//go:build webview && linux

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func waitVisibleWindowCount(t *testing.T, want int, timeout time.Duration) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		out, _ := exec.Command("xdotool", "search", "--onlyvisible", "--name", "^PubCraft$").Output()
		fields := strings.Fields(string(out))
		if len(fields) == want {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("visible PubCraft window count = %d, want %d", len(fields), want)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func TestNativeDesktopMuteRendererFallsBackAfterTimeout(t *testing.T) {
	if os.Getenv("PUBCRAFT_NATIVE_SMOKE") != "1" {
		t.Skip("requires an isolated display and WebKitGTK runtime")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	openMarker := nativeTestOpenScript(t)
	oldTimeout := linuxDesktopReadyTimeout
	linuxDesktopReadyTimeout = 1200 * time.Millisecond
	t.Cleanup(func() { linuxDesktopReadyTimeout = oldTimeout })

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	origin := "http://" + listener.Addr().String()
	var rootHits atomic.Int32
	loaded := make(chan struct{}, 1)
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/":
			rootHits.Add(1)
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = io.WriteString(w, `<!doctype html><title>mute renderer</title><p id="editor">MUTE</p><script>fetch('/loaded');</script>`)
		case "/loaded":
			select {
			case loaded <- struct{}{}:
			default:
			}
			_, _ = io.WriteString(w, "ok")
		case "/probe":
			_, _ = io.WriteString(w, "probe-ok")
		default:
			http.NotFound(w, r)
		}
	})
	server := &http.Server{Handler: mux}
	interaction := make(chan error, 1)
	go func() {
		select {
		case <-loaded:
		case <-time.After(5 * time.Second):
			interaction <- fmt.Errorf("mute page did not load")
			_ = server.Close()
			return
		}
		// The page committed and loaded, but never sent the app ready signal:
		// the window must stay hidden and fall back to the browser on timeout.
		out, _ := exec.Command("xdotool", "search", "--onlyvisible", "--name", "^PubCraft$").Output()
		if fields := strings.Fields(string(out)); len(fields) != 0 {
			interaction <- fmt.Errorf("window visible before app ready: %v", fields)
			_ = server.Close()
			return
		}
		deadline := time.Now().Add(5 * time.Second)
		for {
			data, _ := os.ReadFile(openMarker)
			if strings.TrimSpace(string(data)) == origin+"/" {
				break
			}
			if time.Now().After(deadline) {
				interaction <- fmt.Errorf("mute renderer did not fall back: opened=%q", string(data))
				_ = server.Close()
				return
			}
			time.Sleep(40 * time.Millisecond)
		}
		waitVisibleWindowCount(t, 0, 2*time.Second)
		client := &http.Client{Timeout: 2 * time.Second}
		resp, err := client.Get(origin + "/probe")
		if err != nil {
			interaction <- fmt.Errorf("fallback server stopped serving: %v", err)
			_ = server.Close()
			return
		}
		body, _ := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if string(body) != "probe-ok" {
			interaction <- fmt.Errorf("fallback probe = %q", body)
			_ = server.Close()
			return
		}
		if got := rootHits.Load(); got != 1 {
			interaction <- fmt.Errorf("mute startup loaded root %d times, want 1", got)
		}
		_ = server.Close()
		interaction <- nil
	}()

	err = serveLinuxDesktopApplication(server, listener, origin+"/", true, func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		_ = server.Shutdown(ctx)
	})
	if err != nil {
		t.Fatalf("serve fallback returned %v", err)
	}
	if err := <-interaction; err != nil {
		t.Fatal(err)
	}
}

