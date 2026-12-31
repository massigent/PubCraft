package main

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestDesktopInstanceLockExcludesSecondOwnerAndReleases(t *testing.T) {
	config := t.TempDir()
	t.Setenv("PUBCRAFT_CONFIG_DIR", config)
	unlock, acquired, err := acquireDesktopInstance()
	if err != nil || !acquired {
		t.Fatalf("first acquire = (%v, %v), want acquired", acquired, err)
	}
	lockPath := filepath.Join(config, "desktop-window.lock")
	info, err := os.Stat(lockPath)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Fatalf("lock permissions = %o, want 600", info.Mode().Perm())
	}
	unlock2, acquired, err := acquireDesktopInstance()
	if err != nil || acquired {
		if unlock2 != nil {
			unlock2()
		}
		t.Fatalf("second acquire = (%v, %v), want locked", acquired, err)
	}
	unlock()
	unlock3, acquired, err := acquireDesktopInstance()
	if err != nil || !acquired {
		t.Fatalf("acquire after release = (%v, %v), want acquired", acquired, err)
	}
	unlock3()
}
