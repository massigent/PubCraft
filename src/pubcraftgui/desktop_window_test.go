package main

import (
	"io"
	"net"
	"net/http"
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
		t.Run(map[bool]string{false: "browser", true: "native requested but blocked"}[requested], func(t *testing.T) {
			testServeApplicationWithoutWindow(t, requested)
		})
	}
}

func testServeApplicationWithoutWindow(t *testing.T, requested bool) {
	t.Helper()
	if nativeDesktopEnabled() {
		t.Fatal("unsafe native desktop must remain disabled")
	}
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
	if err := <-done; err != http.ErrServerClosed {
		t.Errorf("Serve returned %v, want ErrServerClosed", err)
	}
}
