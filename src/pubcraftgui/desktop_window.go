package main

import (
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

var nativeDesktopCloseRequest struct {
	sync.RWMutex
	request func()
}

// The native Linux startup waits for this explicit ready signal from app.js
// before showing/unlocking the editor. It is set only for the duration of a
// startup attempt; a browser-only or later page request is a no-op.
var desktopEditorReady struct {
	sync.Mutex
	ch chan struct{}
}

func armDesktopEditorReady() <-chan struct{} {
	ch := make(chan struct{}, 1)
	desktopEditorReady.Lock()
	desktopEditorReady.ch = ch
	desktopEditorReady.Unlock()
	return ch
}

func disarmDesktopEditorReady(ch <-chan struct{}) {
	desktopEditorReady.Lock()
	if desktopEditorReady.ch == ch {
		desktopEditorReady.ch = nil
	}
	desktopEditorReady.Unlock()
}

func signalDesktopEditorReady() {
	desktopEditorReady.Lock()
	ch := desktopEditorReady.ch
	desktopEditorReady.Unlock()
	if ch == nil {
		return
	}
	select {
	case ch <- struct{}{}:
	default:
	}
}

func setNativeDesktopCloseRequest(request func()) {
	nativeDesktopCloseRequest.Lock()
	nativeDesktopCloseRequest.request = request
	nativeDesktopCloseRequest.Unlock()
}

func requestNativeDesktopClose() bool {
	nativeDesktopCloseRequest.RLock()
	request := nativeDesktopCloseRequest.request
	nativeDesktopCloseRequest.RUnlock()
	if request == nil {
		return false
	}
	request()
	return true
}

var nativeDesktopPresentRequest struct {
	sync.RWMutex
	request func()
}

func setNativeDesktopPresentRequest(request func()) {
	nativeDesktopPresentRequest.Lock()
	nativeDesktopPresentRequest.request = request
	nativeDesktopPresentRequest.Unlock()
}

func requestNativeDesktopPresent() bool {
	nativeDesktopPresentRequest.RLock()
	request := nativeDesktopPresentRequest.request
	nativeDesktopPresentRequest.RUnlock()
	if request == nil {
		return false
	}
	request()
	return true
}

const desktopBridgeInitScript = `(() => {
  'use strict';
  const external = (raw) => {
    try {
      const u = new URL(raw, location.href);
      return (u.protocol === 'http:' || u.protocol === 'https:' || u.protocol === 'mailto:') &&
        (u.protocol === 'mailto:' || u.origin !== location.origin);
    } catch (_) { return false; }
  };
  const sendExternal = (raw) => {
    try {
      const fn = window.pubcraftDesktopOpenExternal;
      if (typeof fn !== 'function') return;
      const pending = fn(String(raw));
      if (pending && typeof pending.catch === 'function') pending.catch(() => {});
    } catch (_) {}
  };
  document.addEventListener('click', (event) => {
    const node = event.target && event.target.nodeType === 1 ? event.target : event.target && event.target.parentElement;
    const anchor = node && node.closest ? node.closest('a[href]') : null;
    if (!anchor || !external(anchor.href)) return;
    event.preventDefault();
    event.stopImmediatePropagation();
    sendExternal(anchor.href);
  }, true);
  window.open = function (url, target, features) {
    if (url && external(String(url))) sendExternal(url);
    return null;
  };
  window.__pubcraftDesktopHasUnsavedChanges = function () {
    try {
      if (typeof dirty === 'undefined' && typeof noteDirty === 'undefined') return true;
      return !!((typeof dirty !== 'undefined' && dirty) ||
        (typeof noteDirty !== 'undefined' && noteDirty) ||
        (typeof saveRevision !== 'undefined' && typeof lastSavedRevision !== 'undefined' && saveRevision > lastSavedRevision) ||
        (typeof noteRevision !== 'undefined' && typeof lastSavedNoteRevision !== 'undefined' && noteRevision > lastSavedNoteRevision));
    } catch (_) {
      return true;
    }
  };
})();`

func desktopCloseStateScript(token int64) string {
	return fmt.Sprintf(`(function () {
  var dirty = true;
  try {
    if (typeof window.__pubcraftDesktopHasUnsavedChanges === 'function') {
      dirty = !!window.__pubcraftDesktopHasUnsavedChanges();
    }
  } catch (_) { dirty = true; }
  try {
    if (typeof window.pubcraftDesktopCloseState === 'function') {
      var pending = window.pubcraftDesktopCloseState(%d, dirty);
      if (pending && typeof pending.catch === 'function') pending.catch(function () {});
    }
  } catch (_) {}
})();`, token)
}

func desktopClosePromptScript(token int64) string {
	return fmt.Sprintf(`(function () {
  var ok = false;
  try {
    ok = window.confirm('Ci sono modifiche non salvate. Chiudere comunque?');
  } catch (_) { ok = false; }
  try {
    if (typeof window.pubcraftDesktopCloseDecision === 'function') {
      var pending = window.pubcraftDesktopCloseDecision(%d, !!ok);
      if (pending && typeof pending.catch === 'function') pending.catch(function () {});
    }
  } catch (_) {}
})();`, token)
}

// serveBrowser preserves the command-line/server mode: only open a browser when
// requested, then keep serving until the existing shutdown path stops the HTTP
// server.
func serveBrowser(server *http.Server, listener net.Listener, targetURL string, launch bool) error {
	if launch {
		go func() {
			if err := openPath(targetURL); err != nil {
				fmt.Fprintf(os.Stderr, "Avviso: impossibile aprire il browser: %v\n", err)
			}
		}()
	}
	return server.Serve(listener)
}

// desktopWindowOrigin extracts the exact loopback origin of the editor. The
// native window only trusts http://127.0.0.1:<port> with the editor root or
// the optional Live Watch entry (/watch), never another loopback spelling or
// an explicit port:0.
func desktopWindowOrigin(appURL string) (string, error) {
	u, err := url.Parse(appURL)
	if err != nil {
		return "", fmt.Errorf("URL applicazione non valido: %w", err)
	}
	if u.Scheme != "http" || u.Hostname() != "127.0.0.1" || u.Port() == "" || u.User != nil ||
		(u.Path != "" && u.Path != "/" && u.Path != "/watch") || u.RawQuery != "" || u.Fragment != "" {
		return "", fmt.Errorf("origine applicazione non consentita: %q", appURL)
	}
	return "http://" + u.Host, nil
}

func desktopEditorURL(appURL string) string {
	origin, err := desktopWindowOrigin(appURL)
	if err != nil {
		return appURL
	}
	u, err := url.Parse(appURL)
	if err == nil && u.Path == "/watch" {
		return origin + "/watch"
	}
	return origin + "/"
}

// allowedDesktopBrowserURL is the explicit allowlist for native-window link
// and popup requests handed to the system browser: http(s), mailto, and the
// three local browser routes. Other same-origin API/static paths are not
// allowed to escape into the browser from page content.
func allowedDesktopBrowserURL(candidate, appURL string) bool {
	app, err := url.Parse(appURL)
	if err != nil || app.Scheme == "" || app.Host == "" {
		return false
	}
	u, err := url.Parse(candidate)
	if err != nil {
		return false
	}
	if !u.IsAbs() {
		if !strings.HasPrefix(candidate, "/") || strings.HasPrefix(candidate, "//") {
			return false
		}
		u = app.ResolveReference(u)
	}
	switch u.Scheme {
	case "mailto":
		return u.Opaque != "" || u.Path != ""
	case "http", "https":
		if u.Host == "" {
			return false
		}
		if strings.EqualFold(u.Scheme, app.Scheme) && strings.EqualFold(u.Host, app.Host) {
			if u.User != nil {
				return false
			}
			switch u.Path {
			case "/watch", "/api/watch/pdf":
				return true
			}
			return u.Path == "/api/viewprint/" || strings.HasPrefix(u.Path, "/api/viewprint/")
		}
		return true
	default:
		return false
	}
}

// allowedDesktopPreviewDownloadURL permits only the exact download link of a
// publication preview artifact that the server created and whose file still
// exists. This is the first-round Linux export path: the native window cancels
// WebKit downloads and hands this one known link to the system browser.
func allowedDesktopPreviewDownloadURL(candidate, appURL string) bool {
	app, err := url.Parse(appURL)
	if err != nil || app.Scheme != "http" || app.Host == "" || app.User != nil {
		return false
	}
	u, err := url.Parse(candidate)
	if err != nil || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return false
	}
	if !u.IsAbs() {
		if !strings.HasPrefix(candidate, "/") || strings.HasPrefix(candidate, "//") {
			return false
		}
		u = app.ResolveReference(u)
	}
	if u.Scheme != "http" || !strings.EqualFold(u.Host, app.Host) {
		return false
	}
	const prefix = "/api/publication-preview/"
	if !strings.HasPrefix(u.Path, prefix) {
		return false
	}
	parts := strings.Split(strings.TrimPrefix(u.Path, prefix), "/")
	if len(parts) != 2 || parts[0] == "" || parts[1] != "download" {
		return false
	}
	art := getPreviewArtifact(parts[0])
	return art != nil && fileExists(art.FilePath)
}

