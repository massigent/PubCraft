//go:build webview && linux

package main

import (
	"fmt"
	"net"
	"net/http"
	"os"

	"github.com/crgimenes/glaze"
)

func nativeDesktopEnabled() bool { return !desktopNativeSafetyBlocked }

func nativeDesktopSafetyWarning() string {
	if desktopNativeSafetyBlocked {
		return "La finestra nativa è temporaneamente disabilitata per sicurezza. PubCraft si apre nel browser."
	}
	return ""
}

func newLinuxDesktopWindow(appURL string, onCloseDecision func(bool)) (glaze.WebView, func(), func(), error) {
	var w glaze.WebView
	var closeHandler *linuxGTKCloseHandler
	flow := newDesktopCloseFlow(desktopCloseFlowOptions{
		query: func(token int64) {
			w.Dispatch(func() { w.Eval(desktopCloseStateScript(token)) })
		},
		prompt: func(token int64) {
			w.Dispatch(func() { w.Eval(desktopClosePromptScript(token)) })
		},
		terminate: func() {
			if closeHandler != nil {
				closeHandler.terminate()
			} else if w != nil {
				w.Terminate()
			}
		},
		onDecision: onCloseDecision,
	})
	w, err := glaze.NewWithOptions(glaze.Options{
		HideUntilLoaded: true,
		OnNewWindow: func(target string) {
			if externalDesktopURL(target, appURL) {
				go func() {
					if err := openPath(target); err != nil {
						fmt.Fprintf(os.Stderr, "Avviso: impossibile aprire il collegamento esterno: %v\n", err)
					}
				}()
			}
		},
		OnDownload: func(name string) string {
			path := desktopDownloadTarget(name)
			if path == "" {
				fmt.Fprintln(os.Stderr, "Avviso: cartella Download non disponibile; export annullato.")
			}
			return path
		},
		OnDownloadDone: func(_ string, err error) {
			if err != nil {
				fmt.Fprintf(os.Stderr, "Avviso: export non completato (nessun file esistente è stato sovrascritto): %v\n", err)
			}
		},
	})
	if err != nil {
		return nil, nil, nil, err
	}
	closeHandler, err = attachLinuxGTKCloseHandler(w, flow)
	if err != nil {
		w.Destroy()
		return nil, nil, nil, err
	}
	if err := bindDesktopBridge(w, appURL, flow); err != nil {
		closeHandler.markAllowed()
		w.Destroy()
		return nil, nil, nil, err
	}
	w.SetTitle("PubCraft")
	w.SetSize(1200, 800, glaze.HintNone)
	w.Init(desktopBridgeInitScript)
	requestClose := func() { flow.Requested() }
	cleanup := func() { closeHandler.markAllowed() }
	return w, requestClose, cleanup, nil
}

func serveApplication(server *http.Server, listener net.Listener, appURL string, launch, useNative bool, shutdown func()) error {
	if !useNative || desktopNativeSafetyBlocked {
		return serveBrowser(server, listener, appURL, launch)
	}
	w, requestClose, cleanup, err := newLinuxDesktopWindow(appURL, nil)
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
