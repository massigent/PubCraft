package main

import (
	"strings"
	"sync"
	"time"
)

const (
	desktopCloseQueryTimeout  = 2 * time.Second
	desktopClosePromptTimeout = 30 * time.Second
)

// desktopClosePrompt carries the reason shown in the explicit close
// confirmation. TimedOut means the renderer did not answer the snapshot
// request; Reasons lists the draft sources reported by the live page.
type desktopClosePrompt struct {
	TimedOut     bool
	RendererGone bool
	Reasons      []string
}

type desktopCloseFlowOptions struct {
	query      func(token int64)
	unfreeze   func(token int64)
	terminate  func()
	onDecision func(confirmed bool)
	// prompt and promptDetail are alternative confirmation callbacks. The
	// plain prompt is kept for compatibility; promptDetail receives why the
	// close needs explicit confirmation.
	prompt       func(token int64)
	promptDetail func(token int64, prompt desktopClosePrompt)
	cancelPrompt func(token int64)
	// otherDrafts reports unsaved drafts held by other browser clients/tabs,
	// excluding the native page's own client id from its snapshot.
	otherDrafts   func(excludeClientID string) []string
	queryTimeout  time.Duration
	promptTimeout time.Duration
}

// desktopCloseFlow coordinates the asynchronous close check without ever
// allowing an unconfirmed path to discard editor state. A native close request
// is always declined at first; the page freezes input and actions, reports its
// live state, and only a clean, current answer terminates the window. A dirty
// or timed-out check unfreezes the page and asks for explicit confirmation
// (default: stay open). A dead web process allows the window to close without
// waiting for JavaScript that can no longer answer.
type desktopCloseFlow struct {
	mu            sync.Mutex
	state         closeFlowState
	dead          bool
	token         int64
	timer         *time.Timer
	queryTimeout  time.Duration
	promptTimeout time.Duration
	query         func(token int64)
	unfreeze      func(token int64)
	prompt        func(token int64)
	promptDetail  func(token int64, prompt desktopClosePrompt)
	cancelPrompt  func(token int64)
	otherDrafts   func(excludeClientID string) []string
	terminate     func()
	onDecision    func(confirmed bool)
}

type closeFlowState uint8

const (
	closeFlowIdle closeFlowState = iota
	closeFlowChecking
	closeFlowPrompting
	closeFlowDone
)

func newDesktopCloseFlow(opts desktopCloseFlowOptions) *desktopCloseFlow {
	queryTimeout := opts.queryTimeout
	if queryTimeout <= 0 {
		queryTimeout = desktopCloseQueryTimeout
	}
	promptTimeout := opts.promptTimeout
	if promptTimeout <= 0 {
		promptTimeout = desktopClosePromptTimeout
	}
	return &desktopCloseFlow{
		queryTimeout:  queryTimeout,
		promptTimeout: promptTimeout,
		query:         opts.query,
		unfreeze:      opts.unfreeze,
		prompt:        opts.prompt,
		promptDetail:  opts.promptDetail,
		cancelPrompt:  opts.cancelPrompt,
		otherDrafts:   opts.otherDrafts,
		terminate:     opts.terminate,
		onDecision:    opts.onDecision,
	}
}

// Requested is the synchronous delete-event / close-request hook. It returns
// false: the native window must stay alive until the asynchronous check (or an
// explicit confirmation) completes. If the web process is already dead there
// is no page state left to check, so the window is allowed to close at once.
func (f *desktopCloseFlow) Requested() bool {
	f.mu.Lock()
	if f.dead {
		if f.state == closeFlowDone || f.state == closeFlowPrompting {
			// Closed already, or a confirmation is on screen.
			f.mu.Unlock()
			return false
		}
		f.mu.Unlock()
		var drafts []string
		if f.otherDrafts != nil {
			drafts = f.otherDrafts("")
		}
		f.mu.Lock()
		if f.state == closeFlowDone || f.state == closeFlowPrompting {
			f.mu.Unlock()
			return false
		}
		if len(drafts) == 0 {
			f.state = closeFlowDone
			f.stopTimerLocked()
			decision := f.onDecision
			terminate := f.terminate
			f.mu.Unlock()
			if decision != nil {
				decision(true)
			}
			if terminate != nil {
				terminate()
			}
			return false
		}
		f.state = closeFlowPrompting
		f.token++
		token := f.token
		f.stopTimerLocked()
		f.timer = time.AfterFunc(f.promptTimeout, func() { f.promptTimedOut(token) })
		f.mu.Unlock()
		f.ask(token, desktopClosePrompt{RendererGone: true, Reasons: drafts})
		return false
	}
	if f.state != closeFlowIdle {
		f.mu.Unlock()
		return false
	}
	f.state = closeFlowChecking
	f.token++
	token := f.token
	f.stopTimerLocked()
	f.timer = time.AfterFunc(f.queryTimeout, func() { f.queryTimedOut(token) })
	query := f.query
	f.mu.Unlock()
	if query != nil {
		query(token)
	} else {
		f.fail(token)
	}
	return false
}