func TestNativeDesktopReadyRevealsAndLaterFailureStaysOpenWithoutReload(t *testing.T) {
	if os.Getenv("PUBCRAFT_NATIVE_SMOKE") != "1" {
		t.Skip("requires an isolated display and WebKitGTK runtime")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	openMarker := nativeTestOpenScript(t)
	oldTimeout := linuxDesktopReadyTimeout
	linuxDesktopReadyTimeout = 5 * time.Second
	t.Cleanup(func() { linuxDesktopReadyTimeout = oldTimeout })

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	origin := "http://" + listener.Addr().String()
	var rootHits atomic.Int32
	loaded := make(chan struct{}, 1)
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/":
			rootHits.Add(1)
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = io.WriteString(w, `<!doctype html><title>ready gate</title><p id="editor">EDITOR</p>
<script>
window.__pubcraftDesktopHasUnsavedChanges = function () { return false; };
window.__pubcraftDesktopBeginClose = function (token) { return JSON.stringify({token: token, clean: true, reasons: []}); };
window.__pubcraftDesktopCancelClose = function () { return true; };
fetch('/loaded');
setTimeout(function () {
  fetch('/api/desktop-ready', {method: 'POST', headers: {'Content-Type': 'application/json'}, body: '{}'});
}, 350);
</script>`)
		case "/loaded":
			select {
			case loaded <- struct{}{}:
			default:
			}
			_, _ = io.WriteString(w, "ok")
		default:
			http.NotFound(w, r)
		}
	})
	mux.HandleFunc("/api/desktop-ready", apiDesktopReady)
	server := &http.Server{Handler: mux}
	interaction := make(chan error, 1)
	go func() {
		select {
		case <-loaded:
		case <-time.After(5 * time.Second):
			interaction <- fmt.Errorf("page did not load")
			_ = server.Close()
			return
		}
		out, _ := exec.Command("xdotool", "search", "--onlyvisible", "--name", "^PubCraft$").Output()
		if fields := strings.Fields(string(out)); len(fields) != 0 {
			interaction <- fmt.Errorf("window visible at WebKit commit before app ready: %v", fields)
			_ = server.Close()
			return
		}
		waitVisibleWindowCount(t, 1, 5*time.Second)
		// A failure after the app ready signal must not fall back to the browser,
		// reload the editor or close the window on its own.
		_ = server.Close()
		time.Sleep(400 * time.Millisecond)
		if got := rootHits.Load(); got != 1 {
			interaction <- fmt.Errorf("post-ready failure reloaded editor root %d times", got)
			requestNativeDesktopClose()
			return
		}
		if data, _ := os.ReadFile(openMarker); strings.TrimSpace(string(data)) != "" {
			interaction <- fmt.Errorf("post-ready failure opened browser fallback: %q", string(data))
			requestNativeDesktopClose()
			return
		}
		if !requestNativeDesktopClose() {
			interaction <- fmt.Errorf("native close hook missing after ready")
			return
		}
		interaction <- nil
	}()

	err = serveLinuxDesktopApplication(server, listener, origin+"/", true, func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		_ = server.Shutdown(ctx)
	})
	if err != nil {
		t.Fatalf("serve returned %v", err)
	}
	if err := <-interaction; err != nil {
		t.Fatal(err)
	}
}

