package main

import (
	"strings"
	"testing"
	"time"
)

func newTestCloseFlow(query func(token int64), prompt func(token int64), terminate func()) *desktopCloseFlow {
	return newDesktopCloseFlow(desktopCloseFlowOptions{
		query:         query,
		prompt:        prompt,
		terminate:     terminate,
		queryTimeout:  50 * time.Millisecond,
		promptTimeout: 50 * time.Millisecond,
	})
}

func TestDesktopCloseFlowCleanCloseSkipsPrompt(t *testing.T) {
	queries := make(chan int64, 1)
	prompted := make(chan struct{}, 1)
	terminated := make(chan struct{}, 1)
	var flow *desktopCloseFlow
	flow = newTestCloseFlow(func(token int64) {
		queries <- token
		go flow.Report(token, false)
	}, func(int64) {
		prompted <- struct{}{}
	}, func() { terminated <- struct{}{} })

	flow.Requested()
	select {
	case <-terminated:
	case <-time.After(time.Second):
		t.Fatal("clean close did not terminate")
	}
	select {
	case <-prompted:
		t.Fatal("clean close prompted")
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

func TestDesktopCloseFlowDirtyPromptCancelThenConfirm(t *testing.T) {
	queries := make(chan int64, 2)
	prompts := make(chan int64, 2)
	terminated := make(chan struct{}, 2)
	flow := newTestCloseFlow(func(token int64) {
		queries <- token
	}, func(token int64) {
		prompts <- token
	}, func() {
		terminated <- struct{}{}
	})

	flow.Requested()
	first := <-queries
	flow.Report(first, true)
	if got := <-prompts; got != first {
		t.Fatalf("prompt token = %d, want %d", got, first)
	}
	flow.Decision(first, false)
	select {
	case <-terminated:
		t.Fatal("cancel terminated the window")
	case <-time.After(10 * time.Millisecond):
	}

	flow.Requested()
	second := <-queries
	if second == first {
		t.Fatalf("retry reused token %d", second)
	}
	flow.Report(second, true)
	if got := <-prompts; got != second {
		t.Fatalf("prompt token = %d, want %d", got, second)
	}
	flow.Decision(second, true)
	select {
	case <-terminated:
	case <-time.After(time.Second):
		t.Fatal("confirmed dirty close did not terminate")
	}
}

func TestDesktopCloseFlowTimeoutAsksInsteadOfDiscarding(t *testing.T) {
	prompted := make(chan int64, 1)
	terminated := make(chan struct{}, 1)
	flow := newDesktopCloseFlow(desktopCloseFlowOptions{
		query:         func(int64) {},
		prompt:        func(token int64) { prompted <- token },
		terminate:     func() { terminated <- struct{}{} },
		queryTimeout:  10 * time.Millisecond,
		promptTimeout: 100 * time.Millisecond,
	})
	flow.Requested()
	if token := <-prompted; token != 1 {
		t.Fatalf("timeout prompt token = %d, want 1", token)
	}
	select {
	case <-terminated:
		t.Fatal("a page that cannot answer must not close without confirmation")
	default:
	}
	flow.Decision(1, false)
	// A stale report from the timed-out query must not close or prompt again.
	flow.Report(1, false)
	select {
	case <-terminated:
		t.Fatal("stale clean report bypassed confirmation")
	case <-prompted:
		t.Fatal("stale report prompted twice")
	default:
	}
}

func TestDesktopCloseFlowIgnoresDuplicateAndStaleRequests(t *testing.T) {
	queries := make(chan int64, 2)
	flow := newTestCloseFlow(func(token int64) {
		queries <- token
	}, func(int64) {}, func() {})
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
	prompt := desktopClosePromptScript(42)
	if !strings.Contains(prompt, "pubcraftDesktopCloseDecision(42, !!ok)") {
		t.Fatalf("prompt script missing decision call: %s", prompt)
	}
}
