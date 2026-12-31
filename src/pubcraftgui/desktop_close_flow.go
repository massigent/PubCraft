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
	query      func(token int64)
	unfreeze   func(token int64)
	terminate  func()
	onDecision func(confirmed bool)
	// prompt and promptTimeout are retained only for source compatibility with
	// the disabled Windows path. The first close protocol has no discard
	// confirmation: any dirty, failed or stale snapshot stays open.
	prompt        func(token int64)
	queryTimeout  time.Duration
	promptTimeout time.Duration
}

// desktopCloseFlow coordinates the asynchronous close check without ever
// allowing an unconfirmed path to discard editor state. A native close request
// is always declined at first; the page freezes input and actions, reports its
// live state, and only a clean, current answer terminates the window. Dirty,
// failed, stale or timed-out checks unfreeze the page and keep the editor open.
type desktopCloseFlow struct {
	mu            sync.Mutex
	state         closeFlowState
	token         int64
	timer         *time.Timer
	queryTimeout  time.Duration
	promptTimeout time.Duration
	query         func(token int64)
	unfreeze      func(token int64)
	terminate     func()
	onDecision    func(confirmed bool)
}

type closeFlowState uint8

const (
	closeFlowIdle closeFlowState = iota
	closeFlowChecking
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
		terminate:     opts.terminate,
		onDecision:    opts.onDecision,
	}
}

// Requested is the synchronous delete-event / close-request hook. It always
// returns false: the native window must stay alive until the asynchronous
// clean-state check has completed.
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
	query := f.query
	f.mu.Unlock()
	if query != nil {
		query(token)
	} else {
		f.fail(token)
	}
	return false
}

// Report receives the frozen snapshot from the page. Only a clean answer for
// the current request may terminate; a dirty answer unfreezes and stays open.
func (f *desktopCloseFlow) Report(token int64, dirty bool) {
	f.mu.Lock()
	if f.state != closeFlowChecking || f.token != token {
		f.mu.Unlock()
		return
	}
	f.stopTimerLocked()
	if dirty {
		f.state = closeFlowIdle
		unfreeze := f.unfreeze
		decision := f.onDecision
		f.mu.Unlock()
		if unfreeze != nil {
			unfreeze(token)
		}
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

// ReportError handles any evaluation, parse or script failure: never treat an
// unknown page state as clean; unfreeze and keep the window open for a retry.
func (f *desktopCloseFlow) ReportError(token int64) {
	f.fail(token)
}

func (f *desktopCloseFlow) queryTimedOut(token int64) {
	f.fail(token)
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

// Decision is retained for the disabled Windows bridge. The first close
// protocol never offers a discard confirmation, so a decision can never close
// the window on its own; it only releases the frozen page.
func (f *desktopCloseFlow) Decision(token int64, confirmed bool) {
	f.fail(token)
}

func (f *desktopCloseFlow) stopTimerLocked() {
	if f.timer != nil {
		f.timer.Stop()
		f.timer = nil
	}
}
