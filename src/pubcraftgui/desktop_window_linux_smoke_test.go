//go:build webview && linux

package main

import (
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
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
		NoBridge: true,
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

func nativeTestOpenScript(t *testing.T) (marker string) {
	t.Helper()
	home := t.TempDir()
	marker = filepath.Join(home, "opened-url.txt")
	bin := filepath.Join(home, "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	script := "#!/bin/sh\nprintf '%s\\n' \"$1\" >> \"$PUBCRAFT_OPEN_MARKER\"\n"
	if err := os.WriteFile(filepath.Join(bin, "xdg-open"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "config"))
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("PUBCRAFT_OPEN_MARKER", marker)
	return marker
}

func waitOpenedLines(t *testing.T, marker string, want []string) {
	t.Helper()
	deadline := time.Now().Add(4 * time.Second)
	for {
		data, _ := os.ReadFile(marker)
		got := strings.Split(strings.TrimSpace(string(data)), "\n")
		if strings.TrimSpace(string(data)) == "" {
			got = nil
		}
		if len(got) == len(want) {
			match := true
			for i := range want {
				if got[i] != want[i] {
					match = false
					break
				}
			}
			if match {
				return
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("opened URLs = %q, want %q", got, want)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func TestNativeDesktopPolicyConfinesEditor(t *testing.T) {
	if os.Getenv("PUBCRAFT_NATIVE_SMOKE") != "1" {
		t.Skip("requires an isolated display and WebKitGTK runtime")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	openMarker := nativeTestOpenScript(t)

	decoy, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	var decoyHits atomic.Int32
	decoyServer := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		decoyHits.Add(1)
		_, _ = io.WriteString(w, "<!doctype html><p>DECOY</p>")
	})}
	decoyDone := make(chan error, 1)
	go func() { decoyDone <- decoyServer.Serve(decoy) }()
	defer func() {
		_ = decoyServer.Close()
		<-decoyDone
	}()
	decoyURL := "http://" + decoy.Addr().String() + "/"

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	origin := "http://" + listener.Addr().String()
	var mu sync.Mutex
	hits := map[string]int{}
	reports := map[string]url.Values{}
	ready := make(chan struct{}, 1)
	doneReport := make(chan struct{}, 1)
	rootHTML := fmt.Sprintf(`<!doctype html><html><head><meta charset="utf-8"><title>editor</title></head><body>
<p id="editor">EDITOR</p>
<iframe id="srcdocFrame" srcdoc="<p>SRCDOC</p><img src='/srcdoc-image.png'>"></iframe>
<iframe id="pubFrame" src="/api/publication-preview/abc/epub/ch.xhtml"></iframe>
<script>
const report = (k, extra) => fetch('/report?k=' + encodeURIComponent(k) + '&href=' + encodeURIComponent(location.href) + '&editor=' + (document.getElementById('editor') ? '1' : '0') + '&bridge=' + ((typeof window.__webview__ === 'undefined' && typeof window.pubcraftDesktopOpenExternal === 'undefined') ? '0' : '1') + '&extra=' + encodeURIComponent(extra || ''));
window.__report = report;
window.addEventListener('load', () => report('loaded'));
const wait = (ms) => new Promise(r => setTimeout(r, ms));
window.__attempts = async () => {
  const keep = () => !!document.getElementById('editor');
  location.href = 'https://example.invalid/script-nav';
  await wait(150); if (!keep()) return;
  location.href = '/redirect';
  await wait(150); if (!keep()) return;
  location.href = 'file:///etc/hostname';
  await wait(150); if (!keep()) return;
  location.href = 'data:text/html,<h1>data</h1>';
  await wait(150); if (!keep()) return;
  location.href = %q;
  await wait(150); if (!keep()) return;
  location.href = '/';
  await wait(150); if (!keep()) return;
  location.href = 'about:blank';
  await wait(150); if (!keep()) return;
  location.href = '/api/publication-preview/abc/epub/asmain.html';
  await wait(150); if (!keep()) return;
  for (const u of ['https://example.invalid/frame', '/watch', 'file:///etc/hostname', 'data:text/html,<p>x</p>', %q]) {
    const f = document.createElement('iframe'); f.src = u; document.body.appendChild(f);
  }
  window.open('https://example.invalid/popup');
  const pop = document.createElement('a'); pop.href = 'https://example.invalid/popup-link'; pop.target = '_blank'; pop.click();
  await wait(300);
  report('done', 'ok');
};
setTimeout(() => { window.__attempts(); }, 100);
</script></body></html>`, decoyURL, decoyURL)

	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		hits[r.URL.Path]++
		mu.Unlock()
		switch r.URL.Path {
		case "/":
			select {
			case ready <- struct{}{}:
			default:
			}
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = io.WriteString(w, rootHTML)
		case "/api/publication-preview/abc/epub/asmain.html":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = io.WriteString(w, `<!doctype html><p>must not commit as main frame</p>`)
		case "/api/publication-preview/abc/epub/ch.xhtml":
			w.Header().Set("Content-Type", "application/xhtml+xml; charset=utf-8")
			w.Header().Set("Content-Security-Policy", "default-src 'self' data: blob:; script-src 'none'; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:; font-src 'self' data:; connect-src 'none'; frame-src 'none'; object-src 'none';")
			_, _ = io.WriteString(w, `<?xml version="1.0" encoding="utf-8"?><html xmlns="http://www.w3.org/1999/xhtml"><head><title>preview</title></head><body><p id="preview">PREVIEW</p><img src="/api/publication-preview/abc/epub/pic.png"/><script>fetch('/frame-script-ran')</script></body></html>`)
		case "/api/publication-preview/abc/epub/pic.png", "/srcdoc-image.png":
			w.Header().Set("Content-Type", "image/gif")
			_, _ = io.WriteString(w, "GIF89a")
		case "/report":
			q := r.URL.Query()
			mu.Lock()
			reports[q.Get("k")] = q
			mu.Unlock()
			if q.Get("k") == "done" {
				select {
				case doneReport <- struct{}{}:
				default:
				}
			}
			_, _ = io.WriteString(w, "ok")
		case "/redirect":
			http.Redirect(w, r, "/other", http.StatusFound)
		case "/other":
			_, _ = io.WriteString(w, "<!doctype html><p>OTHER</p>")
		case "/frame-script-ran":
			_, _ = io.WriteString(w, "script ran")
		default:
			_, _ = io.WriteString(w, "<!doctype html><p>HIT</p>")
		}
	})
	server := &http.Server{Handler: mux}
	serverDone := make(chan error, 1)
	go func() { serverDone <- server.Serve(listener) }()

	w, _, cleanup, err := newLinuxDesktopWindow(origin+"/", nil)
	if err != nil {
		_ = server.Close()
		<-serverDone
		t.Fatalf("create app-configured native window: %v", err)
	}
	defer func() {
		cleanup()
		w.Destroy()
		time.Sleep(300 * time.Millisecond)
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
		select {
		case <-doneReport:
			interaction <- nil
		case <-time.After(15 * time.Second):
			interaction <- nativeSmokeTimeout{}
		}
		w.Terminate()
	}()
	w.Navigate(origin + "/")
	w.Run()
	close(runDone)
	_ = server.Close()
	if err := <-serverDone; err != nil && err != http.ErrServerClosed {
		t.Errorf("HTTP server returned %v", err)
	}
	if err := <-interaction; err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	defer mu.Unlock()
	done, ok := reports["done"]
	if !ok {
		t.Fatal("editor script did not finish its navigation attempts")
	}
	if done.Get("editor") != "1" || done.Get("href") != origin+"/" {
		t.Fatalf("editor was replaced: editor=%q href=%q", done.Get("editor"), done.Get("href"))
	}
	if done.Get("bridge") != "0" {
		t.Fatalf("page still sees a desktop bridge: %q", done.Get("bridge"))
	}
	if hits["/"] != 1 {
		t.Fatalf("editor root requested %d times (reload allowed?)", hits["/"])
	}
	for _, forbidden := range []string{"/redirect", "/other", "/watch", "/frame-script-ran", "/api/state"} {
		if hits[forbidden] != 0 {
			t.Fatalf("forbidden navigation reached %s (%d times)", forbidden, hits[forbidden])
		}
	}
	if decoyHits.Load() != 0 {
		t.Fatalf("different-port navigation reached decoy %d times", decoyHits.Load())
	}
	if hits["/api/publication-preview/abc/epub/ch.xhtml"] != 1 ||
		hits["/api/publication-preview/abc/epub/asmain.html"] != 1 ||
		hits["/api/publication-preview/abc/epub/pic.png"] != 1 ||
		hits["/srcdoc-image.png"] != 1 {
		t.Fatalf("preview frames did not load: %v", hits)
	}
	if data, _ := os.ReadFile(openMarker); string(data) != "" {
		t.Fatalf("script-initiated URL opened in browser: %q", data)
	}
}

func TestNativeDesktopInitialRedirectBlocked(t *testing.T) {
	if os.Getenv("PUBCRAFT_NATIVE_SMOKE") != "1" {
		t.Skip("requires an isolated display and WebKitGTK runtime")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	var otherHits atomic.Int32
	rootHit := make(chan struct{}, 1)
	server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/":
			select {
			case rootHit <- struct{}{}:
			default:
			}
			http.Redirect(w, r, "/other", http.StatusFound)
		case "/other":
			otherHits.Add(1)
			_, _ = io.WriteString(w, "<!doctype html><p>redirect target</p>")
		default:
			http.NotFound(w, r)
		}
	})}
	origin := "http://" + listener.Addr().String()
	serverDone := make(chan error, 1)
	go func() { serverDone <- server.Serve(listener) }()
	w, _, cleanup, err := newLinuxDesktopWindow(origin+"/", nil)
	if err != nil {
		_ = server.Close()
		<-serverDone
		t.Fatalf("create app-configured native window: %v", err)
	}
	defer func() {
		cleanup()
		w.Destroy()
		time.Sleep(300 * time.Millisecond)
	}()
	interaction := make(chan error, 1)
	go func() {
		select {
		case <-rootHit:
		case <-time.After(10 * time.Second):
			interaction <- nativeSmokeTimeout{}
			w.Terminate()
			return
		}
		time.Sleep(800 * time.Millisecond)
		if otherHits.Load() != 0 {
			interaction <- fmt.Errorf("main-frame redirect committed: /other requested %d times", otherHits.Load())
		} else {
			interaction <- nil
		}
		w.Terminate()
	}()
	w.Navigate(origin + "/")
	w.Run()
	_ = server.Close()
	if err := <-serverDone; err != nil && err != http.ErrServerClosed {
		t.Errorf("HTTP server returned %v", err)
	}
	if err := <-interaction; err != nil {
		t.Fatal(err)
	}
}

