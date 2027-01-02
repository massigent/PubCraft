//go:build linux && !amd64 && !arm64

package core

// PubCraft ships Linux builds for amd64 only, and the sigaction layout differs
// on some other architectures. There GLib's SIGCHLD handler is left as it is:
// with GLib before 2.82 the crash described in foreign_signals_linux.go remains
// possible.

func keepGLibSIGCHLDOnSignalStack(uintptr) error { return nil }

func fixSIGCHLDHandler() (bool, error) { return false, nil }
