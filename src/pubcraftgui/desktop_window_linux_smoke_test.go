//go:build webview && linux

package main

import (
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/crgimenes/glaze"
)

// Run with PUBCRAFT_NATIVE_SMOKE=1 under an isolated display with WebKitGTK.
// OnURLChange can only be emitted by the native webview, not by an HTTP probe.
func TestNativeDesktopWindowLoads(t *testing.T) {
	if os.Getenv("PUBCRAFT_NATIVE_SMOKE") != "1" {
		t.Skip("requires an isolated display and WebKitGTK runtime")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	pageLoaded := make(chan struct{}, 1)
	server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "<!doctype html><title>synthetic</title><p>native test page</p>")
	})}
	url := "http://" + listener.Addr().String() + "/"
	serverDone := make(chan error, 1)
	go func() { serverDone <- server.Serve(listener) }()
	w, err := glaze.NewWithOptions(glaze.Options{
		OnURLChange: func(got string) {
			if got == url {
				select {
				case pageLoaded <- struct{}{}:
				default:
				}
			}
		},
	})
	if err != nil {
		_ = server.Close()
		<-serverDone
		t.Fatalf("create native webview (no browser fallback in this test): %v", err)
	}
	defer w.Destroy()
	w.SetTitle("PubCraft")
	w.SetSize(800, 600, glaze.HintNone)
	w.Navigate(url)
	interaction := make(chan error, 1)
	go func() {
		select {
		case <-pageLoaded:
			w.Terminate()
			interaction <- nil
		case <-time.After(15 * time.Second):
			interaction <- nativeSmokeTimeout{}
			w.Terminate()
		}
	}()
	w.Run()
	_ = server.Close()
	if err := <-serverDone; err != nil && err != http.ErrServerClosed {
		t.Errorf("HTTP server returned %v", err)
	}
	if err := <-interaction; err != nil {
		t.Fatal(err)
	}
}

func TestNativeDesktopCleanCloseSkipsConfirmation(t *testing.T) {
	if os.Getenv("PUBCRAFT_NATIVE_SMOKE") != "1" {
		t.Skip("requires an isolated display and WebKitGTK runtime")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ready := make(chan struct{}, 1)
	server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/ready" {
			select {
			case ready <- struct{}{}:
			default:
			}
			_, _ = io.WriteString(w, "ok")
			return
		}
		_, _ = io.WriteString(w, `<!doctype html><title>synthetic</title>
<script>
let dirty = false, noteDirty = false;
let saveRevision = 0, lastSavedRevision = 0;
let noteRevision = 0, lastSavedNoteRevision = 0;
fetch('/ready');
</script><p>clean editor state</p>`)
	})}
	url := "http://" + listener.Addr().String() + "/"
	serverDone := make(chan error, 1)
	go func() { serverDone <- server.Serve(listener) }()
	w, requestClose, cleanup, err := newLinuxDesktopWindow(url, nil)
	if err != nil {
		_ = server.Close()
		<-serverDone
		t.Fatalf("create app-configured native window: %v", err)
	}
	defer func() {
		cleanup()
		w.Destroy()
	}()

	runDone := make(chan struct{})
	interaction := make(chan error, 1)
	go func() {
		select {
		case <-ready:
		case <-time.After(10 * time.Second):
			interaction <- nativeSmokeTimeout{}
			w.Terminate()
			return
		}
		requestClose()
		select {
		case <-runDone:
			interaction <- nil
		case <-time.After(5 * time.Second):
			interaction <- nativeSmokeTimeout{}
			w.Terminate()
		}
	}()
	w.Navigate(url)
	w.Run()
	close(runDone)
	_ = server.Close()
	if err := <-serverDone; err != nil && err != http.ErrServerClosed {
		t.Errorf("HTTP server returned %v", err)
	}
	if err := <-interaction; err != nil {
		t.Fatal(err)
	}
}

func TestNativeDesktopCloseConfirmation(t *testing.T) {
	if os.Getenv("PUBCRAFT_NATIVE_SMOKE") != "1" {
		t.Skip("requires an isolated display, WebKitGTK, a window manager and xdotool")
	}
	if _, err := exec.LookPath("xdotool"); err != nil {
		t.Skip("xdotool is not installed")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ready := make(chan struct{}, 1)
	server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/ready" {
			select {
			case ready <- struct{}{}:
			default:
			}
			_, _ = io.WriteString(w, "ok")
			return
		}
		_, _ = io.WriteString(w, `<!doctype html><title>synthetic</title>
<script>
let dirty = true, noteDirty = false;
fetch('/ready');
</script><p>dirty editor state</p>`)
	})}
	url := "http://" + listener.Addr().String() + "/"
	serverDone := make(chan error, 1)
	go func() { serverDone <- server.Serve(listener) }()
	decisions := make(chan bool, 2)
	w, requestClose, cleanup, err := newLinuxDesktopWindow(url, func(confirmed bool) { decisions <- confirmed })
	if err != nil {
		_ = server.Close()
		<-serverDone
		t.Fatalf("create app-configured native window: %v", err)
	}
	defer func() {
		cleanup()
		w.Destroy()
	}()

	runDone := make(chan struct{})
	interaction := make(chan error, 1)
	go func() {
		select {
		case <-ready:
		case <-time.After(10 * time.Second):
			interaction <- nativeSmokeTimeout{}
			w.Terminate()
			return
		}
		requestClose()
		time.Sleep(500 * time.Millisecond)
		if err := exec.Command("xdotool", "key", "Escape").Run(); err != nil {
			interaction <- err
			w.Terminate()
			return
		}
		select {
		case confirmed := <-decisions:
			if confirmed {
				interaction <- nativeSmokeClosedUnexpectedly{}
				return
			}
		case <-time.After(3 * time.Second):
			interaction <- nativeSmokeTimeout{}
			w.Terminate()
			return
		}
		select {
		case <-runDone:
			interaction <- nativeSmokeClosedUnexpectedly{}
			return
		default:
		}
		requestClose()
		time.Sleep(500 * time.Millisecond)
		if err := exec.Command("xdotool", "key", "Return").Run(); err != nil {
			interaction <- err
			w.Terminate()
			return
		}
		select {
		case confirmed := <-decisions:
			if !confirmed {
				interaction <- nativeSmokeClosedUnexpectedly{}
				return
			}
		case <-time.After(3 * time.Second):
			interaction <- nativeSmokeTimeout{}
			w.Terminate()
			return
		}
		select {
		case <-runDone:
			interaction <- nil
		case <-time.After(5 * time.Second):
			interaction <- nativeSmokeTimeout{}
			w.Terminate()
		}
	}()
	w.Navigate(url)
	w.Run()
	close(runDone)
	_ = server.Close()
	if err := <-serverDone; err != nil && err != http.ErrServerClosed {
		t.Errorf("HTTP server returned %v", err)
	}
	if err := <-interaction; err != nil {
		t.Fatal(err)
	}
}

