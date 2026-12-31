//go:build webview && windows

package main

import (
	"fmt"
	"net"
	"net/http"
	"os"
	"runtime"

	"github.com/crgimenes/glaze"
)

func init() { runtime.LockOSThread() }

// The Windows native window remains disabled: its close protocol, download
// handling and shutdown/logoff lifetime are not yet independently tested.
const windowsDesktopNativeSafetyBlocked = true

func nativeDesktopEnabled() bool { return !windowsDesktopNativeSafetyBlocked }

func nativeDesktopSafetyWarning() string {
	if windowsDesktopNativeSafetyBlocked {
		return "La finestra nativa è temporaneamente disabilitata per sicurezza. PubCraft si apre nel browser."
	}
	return ""
}

func newWindowsDesktopWindow(appURL string) (glaze.WebView, func(), func(), error) {
	var w glaze.WebView
	var closeHandler *windowsCloseHandler
	var flow *desktopCloseFlow
	flow = newDesktopCloseFlow(desktopCloseFlowOptions{
		query: func(token int64) {
			w.Dispatch(func() { w.Eval(desktopCloseStateScript(token)) })
		},
		prompt: func(token int64) {
			flow.Decision(token, showDesktopCloseConfirmation(uintptr(w.Window())))
		},
		terminate: func() {
			if w != nil {
				w.Terminate()
			}
		},
	})
	w, err := glaze.NewWithOptions(glaze.Options{
		HideUntilLoaded: true,
		OnDownload: func(name string) string {
			path := desktopDownloadTarget(name)
			if path == "" {
				fmt.Fprintln(os.Stderr, "Avviso: cartella Download non disponibile; export annullato.")
			}
			return path
		},
	})
	if err != nil {
		return nil, nil, nil, err
	}
	closeHandler, err = attachWindowsCloseHandler(w, flow)
	if err != nil {
		w.Destroy()
		return nil, nil, nil, err
	}
	if err := bindDesktopBridge(w, appURL, flow); err != nil {
		closeHandler.cleanup()
		w.Destroy()
		return nil, nil, nil, err
	}
	w.SetTitle("PubCraft")
	w.SetSize(1200, 800, glaze.HintNone)
	w.Init(desktopBridgeInitScript)
	requestClose := func() { flow.Requested() }
	cleanup := func() { closeHandler.cleanup() }
	return w, requestClose, cleanup, nil
}

func serveApplication(server *http.Server, listener net.Listener, appURL string, launch, useNative bool, shutdown func()) error {
	if !useNative || windowsDesktopNativeSafetyBlocked {
		return serveBrowser(server, listener, appURL, launch)
	}
	w, requestClose, cleanup, err := newWindowsDesktopWindow(appURL)
	if err != nil {
		desktopWindowFallback(err)
		return serveBrowser(server, listener, appURL, launch)
	}
	setNativeDesktopCloseRequest(requestClose)
	defer func() {
		setNativeDesktopCloseRequest(nil)
		cleanup()
		w.Destroy()
	}()

	served := make(chan error, 1)
	go func() {
		err := server.Serve(listener)
		w.Terminate()
		served <- err
	}()
	w.Navigate(appURL)
	w.Run()
	shutdown()
	err = <-served
	if err == http.ErrServerClosed {
		return nil
	}
	return err
}
