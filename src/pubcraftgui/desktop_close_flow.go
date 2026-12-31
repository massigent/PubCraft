package main

import (
	"sync"
	"time"
)

const (
	desktopCloseQueryTimeout  = 2 * time.Second
	desktopClosePromptTimeout = 30 * time.Second
)

type desktopCloseFlowOptions struct {
	query         func(token int64)
	prompt        func(token int64)
	terminate     func()
	onDecision    func(confirmed bool)
	queryTimeout  time.Duration
	promptTimeout time.Duration
}

// desktopCloseFlow coordinates the asynchronous close check without ever
// allowing an unconfirmed path to discard editor state. A native close request
// is always declined at first; the page reports its live dirty state, and only
// then is the window terminated (directly when clean, after confirmation when
// dirty or when the page cannot answer).
type desktopCloseFlow struct {
	mu            sync.Mutex
	state         closeFlowState
	token         int64
	timer         *time.Timer
	queryTimeout  time.Duration
	promptTimeout time.Duration
	query         func(token int64)
	prompt        func(token int64)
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
		prompt:        opts.prompt,
		terminate:     opts.terminate,
		onDecision:    opts.onDecision,
	}
}

// Requested is the synchronous OnCloseRequested hook. It always returns false:
// the native window must stay alive until the asynchronous editor check (and
// any required user confirmation) has completed.
func (f *desktopCloseFlow) Requested() bool {
	f.mu.Lock()
	if f.state != closeFlowIdle {
		f.mu.Unlock()
		return false
	}
	f.state = closeFlowChecking
	f.token++
	token := f.token
	f.stopTimerLocked()
	f.timer = time.AfterFunc(f.queryTimeout, func() { f.queryTimedOut(token) })
	f.mu.Unlock()
	if f.query != nil {
		f.query(token)
	} else {
		f.queryTimedOut(token)
	}
	return false
}

// Report receives the live dirty state from the page. A clean answer closes
// immediately; a dirty answer prompts first.
func (f *desktopCloseFlow) Report(token int64, dirty bool) {
	f.mu.Lock()
	if f.state != closeFlowChecking || f.token != token {
		f.mu.Unlock()
		return
	}
	f.stopTimerLocked()
	if dirty {
		f.state = closeFlowPrompting
		f.timer = time.AfterFunc(f.promptTimeout, func() { f.promptTimedOut(token) })
		f.mu.Unlock()
		f.promptFor(token)
		return
	}
	f.state = closeFlowDone
	f.mu.Unlock()
	f.finish()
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
	f.mu.Unlock()
	// Unknown state is never treated as clean: ask before closing.
	f.promptFor(token)
}

func (f *desktopCloseFlow) promptFor(token int64) {
	if f.prompt == nil {
		f.Decision(token, false)
		return
	}
	f.prompt(token)
}

func (f *desktopCloseFlow) promptTimedOut(token int64) {
	f.mu.Lock()
	if f.state != closeFlowPrompting || f.token != token {
		f.mu.Unlock()
		return
	}
	// The user never answered: keep the editor open and allow a later retry.
	f.state = closeFlowIdle
	f.stopTimerLocked()
	f.mu.Unlock()
}

// Decision receives the user's answer from the native or in-page prompt.
func (f *desktopCloseFlow) Decision(token int64, confirmed bool) {
	f.mu.Lock()
	if f.state != closeFlowPrompting || f.token != token {
		f.mu.Unlock()
		return
	}
	f.stopTimerLocked()
	if !confirmed {
		f.state = closeFlowIdle
		f.mu.Unlock()
		if f.onDecision != nil {
			f.onDecision(false)
		}
		return
	}
	f.state = closeFlowDone
	f.mu.Unlock()
	if f.onDecision != nil {
		f.onDecision(true)
	}
	f.finish()
}

func (f *desktopCloseFlow) finish() {
	if f.terminate != nil {
		f.terminate()
	}
}

func (f *desktopCloseFlow) stopTimerLocked() {
	if f.timer != nil {
		f.timer.Stop()
		f.timer = nil
	}
}
