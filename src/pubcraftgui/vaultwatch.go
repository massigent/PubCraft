package main

import (
	"context"
	"time"
)

var vaultWatcherWake = make(chan struct{}, 1)

func wakeVaultWatcher() {
	select {
	case vaultWatcherWake <- struct{}{}:
	default:
	}
}

// Keep the portable external-editor fallback: no platform-specific dependency
// or file-descriptor limit for large vaults. Internal invalidations and new SSE
// subscribers wake it immediately; an unchanged vault backs off instead of
// being walked 2.5 times per second for the lifetime of the application.
func nextVaultScanDelay(previous time.Duration, changed, subscribed bool) time.Duration {
	const active = 400 * time.Millisecond
	limit := 5 * time.Second
	if subscribed {
		limit = 2 * time.Second
	}
	if changed || previous < active {
		return active
	}
	next := previous * 2
	if next > limit {
		next = limit
	}
	return next
}

func startVaultWatcher() context.CancelFunc {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		timer := time.NewTimer(0)
		defer timer.Stop()
		var lastDir, lastHash string
		var ready bool
		var delay time.Duration
		for {
			select {
			case <-ctx.Done():
				return
			case <-vaultWatcherWake:
				if delay == 0 {
					continue // An immediate/debounced scan is already pending.
				}
				// Coalesce bursts of saves/reorders without delaying a direct
				// fingerprint read. Reset works on the project's Go 1.23 minimum.
				if !timer.Stop() {
					select {
					case <-timer.C:
					default:
					}
				}
				timer.Reset(80 * time.Millisecond)
				delay = 0
				continue
			case <-timer.C:
			}
			dir := getVaultDir()
			changed := dir != lastDir
			if dir != "" {
				fp := refreshVaultFingerprint(dir, true)
				if dir != getVaultDir() {
					timer.Reset(0)
					continue
				}
				changed = changed || (ready && fp.Hash != lastHash)
				lastHash = fp.Hash
				ready = true
			} else {
				ready = false
				lastHash = ""
			}
			if changed {
				broadcastWatchChange()
			}
			lastDir = dir
			watchMu.Lock()
			subscribed := len(watchClients) > 0
			watchMu.Unlock()
			delay = nextVaultScanDelay(delay, changed, subscribed)
			timer.Reset(delay)
		}
	}()
	return func() {
		cancel()
		waitForVaultWatcher(done, time.Second)
	}
}

func waitForVaultWatcher(done <-chan struct{}, timeout time.Duration) {
	// A stalled network filesystem must not prevent the application exiting.
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case <-done:
	case <-timer.C:
	}
}