func externalDesktopURL(candidate, appURL string) bool {
	u, err := url.Parse(candidate)
	if err != nil {
		return false
	}
	if u.Scheme == "mailto" {
		return true
	}
	if u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return false
	}
	app, err := url.Parse(appURL)
	if err != nil {
		return true
	}
	return !strings.EqualFold(u.Scheme, app.Scheme) || !strings.EqualFold(u.Host, app.Host)
}

// desktopDownloadTarget keeps exports out of the editor's source tree and never
// chooses an existing file: WebKitGTK's synchronous download callback runs on
// the UI thread, so opening a nested save dialog there would deadlock.
func desktopDownloadTarget(suggestedName string) string {
	name := filepath.Base(strings.ReplaceAll(strings.TrimSpace(suggestedName), "\\", "/"))
	if name == "" || name == "." || name == string(filepath.Separator) {
		name = "pubcraft-download"
	}
	dir := xdgUserDir("XDG_DOWNLOAD_DIR", "Downloads")
	if dir == "" || os.MkdirAll(dir, 0o755) != nil {
		return ""
	}
	candidate := filepath.Join(dir, name)
	for i := 1; i < 10000; i++ {
		_, statErr := os.Lstat(candidate)
		if os.IsNotExist(statErr) {
			return candidate
		}
		if statErr != nil {
			return ""
		}
		ext := filepath.Ext(name)
		stem := strings.TrimSuffix(name, ext)
		candidate = filepath.Join(dir, fmt.Sprintf("%s (%d)%s", stem, i, ext))
	}
	return ""
}

// showDesktopNotice mostra un avviso all'utente. È un riferimento sostituibile
// nei test per verificare che l'avviso venga richiesto senza aprire dialoghi
// reali della piattaforma.
var showDesktopNotice = showDesktopNoticeSystem

func desktopWindowFallback(err error) {
	message := fmt.Sprintf("Finestra nativa non disponibile; PubCraft verrà aperto nel browser.\n\nDettagli: %v", err)
	fmt.Fprintln(os.Stderr, "Avviso:", message)
	showDesktopNotice(message)
}
