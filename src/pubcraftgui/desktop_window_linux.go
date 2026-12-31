//go:build webview && linux

package main

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"sync"
	"sync/atomic"
	"time"

	"github.com/crgimenes/glaze"
)

const linuxNativeWindowInitScript = `(function () {
  'use strict';
  window.__pubcraftNativeWindow = true;
})();`

// linuxDesktopReadyTimeout bounds how long the hidden native window waits for
// the explicit app.js ready signal before falling back to the browser. It is
// a variable so isolated native tests can shorten the wait without changing
// the production default.
var linuxDesktopReadyTimeout = 10 * time.Second

func nativeDesktopEnabled() bool { return true }

func nativeDesktopSafetyWarning() string { return "" }

type linuxDesktopWindowOptions struct {
	onCloseDecision func(bool)
	hideUntilReady  bool
	onNavigation    func(glaze.NavigationEvent)
	queryTimeout    time.Duration
	promptTimeout   time.Duration
}

type linuxDesktopWindowControl struct {
	view         glaze.WebView
	requestClose func()
	cleanup      func()
	reveal       func()
}

func newLinuxDesktopWindow(appURL string, onCloseDecision func(bool)) (glaze.WebView, func(), func(), error) {
	ctrl, err := newLinuxDesktopWindowWithOptions(appURL, linuxDesktopWindowOptions{
		onCloseDecision: onCloseDecision,
	})
	if err != nil {
		return nil, nil, nil, err
	}
	return ctrl.view, ctrl.requestClose, ctrl.cleanup, nil
}

func newLinuxDesktopWindowWithOptions(appURL string, opts linuxDesktopWindowOptions) (*linuxDesktopWindowControl, error) {
	origin, err := desktopWindowOrigin(appURL)
	if err != nil {
		return nil, err
	}
	initialURL := desktopEditorURL(appURL)
	var w glaze.WebView
	var closeHandler *linuxGTKCloseHandler
	var flow *desktopCloseFlow
	flow = newDesktopCloseFlow(desktopCloseFlowOptions{
		query: func(token int64) {
			w.Dispatch(func() {
				if closeHandler == nil {
					flow.ReportError(token)
					return
				}
				closeHandler.beginClose(token, flow)
			})
		},
		unfreeze: func(token int64) {
			w.Dispatch(func() {
				if closeHandler != nil {
					closeHandler.cancelClose(token)
				}
			})
		},
		cancelPrompt: func(token int64) {
			w.Dispatch(func() { cancelLinuxClosePrompt(token) })
		},
		promptDetail: func(token int64, prompt desktopClosePrompt) {
			message := desktopClosePromptMessage(prompt)
			w.Dispatch(func() {
				if w == nil {
					flow.Decision(token, false)
					return
				}
				linuxPrompt(token, uintptr(w.Window()), message, func(confirmed bool) {
					flow.Decision(token, confirmed)
				})
			})
		},
		terminate: func() {
			if w != nil {
				w.Terminate()
			}
		},
		onDecision: opts.onCloseDecision,
		otherDrafts: func(excludeClientID string) []string {
			if dirty, desc, _ := getAnyClientDirtyExcept(excludeClientID); dirty {
				if desc == "" {
					desc = "chapter"
				}
				return []string{"other-client:" + desc}
			}
			return nil
		},
		queryTimeout:  opts.queryTimeout,
		promptTimeout: opts.promptTimeout,
	})
	if err := glaze.Init(); err != nil {
		return nil, err
	}
	if !linuxCloseConfirmationAvailable() {
		return nil, errors.New("finestra nativa GTK4 senza strumento di conferma chiusura (zenity, kdialog o xmessage): uso il browser")
	}
	w, err = glaze.NewWithOptions(glaze.Options{
		NoBridge:        true,
		HideUntilLoaded: true,
		OnNavigation:    opts.onNavigation,
		NavigationPolicy: &glaze.NavigationPolicy{
			Origin:        origin,
			InitialURL:    initialURL,
			FramePrefixes: []string{"/api/publication-preview/"},
			OnExternalRequest: func(target string) bool {
				if !allowedDesktopBrowserURL(target, origin) &&
					!allowedDesktopPreviewDownloadURL(target, origin) {
					return false
				}
				go func() {
					if err := openPath(target); err != nil {
						fmt.Fprintf(os.Stderr, "Avviso: impossibile aprire il collegamento esterno: %v\n", err)
					}
				}()
				return true
			},
		},
		OnWebProcessTerminated: func() { flow.RendererGone() },
		// No OnDownload: glaze cancels every WebKit download instead of using
		// its overwrite-enabled destination callback. Exports go through the
		// system browser using only the known preview-artifact download link.
	})
	if err != nil {
		return nil, err
	}
	w.SetTitle("PubCraft")
	w.SetSize(1200, 800, glaze.HintNone)
	closeHandler, err = attachLinuxGTKCloseHandler(w, flow)
	if err != nil {
		w.Destroy()
		return nil, err
	}
	w.Init(linuxNativeWindowInitScript)
	window := uintptr(w.Window())
	gtk4 := linuxGTK4Runtime()
	if opts.hideUntilReady {
		if err := linuxSetWindowVisible(window, gtk4, false); err != nil {
			closeHandler.markAllowed()
			w.Destroy()
			return nil, err
		}
	}
	var revealOnce sync.Once
	reveal := func() {
		if !opts.hideUntilReady {
			return
		}
		revealOnce.Do(func() {
			w.Dispatch(func() {
				if err := linuxSetWindowVisible(window, gtk4, true); err != nil {
					fmt.Fprintf(os.Stderr, "Avviso: impossibile mostrare la finestra nativa: %v\n", err)
					return
				}
				w.Focus()
				w.Raise()
			})
		})
	}
	requestClose := func() { closeHandler.request(w) }
	cleanup := func() { closeHandler.markAllowed() }
	return &linuxDesktopWindowControl{
		view:         w,
		requestClose: requestClose,
		cleanup:      cleanup,
		reveal:       reveal,
	}, nil
}