func TestNativeDesktopCancelsDownloads(t *testing.T) {
	if os.Getenv("PUBCRAFT_NATIVE_SMOKE") != "1" {
		t.Skip("requires an isolated display and WebKitGTK runtime")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	home := t.TempDir()
	openMarker := filepath.Join(home, "opened-url.txt")
	bin := filepath.Join(home, "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bin, "xdg-open"), []byte("#!/bin/sh\nprintf '%s\\n' \"$1\" > \"$PUBCRAFT_OPEN_MARKER\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "config"))
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("PUBCRAFT_OPEN_MARKER", openMarker)
	downloads := filepath.Join(home, "Downloads")
	if err := os.MkdirAll(downloads, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(downloads, "book.epub"), []byte("existing synthetic file"), 0o600); err != nil {
		t.Fatal(err)
	}

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ready := make(chan struct{}, 1)
	downloadRequested := make(chan struct{}, 1)
	server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ready":
			select {
			case ready <- struct{}{}:
			default:
			}
			_, _ = io.WriteString(w, "ok")
		case "/book.epub":
			select {
			case downloadRequested <- struct{}{}:
			default:
			}
			w.Header().Set("Content-Type", "application/epub+zip")
			w.Header().Set("Content-Disposition", `attachment; filename="book.epub"`)
			_, _ = io.WriteString(w, "synthetic epub bytes")
		default:
			_, _ = io.WriteString(w, `<!doctype html><title>synthetic</title>
<a id="ext" href="https://example.invalid/reference">external</a>
<a id="dl" href="/book.epub" download="book.epub">download</a>
<script>fetch('/ready');</script>`)
		}
	})}
	url := "http://" + listener.Addr().String() + "/"
	serverDone := make(chan error, 1)
	go func() { serverDone <- server.Serve(listener) }()
	w, _, cleanup, err := newLinuxDesktopWindow(url, nil)
	if err != nil {
		_ = server.Close()
		<-serverDone
		t.Fatalf("create app-configured native window: %v", err)
	}
	defer func() {
		cleanup()
		w.Destroy()
		// WebKit's web process may still flush its profile just after the
		// window closes; let it exit before the temporary HOME is removed.
		time.Sleep(750 * time.Millisecond)
	}()

	runDone := make(chan struct{})
	interaction := make(chan error, 1)
	go func() {
		select {
		case <-ready:
		case <-time.After(10 * time.Second):
			interaction <- nativeSmokeTimeout{}
			w.Terminate()
			return
		}
		w.Dispatch(func() {
			w.Eval(`document.getElementById('ext').click(); document.getElementById('dl').click();`)
		})
		select {
		case <-downloadRequested:
		case <-time.After(10 * time.Second):
			interaction <- nativeSmokeTimeout{}
			w.Terminate()
			return
		}
		// Give WebKit time to complete an incorrectly accepted download.
		time.Sleep(2 * time.Second)
		opened, _ := os.ReadFile(openMarker)
		existing, err := os.ReadFile(filepath.Join(downloads, "book.epub"))
		entries, dirErr := os.ReadDir(downloads)
		if string(opened) != "https://example.invalid/reference\n" || err != nil || string(existing) != "existing synthetic file" || dirErr != nil || len(entries) != 1 {
			interaction <- nativeSmokeUnexpectedDownload{}
		} else {
			interaction <- nil
		}
		w.Terminate()
	}()
	w.Navigate(url)
	w.Run()
	close(runDone)
	_ = server.Close()
	if err := <-serverDone; err != nil && err != http.ErrServerClosed {
		t.Errorf("HTTP server returned %v", err)
	}
	if err := <-interaction; err != nil {
		t.Fatal(err)
	}
}

type nativeSmokeTimeout struct{}

func (nativeSmokeTimeout) Error() string { return "native WebKit load/close callback timed out" }

type nativeSmokeClosedUnexpectedly struct{}

func (nativeSmokeClosedUnexpectedly) Error() string {
	return "native close callback did not retain the window"
}

type nativeSmokeUnexpectedDownload struct{}

func (nativeSmokeUnexpectedDownload) Error() string {
	return "external link failed or WebKit download was not cancelled safely"
}
