package main

import (
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestVaultWatcherBackoff(t *testing.T) {
	for _, tc := range []struct {
		previous            time.Duration
		changed, subscribed bool
		want                time.Duration
	}{
		{0, false, true, 400 * time.Millisecond},
		{400 * time.Millisecond, false, true, 800 * time.Millisecond},
		{1600 * time.Millisecond, false, true, 2 * time.Second},
		{2 * time.Second, false, true, 2 * time.Second},
		{4 * time.Second, false, false, 5 * time.Second},
		{5 * time.Second, true, false, 400 * time.Millisecond},
	} {
		if got := nextVaultScanDelay(tc.previous, tc.changed, tc.subscribed); got != tc.want {
			t.Errorf("%+v: delay %s", tc, got)
		}
	}
}

func TestVaultWatcherExternalChangesAndClose(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	dir := t.TempDir()
	path := filepath.Join(dir, "chapter.md")
	if err := os.WriteFile(path, []byte("one two"), 0600); err != nil {
		t.Fatal(err)
	}
	setVault(dir)
	initial := getCachedVaultFingerprint(dir).Hash
	ch := make(chan struct{}, 1)
	watchMu.Lock()
	watchClients[ch] = struct{}{}
	watchMu.Unlock()
	defer func() { watchMu.Lock(); delete(watchClients, ch); watchMu.Unlock(); setVault("") }()
	stop := startVaultWatcher()
	defer stop()
	if err := os.WriteFile(path, []byte("external synthetic update"), 0600); err != nil {
		t.Fatal(err)
	}
	deadline := time.NewTimer(4 * time.Second)
	defer deadline.Stop()
	for {
		select {
		case <-ch:
			if getCachedVaultFingerprint(dir).Hash != initial {
				goto changed
			}
		case <-deadline.C:
			t.Fatal("external update never reached SSE subscribers")
		}
	}
changed:
	// A closed project has no files to scan: it still needs an explicit event.
	select {
	case <-ch:
	default:
	}
	setVault("")
	select {
	case <-ch:
	case <-time.After(time.Second):
		t.Fatal("closing a vault did not notify clients")
	}
}

func TestVaultScansCoalescePerDirectory(t *testing.T) {
	invalidateVaultFingerprint()
	a, b := t.TempDir(), t.TempDir()
	started, release, doneA, joined := make(chan struct{}), make(chan struct{}), make(chan struct{}), make(chan struct{})
	var once sync.Once
	defer func() { once.Do(func() { close(release) }); <-doneA }()
	var scans atomic.Int32
	go func() {
		defer close(doneA)
		scanVaultFingerprint(a, true, func(string) VaultFingerprint {
			scans.Add(1)
			close(started)
			<-release
			return VaultFingerprint{Hash: "a"}
		})
	}()
	<-started
	go func() {
		defer close(joined)
		scanVaultFingerprint(a, false, func(string) VaultFingerprint {
			scans.Add(1)
			return VaultFingerprint{Hash: "a"}
		})
	}()
	local := make(chan VaultFingerprint, 1)
	go func() {
		local <- scanVaultFingerprint(b, true, func(string) VaultFingerprint { return VaultFingerprint{Hash: "b"} })
	}()
	select {
	case fp := <-local:
		if fp.Hash != "b" {
			t.Fatal(fp)
		}
	case <-time.After(time.Second):
		t.Fatal("a stalled vault blocked scanning another directory")
	}
	once.Do(func() { close(release) })
	<-doneA
	<-joined
	if scans.Load() != 1 {
		t.Fatalf("same-vault cache miss was not coalesced: %d", scans.Load())
	}
}

func TestVaultScanInvalidationDuringWalk(t *testing.T) {
	dir := t.TempDir()
	invalidateVaultFingerprint()
	scanVaultFingerprint(dir, true, func(string) VaultFingerprint {
		invalidateVaultFingerprint()
		return VaultFingerprint{Hash: "obsolete"}
	})
	vaultFingerprintMu.RLock()
	valid := cachedFingerprintValid
	vaultFingerprintMu.RUnlock()
	if valid {
		t.Fatal("scan published a result invalidated during the walk")
	}
	fresh := scanVaultFingerprint(dir, false, func(string) VaultFingerprint { return VaultFingerprint{Hash: "fresh"} })
	if fresh.Hash != "fresh" {
		t.Fatal("invalidated result was reused")
	}
}

func TestVaultWatcherShutdownWaitIsBounded(t *testing.T) {
	// Simulate a worker stuck in an uninterruptible filesystem operation,
	// without actually mounting or stalling a filesystem in the test.
	done := make(chan struct{})
	waitForVaultWatcher(done, time.Millisecond)
	close(done)
	waitForVaultWatcher(done, time.Hour)
}

func TestVaultFingerprintCachesEmptyVault(t *testing.T) {
	dir := t.TempDir()
	invalidateVaultFingerprint()
	got := getCachedVaultFingerprint(dir)
	if got.FileCount != 0 {
		t.Fatal(got)
	}
	vaultFingerprintMu.RLock()
	valid := cachedFingerprintValid && cachedVaultDir == dir
	vaultFingerprintMu.RUnlock()
	if !valid {
		t.Fatal("empty vault treated as perpetual cache miss")
	}
	invalidateVaultFingerprint()
	vaultFingerprintMu.RLock()
	valid = cachedFingerprintValid
	vaultFingerprintMu.RUnlock()
	if valid {
		t.Fatal("invalidation left cache valid")
	}
}