func TestNativeDesktopExportUsesBrowserAndKeepsExistingFile(t *testing.T) {
	if os.Getenv("PUBCRAFT_NATIVE_SMOKE") != "1" {
		t.Skip("requires an isolated display, WebKitGTK, a window manager and xdotool")
	}
	if _, err := exec.LookPath("xdotool"); err != nil {
		t.Skip("xdotool is not installed")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	openMarker := nativeTestOpenScript(t)
	downloads := filepath.Join(filepath.Dir(openMarker), "Downloads")
	if err := os.MkdirAll(downloads, 0o755); err != nil {
		t.Fatal(err)
	}
	existing := filepath.Join(downloads, "book.epub")
	if err := os.WriteFile(existing, []byte("existing synthetic file"), 0o600); err != nil {
		t.Fatal(err)
	}

	h := startRealEditorHarness(t)
	artFile := filepath.Join(t.TempDir(), "synthetic-export.epub")
	const exportBytes = "synthetic native export bytes"
	if err := os.WriteFile(artFile, []byte(exportBytes), 0o600); err != nil {
		t.Fatal(err)
	}
	const artID = "prev-native-export"
	registerPreviewArtifact(&PreviewArtifact{
		ID:          artID,
		Vault:       h.vaultDir,
		Target:      "ebook",
		FilePath:    artFile,
		ContentType: "application/epub+zip",
		Filename:    "book.epub",
		GeneratedAt: time.Now(),
	})
	t.Cleanup(func() {
		previewRegistry.Lock()
		delete(previewRegistry.items, artID)
		previewRegistry.Unlock()
	})
	wantURL := h.origin + "/api/publication-preview/" + artID + "/download"

	w, requestClose, cleanup, err := newLinuxDesktopWindow(h.origin+"/", nil)
	if err != nil {
		t.Fatalf("create app-configured native window: %v", err)
	}
	defer func() {
		cleanup()
		w.Destroy()
		time.Sleep(250 * time.Millisecond)
	}()
	runDone := make(chan struct{})
	interaction := make(chan error, 1)
	go func() {
		time.Sleep(700 * time.Millisecond)
		ready := false
		deadline := time.Now().Add(15 * time.Second)
		for time.Now().Before(deadline) {
			if h.value(t, w, "ready", "typeof currentFile !== 'undefined' && currentFile === '01.md' && ta.value.indexOf('CHAPTER_START') >= 0") == "true" {
				ready = true
				break
			}
			time.Sleep(100 * time.Millisecond)
		}
		if !ready {
			interaction <- fmt.Errorf("editor did not become ready")
			requestClose()
			return
		}
		script := fmt.Sprintf(`(function(){
			pubState.printArtifact = { preview_id: %q, download_url: %q, artifact_url: "" };
			pubState.printStatus = "current";
			document.getElementById("pubPreviewModal").classList.remove("hidden");
			updatePubStatusUI();
		})()`, artID, "/api/publication-preview/"+artID+"/download")
		w.Dispatch(func() { w.Eval(script) })
		time.Sleep(150 * time.Millisecond)
		if got := h.value(t, w, "dlattr", "document.getElementById('btnPubDownload').hasAttribute('download')"); got != "false" {
			interaction <- fmt.Errorf("native download link still has download attribute: %q", got)
			requestClose()
			return
		}
		if got := h.value(t, w, "dlhref", "document.getElementById('btnPubDownload').href"); got != wantURL {
			interaction <- fmt.Errorf("download href = %q, want %q", got, wantURL)
			requestClose()
			return
		}
		rectJSON := h.value(t, w, "dlrect", `JSON.stringify(document.getElementById('btnPubDownload').getBoundingClientRect())`)
		var rect struct {
			X      float64 `json:"x"`
			Y      float64 `json:"y"`
			Width  float64 `json:"width"`
			Height float64 `json:"height"`
		}
		if err := json.Unmarshal([]byte(rectJSON), &rect); err != nil || rect.Width <= 0 || rect.Height <= 0 {
			interaction <- fmt.Errorf("download button rect = %q (%v)", rectJSON, err)
			requestClose()
			return
		}
		wid := nativeFindWindow(t)
		if err := exec.Command("xdotool", "windowactivate", "--sync", wid).Run(); err != nil {
			interaction <- err
			requestClose()
			return
		}
		cx := fmt.Sprint(int(rect.X + rect.Width/2))
		cy := fmt.Sprint(int(rect.Y + rect.Height/2))
		if err := exec.Command("xdotool", "mousemove", "--window", wid, cx, cy, "click", "1").Run(); err != nil {
			interaction <- err
			requestClose()
			return
		}
		openDeadline := time.Now().Add(5 * time.Second)
		for {
			data, _ := os.ReadFile(openMarker)
			if strings.TrimSpace(string(data)) == wantURL {
				break
			}
			if time.Now().After(openDeadline) {
				interaction <- fmt.Errorf("artifact link opened = %q, want %q", string(data), wantURL)
				requestClose()
				return
			}
			time.Sleep(40 * time.Millisecond)
		}
		client := &http.Client{Timeout: 2 * time.Second}
		resp, err := client.Get(wantURL)
		if err != nil {
			interaction <- fmt.Errorf("artifact download request: %v", err)
			requestClose()
			return
		}
		body, _ := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusOK || string(body) != exportBytes ||
			!strings.Contains(resp.Header.Get("Content-Disposition"), "attachment") {
			interaction <- fmt.Errorf("artifact export response = %d %q %q", resp.StatusCode, body, resp.Header.Get("Content-Disposition"))
			requestClose()
			return
		}
		if data, err := os.ReadFile(existing); err != nil || string(data) != "existing synthetic file" {
			interaction <- fmt.Errorf("existing Downloads file changed: %q, %v", data, err)
			requestClose()
			return
		}
		entries, err := os.ReadDir(downloads)
		if err != nil || len(entries) != 1 || entries[0].Name() != "book.epub" {
			interaction <- fmt.Errorf("Downloads entries changed: %v, %v", entries, err)
			requestClose()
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
	w.Navigate(h.origin + "/")
	w.Run()
	close(runDone)
	if err := <-interaction; err != nil {
		t.Fatal(err)
	}
}

func TestNativeDesktopWatchInitialPathLoads(t *testing.T) {
	if os.Getenv("PUBCRAFT_NATIVE_SMOKE") != "1" {
		t.Skip("requires an isolated display and WebKitGTK runtime")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	origin := "http://" + listener.Addr().String()
	var rootHits atomic.Int32
	loaded := make(chan string, 1)
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		rootHits.Add(1)
		_, _ = io.WriteString(w, "unexpected root")
	})
	mux.HandleFunc("/watch", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = io.WriteString(w, `<!doctype html><title>watch</title><script>fetch('/loaded?path=' + encodeURIComponent(location.pathname));</script>`)
	})
	mux.HandleFunc("/loaded", func(w http.ResponseWriter, r *http.Request) {
		select {
		case loaded <- r.URL.Query().Get("path"):
		default:
		}
		_, _ = io.WriteString(w, "ok")
	})
	server := &http.Server{Handler: mux}
	serverDone := make(chan error, 1)
	go func() { serverDone <- server.Serve(listener) }()

	w, _, cleanup, err := newLinuxDesktopWindow(origin+"/watch", nil)
	if err != nil {
		_ = server.Close()
		<-serverDone
		t.Fatalf("create watch native window: %v", err)
	}
	defer func() {
		cleanup()
		w.Destroy()
		time.Sleep(250 * time.Millisecond)
	}()
	interaction := make(chan error, 1)
	go func() {
		select {
		case path := <-loaded:
			if path != "/watch" {
				interaction <- fmt.Errorf("native watch path = %q, want /watch", path)
			} else {
				interaction <- nil
			}
		case <-time.After(10 * time.Second):
			interaction <- nativeSmokeTimeout{}
		}
		w.Terminate()
	}()
	w.Navigate(desktopEditorURL(origin + "/watch"))
	w.Run()
	_ = server.Close()
	if err := <-serverDone; err != nil && err != http.ErrServerClosed {
		t.Errorf("HTTP server returned %v", err)
	}
	if err := <-interaction; err != nil {
		t.Fatal(err)
	}
	if got := rootHits.Load(); got != 0 {
		t.Fatalf("watch startup hit root %d times", got)
	}
}
