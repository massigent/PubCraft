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
	origin, err := desktopWindowOrigin(appURL)
	if err != nil {
		return nil, nil, nil, err
	}
	_ = onCloseDecision // step one has no save-aware close decision; the close is vetoed
	var w glaze.WebView
	w, err = glaze.NewWithOptions(glaze.Options{
		NoBridge:        true,
		HideUntilLoaded: true,
		NavigationPolicy: &glaze.NavigationPolicy{
			Origin:        origin,
			InitialURL:    origin + "/",
			FramePrefixes: []string{"/api/publication-preview/"},
			OnExternalRequest: func(target string) bool {
				if !allowedDesktopBrowserURL(target, origin) {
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
		// No OnDownload: glaze cancels WebKit downloads rather than using its
		// overwrite-enabled destination callback. A safe browser export path
		// still has to be implemented before this backend can be enabled.
	})
	if err != nil {
		return nil, nil, nil, err
	}
	closeHandler, err := attachLinuxGTKCloseHandler(w)
	if err != nil {
		w.Destroy()
		return nil, nil, nil, err
	}
	w.SetTitle("PubCraft")
	w.SetSize(1200, 800, glaze.HintNone)
	requestClose := func() { closeHandler.request(w) }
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
	w.Navigate(desktopEditorURL(appURL))
	w.Run()
	shutdown()
	err = <-served
	if err == http.ErrServerClosed {
		return nil
	}
	return err
}
