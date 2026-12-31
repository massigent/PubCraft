package main

import (
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func newTestCloseFlow(query func(token int64), unfreeze func(token int64), terminate func()) *desktopCloseFlow {
	return newDesktopCloseFlow(desktopCloseFlowOptions{
		query:         query,
		unfreeze:      unfreeze,
		terminate:     terminate,
		queryTimeout:  50 * time.Millisecond,
		promptTimeout: 50 * time.Millisecond,
	})
}

func TestDesktopCloseFlowCleanCloseSkipsUnfreeze(t *testing.T) {
	queries := make(chan int64, 1)
	unfrozen := make(chan int64, 1)
	terminated := make(chan struct{}, 1)
	var flow *desktopCloseFlow
	flow = newTestCloseFlow(func(token int64) {
		queries <- token
		go flow.Report(token, false)
	}, func(token int64) {
		unfrozen <- token
	}, func() { terminated <- struct{}{} })

	if flow.Requested() {
		t.Fatal("Requested must let the asynchronous flow own the close")
	}
	select {
	case <-terminated:
	case <-time.After(time.Second):
		t.Fatal("clean close did not terminate")
	}
	select {
	case token := <-unfrozen:
		t.Fatalf("clean close unfroze token %d", token)
	default:
	}
	select {
	case token := <-queries:
		if token != 1 {
			t.Fatalf("token = %d, want 1", token)
		}
	default:
		t.Fatal("query was not invoked")
	}
}

func TestDesktopCloseFlowDirtyStaysOpenAndCanRetry(t *testing.T) {
	queries := make(chan int64, 2)
	unfrozen := make(chan int64, 2)
	terminated := make(chan struct{}, 2)
	flow := newTestCloseFlow(func(token int64) {
		queries <- token
	}, func(token int64) {
		unfrozen <- token
	}, func() {
		terminated <- struct{}{}
	})

	flow.Requested()
	first := <-queries
	flow.Report(first, true)
	if got := <-unfrozen; got != first {
		t.Fatalf("unfreeze token = %d, want %d", got, first)
	}
	select {
	case <-terminated:
		t.Fatal("dirty close terminated the window")
	case <-time.After(10 * time.Millisecond):
	}

	flow.Requested()
	second := <-queries
	if second == first {
		t.Fatalf("retry reused token %d", second)
	}
	flow.Report(second, false)
	select {
	case <-terminated:
	case <-time.After(time.Second):
		t.Fatal("clean retry did not terminate")
	}
	select {
	case got := <-unfrozen:
		t.Fatalf("clean retry unfroze token %d", got)
	default:
	}
}

func TestDesktopCloseFlowErrorStaysOpenAndUnfreezes(t *testing.T) {
	queries := make(chan int64, 1)
	unfrozen := make(chan int64, 1)
	terminated := make(chan struct{}, 1)
	flow := newTestCloseFlow(func(token int64) {
		queries <- token
	}, func(token int64) {
		unfrozen <- token
	}, func() {
		terminated <- struct{}{}
	})
	flow.Requested()
	token := <-queries
	flow.ReportError(token)
	if got := <-unfrozen; got != token {
		t.Fatalf("unfreeze token = %d, want %d", got, token)
	}
	select {
	case <-terminated:
		t.Fatal("error path terminated the window")
	default:
	}
	// A stale clean answer after the error must not close or unfreeze again.
	flow.Report(token, false)
	select {
	case <-terminated:
		t.Fatal("stale clean report closed after error")
	case got := <-unfrozen:
		t.Fatalf("stale clean report unfroze token %d", got)
	default:
	}
}

func TestDesktopCloseFlowTimeoutUnfreezesInsteadOfPrompting(t *testing.T) {
	unfrozen := make(chan int64, 1)
	terminated := make(chan struct{}, 1)
	prompted := make(chan int64, 1)
	flow := newDesktopCloseFlow(desktopCloseFlowOptions{
		query:         func(int64) {},
		unfreeze:      func(token int64) { unfrozen <- token },
		prompt:        func(token int64) { prompted <- token },
		terminate:     func() { terminated <- struct{}{} },
		queryTimeout:  10 * time.Millisecond,
		promptTimeout: 100 * time.Millisecond,
	})
	flow.Requested()
	if token := <-unfrozen; token != 1 {
		t.Fatalf("timeout unfreeze token = %d, want 1", token)
	}
	select {
	case <-prompted:
		t.Fatal("timeout must not offer a discard prompt")
	case <-terminated:
		t.Fatal("timeout must not close the window")
	default:
	}
	// A stale report from the timed-out query must not close or prompt again.
	flow.Report(1, false)
	select {
	case <-terminated:
		t.Fatal("stale clean report closed after timeout")
	case <-prompted:
		t.Fatal("stale report prompted")
	case got := <-unfrozen:
		t.Fatalf("stale report unfroze token %d", got)
	default:
	}
}

func TestDesktopCloseFlowIgnoresDuplicateAndStaleRequests(t *testing.T) {
	queries := make(chan int64, 2)
	var unfreezes atomic.Int32
	flow := newTestCloseFlow(func(token int64) {
		queries <- token
	}, func(int64) { unfreezes.Add(1) }, func() {})
	if flow.Requested() {
		t.Fatal("Requested must let the asynchronous flow own the close")
	}
	if flow.Requested() {
		t.Fatal("second close request must wait for the first check")
	}
	token := <-queries
	if token != 1 {
		t.Fatalf("token = %d, want 1", token)
	}
	flow.Report(token-1, false)
	flow.Decision(token, true)
	if unfreezes.Load() != 1 {
		t.Fatalf("Decision unfreezes = %d, want 1", unfreezes.Load())
	}
	select {
	case got := <-queries:
		t.Fatalf("unexpected second query %d", got)
	default:
	}
}

func TestDesktopCloseScriptsAskTheLivePage(t *testing.T) {
	bridge := desktopBridgeInitScript
	for _, want := range []string{
		"__pubcraftDesktopHasUnsavedChanges",
		"pubcraftDesktopOpenExternal",
		"external(anchor.href)",
		"event.preventDefault()",
	} {
		if !strings.Contains(bridge, want) {
			t.Fatalf("bridge script missing %q", want)
		}
	}
	state := desktopCloseStateScript(42)
	if !strings.Contains(state, "pubcraftDesktopCloseState(42, dirty)") {
		t.Fatalf("state script missing token call: %s", state)
	}
}