// Report receives the frozen snapshot from the page. Only a clean current
// answer terminates; a dirty answer unfreezes the page and asks for explicit
// confirmation before any text could be discarded.
func (f *desktopCloseFlow) Report(token int64, dirty bool) {
	f.ReportReasons(token, dirty, nil)
}

// ReportReasons is Report with the draft reasons shown in the confirmation.
func (f *desktopCloseFlow) ReportReasons(token int64, dirty bool, reasons []string) {
	f.ReportSnapshot(token, dirty, reasons, "")
}

// ReportSnapshot is ReportReasons with the page's own client id so drafts held
// by other clients can be considered without counting the page itself.
func (f *desktopCloseFlow) ReportSnapshot(token int64, dirty bool, reasons []string, clientID string) {
	f.mu.Lock()
	if f.state != closeFlowChecking || f.token != token {
		f.mu.Unlock()
		return
	}
	otherDrafts := f.otherDrafts
	f.mu.Unlock()
	var others []string
	if otherDrafts != nil {
		others = otherDrafts(clientID)
	}
	f.mu.Lock()
	if f.state != closeFlowChecking || f.token != token {
		f.mu.Unlock()
		return
	}
	f.stopTimerLocked()
	combined := append([]string(nil), reasons...)
	combined = append(combined, others...)
	if dirty || len(combined) > 0 {
		f.state = closeFlowPrompting
		f.timer = time.AfterFunc(f.promptTimeout, func() { f.promptTimedOut(token) })
		unfreeze := f.unfreeze
		f.mu.Unlock()
		if unfreeze != nil {
			unfreeze(token)
		}
		f.ask(token, desktopClosePrompt{Reasons: combined})
		return
	}
	f.state = closeFlowDone
	decision := f.onDecision
	terminate := f.terminate
	f.mu.Unlock()
	if decision != nil {
		decision(true)
	}
	if terminate != nil {
		terminate()
	}
}

// ReportError handles an evaluation, parse or script failure: never treat an
// unknown page state as clean; unfreeze and keep the window open for a retry.
func (f *desktopCloseFlow) ReportError(token int64) {
	f.fail(token)
}

func (f *desktopCloseFlow) queryTimedOut(token int64) {
	f.mu.Lock()
	if f.state != closeFlowChecking || f.token != token {
		f.mu.Unlock()
		return
	}
	f.state = closeFlowPrompting
	f.stopTimerLocked()
	f.timer = time.AfterFunc(f.promptTimeout, func() { f.promptTimedOut(token) })
	unfreeze := f.unfreeze
	f.mu.Unlock()
	if unfreeze != nil {
		unfreeze(token)
	}
	f.ask(token, desktopClosePrompt{TimedOut: true})
}

func (f *desktopCloseFlow) ask(token int64, prompt desktopClosePrompt) {
	if f.promptDetail != nil {
		f.promptDetail(token, prompt)
		return
	}
	if f.prompt != nil {
		f.prompt(token)
		return
	}
	f.Decision(token, false)
}

func (f *desktopCloseFlow) promptTimedOut(token int64) {
	f.mu.Lock()
	if f.state != closeFlowPrompting || f.token != token {
		f.mu.Unlock()
		return
	}
	// No answer from the user: default to staying open, dismiss the native
	// dialog and allow a retry. Without cancelling it, a later "Chiudi comunque"
	// on that stale dialog would target an inactive token and do nothing.
	f.state = closeFlowIdle
	f.stopTimerLocked()
	cancelPrompt := f.cancelPrompt
	decision := f.onDecision
	f.mu.Unlock()
	if cancelPrompt != nil {
		cancelPrompt(token)
	}
	if decision != nil {
		decision(false)
	}
}

