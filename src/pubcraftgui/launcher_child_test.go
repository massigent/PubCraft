package main

import (
	"bufio"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"testing"
	"time"
)

// Exercise the real subprocess: EOF is meaningful only in the opt-in child mode.
func TestLauncherChildStdinLifetime(t *testing.T) {
	root := t.TempDir()
	binary := filepath.Join(root, "pubcraftgui")
	if runtime.GOOS == "windows" {
		binary += ".exe"
	}
	build := exec.Command("go", "build", "-o", binary, ".")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	for _, child := range []bool{true, false} {
		name := "ordinary"
		if child {
			name = "launcher"
		}
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, binary)
			config := filepath.Join(root, name)
			cmd.Env = append(os.Environ(), "HOME="+config, "PUBCRAFT_CONFIG_DIR="+config,
				"PUBCRAFTGUI_NO_BROWSER=1", "PUBCRAFTGUI_LISTEN=127.0.0.1:0", "PUBCRAFTGUI_LAUNCHER_CHILD=0")
			var openerMarker string
			if child {
				// An unsafe inherited listen address must not control a launcher child.
				cmd.Env = append(cmd.Env, "PUBCRAFTGUI_LISTEN=not-a-listen-address", "PUBCRAFTGUI_LAUNCHER_CHILD=1")
				if runtime.GOOS == "linux" {
					// A harmless fake opener lets us check suppression even if a browser
					// would otherwise be available on the test machine.
					dir := filepath.Join(root, "opener")
					if err := os.MkdirAll(dir, 0700); err != nil {
						t.Fatal(err)
					}
					openerMarker = filepath.Join(dir, "invoked")
					if err := os.WriteFile(filepath.Join(dir, "xdg-open"), []byte("#!/bin/sh\nprintf invoked > \"$PUBCRAFT_TEST_OPEN_MARKER\"\n"), 0700); err != nil {
						t.Fatal(err)
					}
					cmd.Env = append(cmd.Env, "PATH="+dir, "PUBCRAFTGUI_NO_BROWSER=0", "PUBCRAFT_TEST_OPEN_MARKER="+openerMarker)
				}
			}
			stdin, err := cmd.StdinPipe()
			if err != nil {
				t.Fatal(err)
			}
			stdout, err := cmd.StdoutPipe()
			if err != nil {
				t.Fatal(err)
			}
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			done := make(chan error, 1)
			go func() { done <- cmd.Wait() }()
			defer func() { _ = cmd.Process.Kill(); <-done }()
			ready := make(chan string, 1)
			go func() {
				s := bufio.NewScanner(stdout)
				for s.Scan() {
					if regexp.MustCompile(`^PubCraft GUI: http://127\.0\.0\.1:[1-9][0-9]*$`).MatchString(s.Text()) {
						ready <- s.Text()
					}
				}
			}()
			select {
			case <-ready:
			case <-ctx.Done():
				t.Fatal("server did not announce loopback readiness")
			}
			if openerMarker != "" {
				time.Sleep(900 * time.Millisecond) // browser launch is delayed 400 ms
				if _, err := os.Stat(openerMarker); !os.IsNotExist(err) {
					t.Fatalf("launcher child invoked the browser opener: %v", err)
				}
			}
			if err := stdin.Close(); err != nil {
				t.Fatal(err)
			}
			if child {
				select {
				case err := <-done:
					done <- err // leave the result for deferred cleanup
					if err != nil {
						t.Fatalf("child exit: %v", err)
					}
					if _, err := os.Stat(filepath.Join(config, "instance.json")); !os.IsNotExist(err) {
						t.Fatalf("instance descriptor remains: %v", err)
					}
				case <-time.After(5 * time.Second):
					t.Fatal("launcher child ignored EOF")
				}
			} else {
				select {
				case err := <-done:
					done <- err
					t.Fatalf("ordinary GUI exited on stdin EOF: %v", err)
				case <-time.After(500 * time.Millisecond):
				}
			}
		})
	}
}
