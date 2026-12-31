package main

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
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

// openExistingDesktopInstance handles a second launch when the desktop lock is
// held. When the first instance owns a live native window it asks that window
// to come to the front instead of opening another editor in the browser. The
// browser is opened only when the first instance is in browser fallback. If the
// second launch requested a different book, that is reported to the user.
func openExistingDesktopInstance(timeout time.Duration) bool {
	return openExistingDesktopInstanceFor("", timeout)
}

func openExistingDesktopInstanceFor(requestedVault string, timeout time.Duration) bool {
	if timeout <= 0 {
		timeout = 2 * time.Second
	}
	deadline := time.Now().Add(timeout)
	for {
		if inst := getActiveGUIInstance(); inst != nil && inst.URL != "" {
			differentBook := ""
			if requestedVault != "" && inst.Vault != "" && !sameVaultPath(requestedVault, inst.Vault) {
				differentBook = fmt.Sprintf("Il libro richiesto (%s) è diverso da quello già aperto (%s); l'istanza esistente resta sul libro aperto.", requestedVault, inst.Vault)
			}
			if inst.Mode == instanceModeNative {
				if requestDesktopPresent(inst.URL) {
					fmt.Fprintln(os.Stderr, "PubCraft è già in esecuzione: porto in primo piano la finestra esistente.")
					if differentBook != "" {
						fmt.Fprintln(os.Stderr, differentBook)
						showDesktopNotice(differentBook)
					}
					return true
				}
				// During startup the descriptor is already native before the
				// window is ready to be presented. Wait for the presentation
				// hook (or for the descriptor to switch to browser fallback)
				// instead of showing a misleading warning.
				if time.Now().After(deadline) {
					if differentBook != "" {
						fmt.Fprintln(os.Stderr, differentBook)
						showDesktopNotice(differentBook)
					}
					return true
				}
				time.Sleep(50 * time.Millisecond)
				continue
			}
			fmt.Fprintf(os.Stderr, "PubCraft è già in esecuzione: apro l'istanza esistente nel browser (%s).\n", inst.URL)
			if differentBook != "" {
				fmt.Fprintln(os.Stderr, differentBook)
				showDesktopNotice(differentBook)
			}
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

func sameVaultPath(a, b string) bool {
	clean := func(p string) string {
		if abs, err := filepath.Abs(p); err == nil {
			p = abs
		}
		if resolved, err := filepath.EvalSymlinks(p); err == nil {
			p = resolved
		}
		return filepath.Clean(p)
	}
	return clean(a) == clean(b)
}

func requestDesktopPresent(baseURL string) bool {
	target := strings.TrimRight(baseURL, "/") + "/api/desktop-present"
	req, err := http.NewRequest(http.MethodPost, target, strings.NewReader("{}"))
	if err != nil {
		return false
	}
	req.Header.Set("Content-Type", "application/json")
	client := &http.Client{Timeout: time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return false
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	_ = resp.Body.Close()
	return resp.StatusCode >= 200 && resp.StatusCode < 300
}
