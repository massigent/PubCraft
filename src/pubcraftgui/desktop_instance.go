package main

import (
	"os"
	"path/filepath"

	"github.com/gofrs/flock"
)

// acquireDesktopInstance takes an OS-backed exclusive lock in the user's
// private configuration directory. The lock is released by the kernel even if
// the process crashes, so an old lock file cannot strand the application.
func acquireDesktopInstance() (release func(), acquired bool, err error) {
	dir := getPubCraftConfigDir()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, false, err
	}
	if err := os.Chmod(dir, 0o700); err != nil {
		return nil, false, err
	}
	path := filepath.Join(dir, "desktop-window.lock")
	if err := ensurePrivateLockFile(path); err != nil {
		return nil, false, err
	}
	lock := flock.New(path)
	ok, err := lock.TryLock()
	if err != nil {
		return nil, false, err
	}
	if !ok {
		return nil, false, nil
	}
	return func() { _ = lock.Unlock() }, true, nil
}

func ensurePrivateLockFile(path string) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return err
	}
	closeErr := f.Close()
	if closeErr != nil {
		return closeErr
	}
	if err := os.Chmod(path, 0o600); err != nil {
		return err
	}
	return nil
}