func (f *desktopCloseFlow) fail(token int64) {
	f.mu.Lock()
	if f.state != closeFlowChecking || f.token != token {
		f.mu.Unlock()
		return
	}
	f.state = closeFlowIdle
	f.stopTimerLocked()
	unfreeze := f.unfreeze
	decision := f.onDecision
	f.mu.Unlock()
	if unfreeze != nil {
		unfreeze(token)
	}
	if decision != nil {
		decision(false)
	}
}

// RendererGone is called when WebKit reports that the web process died. The
// page can no longer report or save anything; an in-flight close is allowed to
// finish, and a later close request closes immediately.
func (f *desktopCloseFlow) RendererGone() {
	f.mu.Lock()
	f.dead = true
	if f.state != closeFlowChecking && f.state != closeFlowPrompting {
		f.mu.Unlock()
		return
	}
	f.mu.Unlock()
	var drafts []string
	if f.otherDrafts != nil {
		drafts = f.otherDrafts("")
	}
	f.mu.Lock()
	if f.state != closeFlowChecking && f.state != closeFlowPrompting {
		f.mu.Unlock()
		return
	}
	oldToken := f.token
	wasPrompting := f.state == closeFlowPrompting
	if len(drafts) == 0 {
		f.state = closeFlowDone
		f.stopTimerLocked()
		cancelPrompt := f.cancelPrompt
		decision := f.onDecision
		terminate := f.terminate
		f.mu.Unlock()
		if wasPrompting && cancelPrompt != nil {
			cancelPrompt(oldToken)
		}
		if decision != nil {
			decision(true)
		}
		if terminate != nil {
			terminate()
		}
		return
	}
	f.state = closeFlowPrompting
	f.token++
	token := f.token
	f.stopTimerLocked()
	f.timer = time.AfterFunc(f.promptTimeout, func() { f.promptTimedOut(token) })
	cancelPrompt := f.cancelPrompt
	f.mu.Unlock()
	if wasPrompting && cancelPrompt != nil {
		cancelPrompt(oldToken)
	}
	f.ask(token, desktopClosePrompt{RendererGone: true, Reasons: drafts})
}

// RendererDead reports whether the web process has been reported dead.
func (f *desktopCloseFlow) RendererDead() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.dead
}

// Decision receives the user's answer from the explicit close confirmation.
// Only a confirmation for the active prompt may close the window.
func (f *desktopCloseFlow) Decision(token int64, confirmed bool) {
	f.mu.Lock()
	if f.state != closeFlowPrompting || f.token != token {
		f.mu.Unlock()
		return
	}
	f.stopTimerLocked()
	if !confirmed {
		f.state = closeFlowIdle
		decision := f.onDecision
		f.mu.Unlock()
		if decision != nil {
			decision(false)
		}
		return
	}
	f.state = closeFlowDone
	decision := f.onDecision
	terminate := f.terminate
	f.mu.Unlock()
	if decision != nil {
		decision(true)
	}
	if terminate != nil {
		terminate()
	}
}

func (f *desktopCloseFlow) stopTimerLocked() {
	if f.timer != nil {
		f.timer.Stop()
		f.timer = nil
	}
}

func desktopClosePromptMessage(p desktopClosePrompt) string {
	if p.TimedOut {
		return "L'editor non risponde alla verifica di chiusura.\n\n" +
			"\"Chiudi comunque\" può far perdere il testo non salvato. " +
			"La scelta predefinita è \"Resta aperta\"."
	}
	reasons := strings.Join(p.Reasons, ", ")
	if reasons == "" {
		reasons = "modifiche non salvate"
	}
	if p.RendererGone {
		return "La pagina della finestra non funziona più: il processo si è chiuso.\n" +
			"Ci sono modifiche non salvate.\n" +
			"Motivo: " + reasons + "\n\n" +
			"Chiudendo PubCraft, le altre schede non potranno più salvare il testo. " +
			"Salvale prima di chiudere.\n" +
			"\"Chiudi comunque\" chiuderà PubCraft e potrà far perdere il testo non salvato. " +
			"La scelta predefinita è \"Resta aperta\"."
	}
	return "La finestra non può essere chiusa: ci sono modifiche non salvate.\n" +
		"Motivo: " + reasons + "\n\n" +
		"\"Chiudi comunque\" farà perdere il testo non salvato. " +
		"La scelta predefinita è \"Resta aperta\"."
}
