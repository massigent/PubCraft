//go:build webview && linux

package main

import (
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/crgimenes/glaze"
)

type realEditorHarness struct {
	vaultDir     string
	chapterPath  string
	origin       string
	server       *http.Server
	reports      chan url.Values
	mu           sync.Mutex
	counter      int
	content      string
	saveDelayMs  atomic.Int64
	saveFail     atomic.Bool
	saveAttempts atomic.Int32
}

func startRealEditorHarness(t *testing.T) *realEditorHarness {
	t.Helper()
	dir := t.TempDir()
	chapterPath := filepath.Join(dir, "01.md")
	initial := "# Chapter One\n\nCHAPTER_START\n"
	if err := os.WriteFile(chapterPath, []byte(initial), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "book.yaml"), []byte("title: Synthetic Book\nchapters:\n- file: 01.md\n  title: Chapter One\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	h := &realEditorHarness{
		vaultDir:    dir,
		chapterPath: chapterPath,
		reports:     make(chan url.Values, 64),
		content:     initial,
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			if strings.HasPrefix(r.URL.Path, "/api/") {
				t.Logf("unhandled api request: %s", r.URL.String())
			}
			http.NotFound(w, r)
			return
		}
		data, err := webFS.ReadFile("web/index.html")
		if err != nil {
			http.Error(w, "index", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(data)
	})
	static, _ := fs.Sub(webFS, "web/static")
	fileServer := http.FileServer(http.FS(static))
	mux.HandleFunc("/static/", func(w http.ResponseWriter, r *http.Request) {
		http.StripPrefix("/static/", fileServer).ServeHTTP(w, r)
	})
	mux.HandleFunc("/api/state", func(w http.ResponseWriter, r *http.Request) {
		book := &Book{
			Title:      "Synthetic Book",
			Language:   "en",
			Style:      "classico",
			Opening:    "dropcap",
			SceneBreak: "asterischi",
			Chapters: []Chapter{{
				File:  "01.md",
				Title: "Chapter One",
				ID:    "chapter-one",
				Type:  "chapter",
				Words: 2,
			}},
		}
		state := State{
			Vault:        h.vaultDir,
			Book:         book,
			HomeDir:      h.vaultDir,
			DocsDir:      h.vaultDir,
			WorkspaceDir: h.vaultDir,
			VaultModTime: "v1",
			FileCount:    2,
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(state)
	})
	mux.HandleFunc("/api/chapter", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("file") != "01.md" {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		h.mu.Lock()
		content := h.content
		h.counter++
		version := fmt.Sprintf("v%d", h.counter)
		h.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"file":    "01.md",
			"content": content,
			"version": version,
			"vault":   h.vaultDir,
		})
	})
	mux.HandleFunc("/api/save", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			File        string `json:"file"`
			Content     string `json:"content"`
			BaseVersion string `json:"base_version"`
			Vault       string `json:"vault"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.File != "01.md" {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		h.saveAttempts.Add(1)
		if d := h.saveDelayMs.Load(); d > 0 {
			time.Sleep(time.Duration(d) * time.Millisecond)
		}
		if h.saveFail.Load() {
			http.Error(w, `{"error":"synthetic save failed"}`, http.StatusInternalServerError)
			return
		}
		h.mu.Lock()
		err := os.WriteFile(h.chapterPath, []byte(req.Content), 0o600)
		h.content = req.Content
		h.counter++
		version := fmt.Sprintf("v%d", h.counter)
		h.mu.Unlock()
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"ok":      true,
			"version": version,
			"words":   len(strings.Fields(req.Content)),
			"summary": "",
		})
	})
	mux.HandleFunc("/api/notes", func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"notes":[]}`)
	})
	mux.HandleFunc("/api/covers", func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"covers":[]}`)
	})
	mux.HandleFunc("/api/styles", func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"styles":[{"id":"classico","name":"Classico"}]}`)
	})
	mux.HandleFunc("/api/scenebreakcss", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/css")
		_, _ = io.WriteString(w, "")
	})
	mux.HandleFunc("/api/stylecss", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/css")
		_, _ = io.WriteString(w, "")
	})
	mux.HandleFunc("/api/fontcss", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/css")
		_, _ = io.WriteString(w, "")
	})
	mux.HandleFunc("/api/recents", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"recents": []any{}, "workspace_dir": h.vaultDir})
	})
	mux.HandleFunc("/api/vault-fingerprint", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"vault": h.vaultDir, "vaultModTime": "v1"})
	})
	mux.HandleFunc("/api/watch/events", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache")
		if f, ok := w.(http.Flusher); ok {
			_, _ = io.WriteString(w, ": synthetic\n\n")
			f.Flush()
		}
		<-r.Context().Done()
	})
	mux.HandleFunc("/api/client-dirty", func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"ok":true}`)
	})
	mux.HandleFunc("/api/desktop-ready", apiDesktopReady)
	mux.HandleFunc("/api/publication-preview/", apiPublicationPreviewRoute)
	mux.HandleFunc("/report", func(w http.ResponseWriter, r *http.Request) {
		select {
		case h.reports <- r.URL.Query():
		default:
		}
		_, _ = io.WriteString(w, "ok")
	})
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	h.origin = "http://" + ln.Addr().String()
	h.server = &http.Server{Handler: mux}
	go func() { _ = h.server.Serve(ln) }()
	t.Cleanup(func() { _ = h.server.Close() })
	return h
}

func (h *realEditorHarness) reportFromPage(w glaze.WebView, key, expr string) {
	script := fmt.Sprintf(`(function(){try{var v = (%s); fetch('/report?k=%s&value=' + encodeURIComponent(String(v)));}catch(e){fetch('/report?k=%s&err=' + encodeURIComponent(String(e)));}})()`, expr, url.QueryEscape(key), url.QueryEscape(key))
	w.Dispatch(func() { w.Eval(script) })
}

func (h *realEditorHarness) waitReport(t *testing.T, key string, timeout time.Duration) url.Values {
	t.Helper()
	deadline := time.After(timeout)
	for {
		select {
		case q := <-h.reports:
			if q.Get("k") == key {
				return q
			}
		case <-deadline:
			t.Fatalf("page report %q timed out", key)
		}
	}
}

func (h *realEditorHarness) value(t *testing.T, w glaze.WebView, key, expr string) string {
	h.reportFromPage(w, key, expr)
	q := h.waitReport(t, key, 5*time.Second)
	if q.Get("err") != "" {
		return "ERR:" + q.Get("err")
	}
	return q.Get("value")
}

func (h *realEditorHarness) waitClean(t *testing.T, w glaze.WebView, timeout time.Duration) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if h.value(t, w, "cleancheck", "hasUnsavedWork()") == "false" {
			return
		}
		time.Sleep(80 * time.Millisecond)
	}
	t.Fatalf("editor did not become clean: dirty=%s", h.value(t, w, "dirtycheck", "JSON.stringify({dirty:dirty,timer:!!saveTimer,promise:!!savePromise,rev:saveRevision,saved:lastSavedRevision})"))
}

func (h *realEditorHarness) typeDraft(w glaze.WebView, draft string) {
	script := fmt.Sprintf(`(function(){ ta.focus(); ta.value = %q; ta.setSelectionRange(ta.value.length, ta.value.length); ta.dispatchEvent(new Event('input', {bubbles:true})); })()`, draft)
	w.Dispatch(func() { w.Eval(script) })
}

func TestNativeDesktopRealEditorDelayedSaveThenCleanClose(t *testing.T) {
	autoCancelLinuxClosePrompt(t)
	if os.Getenv("PUBCRAFT_NATIVE_SMOKE") != "1" {
		t.Skip("requires an isolated display and WebKitGTK runtime")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	h := startRealEditorHarness(t)
	h.saveDelayMs.Store(1500)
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
		deadline := time.Now().Add(15 * time.Second)
		for time.Now().Before(deadline) {
			if h.value(t, w, "ready", "typeof currentFile !== 'undefined' && currentFile === '01.md' && ta.value.indexOf('CHAPTER_START') >= 0") == "true" {
				break
			}
			time.Sleep(100 * time.Millisecond)
		}
		draft := "# Chapter One\n\nCHAPTER_START\nDELAYED_DRAFT"
		h.typeDraft(w, draft)
		// Close while the 800ms autosave has started/timer is pending.
		requestClose()
		select {
		case <-runDone:
			interaction <- nativeSmokeClosedUnexpectedly{}
			return
		case <-time.After(350 * time.Millisecond):
		}
		if got := h.value(t, w, "textafterclose", "ta.value"); !strings.Contains(got, "DELAYED_DRAFT") {
			interaction <- fmt.Errorf("draft lost after vetoed close: %q", got)
			w.Terminate()
			return
		}
		if got := h.value(t, w, "dirtyafterclose", "hasUnsavedWork()"); got != "true" {
			interaction <- fmt.Errorf("unexpected clean state after vetoed close: %q", got)
			w.Terminate()
			return
		}
		h.waitClean(t, w, 8*time.Second)
		disk, _ := os.ReadFile(h.chapterPath)
		if !strings.Contains(string(disk), "DELAYED_DRAFT") {
			interaction <- fmt.Errorf("save did not persist: %q", string(disk))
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
	w.Navigate(h.origin + "/")
	w.Run()
	close(runDone)
	if err := <-interaction; err != nil {
		t.Fatal(err)
	}
	disk, _ := os.ReadFile(h.chapterPath)
	if !strings.Contains(string(disk), "DELAYED_DRAFT") {
		t.Fatalf("clean close lost persisted draft: %q", string(disk))
	}
}

func TestNativeDesktopRealEditorFailedSaveKeepsDraft(t *testing.T) {
	autoCancelLinuxClosePrompt(t)
	if os.Getenv("PUBCRAFT_NATIVE_SMOKE") != "1" {
		t.Skip("requires an isolated display and WebKitGTK runtime")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	h := startRealEditorHarness(t)
	h.saveFail.Store(true)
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
		deadline := time.Now().Add(15 * time.Second)
		for time.Now().Before(deadline) {
			if h.value(t, w, "ready", "typeof currentFile !== 'undefined' && currentFile === '01.md' && ta.value.indexOf('CHAPTER_START') >= 0") == "true" {
				break
			}
			time.Sleep(100 * time.Millisecond)
		}
		draft := "# Chapter One\n\nCHAPTER_START\nFAILED_THEN_KEPT"
		h.typeDraft(w, draft)
		saveDeadline := time.Now().Add(5 * time.Second)
		for h.saveAttempts.Load() == 0 && time.Now().Before(saveDeadline) {
			time.Sleep(50 * time.Millisecond)
		}
		if h.saveAttempts.Load() == 0 {
			interaction <- fmt.Errorf("autosave was not attempted")
			w.Terminate()
			return
		}
		time.Sleep(200 * time.Millisecond)
		requestClose()
		select {
		case <-runDone:
			interaction <- nativeSmokeClosedUnexpectedly{}
			return
		case <-time.After(350 * time.Millisecond):
		}
		if got := h.value(t, w, "afterfailedclose", "ta.value"); !strings.Contains(got, "FAILED_THEN_KEPT") {
			interaction <- fmt.Errorf("failed-save draft lost after close veto: %q", got)
			w.Terminate()
			return
		}
		if got := h.value(t, w, "dirtyfailed", "hasUnsavedWork()"); got != "true" {
			interaction <- fmt.Errorf("failed save reported clean: %q", got)
			w.Terminate()
			return
		}
		if disk, _ := os.ReadFile(h.chapterPath); strings.Contains(string(disk), "FAILED_THEN_KEPT") {
			interaction <- fmt.Errorf("failed save wrote disk: %q", string(disk))
			w.Terminate()
			return
		}
		h.saveFail.Store(false)
		w.Dispatch(func() { w.Eval(`saveNow()`) })
		h.waitClean(t, w, 8*time.Second)
		if disk, _ := os.ReadFile(h.chapterPath); !strings.Contains(string(disk), "FAILED_THEN_KEPT") {
			interaction <- fmt.Errorf("retry did not persist: %q", string(disk))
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
	w.Navigate(h.origin + "/")
	w.Run()
	close(runDone)
	if err := <-interaction; err != nil {
		t.Fatal(err)
	}
	disk, _ := os.ReadFile(h.chapterPath)
	if !strings.Contains(string(disk), "FAILED_THEN_KEPT") {
		t.Fatalf("clean close lost failed-save draft: %q", string(disk))
	}
}
