//go:build linux && webview

package main

import (
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/crgimenes/glaze"
)

// This verifies WebKit's enforcement rather than merely inspecting a header.
// It deliberately tests the browser-compatible print endpoint, not the still
// disabled experimental application window or its navigation policy.
func TestNativePrintViewSandbox(t *testing.T) {
	if os.Getenv("PUBCRAFT_NATIVE_SMOKE") != "1" {
		t.Skip("requires Xvfb and WebKitGTK")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	vault, out := t.TempDir(), t.TempDir()
	setVault(vault)
	defer func() { setLastPrintHTML(vault, ""); setVault("") }()
	html := `<!doctype html><title>print</title><script>fetch('/script-ran')</script><img src="/api/viewprint/image.svg">`
	if err := os.WriteFile(filepath.Join(out, "print.html"), []byte(html), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(out, "image.svg"), []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="1" height="1"></svg>`), 0o600); err != nil {
		t.Fatal(err)
	}
	setLastPrintHTML(vault, filepath.Join(out, "print.html"))
	image := make(chan struct{}, 1)
	script := make(chan struct{}, 1)
	mux := http.NewServeMux()
	mux.HandleFunc("/api/viewprint/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/viewprint/image.svg" {
			select {
			case image <- struct{}{}:
			default:
			}
		}
		apiViewPrint(w, r)
	})
	mux.HandleFunc("/script-ran", func(w http.ResponseWriter, r *http.Request) {
		select {
		case script <- struct{}{}:
		default:
		}
	})
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	server := &http.Server{Handler: mux}
	go server.Serve(listener)
	defer server.Close()
	loaded := make(chan struct{}, 1)
	w, err := glaze.NewWithOptions(glaze.Options{NoBridge: true, OnNavigation: func(ev glaze.NavigationEvent) {
		if ev.Kind == glaze.NavigationFinished {
			select {
			case loaded <- struct{}{}:
			default:
			}
		}
	}})
	if err != nil {
		t.Fatal(err)
	}
	defer w.Destroy()
	result := make(chan error, 1)
	go func() {
		defer w.Terminate()
		select {
		case <-loaded:
		case <-time.After(15 * time.Second):
			result <- fmt.Errorf("print page not loaded")
			return
		}
		select {
		case <-image:
		case <-time.After(5 * time.Second):
			result <- fmt.Errorf("print image not loaded")
			return
		}
		select {
		case <-script:
			result <- fmt.Errorf("script executed in sandbox")
		case <-time.After(time.Second):
			result <- nil
		}
	}()
	w.Navigate("http://" + listener.Addr().String() + "/api/viewprint/")
	w.Run()
	if err := <-result; err != nil {
		t.Fatal(err)
	}
}