func serveApplication(server *http.Server, listener net.Listener, appURL string, launch, useNative bool, shutdown func()) error {
	if !useNative {
		return serveBrowser(server, listener, appURL, launch)
	}
	return serveLinuxDesktopApplication(server, listener, appURL, launch, shutdown)
}

// serveLinuxDesktopApplication owns the startup decision for the native Linux
// window. The editor stays hidden and is not considered ready at WebKit's load
// commit: only the explicit ready signal from app.js reveals it. Before that
// point a window-creation error, an initial navigation failure or a mute
// renderer (timeout) falls back to the browser while the same HTTP server keeps
// running. After the ready signal, failures are never allowed to trigger a
// fallback, automatic reload or close.
func serveLinuxDesktopApplication(server *http.Server, listener net.Listener, appURL string, launch bool, shutdown func()) error {
	var serverErr error
	serverStopped := make(chan struct{})
	go func() {
		serverErr = server.Serve(listener)
		close(serverStopped)
	}()
	normalize := func(err error) error {
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	}
	finishFallback := func(windowErr error) error {
		_ = updateInstanceDescriptorMode(instanceModeBrowser)
		desktopWindowFallback(windowErr)
		if launch {
			target := appURL
			go func() {
				if err := openPath(target); err != nil {
					fmt.Fprintf(os.Stderr, "Avviso: impossibile aprire il browser: %v\n", err)
				}
			}()
		}
		<-serverStopped
		return normalize(serverErr)
	}

	readyCh := armDesktopEditorReady()
	defer disarmDesktopEditorReady(readyCh)

	var (
		stateMu    sync.Mutex
		startupErr error
		ready      atomic.Bool
	)
	navFailure := make(chan error, 1)
	onNavigation := func(ev glaze.NavigationEvent) {
		if ready.Load() || ev.Kind != glaze.NavigationFailed {
			return
		}
		reason := "caricamento iniziale dell'editor non riuscito"
		if ev.Err != nil {
			reason += ": " + ev.Err.Error()
		}
		if ev.URL != "" {
			reason += " (" + ev.URL + ")"
		}
		select {
		case navFailure <- errors.New(reason):
		default:
		}
	}
	ctrl, err := newLinuxDesktopWindowWithOptions(appURL, linuxDesktopWindowOptions{
		hideUntilReady: true,
		onNavigation:   onNavigation,
	})
	if err != nil {
		return finishFallback(err)
	}
	var destroyOnce sync.Once
	destroyWindow := func() {
		destroyOnce.Do(func() {
			setNativeDesktopCloseRequest(nil)
			setNativeDesktopPresentRequest(nil)
			ctrl.cleanup()
			ctrl.view.Destroy()
		})
	}
	defer destroyWindow()

	timeout := linuxDesktopReadyTimeout
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	stopCoordinator := make(chan struct{})
	var stopOnce sync.Once
	stop := func() { stopOnce.Do(func() { close(stopCoordinator) }) }
	coordinatorDone := make(chan struct{})
	go func() {
		defer close(coordinatorDone)
		timer := time.NewTimer(timeout)
		defer timer.Stop()
		markReady := func() {
			if ready.CompareAndSwap(false, true) {
				setNativeDesktopCloseRequest(ctrl.requestClose)
				setNativeDesktopPresentRequest(func() {
					ctrl.view.Dispatch(func() {
						ctrl.view.Focus()
						ctrl.view.Raise()
					})
				})
				_ = updateInstanceDescriptorMode(instanceModeNative)
				ctrl.reveal()
			}
		}
		select {
		case <-readyCh:
			markReady()
		case err := <-navFailure:
			if !ready.Load() {
				stateMu.Lock()
				if startupErr == nil {
					startupErr = err
				}
				stateMu.Unlock()
				ctrl.view.Terminate()
			}
		case <-timer.C:
			if !ready.Load() {
				select {
				case <-readyCh:
					markReady()
					return
				default:
				}
				stateMu.Lock()
				if startupErr == nil {
					startupErr = fmt.Errorf("l'editor non ha segnalato il pronto entro %s", timeout)
				}
				stateMu.Unlock()
				ctrl.view.Terminate()
			}
		case <-stopCoordinator:
		}
	}()

	runEnded := make(chan struct{})
	go func() {
		select {
		case <-serverStopped:
			if !ready.Load() {
				ctrl.view.Terminate()
			}
		case <-runEnded:
		}
	}()

	ctrl.view.Navigate(desktopEditorURL(appURL))
	ctrl.view.Run()
	close(runEnded)
	stop()
	<-coordinatorDone
	destroyWindow()

	stateMu.Lock()
	failed := startupErr
	stateMu.Unlock()
	wasReady := ready.Load()
	if !wasReady && failed == nil {
		select {
		case <-serverStopped:
			return normalize(serverErr)
		default:
		}
		failed = errors.New("finestra nativa terminata prima del pronto dell'editor")
	}
	if !wasReady {
		return finishFallback(failed)
	}
	if shutdown != nil {
		shutdown()
	}
	<-serverStopped
	return normalize(serverErr)
}
