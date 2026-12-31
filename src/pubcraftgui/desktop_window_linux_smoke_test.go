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
	"os/signal"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/crgimenes/glaze"
	"github.com/ebitengine/purego"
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

// autoCancelLinuxClosePrompt makes close-prompting tests deterministic: the
// confirmation dialog is answered with the default safe choice (stay open).
func autoCancelLinuxClosePrompt(t *testing.T) {
	t.Helper()
	old := linuxShowCloseConfirmation
	linuxShowCloseConfirmation = func(_ int64, _ uintptr, _ string, done func(bool)) {
		done(false)
	}
	t.Cleanup(func() { linuxShowCloseConfirmation = old })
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

const nativeCloseTestHTML = `<!doctype html><html><head><meta charset="utf-8"><title>synthetic</title>
<style>html,body{margin:0;width:100%;height:100%;overflow:hidden}#editor{width:100%;height:100%;box-sizing:border-box;font-size:18px}</style></head><body>
<textarea id="editor">initial draft</textarea>
<script>
window.__dirty = false;
window.__frozen = false;
window.__lastToken = 0;
window.__cancelled = 0;
window.__autosaveDelay = 250;
window.__save = async function () {
  try {
    const body = document.getElementById('editor').value;
    const res = await fetch('/api/save', { method: 'POST', body });
    if (res.ok) window.__dirty = false;
  } catch (_) {}
};
document.getElementById('editor').addEventListener('input', function () {
  window.__dirty = true;
  const delay = Number(window.__autosaveDelay);
  if (delay >= 0) {
    clearTimeout(window.__timer);
    window.__timer = setTimeout(window.__save, delay);
  }
});
window.__report = function (k) {
  const e = document.getElementById('editor');
  fetch('/report?k=' + encodeURIComponent(k) +
    '&dirty=' + (window.__dirty ? '1' : '0') +
    '&frozen=' + (window.__frozen ? '1' : '0') +
    '&cancelled=' + window.__cancelled +
    '&text=' + encodeURIComponent(e.value));
};
window.__pubcraftDesktopHasUnsavedChanges = function () { return !!window.__dirty; };
window.__pubcraftDesktopBeginClose = function (token) {
  window.__frozen = true;
  window.__lastToken = token;
  fetch('/event?type=begin&token=' + token +
    '&dirty=' + (window.__dirty ? '1' : '0') +
    '&text=' + encodeURIComponent(document.getElementById('editor').value));
  return JSON.stringify({ token: token, clean: !window.__dirty, reasons: window.__dirty ? ['draft'] : [] });
};
window.__pubcraftDesktopCancelClose = function (token) {
  if (token !== window.__lastToken) {
    fetch('/event?type=stale&token=' + token);
    return false;
  }
  window.__frozen = false;
  window.__cancelled++;
  fetch('/event?type=cancel&token=' + token +
    '&text=' + encodeURIComponent(document.getElementById('editor').value));
  return true;
};
fetch('/report?k=ready');
</script></body></html>`

type nativeCloseHarness struct {
	origin    string
	savePath  string
	server    *http.Server
	listener  net.Listener
	reports   chan url.Values
	events    chan url.Values
	mu        sync.Mutex
	saveFail  atomic.Bool
	saveDelay atomic.Int64
	saveCount atomic.Int32
}

func startNativeCloseHarness(t *testing.T) *nativeCloseHarness {
	t.Helper()
	h := &nativeCloseHarness{
		savePath: filepath.Join(t.TempDir(), "saved-chapter.txt"),
		reports:  make(chan url.Values, 64),
		events:   make(chan url.Values, 64),
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = io.WriteString(w, nativeCloseTestHTML)
	})
	mux.HandleFunc("/api/save", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method", http.StatusMethodNotAllowed)
			return
		}
		data, _ := io.ReadAll(r.Body)
		if d := h.saveDelay.Load(); d > 0 {
			time.Sleep(time.Duration(d) * time.Millisecond)
		}
		h.saveCount.Add(1)
		if h.saveFail.Load() {
			http.Error(w, "synthetic save failure", http.StatusInternalServerError)
			return
		}
		h.mu.Lock()
		err := os.WriteFile(h.savePath, data, 0o600)
		h.mu.Unlock()
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"ok":true}`)
	})
	mux.HandleFunc("/report", func(w http.ResponseWriter, r *http.Request) {
		select {
		case h.reports <- r.URL.Query():
		default:
		}
		_, _ = io.WriteString(w, "ok")
	})
	mux.HandleFunc("/event", func(w http.ResponseWriter, r *http.Request) {
		select {
		case h.events <- r.URL.Query():
		default:
		}
		_, _ = io.WriteString(w, "ok")
	})
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	h.listener = ln
	h.origin = "http://" + ln.Addr().String()
	h.server = &http.Server{Handler: mux}
	go func() { _ = h.server.Serve(ln) }()
	t.Cleanup(func() { _ = h.server.Close() })
	return h
}

func (h *nativeCloseHarness) waitReport(t *testing.T, key string, timeout time.Duration) url.Values {
	t.Helper()
	deadline := time.After(timeout)
	for {
		select {
		case q := <-h.reports:
			if q.Get("k") == key {
				return q
			}
		case <-deadline:
			t.Fatalf("report %q timed out", key)
		}
	}
}

func (h *nativeCloseHarness) waitEvent(t *testing.T, typ string, timeout time.Duration) url.Values {
	t.Helper()
	deadline := time.After(timeout)
	for {
		select {
		case q := <-h.events:
			if q.Get("type") == typ {
				return q
			}
		case <-deadline:
			t.Fatalf("event %q timed out", typ)
		}
	}
}

func (h *nativeCloseHarness) savedText() string {
	h.mu.Lock()
	defer h.mu.Unlock()
	data, _ := os.ReadFile(h.savePath)
	return string(data)
}

func (h *nativeCloseHarness) waitSavedContains(t *testing.T, want string, timeout time.Duration) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if strings.Contains(h.savedText(), want) {
			return
		}
		time.Sleep(30 * time.Millisecond)
	}
	t.Fatalf("saved text %q did not contain %q", h.savedText(), want)
}

func nativeFindWindow(t *testing.T) string {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		out, _ := exec.Command("xdotool", "search", "--onlyvisible", "--name", "^PubCraft$").Output()
		fields := strings.Fields(string(out))
		if len(fields) > 0 {
			return fields[len(fields)-1]
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("native window not found by xdotool")
	return ""
}

func nativeCloseButtonClick(t *testing.T, wid string) error {
	t.Helper()
	if err := exec.Command("xdotool", "windowactivate", "--sync", wid).Run(); err != nil {
		return err
	}
	out, err := exec.Command("xwininfo", "-id", wid).Output()
	if err != nil {
		return err
	}
	var x, y, width, height int
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		var label string
		var value int
		switch {
		case strings.HasPrefix(line, "Absolute upper-left X:"):
			label = "x"
			_, _ = fmt.Sscanf(line, "Absolute upper-left X: %d", &value)
			x = value
		case strings.HasPrefix(line, "Absolute upper-left Y:"):
			label = "y"
			_, _ = fmt.Sscanf(line, "Absolute upper-left Y: %d", &value)
			y = value
		case strings.HasPrefix(line, "Width:"):
			label = "w"
			_, _ = fmt.Sscanf(line, "Width: %d", &value)
			width = value
		case strings.HasPrefix(line, "Height:"):
			label = "h"
			_, _ = fmt.Sscanf(line, "Height: %d", &value)
			height = value
		}
		_ = label
	}
	if width == 0 || height == 0 {
		return fmt.Errorf("invalid window geometry %q", string(out))
	}
	right, top := 2, 19
	if extOut, extErr := exec.Command("xprop", "-id", wid, "_NET_FRAME_EXTENTS").Output(); extErr == nil {
		line := string(extOut)
		if idx := strings.Index(line, "="); idx >= 0 {
			var l, r, tp, b int
			nums := strings.NewReplacer(",", " ", "=", " ").Replace(line[idx+1:])
			if n, _ := fmt.Sscanf(nums, "%d %d %d %d", &l, &r, &tp, &b); n == 4 {
				right, top = r, tp
			}
		}
	}
	// Click the close button of the Openbox title bar (rightmost, NLIMC layout).
	cx := x + width + right - 12
	cy := y - top + top/2
	if top <= 0 {
		cx, cy = x+width-12, y+8
	}
	return exec.Command("xdotool", "mousemove", strconv.Itoa(cx), strconv.Itoa(cy), "click", "1").Run()
}
func nativeTypeInEditor(w glaze.WebView, wid, text string) error {
	if err := exec.Command("xdotool", "windowactivate", "--sync", wid).Run(); err != nil {
		return err
	}
	if err := exec.Command("xdotool", "mousemove", "--window", wid, "180", "180", "click", "1").Run(); err != nil {
		return err
	}
	time.Sleep(250 * time.Millisecond)
	return exec.Command("xdotool", "type", "--delay", "40", text).Run()
}

func nativeReport(w glaze.WebView, key string) {
	w.Dispatch(func() {
		w.Eval(fmt.Sprintf("window.__report(%q)", key))
	})
}

func TestNativeDesktopCloseRequiresCleanSnapshot(t *testing.T) {
	autoCancelLinuxClosePrompt(t)
	if os.Getenv("PUBCRAFT_NATIVE_SMOKE") != "1" {
		t.Skip("requires an isolated display and WebKitGTK runtime")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	h := startNativeCloseHarness(t)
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
		select {
		case <-h.reports:
		case <-time.After(10 * time.Second):
			interaction <- nativeSmokeTimeout{}
			w.Terminate()
			return
		}
		// Dirty draft: close request must veto, unfreeze and preserve text.
		w.Dispatch(func() { w.Eval(`document.getElementById('editor').value = 'draft kept'; window.__dirty = true;`) })
		requestClose()
		begin := h.waitEvent(t, "begin", 3*time.Second)
		if begin.Get("dirty") != "1" || begin.Get("text") != "draft kept" {
			interaction <- fmt.Errorf("dirty snapshot = %v", begin)
			w.Terminate()
			return
		}
		cancel := h.waitEvent(t, "cancel", 3*time.Second)
		if cancel.Get("text") != "draft kept" {
			interaction <- fmt.Errorf("cancel lost text: %v", cancel)
			w.Terminate()
			return
		}
		select {
		case <-runDone:
			interaction <- nativeSmokeClosedUnexpectedly{}
			return
		case <-time.After(300 * time.Millisecond):
		}
		// Clean state: the next request closes the window.
		w.Dispatch(func() { w.Eval(`window.__dirty = false;`) })
		requestClose()
		if got := h.waitEvent(t, "begin", 3*time.Second); got.Get("dirty") != "0" {
			interaction <- fmt.Errorf("clean snapshot = %v", got)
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
	w.Navigate(h.origin + "/")
	w.Run()
	close(runDone)
	if err := <-interaction; err != nil {
		t.Fatal(err)
	}
}

func TestNativeDesktopCloseXButtonDuringTypingWithDelayedSave(t *testing.T) {
	autoCancelLinuxClosePrompt(t)
	if os.Getenv("PUBCRAFT_NATIVE_SMOKE") != "1" {
		t.Skip("requires an isolated display, WebKitGTK, a window manager and xdotool")
	}
	if _, err := exec.LookPath("xdotool"); err != nil {
		t.Skip("xdotool is not installed")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	h := startNativeCloseHarness(t)
	w, _, cleanup, err := newLinuxDesktopWindow(h.origin+"/", nil)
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
		if q := h.waitReport(t, "ready", 10*time.Second); q == nil {
			interaction <- nativeSmokeTimeout{}
			w.Terminate()
			return
		}
		time.Sleep(400 * time.Millisecond)
		w.Dispatch(func() { w.Eval(`window.__autosaveDelay = 1500;`) })
		wid := nativeFindWindow(t)
		if err := nativeTypeInEditor(w, wid, "typed text"); err != nil {
			interaction <- err
			w.Terminate()
			return
		}
		if err := nativeCloseButtonClick(t, wid); err != nil {
			interaction <- err
			w.Terminate()
			return
		}
		begin := h.waitEvent(t, "begin", 3*time.Second)
		if begin.Get("dirty") != "1" || !strings.Contains(begin.Get("text"), "typed text") {
			interaction <- fmt.Errorf("X click snapshot = %v", begin)
			w.Terminate()
			return
		}
		if cancel := h.waitEvent(t, "cancel", 3*time.Second); !strings.Contains(cancel.Get("text"), "typed text") {
			interaction <- fmt.Errorf("X click cancel lost text: %v", cancel)
			w.Terminate()
			return
		}
		select {
		case <-runDone:
			interaction <- nativeSmokeClosedUnexpectedly{}
			return
		case <-time.After(300 * time.Millisecond):
		}
		nativeReport(w, "after-x")
		report := h.waitReport(t, "after-x", 3*time.Second)
		if !strings.Contains(report.Get("text"), "typed text") || report.Get("frozen") != "0" {
			interaction <- fmt.Errorf("after cancel state = %v", report)
			w.Terminate()
			return
		}
		h.waitSavedContains(t, "typed text", 6*time.Second)
		// Wait for the page's save response to mark the draft clean.
		deadline := time.Now().Add(3 * time.Second)
		for {
			nativeReport(w, "after-save")
			q := h.waitReport(t, "after-save", time.Second)
			if q.Get("dirty") == "0" {
				break
			}
			if time.Now().After(deadline) {
				interaction <- fmt.Errorf("page did not become clean after save: %v", q)
				w.Terminate()
				return
			}
			time.Sleep(50 * time.Millisecond)
		}
		if err := exec.Command("xdotool", "windowactivate", "--sync", wid).Run(); err != nil {
			interaction <- err
			w.Terminate()
			return
		}
		if err := exec.Command("xdotool", "key", "alt+F4").Run(); err != nil {
			interaction <- err
			w.Terminate()
			return
		}
		if begin := h.waitEvent(t, "begin", 3*time.Second); begin.Get("dirty") != "0" {
			interaction <- fmt.Errorf("Alt+F4 clean snapshot = %v", begin)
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
	w.Navigate(h.origin + "/")
	w.Run()
	close(runDone)
	if err := <-interaction; err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(h.savedText(), "typed text") {
		t.Fatalf("clean close did not persist text on disk: %q", h.savedText())
	}
}

func TestNativeDesktopCloseAltF4FailedSaveKeepsDraft(t *testing.T) {
	autoCancelLinuxClosePrompt(t)
	if os.Getenv("PUBCRAFT_NATIVE_SMOKE") != "1" {
		t.Skip("requires an isolated display, WebKitGTK, a window manager and xdotool")
	}
	if _, err := exec.LookPath("xdotool"); err != nil {
		t.Skip("xdotool is not installed")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	h := startNativeCloseHarness(t)
	h.saveFail.Store(true)
	w, _, cleanup, err := newLinuxDesktopWindow(h.origin+"/", nil)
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
		if q := h.waitReport(t, "ready", 10*time.Second); q == nil {
			interaction <- nativeSmokeTimeout{}
			w.Terminate()
			return
		}
		time.Sleep(400 * time.Millisecond)
		w.Dispatch(func() { w.Eval(`window.__autosaveDelay = 80;`) })
		wid := nativeFindWindow(t)
		if err := nativeTypeInEditor(w, wid, "important failure draft"); err != nil {
			interaction <- err
			w.Terminate()
			return
		}
		deadline := time.Now().Add(4 * time.Second)
		for h.saveCount.Load() == 0 && time.Now().Before(deadline) {
			time.Sleep(30 * time.Millisecond)
		}
		if h.saveCount.Load() == 0 {
			interaction <- fmt.Errorf("failed autosave was not attempted")
			w.Terminate()
			return
		}
		time.Sleep(120 * time.Millisecond)
		if err := exec.Command("xdotool", "windowactivate", "--sync", wid).Run(); err != nil {
			interaction <- err
			w.Terminate()
			return
		}
		if err := exec.Command("xdotool", "key", "alt+F4").Run(); err != nil {
			interaction <- err
			w.Terminate()
			return
		}
		begin := h.waitEvent(t, "begin", 3*time.Second)
		if begin.Get("dirty") != "1" || !strings.Contains(begin.Get("text"), "important failure draft") {
			interaction <- fmt.Errorf("failed-save snapshot = %v", begin)
			w.Terminate()
			return
		}
		cancel := h.waitEvent(t, "cancel", 3*time.Second)
		if !strings.Contains(cancel.Get("text"), "important failure draft") {
			interaction <- fmt.Errorf("failed-save cancel lost text: %v", cancel)
			w.Terminate()
			return
		}
		select {
		case <-runDone:
			interaction <- nativeSmokeClosedUnexpectedly{}
			return
		case <-time.After(250 * time.Millisecond):
		}
		if h.savedText() != "" {
			interaction <- fmt.Errorf("failed save wrote disk: %q", h.savedText())
			w.Terminate()
			return
		}
		nativeReport(w, "after-failed")
		report := h.waitReport(t, "after-failed", 3*time.Second)
		if !strings.Contains(report.Get("text"), "important failure draft") || report.Get("dirty") != "1" {
			interaction <- fmt.Errorf("draft lost after failed save: %v", report)
			w.Terminate()
			return
		}
		// Retry succeeds, then Alt+F4 closes cleanly and text is on disk.
		h.saveFail.Store(false)
		w.Dispatch(func() { w.Eval(`window.__dirty = false; window.__save();`) })
		h.waitSavedContains(t, "important failure draft", 4*time.Second)
		time.Sleep(150 * time.Millisecond)
		if err := exec.Command("xdotool", "windowactivate", "--sync", wid).Run(); err != nil {
			interaction <- err
			w.Terminate()
			return
		}
		if err := exec.Command("xdotool", "key", "alt+F4").Run(); err != nil {
			interaction <- err
			w.Terminate()
			return
		}
		if got := h.waitEvent(t, "begin", 3*time.Second); got.Get("dirty") != "0" {
			interaction <- fmt.Errorf("clean retry snapshot = %v", got)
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
	w.Navigate(h.origin + "/")
	w.Run()
	close(runDone)
	if err := <-interaction; err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(h.savedText(), "important failure draft") {
		t.Fatalf("retry did not persist text on disk: %q", h.savedText())
	}
}

func TestNativeDesktopCloseSignalUsesSameCleanProtocol(t *testing.T) {
	autoCancelLinuxClosePrompt(t)
	if os.Getenv("PUBCRAFT_NATIVE_SMOKE") != "1" {
		t.Skip("requires an isolated display and WebKitGTK runtime")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	h := startNativeCloseHarness(t)
	w, requestClose, cleanup, err := newLinuxDesktopWindow(h.origin+"/", nil)
	if err != nil {
		t.Fatalf("create app-configured native window: %v", err)
	}
	defer func() {
		cleanup()
		w.Destroy()
		time.Sleep(250 * time.Millisecond)
	}()
	setNativeDesktopCloseRequest(requestClose)
	defer setNativeDesktopCloseRequest(nil)
	sigCh := make(chan os.Signal, 4)
	signal.Notify(sigCh, syscall.SIGTERM, os.Interrupt)
	defer signal.Stop(sigCh)
	stopSignals := make(chan struct{})
	defer close(stopSignals)
	go func() {
		for {
			select {
			case <-sigCh:
				// Mirrors main.go: a handled signal goes through the same
				// asynchronous native close protocol before anything exits.
				requestNativeDesktopClose()
			case <-stopSignals:
				return
			}
		}
	}()
	runDone := make(chan struct{})
	interaction := make(chan error, 1)
	go func() {
		if q := h.waitReport(t, "ready", 10*time.Second); q == nil {
			interaction <- nativeSmokeTimeout{}
			w.Terminate()
			return
		}
		w.Dispatch(func() { w.Eval(`document.getElementById('editor').value = 'signal draft'; window.__dirty = true;`) })
		if err := syscall.Kill(os.Getpid(), syscall.SIGTERM); err != nil {
			interaction <- err
			w.Terminate()
			return
		}
		begin := h.waitEvent(t, "begin", 3*time.Second)
		if begin.Get("dirty") != "1" || begin.Get("text") != "signal draft" {
			interaction <- fmt.Errorf("signal dirty snapshot = %v", begin)
			w.Terminate()
			return
		}
		if cancel := h.waitEvent(t, "cancel", 3*time.Second); cancel.Get("text") != "signal draft" {
			interaction <- fmt.Errorf("signal cancel lost text: %v", cancel)
			w.Terminate()
			return
		}
		select {
		case <-runDone:
			interaction <- nativeSmokeClosedUnexpectedly{}
			return
		case <-time.After(250 * time.Millisecond):
		}
		w.Dispatch(func() { w.Eval(`window.__dirty = false;`) })
		if err := syscall.Kill(os.Getpid(), syscall.SIGTERM); err != nil {
			interaction <- err
			w.Terminate()
			return
		}
		if got := h.waitEvent(t, "begin", 3*time.Second); got.Get("dirty") != "0" {
			interaction <- fmt.Errorf("signal clean snapshot = %v", got)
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
	w.Navigate(h.origin + "/")
	w.Run()
	close(runDone)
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

func TestNativeDesktopDeadRendererAllowsClose(t *testing.T) {
	if os.Getenv("PUBCRAFT_NATIVE_SMOKE") != "1" {
		t.Skip("requires an isolated display and WebKitGTK runtime")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	oldPrompt := linuxShowCloseConfirmation
	prompted := make(chan string, 1)
	linuxShowCloseConfirmation = func(_ int64, _ uintptr, message string, done func(bool)) {
		prompted <- message
		done(false)
	}
	t.Cleanup(func() { linuxShowCloseConfirmation = oldPrompt })

	h := startNativeCloseHarness(t)
	w, requestClose, cleanup, err := newLinuxDesktopWindow(h.origin+"/", nil)
	if err != nil {
		t.Fatalf("create native window: %v", err)
	}
	var terminateWebProcess func(uintptr)
	sym, symErr := purego.Dlsym(purego.RTLD_DEFAULT, "webkit_web_view_terminate_web_process")
	if symErr != nil || sym == 0 {
		cleanup()
		w.Destroy()
		t.Skip("webkit_web_view_terminate_web_process unavailable")
	}
	purego.RegisterFunc(&terminateWebProcess, sym)
	defer func() {
		cleanup()
		w.Destroy()
		time.Sleep(250 * time.Millisecond)
	}()
	runDone := make(chan struct{})
	interaction := make(chan error, 1)
	go func() {
		if q := h.waitReport(t, "ready", 10*time.Second); q == nil {
			interaction <- nativeSmokeTimeout{}
			w.Terminate()
			return
		}
		viewErr := make(chan error, 1)
		w.Dispatch(func() {
			view, err := linuxFindWebView(uintptr(w.Window()), linuxGTK4Runtime())
			if err != nil {
				viewErr <- err
				return
			}
			terminateWebProcess(view)
			viewErr <- nil
		})
		if err := <-viewErr; err != nil {
			interaction <- err
			w.Terminate()
			return
		}
		time.Sleep(500 * time.Millisecond)
		requestClose()
		select {
		case <-runDone:
			interaction <- nil
		case msg := <-prompted:
			interaction <- fmt.Errorf("dead renderer asked confirmation: %s", msg)
			w.Terminate()
		case <-time.After(1500 * time.Millisecond):
			interaction <- fmt.Errorf("dead renderer did not allow close")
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

func TestNativeDesktopUnresponsiveRendererPromptsAfterTimeout(t *testing.T) {
	if os.Getenv("PUBCRAFT_NATIVE_SMOKE") != "1" {
		t.Skip("requires an isolated display and WebKitGTK runtime")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	oldPrompt := linuxShowCloseConfirmation
	prompts := make(chan string, 2)
	var promptCount atomic.Int32
	linuxShowCloseConfirmation = func(_ int64, _ uintptr, message string, done func(bool)) {
		prompts <- message
		n := promptCount.Add(1)
		// First timeout: default answer keeps the window open; second confirms.
		done(n > 1)
	}
	t.Cleanup(func() { linuxShowCloseConfirmation = oldPrompt })

	h := startNativeCloseHarness(t)
	ctrl, err := newLinuxDesktopWindowWithOptions(h.origin+"/", linuxDesktopWindowOptions{
		queryTimeout:  250 * time.Millisecond,
		promptTimeout: 2 * time.Second,
	})
	if err != nil {
		t.Fatalf("create native window: %v", err)
	}
	defer func() {
		ctrl.cleanup()
		ctrl.view.Destroy()
		time.Sleep(250 * time.Millisecond)
	}()
	runDone := make(chan struct{})
	interaction := make(chan error, 1)
	go func() {
		if q := h.waitReport(t, "ready", 10*time.Second); q == nil {
			interaction <- nativeSmokeTimeout{}
			ctrl.view.Terminate()
			return
		}
		ctrl.view.Dispatch(func() {
			ctrl.view.Eval(`window.__pubcraftDesktopBeginClose = function(){ while (true) {} };`)
		})
		time.Sleep(150 * time.Millisecond)
		ctrl.requestClose()
		select {
		case msg := <-prompts:
			if !strings.Contains(msg, "non risponde") || !strings.Contains(msg, "Resta aperta") || !strings.Contains(msg, "Chiudi comunque") {
				interaction <- fmt.Errorf("timeout prompt unexpected: %q", msg)
				ctrl.view.Terminate()
				return
			}
		case <-time.After(3 * time.Second):
			interaction <- fmt.Errorf("timeout did not show confirmation")
			ctrl.view.Terminate()
			return
		}
		select {
		case <-runDone:
			interaction <- fmt.Errorf("timeout cancel closed the window")
			return
		case <-time.After(200 * time.Millisecond):
		}
		ctrl.requestClose()
		select {
		case msg := <-prompts:
			if !strings.Contains(msg, "Chiudi comunque") {
				interaction <- fmt.Errorf("second prompt unexpected: %q", msg)
				ctrl.view.Terminate()
				return
			}
		case <-time.After(3 * time.Second):
			interaction <- fmt.Errorf("second timeout did not prompt")
			ctrl.view.Terminate()
			return
		}
		select {
		case <-runDone:
			interaction <- nil
		case <-time.After(3 * time.Second):
			interaction <- fmt.Errorf("explicit close-anyway did not close")
			ctrl.view.Terminate()
		}
	}()
	ctrl.view.Navigate(desktopEditorURL(h.origin + "/"))
	ctrl.view.Run()
	close(runDone)
	if err := <-interaction; err != nil {
		t.Fatal(err)
	}
}

func waitXWindowByTitle(t *testing.T, pattern string) string {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		out, _ := exec.Command("xdotool", "search", "--onlyvisible", "--name", pattern).Output()
		fields := strings.Fields(string(out))
		if len(fields) > 0 {
			return fields[len(fields)-1]
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("window matching %q not found", pattern)
	return ""
}

func TestNativeDesktopDirtyCloseShowsReasonAndNeedsExplicitConfirm(t *testing.T) {
	if os.Getenv("PUBCRAFT_NATIVE_SMOKE") != "1" {
		t.Skip("requires an isolated display, WebKitGTK, a window manager and xdotool")
	}
	if _, err := exec.LookPath("xdotool"); err != nil {
		t.Skip("xdotool is not installed")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	h := startNativeCloseHarness(t)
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
		if q := h.waitReport(t, "ready", 10*time.Second); q == nil {
			interaction <- nativeSmokeTimeout{}
			w.Terminate()
			return
		}
		w.Dispatch(func() { w.Eval(`document.getElementById('editor').value = 'draft to keep'; window.__dirty = true;`) })
		requestClose()
		if begin := h.waitEvent(t, "begin", 3*time.Second); begin.Get("dirty") != "1" {
			interaction <- fmt.Errorf("dirty snapshot = %v", begin)
			w.Terminate()
			return
		}
		if cancel := h.waitEvent(t, "cancel", 3*time.Second); cancel.Get("text") != "draft to keep" {
			interaction <- fmt.Errorf("cancel lost text: %v", cancel)
			w.Terminate()
			return
		}
		dialog := waitXWindowByTitle(t, "conferma chiusura")
		if err := exec.Command("xdotool", "windowactivate", "--sync", dialog).Run(); err != nil {
			interaction <- err
			w.Terminate()
			return
		}
		// Escape / the default choice must keep the window open.
		if err := exec.Command("xdotool", "key", "Escape").Run(); err != nil {
			interaction <- err
			w.Terminate()
			return
		}
		select {
		case <-runDone:
			interaction <- fmt.Errorf("default close-anyway dismissed without choice")
			return
		case <-time.After(250 * time.Millisecond):
		}
		// A second request shows the confirmation again; Tab moves from the
		// default "Resta aperta" to "Chiudi comunque", Return confirms it.
		requestClose()
		if begin := h.waitEvent(t, "begin", 3*time.Second); begin.Get("dirty") != "1" {
			interaction <- fmt.Errorf("second dirty snapshot = %v", begin)
			w.Terminate()
			return
		}
		h.waitEvent(t, "cancel", 3*time.Second)
		dialog = waitXWindowByTitle(t, "conferma chiusura")
		if err := exec.Command("xdotool", "windowactivate", "--sync", dialog).Run(); err != nil {
			interaction <- err
			w.Terminate()
			return
		}
		if err := exec.Command("xdotool", "key", "Tab", "Return").Run(); err != nil {
			interaction <- err
			w.Terminate()
			return
		}
		select {
		case <-runDone:
			interaction <- nil
		case <-time.After(4 * time.Second):
			interaction <- fmt.Errorf("explicit close-anyway confirmation did not close")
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
