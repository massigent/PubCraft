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

func TestDesktopCloseFlowDirtyPromptsThenCancelRetryAndConfirm(t *testing.T) {
	queries := make(chan int64, 2)
	prompts := make(chan desktopClosePrompt, 2)
	unfrozen := make(chan int64, 2)
	terminated := make(chan struct{}, 2)
	flow := newDesktopCloseFlow(desktopCloseFlowOptions{
		query:        func(token int64) { queries <- token },
		unfreeze:     func(token int64) { unfrozen <- token },
		promptDetail: func(_ int64, p desktopClosePrompt) { prompts <- p },
		terminate:    func() { terminated <- struct{}{} },
		queryTimeout: 50 * time.Millisecond,
	})
	flow.Requested()
	first := <-queries
	flow.ReportReasons(first, true, []string{"chapter-dirty"})
	if got := <-unfrozen; got != first {
		t.Fatalf("dirty unfreeze token = %d, want %d", got, first)
	}
	prompt := <-prompts
	if len(prompt.Reasons) != 1 || prompt.Reasons[0] != "chapter-dirty" {
		t.Fatalf("prompt reasons = %v", prompt.Reasons)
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
	<-unfrozen
	<-prompts
	flow.Decision(second, true)
	select {
	case <-terminated:
	case <-time.After(time.Second):
		t.Fatal("confirmed dirty close did not terminate")
	}
}

func TestDesktopCloseFlowErrorStaysOpenAndUnfreezes(t *testing.T) {
	queries := make(chan int64, 1)
	unfrozen := make(chan int64, 1)
	terminated := make(chan struct{}, 1)
	prompted := make(chan struct{}, 1)
	flow := newDesktopCloseFlow(desktopCloseFlowOptions{
		query:        func(token int64) { queries <- token },
		unfreeze:     func(token int64) { unfrozen <- token },
		prompt:       func(int64) { prompted <- struct{}{} },
		terminate:    func() { terminated <- struct{}{} },
		queryTimeout: 50 * time.Millisecond,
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
	case <-prompted:
		t.Fatal("error path prompted")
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

func TestDesktopCloseFlowTimeoutUnfreezesAndAsksConfirmation(t *testing.T) {
	unfrozen := make(chan int64, 1)
	terminated := make(chan struct{}, 1)
	prompts := make(chan desktopClosePrompt, 1)
	decisions := make(chan int64, 1)
	flow := newDesktopCloseFlow(desktopCloseFlowOptions{
		query:         func(int64) {},
		unfreeze:      func(token int64) { unfrozen <- token },
		promptDetail:  func(_ int64, p desktopClosePrompt) { prompts <- p },
		terminate:     func() { terminated <- struct{}{} },
		onDecision:    func(confirmed bool) { decisions <- 1 },
		queryTimeout:  10 * time.Millisecond,
		promptTimeout: 500 * time.Millisecond,
	})
	flow.Requested()
	if token := <-unfrozen; token != 1 {
		t.Fatalf("timeout unfreeze token = %d, want 1", token)
	}
	select {
	case p := <-prompts:
		if !p.TimedOut {
			t.Fatal("timeout prompt must be marked TimedOut")
		}
	case <-time.After(time.Second):
		t.Fatal("timeout did not prompt")
	}
	select {
	case <-terminated:
		t.Fatal("timeout must not close the window without confirmation")
	default:
	}
	// Default answer (or prompt timeout) keeps the window open.
	flow.Decision(1, false)
	select {
	case <-decisions:
	case <-time.After(time.Second):
		t.Fatal("cancel decision was not reported")
	}
	select {
	case <-terminated:
		t.Fatal("cancel decision terminated the window")
	default:
	}
	// A stale report from the timed-out query must not close or prompt again.
	flow.Report(1, false)
	select {
	case <-terminated:
		t.Fatal("stale clean report closed after timeout")
	case <-prompts:
		t.Fatal("stale report prompted twice")
	default:
	}
}

func TestDesktopCloseFlowTimeoutConfirmCloses(t *testing.T) {
	prompts := make(chan int64, 1)
	terminated := make(chan struct{}, 1)
	flow := newDesktopCloseFlow(desktopCloseFlowOptions{
		query:         func(int64) {},
		prompt:        func(token int64) { prompts <- token },
		terminate:     func() { terminated <- struct{}{} },
		queryTimeout:  10 * time.Millisecond,
		promptTimeout: time.Second,
	})
	flow.Requested()
	token := <-prompts
	flow.Decision(token, true)
	select {
	case <-terminated:
	case <-time.After(time.Second):
		t.Fatal("explicit confirm after timeout did not terminate")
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
	flow.Decision(token, true) // wrong state: ignored
	if unfreezes.Load() != 0 {
		t.Fatalf("Decision during check unfreezes = %d, want 0", unfreezes.Load())
	}
	select {
	case got := <-queries:
		t.Fatalf("unexpected second query %d", got)
	default:
	}
}

func TestDesktopCloseFlowDeadRendererAllowsClose(t *testing.T) {
	var queries atomic.Int32
	var unfreezes atomic.Int32
	terminated := make(chan struct{}, 2)
	flow := newTestCloseFlow(func(int64) { queries.Add(1) }, func(int64) { unfreezes.Add(1) }, func() { terminated <- struct{}{} })
	flow.RendererGone()
	if !flow.RendererDead() {
		t.Fatal("RendererDead must report dead renderer")
	}
	flow.Requested()
	select {
	case <-terminated:
	case <-time.After(time.Second):
		t.Fatal("dead renderer did not allow close")
	}
	if queries.Load() != 0 || unfreezes.Load() != 0 {
		t.Fatalf("dead renderer queried/unfroze page: queries=%d unfreezes=%d", queries.Load(), unfreezes.Load())
	}
}

func TestDesktopCloseFlowRendererGoneDuringCheckTerminates(t *testing.T) {
	queries := make(chan int64, 1)
	terminated := make(chan struct{}, 1)
	flow := newTestCloseFlow(func(token int64) { queries <- token }, func(int64) {}, func() { terminated <- struct{}{} })
	flow.Requested()
	<-queries
	flow.RendererGone()
	select {
	case <-terminated:
	case <-time.After(time.Second):
		t.Fatal("renderer death during close check did not terminate")
	}
}

func TestDesktopClosePromptMessagesAreExplicitAndDefaultSafe(t *testing.T) {
	dirty := desktopClosePromptMessage(desktopClosePrompt{Reasons: []string{"chapter-dirty", "note-dirty"}})
	for _, want := range []string{"modifiche non salvate", "chapter-dirty", "note-dirty", "Resta aperta", "Chiudi comunque", "perdere il testo non salvato"} {
		if !strings.Contains(dirty, want) {
			t.Fatalf("dirty prompt missing %q: %s", want, dirty)
		}
	}
	timeout := desktopClosePromptMessage(desktopClosePrompt{TimedOut: true})
	for _, want := range []string{"non risponde", "Resta aperta", "Chiudi comunque", "perdere il testo non salvato"} {
		if !strings.Contains(timeout, want) {
			t.Fatalf("timeout prompt missing %q: %s", want, timeout)
		}
	}
	gone := desktopClosePromptMessage(desktopClosePrompt{RendererGone: true, Reasons: []string{"other-client:chapter"}})
	for _, want := range []string{"non funziona più", "modifiche non salvate", "Motivo: other-client:chapter", "PubCraft", "altre schede", "salvare", "Salvale prima", "Resta aperta", "Chiudi comunque"} {
		if !strings.Contains(gone, want) {
			t.Fatalf("renderer-gone prompt missing %q: %s", want, gone)
		}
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

func TestDesktopCloseFlowOtherClientDirtyPromptsAndExcludesOwnPage(t *testing.T) {
	queries := make(chan int64, 1)
	prompts := make(chan desktopClosePrompt, 1)
	unfrozen := make(chan int64, 1)
	terminated := make(chan struct{}, 1)
	excluded := make(chan string, 1)
	flow := newDesktopCloseFlow(desktopCloseFlowOptions{
		query:    func(token int64) { queries <- token },
		unfreeze: func(token int64) { unfrozen <- token },
		promptDetail: func(_ int64, p desktopClosePrompt) {
			prompts <- p
		},
		otherDrafts: func(excludeClientID string) []string {
			excluded <- excludeClientID
			if excludeClientID != "tab_own" {
				return []string{"wrong-client-excluded"}
			}
			return []string{"other-client:chapter"}
		},
		terminate:     func() { terminated <- struct{}{} },
		queryTimeout:  time.Second,
		promptTimeout: time.Second,
	})
	flow.Requested()
	token := <-queries
	flow.ReportSnapshot(token, false, nil, "tab_own")
	if got := <-unfrozen; got != token {
		t.Fatalf("other-client dirty unfreeze token = %d, want %d", got, token)
	}
	if got := <-excluded; got != "tab_own" {
		t.Fatalf("excluded client id = %q, want tab_own", got)
	}
	select {
	case p := <-prompts:
		if len(p.Reasons) != 1 || p.Reasons[0] != "other-client:chapter" {
			t.Fatalf("prompt reasons = %v, want other client reason", p.Reasons)
		}
	case <-time.After(time.Second):
		t.Fatal("other dirty client did not prompt")
	}
	flow.Decision(token, true)
	select {
	case <-terminated:
	case <-time.After(time.Second):
		t.Fatal("explicit confirm with other dirty client did not terminate")
	}
}

func TestGetAnyClientDirtyExceptExcludesOwnPage(t *testing.T) {
	clientDirtyMu.Lock()
	old := dirtyClients
	dirtyClients = map[string]clientDirtyEntry{
		"own":   {Dirty: true, Description: "chapter", Vault: "/book", UpdatedAt: time.Now()},
		"other": {Dirty: true, Description: "note", Vault: "/book", UpdatedAt: time.Now()},
	}
	clientDirtyMu.Unlock()
	t.Cleanup(func() {
		clientDirtyMu.Lock()
		dirtyClients = old
		clientDirtyMu.Unlock()
	})
	dirty, desc, _ := getAnyClientDirtyExcept("own")
	if !dirty || desc != "note" {
		t.Fatalf("getAnyClientDirtyExcept(own) = (%v, %q), want other note", dirty, desc)
	}
	clientDirtyMu.Lock()
	delete(dirtyClients, "other")
	clientDirtyMu.Unlock()
	if dirty, desc, _ := getAnyClientDirtyExcept("own"); dirty || desc != "" {
		t.Fatalf("getAnyClientDirtyExcept(own) after clearing other = (%v, %q), want clean", dirty, desc)
	}
}

func TestDesktopCloseFlowPromptTimeoutCancelsDialogAndIgnoresLateConfirm(t *testing.T) {
	queries := make(chan int64, 2)
	prompts := make(chan int64, 2)
	cancels := make(chan int64, 2)
	decisions := make(chan bool, 2)
	terminated := make(chan struct{}, 2)
	flow := newDesktopCloseFlow(desktopCloseFlowOptions{
		query:         func(token int64) { queries <- token },
		prompt:        func(token int64) { prompts <- token },
		cancelPrompt:  func(token int64) { cancels <- token },
		onDecision:    func(confirmed bool) { decisions <- confirmed },
		terminate:     func() { terminated <- struct{}{} },
		queryTimeout:  time.Second,
		promptTimeout: 40 * time.Millisecond,
	})
	flow.Requested()
	token := <-queries
	flow.Report(token, true)
	if got := <-prompts; got != token {
		t.Fatalf("prompt token = %d, want %d", got, token)
	}
	select {
	case got := <-cancels:
		if got != token {
			t.Fatalf("cancel token = %d, want %d", got, token)
		}
	case <-time.After(time.Second):
		t.Fatal("prompt timeout did not cancel/dismiss the stale native dialog")
	}
	select {
	case confirmed := <-decisions:
		if confirmed {
			t.Fatal("prompt timeout reported confirmed close")
		}
	case <-time.After(time.Second):
		t.Fatal("prompt timeout did not report stay-open decision")
	}
	// A late "Chiudi comunque" from the expired dialog must be ignored.
	flow.Decision(token, true)
	select {
	case <-terminated:
		t.Fatal("late confirm on an expired prompt closed the window")
	case <-time.After(30 * time.Millisecond):
	}
	// The flow must allow a fresh attempt instead of staying wedged.
	flow.Requested()
	next := <-queries
	if next == token {
		t.Fatalf("retry reused token %d", token)
	}
	flow.Report(next, false)
	select {
	case <-terminated:
	case <-time.After(time.Second):
		t.Fatal("fresh clean retry did not close")
	}
}

func TestDesktopCloseFlowDeadRendererWithDraftsPromptsAndConfirmCloses(t *testing.T) {
	var queries atomic.Int32
	var unfreezes atomic.Int32
	prompts := make(chan int64, 1)
	promptDetails := make(chan desktopClosePrompt, 1)
	terminated := make(chan struct{}, 1)
	excludes := make(chan string, 1)
	var flow *desktopCloseFlow
	flow = newDesktopCloseFlow(desktopCloseFlowOptions{
		query:        func(int64) { queries.Add(1) },
		unfreeze:     func(int64) { unfreezes.Add(1) },
		promptDetail: func(token int64, p desktopClosePrompt) { prompts <- token; promptDetails <- p },
		otherDrafts: func(excludeClientID string) []string {
			if !flow.RendererDead() {
				t.Error("otherDrafts called without dead renderer")
			}
			excludes <- excludeClientID
			return []string{"other-client:chapter"}
		},
		terminate:     func() { terminated <- struct{}{} },
		queryTimeout:  time.Minute,
		promptTimeout: time.Minute,
	})
	flow.RendererGone() // idle: unchanged, no terminal action
	flow.Requested()
	select {
	case got := <-excludes:
		if got != "" {
			t.Fatalf("dead renderer excluded client id = %q, want empty", got)
		}
	case <-time.After(time.Second):
		t.Fatal("otherDrafts was not called")
	}
	var token int64
	select {
	case token = <-prompts:
	case <-time.After(time.Second):
		t.Fatal("dead renderer with drafts did not prompt")
	}
	// A second request while the confirmation is open must not replace it.
	flow.Requested()
	select {
	case <-prompts:
		t.Fatal("second request replaced the open confirmation")
	default:
	}
	prompt := <-promptDetails
	if !prompt.RendererGone {
		t.Fatal("dead-renderer prompt must be flagged RendererGone")
	}
	if len(prompt.Reasons) != 1 || prompt.Reasons[0] != "other-client:chapter" {
		t.Fatalf("prompt reasons = %v", prompt.Reasons)
	}
	select {
	case <-terminated:
		t.Fatal("dead renderer with drafts closed before confirmation")
	default:
	}
	if queries.Load() != 0 || unfreezes.Load() != 0 {
		t.Fatalf("dead renderer queried/unfroze page: queries=%d unfreezes=%d", queries.Load(), unfreezes.Load())
	}
	flow.Decision(token, true)
	select {
	case <-terminated:
	case <-time.After(time.Second):
		t.Fatal("confirmed dead-renderer close did not terminate")
	}
}

func TestDesktopCloseFlowDeadRendererWithDraftsDeclineRetriesAndTimeoutRetries(t *testing.T) {
	prompts := make(chan int64, 3)
	decisions := make(chan bool, 3)
	terminated := make(chan struct{}, 2)
	flow := newDesktopCloseFlow(desktopCloseFlowOptions{
		promptDetail: func(token int64, p desktopClosePrompt) {
			if !p.RendererGone || len(p.Reasons) != 1 || p.Reasons[0] != "other-client:note" {
				t.Errorf("unexpected prompt: %+v", p)
			}
			prompts <- token
		},
		onDecision: func(confirmed bool) { decisions <- confirmed },
		otherDrafts: func(string) []string {
			return []string{"other-client:note"}
		},
		terminate:     func() { terminated <- struct{}{} },
		queryTimeout:  time.Minute,
		promptTimeout: 40 * time.Millisecond,
	})
	flow.RendererGone()
	flow.Requested()
	first := <-prompts
	flow.Decision(first, false)
	select {
	case confirmed := <-decisions:
		if confirmed {
			t.Fatal("decline reported confirmed close")
		}
	case <-time.After(time.Second):
		t.Fatal("decline did not report stay-open")
	}
	select {
	case <-terminated:
		t.Fatal("decline terminated the window")
	case <-time.After(20 * time.Millisecond):
	}

	// A later request asks again with a new token, then the prompt times out.
	flow.Requested()
	second := <-prompts
	if second == first {
		t.Fatalf("retry reused token %d", first)
	}
	select {
	case confirmed := <-decisions:
		if confirmed {
			t.Fatal("prompt timeout reported confirmed close")
		}
	case <-time.After(time.Second):
		t.Fatal("prompt timeout did not report stay-open")
	}
	select {
	case <-terminated:
		t.Fatal("prompt timeout terminated the window")
	case <-time.After(20 * time.Millisecond):
	}
	// The expired token can no longer close.
	flow.Decision(second, true)
	select {
	case <-terminated:
		t.Fatal("late confirm on expired dead-renderer prompt closed the window")
	case <-time.After(20 * time.Millisecond):
	}

	flow.Requested()
	third := <-prompts
	if third == second {
		t.Fatalf("retry after timeout reused token %d", second)
	}
	flow.Decision(third, true)
	select {
	case <-terminated:
	case <-time.After(time.Second):
		t.Fatal("confirmed retry after timeout did not terminate")
	}
}

func TestDesktopCloseFlowRendererGoneDuringCheckWithDraftsPromptsInsteadOfClosing(t *testing.T) {
	queries := make(chan int64, 1)
	prompts := make(chan int64, 1)
	promptDetails := make(chan desktopClosePrompt, 1)
	terminated := make(chan struct{}, 1)
	var unfreezes atomic.Int32
	flow := newDesktopCloseFlow(desktopCloseFlowOptions{
		query:    func(token int64) { queries <- token },
		unfreeze: func(int64) { unfreezes.Add(1) },
		promptDetail: func(token int64, p desktopClosePrompt) {
			prompts <- token
			promptDetails <- p
		},
		otherDrafts: func(string) []string {
			return []string{"other-client:chapter"}
		},
		terminate:     func() { terminated <- struct{}{} },
		queryTimeout:  time.Minute,
		promptTimeout: time.Minute,
	})
	flow.Requested()
	old := <-queries
	flow.RendererGone()
	select {
	case <-terminated:
		t.Fatal("renderer death during check closed despite drafts")
	default:
	}
	var token int64
	select {
	case token = <-prompts:
	case <-time.After(time.Second):
		t.Fatal("renderer death during check did not prompt")
	}
	prompt := <-promptDetails
	if !prompt.RendererGone || len(prompt.Reasons) != 1 || prompt.Reasons[0] != "other-client:chapter" {
		t.Fatalf("prompt = %+v", prompt)
	}
	// Late report/decision for the old token must be ignored.
	flow.Report(old, false)
	flow.Decision(old, true)
	select {
	case <-terminated:
		t.Fatal("stale old-token answer closed the window")
	case <-time.After(20 * time.Millisecond):
	}
	if unfreezes.Load() != 0 {
		t.Fatalf("dead renderer unfroze page %d times", unfreezes.Load())
	}
	flow.Decision(token, true)
	select {
	case <-terminated:
	case <-time.After(time.Second):
		t.Fatal("confirmed prompt after renderer death did not terminate")
	}
}

func TestDesktopCloseFlowRendererGoneDuringPromptWithDraftsRepromptsAndCancelsOld(t *testing.T) {
	queries := make(chan int64, 1)
	prompts := make(chan int64, 2)
	promptDetails := make(chan desktopClosePrompt, 2)
	cancels := make(chan int64, 1)
	terminated := make(chan struct{}, 1)
	var flow *desktopCloseFlow
	flow = newDesktopCloseFlow(desktopCloseFlowOptions{
		query:        func(token int64) { queries <- token },
		unfreeze:     func(int64) {},
		promptDetail: func(token int64, p desktopClosePrompt) { prompts <- token; promptDetails <- p },
		cancelPrompt: func(token int64) { cancels <- token },
		otherDrafts: func(string) []string {
			_ = flow.RendererDead() // must not deadlock: otherDrafts is called without f.mu
			return []string{"other-client:note"}
		},
		terminate:     func() { terminated <- struct{}{} },
		queryTimeout:  time.Minute,
		promptTimeout: time.Minute,
	})
	flow.Requested()
	old := <-queries
	flow.Report(old, true)
	first := <-prompts
	firstPrompt := <-promptDetails
	if firstPrompt.RendererGone {
		t.Fatal("initial prompt must not be flagged RendererGone")
	}
	flow.RendererGone()
	select {
	case got := <-cancels:
		if got != first {
			t.Fatalf("cancelled token = %d, want %d", got, first)
		}
	case <-time.After(time.Second):
		t.Fatal("renderer death did not cancel the old prompt")
	}
	var second int64
	select {
	case second = <-prompts:
	case <-time.After(time.Second):
		t.Fatal("renderer death during prompt did not re-prompt")
	}
	if second == first {
		t.Fatalf("re-prompt reused token %d", first)
	}
	secondPrompt := <-promptDetails
	if !secondPrompt.RendererGone || len(secondPrompt.Reasons) != 1 || secondPrompt.Reasons[0] != "other-client:note" {
		t.Fatalf("re-prompt = %+v", secondPrompt)
	}
	select {
	case <-terminated:
		t.Fatal("renderer death during prompt closed despite drafts")
	default:
	}
	// Old token decision must be ignored; new token confirm closes.
	flow.Decision(first, true)
	select {
	case <-terminated:
		t.Fatal("old prompt decision closed the window")
	case <-time.After(20 * time.Millisecond):
	}
	flow.Decision(second, true)
	select {
	case <-terminated:
	case <-time.After(time.Second):
		t.Fatal("confirmed re-prompt did not terminate")
	}
}

func TestDesktopCloseFlowRendererGoneDuringCheckWithoutDraftsTerminates(t *testing.T) {
	queries := make(chan int64, 1)
	terminated := make(chan struct{}, 1)
	prompts := make(chan struct{}, 1)
	flow := newDesktopCloseFlow(desktopCloseFlowOptions{
		query:         func(token int64) { queries <- token },
		unfreeze:      func(int64) {},
		prompt:        func(int64) { prompts <- struct{}{} },
		otherDrafts:   func(string) []string { return nil },
		terminate:     func() { terminated <- struct{}{} },
		queryTimeout:  time.Minute,
		promptTimeout: time.Minute,
	})
	flow.Requested()
	<-queries
	flow.RendererGone()
	select {
	case <-terminated:
	case <-time.After(time.Second):
		t.Fatal("renderer death without drafts did not terminate")
	}
	select {
	case <-prompts:
		t.Fatal("renderer death without drafts prompted")
	default:
	}
}
