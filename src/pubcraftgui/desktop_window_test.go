package main

import (
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestNativeDesktopCloseRequestHook(t *testing.T) {
	called := false
	setNativeDesktopCloseRequest(func() { called = true })
	if !requestNativeDesktopClose() || !called {
		t.Fatal("registered native close request was not dispatched")
	}
	setNativeDesktopCloseRequest(nil)
	if requestNativeDesktopClose() {
		t.Fatal("close request remained registered after teardown")
	}
}

func TestExternalDesktopURL(t *testing.T) {
	app := "http://127.0.0.1:4567"
	for _, tc := range []struct {
		name string
		url  string
		want bool
	}{
		{"same app origin", app + "/watch", false},
		{"other local port", "http://127.0.0.1:4568/", true},
		{"external https", "https://example.invalid/path", true},
		{"mailto", "mailto:editor@example.invalid", true},
		{"relative", "/api/state", false},
		{"javascript", "javascript:alert(1)", false},
		{"invalid", "http://[::1", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := externalDesktopURL(tc.url, app); got != tc.want {
				t.Fatalf("externalDesktopURL(%q) = %v, want %v", tc.url, got, tc.want)
			}
		})
	}
}

func TestDesktopWindowOrigin(t *testing.T) {
	origin, err := desktopWindowOrigin("http://127.0.0.1:4567")
	if err != nil || origin != "http://127.0.0.1:4567" {
		t.Fatalf("origin = %q, %v", origin, err)
	}
	if got := desktopEditorURL("http://127.0.0.1:4567/watch"); got != "http://127.0.0.1:4567/watch" {
		t.Fatalf("watch URL = %q", got)
	}
	if origin, err := desktopWindowOrigin("http://127.0.0.1:4567/watch"); err != nil || origin != "http://127.0.0.1:4567" {
		t.Fatalf("watch origin = %q, %v", origin, err)
	}
	for _, raw := range []string{
		"https://127.0.0.1:4567",
		"http://localhost:4567",
		"http://127.0.0.2:4567",
		"http://127.0.0.1",
		"http://127.0.0.1:4567/path",
		"http://127.0.0.1:4567/watch/",
		"http://user@127.0.0.1:4567",
		"file:///tmp/book",
	} {
		if _, err := desktopWindowOrigin(raw); err == nil {
			t.Errorf("desktopWindowOrigin(%q) accepted", raw)
		}
	}
}

func TestAllowedDesktopBrowserURL(t *testing.T) {
	app := "http://127.0.0.1:4567"
	for _, tc := range []struct {
		name string
		url  string
		want bool
	}{
		{"external https", "https://example.invalid/path", true},
		{"external http", "http://example.invalid/path", true},
		{"other local port", "http://127.0.0.1:4568/", true},
		{"mailto", "mailto:editor@example.invalid", true},
		{"local watch", app + "/watch", true},
		{"relative watch", "/watch", true},
		{"viewprint root", app + "/api/viewprint/", true},
		{"viewprint resource", app + "/api/viewprint/style.css", true},
		{"watch pdf", app + "/api/watch/pdf", true},
		{"watch pdf query", app + "/api/watch/pdf?auto=1", true},
		{"same origin state", app + "/api/state", false},
		{"same origin root", app + "/", false},
		{"same origin watch sibling", app + "/watch/extra", false},
		{"same origin userinfo", "http://user@127.0.0.1:4567/watch", false},
		{"file", "file:///etc/passwd", false},
		{"data", "data:text/html,hi", false},
		{"javascript", "javascript:alert(1)", false},
		{"about", "about:blank", false},
		{"relative api", "/api/state", false},
		{"scheme relative", "//example.invalid/x", false},
		{"empty mailto", "mailto:", false},
		{"invalid", "http://[::1", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := allowedDesktopBrowserURL(tc.url, app); got != tc.want {
				t.Fatalf("allowedDesktopBrowserURL(%q) = %v, want %v", tc.url, got, tc.want)
			}
		})
	}
}

// This checks an already-existing name, not atomic protection against a racing
// writer. The embedded window remains disabled until that race is resolved.
func TestDesktopDownloadTargetExistingName(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home) // os.UserHomeDir uses this on Windows.
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	dir := filepath.Join(home, "Downloads")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	first := filepath.Join(dir, "book.epub")
	if err := os.WriteFile(first, []byte("existing synthetic file"), 0o600); err != nil {
		t.Fatal(err)
	}
	got := desktopDownloadTarget("../../book.epub")
	if got != filepath.Join(dir, "book (1).epub") {
		t.Fatalf("target = %q, want a unique Downloads path", got)
	}
	if data, err := os.ReadFile(first); err != nil || string(data) != "existing synthetic file" {
		t.Fatalf("existing download changed: %q, %v", data, err)
	}
}

func TestServeApplicationWithoutWindow(t *testing.T) {
	for _, requested := range []bool{false, true} {
		t.Run(map[bool]string{false: "browser", true: "native requested"}[requested], func(t *testing.T) {
			testServeApplicationWithoutWindow(t, requested)
		})
	}
}

func testServeApplicationWithoutWindow(t *testing.T, requested bool) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "ready")
	})}
	done := make(chan error, 1)
	go func() {
		done <- serveApplication(server, listener, "http://"+listener.Addr().String(), false, requested, func() {})
	}()
	client := &http.Client{Timeout: 2 * time.Second}
	resp, err := client.Get("http://" + listener.Addr().String())
	if err != nil {
		_ = server.Close()
		t.Fatal(err)
	}
	body, err := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if err != nil || string(body) != "ready" {
		t.Errorf("response = %q, %v", body, err)
	}
	_ = server.Close()
	if err := <-done; err != nil && err != http.ErrServerClosed {
		t.Errorf("Serve returned %v, want nil or ErrServerClosed", err)
	}
}

func TestNativeDesktopPresentEndpointUsesRegisteredHook(t *testing.T) {
	called := 0
	setNativeDesktopPresentRequest(func() { called++ })
	t.Cleanup(func() { setNativeDesktopPresentRequest(nil) })

	req := httptest.NewRequest(http.MethodPost, "/api/desktop-present", nil)
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	apiDesktopPresent(w, req)
	if w.Code != http.StatusNoContent || called != 1 {
		t.Fatalf("POST /api/desktop-present = %d called=%d, want 204/1", w.Code, called)
	}
	get := httptest.NewRecorder()
	apiDesktopPresent(get, httptest.NewRequest(http.MethodGet, "/api/desktop-present", nil))
	if get.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET /api/desktop-present = %d, want 405", get.Code)
	}
	setNativeDesktopPresentRequest(nil)
	missing := httptest.NewRecorder()
	apiDesktopPresent(missing, httptest.NewRequest(http.MethodPost, "/api/desktop-present", nil))
	if missing.Code != http.StatusConflict {
		t.Fatalf("POST without native hook = %d, want 409", missing.Code)
	}
}
