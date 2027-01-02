//go:build linux && (amd64 || arm64)

package core

import (
	"errors"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/ebitengine/purego"
)

const sigchldHelperEnv = "GLAZE_TEST_SIGCHLD_HELPER"

// The scenarios change process-wide signal state and a regression kills the
// process, so each one runs in a child. GLib warnings are fatal there.
func TestGLibSIGCHLDHandlerWithRealChildExits(t *testing.T) {
	if _, err := openFirst("libglib-2.0.so.0"); err != nil {
		t.Skip(err)
	}
	for _, mode := range []string{"guard", "recheck"} {
		t.Run(mode, func(t *testing.T) {
			cmd := exec.Command(os.Args[0], "-test.run=^TestSIGCHLDHelperProcess$", "-test.v", "-test.timeout=60s")
			cmd.Env = append(os.Environ(), sigchldHelperEnv+"="+mode, "G_DEBUG=fatal-warnings")
			out, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("helper: %v\n%s", err, out)
			}
			if !strings.Contains(string(out), "--- PASS: TestSIGCHLDHelperProcess") {
				t.Fatalf("helper did not run:\n%s", out)
			}
			if strings.Contains(string(out), "WARNING") || strings.Contains(string(out), "CRITICAL") {
				t.Fatalf("GLib complained:\n%s", out)
			}
			t.Logf("%s", out)
		})
	}
}

func TestSIGCHLDHelperProcess(t *testing.T) {
	mode := os.Getenv(sigchldHelperEnv)
	if mode == "" {
		t.Skip("helper for TestGLibSIGCHLDHandlerWithRealChildExits")
	}
	glib, err := openFirst("libglib-2.0.so.0")
	if err != nil {
		t.Fatal(err)
	}
	var newWatch func(int32) uintptr
	var unref func(uintptr)
	purego.RegisterLibFunc(&newWatch, glib, "g_child_watch_source_new")
	purego.RegisterLibFunc(&unref, glib, "g_source_unref")
	goHandler := readSIGCHLD(t).handler

	if mode == "guard" {
		if err := keepGLibSIGCHLDOnSignalStack(glib); err != nil {
			t.Fatal(err)
		}
		// The last of WebKitGTK's own watches going away must not reset it.
		child := startSleeper(t)
		unref(newWatch(int32(child.Process.Pid)))
		_ = child.Process.Kill()
		_ = child.Wait()
	}

	// A watched child, as WebKitGTK has for each of its processes.
	watched := startSleeper(t)
	watch := newWatch(int32(watched.Process.Pid))
	if mode == "recheck" {
		// No guard, as when GLib's pidfd path fails only later on.
		if _, err := fixSIGCHLDHandler(); err != nil {
			t.Fatal(err)
		}
	}
	act := readSIGCHLD(t)
	glibHandler := act.handler > 1 && act.handler != goHandler
	t.Logf("GLib handler installed: %v, flags %#x", glibHandler, act.flags)
	if act.handler > 1 && act.flags&saOnStack == 0 {
		t.Fatalf("SIGCHLD handler flags %#x lack SA_ONSTACK", act.flags)
	}

	exitChildrenUnderLoad(t, 2*time.Second)

	// GLib must still notice its own child: without an attached main context
	// only GLib before 2.78 reaps it from the signal, so wait for it if it does.
	_ = syscall.Kill(watched.Process.Pid, syscall.SIGKILL)
	if glibHandler && glibReapsUnattached(glib) {
		deadline := time.Now().Add(10 * time.Second)
		for !errors.Is(syscall.Kill(watched.Process.Pid, 0), syscall.ESRCH) {
			if time.Now().After(deadline) {
				t.Fatal("GLib did not reap its child after SIGCHLD")
			}
			time.Sleep(5 * time.Millisecond)
		}
	} else {
		_ = watched.Wait()
	}
	if act := readSIGCHLD(t); act.handler > 1 && act.flags&saOnStack == 0 {
		t.Fatalf("SIGCHLD handler lost SA_ONSTACK: flags %#x", act.flags)
	}
	unref(watch)
}

func glibReapsUnattached(glib uintptr) bool {
	var checkVersion func(major, minor, micro uint32) uintptr
	purego.RegisterLibFunc(&checkVersion, glib, "glib_check_version")
	return checkVersion(2, 77, 0) != 0 // non-NULL: older than requested
}

func readSIGCHLD(t *testing.T) kernelSigaction {
	t.Helper()
	var act kernelSigaction
	if err := rtSigaction(syscall.SIGCHLD, nil, &act); err != nil {
		t.Fatal(err)
	}
	return act
}

func startSleeper(t *testing.T) *exec.Cmd {
	t.Helper()
	cmd := exec.Command("/bin/sh", "-c", "exec sleep 60")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	return cmd
}

// exitChildrenUnderLoad lets children exit while every thread is running
// goroutines with small stacks, which is when a bad handler corrupts memory.
func exitChildrenUnderLoad(t *testing.T, d time.Duration) {
	t.Helper()
	stop := make(chan struct{})
	var wg sync.WaitGroup
	for range 400 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			x := 1
			for {
				select {
				case <-stop:
					return
				default:
				}
				for i := range 2000 {
					x = x*31 + i
				}
				runtime.Gosched()
			}
		}()
	}
	exits := 0
	for deadline := time.Now().Add(d); time.Now().Before(deadline); exits++ {
		if err := exec.Command("/bin/sh", "-c", ":").Run(); err != nil {
			t.Errorf("child %d: %v", exits, err)
			break
		}
	}
	close(stop)
	wg.Wait()
	t.Logf("%d children exited under load", exits)
}