func TestNativeDesktopAllowedLinksOpenBrowser(t *testing.T) {
	if os.Getenv("PUBCRAFT_NATIVE_SMOKE") != "1" {
		t.Skip("requires an isolated display, WebKitGTK, a window manager and xdotool")
	}
	if _, err := exec.LookPath("xdotool"); err != nil {
		t.Skip("xdotool is not installed")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	openMarker := nativeTestOpenScript(t)

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	origin := "http://" + listener.Addr().String()
	var stateHits atomic.Int32
	ready := make(chan struct{}, 1)
	reportCh := make(chan url.Values, 1)
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/state" {
			stateHits.Add(1)
		}
		if r.URL.Path == "/report" {
			select {
			case reportCh <- r.URL.Query():
			default:
			}
			_, _ = io.WriteString(w, "ok")
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = io.WriteString(w, `<style>a,button{position:fixed;left:20px;width:220px;height:48px;display:block;background:#ccc}</style>
<p id="editor">EDITOR</p>
<a id="good" href="https://example.invalid/allowed" style="top:20px">good</a>
<a id="mail" href="mailto:editor@example.invalid" style="top:80px">mail</a>
<a id="watch" href="/watch" style="top:140px">watch</a>
<a id="viewprint" href="/api/viewprint/" style="top:200px">viewprint</a>
<a id="file" href="file:///etc/hostname" style="top:260px">file</a>
<a id="localbad" href="/api/state" style="top:320px">localbad</a>
<button id="btnwatch" style="top:380px" onclick="window.open('/watch','_blank')">btnwatch</button>
<button id="btnpdf" style="top:440px" onclick="window.open('/api/watch/pdf','_blank')">btnpdf</button>
<a id="blank" href="https://example.invalid/blank" target="_blank" style="top:500px">blank</a>
<script>fetch('/ready');</script>`)
	})
	mux.HandleFunc("/ready", func(w http.ResponseWriter, _ *http.Request) {
		select {
		case ready <- struct{}{}:
		default:
		}
		_, _ = io.WriteString(w, "ok")
	})
	server := &http.Server{Handler: mux}
	serverDone := make(chan error, 1)
	go func() { serverDone <- server.Serve(listener) }()

	w, _, cleanup, err := newLinuxDesktopWindow(origin+"/", nil)
	if err != nil {
		_ = server.Close()
		<-serverDone
		t.Fatalf("create app-configured native window: %v", err)
	}
	defer func() {
		cleanup()
		w.Destroy()
		time.Sleep(300 * time.Millisecond)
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
		wid := ""
		for i := 0; i < 100 && wid == ""; i++ {
			out, _ := exec.Command("xdotool", "search", "--onlyvisible", "--name", "^PubCraft$").Output()
			fields := strings.Fields(string(out))
			if len(fields) > 0 {
				wid = fields[0]
				break
			}
			time.Sleep(50 * time.Millisecond)
		}
		if wid == "" {
			interaction <- fmt.Errorf("native window not found by xdotool")
			w.Terminate()
			return
		}
		click := func(y int) error {
			// Let the compositor/window manager settle before synthesising the user click.
			time.Sleep(120 * time.Millisecond)
			return exec.Command("xdotool", "mousemove", "--window", wid, "100", fmt.Sprint(y), "click", "1").Run()
		}
		for _, y := range []int{44, 104, 164, 224, 284, 344, 404, 464, 524} {
			if err := click(y); err != nil {
				interaction <- err
				w.Terminate()
				return
			}
		}
		w.Dispatch(func() {
			w.Eval(`fetch('/report?editor=' + (document.getElementById('editor') ? '1' : '0') + '&href=' + encodeURIComponent(location.href))`)
		})
		select {
		case q := <-reportCh:
			if q.Get("editor") != "1" || q.Get("href") != origin+"/" {
				interaction <- fmt.Errorf("editor replaced after link clicks: editor=%q href=%q", q.Get("editor"), q.Get("href"))
			} else if stateHits.Load() != 0 {
				interaction <- fmt.Errorf("blocked local route hit server %d times", stateHits.Load())
			} else {
				interaction <- nil
			}
		case <-time.After(5 * time.Second):
			interaction <- nativeSmokeTimeout{}
		}
		w.Terminate()
	}()
	w.Navigate(origin + "/")
	w.Run()
	close(runDone)
	_ = server.Close()
	if err := <-serverDone; err != nil && err != http.ErrServerClosed {
		t.Errorf("HTTP server returned %v", err)
	}
	if err := <-interaction; err != nil {
		t.Fatal(err)
	}
	if stateHits.Load() != 0 {
		t.Fatalf("blocked local route hit server %d times", stateHits.Load())
	}
	want := []string{
		"https://example.invalid/allowed",
		"mailto:editor@example.invalid",
		origin + "/watch",
		origin + "/api/viewprint/",
		origin + "/watch",
		origin + "/api/watch/pdf",
		"https://example.invalid/blank",
	}
	// One marker per allowed click; wait for each appended line in order.
	deadline := time.Now().Add(4 * time.Second)
	for {
		data, _ := os.ReadFile(openMarker)
		text := strings.TrimSpace(string(data))
		var got []string
		if text != "" {
			got = strings.Split(text, "\n")
		}
		if len(got) == len(want) {
			match := true
			for i := range want {
				if got[i] != want[i] {
					match = false
					break
				}
			}
			if match {
				break
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("opened URLs = %q, want %q", got, want)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func TestNativeDesktopCloseIsVetoed(t *testing.T) {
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
		_, _ = io.WriteString(w, `<!doctype html><title>synthetic</title><script>fetch('/ready');</script><p>editor</p>`)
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
			interaction <- nativeSmokeClosedUnexpectedly{}
			return
		case <-time.After(600 * time.Millisecond):
		}
		requestClose()
		select {
		case <-runDone:
			interaction <- nativeSmokeClosedUnexpectedly{}
			return
		case <-time.After(400 * time.Millisecond):
		}
		interaction <- nil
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

func TestNativeDesktopCancelsDownloads(t *testing.T) {
	if os.Getenv("PUBCRAFT_NATIVE_SMOKE") != "1" {
		t.Skip("requires an isolated display and WebKitGTK runtime")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	openMarker := nativeTestOpenScript(t)
	downloads := filepath.Join(filepath.Dir(openMarker), "Downloads")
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
	var bookHits atomic.Int32
	ready := make(chan struct{}, 1)
	server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ready":
			select {
			case ready <- struct{}{}:
			default:
			}
			_, _ = io.WriteString(w, "ok")
		case "/book.epub":
			bookHits.Add(1)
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
		time.Sleep(750 * time.Millisecond)
	}()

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
		time.Sleep(2 * time.Second)
		opened, _ := os.ReadFile(openMarker)
		existing, err := os.ReadFile(filepath.Join(downloads, "book.epub"))
		entries, dirErr := os.ReadDir(downloads)
		if string(opened) != "https://example.invalid/reference\n" || err != nil || string(existing) != "existing synthetic file" || dirErr != nil || len(entries) != 1 {
			interaction <- nativeSmokeUnexpectedDownload{}
		} else if bookHits.Load() != 0 {
			interaction <- nativeSmokeUnexpectedDownload{}
		} else {
			interaction <- nil
		}
		w.Terminate()
	}()
	w.Navigate(url)
	w.Run()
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
	return "external link failed or WebKit download was not prevented"
}
