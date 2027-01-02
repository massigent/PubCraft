//go:build linux && (amd64 || arm64)

package core

import (
	"errors"
	"fmt"
	"syscall"
	"unsafe"

	"github.com/ebitengine/purego"
)

const saOnStack = 0x08000000

// kernelSigaction is the rt_sigaction layout on linux/amd64 and linux/arm64.
type kernelSigaction struct {
	handler, flags, restorer uintptr
	mask                     uint64
}

func rtSigaction(sig syscall.Signal, set, old *kernelSigaction) error {
	_, _, errno := syscall.RawSyscall6(syscall.SYS_RT_SIGACTION, uintptr(sig),
		uintptr(unsafe.Pointer(set)), uintptr(unsafe.Pointer(old)), unsafe.Sizeof(uint64(0)), 0, 0)
	if errno != 0 {
		return errno
	}
	return nil
}

// fixSIGCHLDHandler adds SA_ONSTACK to the installed SIGCHLD handler if it is
// missing, and reports whether it had to. If GLib removes its handler between
// the two calls, the stale one is put back: it only sets a flag and wakes
// GLib's worker, so that is harmless.
func fixSIGCHLDHandler() (changed bool, err error) {
	var act kernelSigaction
	if err := rtSigaction(syscall.SIGCHLD, nil, &act); err != nil {
		return false, fmt.Errorf("webview: read SIGCHLD handler: %w", err)
	}
	if act.handler <= 1 || act.flags&saOnStack != 0 { // SIG_DFL, SIG_IGN or already safe
		return false, nil
	}
	act.flags |= saOnStack
	if err := rtSigaction(syscall.SIGCHLD, &act, nil); err != nil {
		return false, fmt.Errorf("webview: set SA_ONSTACK on SIGCHLD handler: %w", err)
	}
	return true, nil
}

// exitedChild starts a trivial child and returns once it has exited, without
// reaping it.
func exitedChild() (pid int, err error) {
	pid, err = syscall.ForkExec("/bin/sh", []string{"sh", "-c", ":"}, nil)
	if err != nil {
		return 0, fmt.Errorf("webview: start helper child: %w", err)
	}
	const (
		pPID    = 1
		wExited = 4
		wNoWait = 0x01000000
	)
	for {
		_, _, errno := syscall.Syscall6(syscall.SYS_WAITID, pPID, uintptr(pid), 0, wExited|wNoWait, 0, 0)
		switch errno {
		case 0:
			return pid, nil
		case syscall.EINTR:
			continue
		}
		reapChild(pid)
		return 0, fmt.Errorf("webview: wait for helper child: %w", errno)
	}
}

// reapChild collects an exited child; it is a no-op if GLib already did.
func reapChild(pid int) {
	for {
		_, err := syscall.Wait4(pid, nil, syscall.WNOHANG, nil)
		if !errors.Is(err, syscall.EINTR) {
			return
		}
	}
}

// keepGLibSIGCHLDOnSignalStack makes GLib's SIGCHLD handler safe in a Go
// process. GLib before 2.82 installs it without SA_ONSTACK when it cannot use
// pidfds (always before 2.74, e.g. Ubuntu 22.04). A child exiting while the
// thread runs Go code then pushes the signal frame onto a small goroutine stack
// and overwrites the neighbouring one.
//
// GLib installs the handler with its first child watch and resets it with the
// last, so when the handler needed fixing one watch is deliberately never
// released: the corrected flags then last for the life of the process. The
// watch is for a child that has already exited, because GLib reaps it at once
// and never looks at it again; a watch for any other pid makes GLib warn about
// ECHILD. Must run before WebKitGTK starts its first process.
//
// With GLib 2.74 to 2.80 a handler can still appear later if pidfd_open fails
// transiently (e.g. no free descriptors); load-changed rechecks for that.
//
// Do not extend this to JavaScriptCore's SIGUSR1 handler, which checks that it
// runs on the thread's own stack.
func keepGLibSIGCHLDOnSignalStack(glib uintptr) error {
	var childWatchSourceNew func(pid int32) uintptr
	var sourceUnref func(source uintptr)
	purego.RegisterLibFunc(&childWatchSourceNew, glib, "g_child_watch_source_new")
	purego.RegisterLibFunc(&sourceUnref, glib, "g_source_unref")

	pid, err := exitedChild()
	if err != nil {
		return err
	}
	defer reapChild(pid)
	source := childWatchSourceNew(int32(pid))
	if source == 0 {
		return errors.New("webview: g_child_watch_source_new failed")
	}
	changed, err := fixSIGCHLDHandler()
	if err != nil || !changed {
		sourceUnref(source) // also removes a handler that could not be fixed
	}
	return err
}
