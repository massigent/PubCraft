//go:build !webview || (!linux && !windows)

package main

import (
	"net"
	"net/http"
)

func nativeDesktopEnabled() bool { return false }

func nativeDesktopSafetyWarning() string { return "" }

func serveApplication(server *http.Server, listener net.Listener, url string, launch, _ bool, _ func()) error {
	return serveBrowser(server, listener, url, launch)
}
