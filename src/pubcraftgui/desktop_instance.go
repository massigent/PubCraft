package main

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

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

// openExistingDesktopInstance reopens the URL of the already-running instance
// in the system browser. This is used when the desktop lock is held, including
// after the first launch fell back to the browser (no display/WebKit or the
// editor did not become ready): the lock stays held by that server, so the
// user needs a working window rather than a misleading "close the existing
// window" error. It waits briefly for instance.json because the lock is taken
// just before the HTTP server writes its descriptor.
func openExistingDesktopInstance(timeout time.Duration) bool {
	if timeout <= 0 {
		timeout = 2 * time.Second
	}
	deadline := time.Now().Add(timeout)
	for {
		if inst := getActiveGUIInstance(); inst != nil && inst.URL != "" {
			fmt.Fprintf(os.Stderr, "PubCraft è già in esecuzione: apro l'istanza esistente nel browser (%s).\n", inst.URL)
			if err := openPath(inst.URL); err != nil {
				fmt.Fprintf(os.Stderr, "Avviso: impossibile aprire il browser per l'istanza esistente: %v\n", err)
				showDesktopNotice(fmt.Sprintf("PubCraft è già in esecuzione, ma non è stato possibile aprire il browser su %s:\n%v", inst.URL, err))
			}
			return true
		}
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(50 * time.Millisecond)
	}
}
