package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func fakeBrowserOpener(t *testing.T) string {
	t.Helper()
	marker := filepath.Join(t.TempDir(), "opened.txt")
	previous := openPath
	openPath = func(path string) error {
		f, err := os.OpenFile(marker, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
		if err != nil {
			return err
		}
		defer f.Close()
		_, err = fmt.Fprintf(f, "%s\n", path)
		return err
	}
	t.Cleanup(func() { openPath = previous })
	t.Setenv("DISPLAY", "")
	t.Setenv("WAYLAND_DISPLAY", "")
	return marker
}

type desktopNoticeRecorder struct {
	mu       sync.Mutex
	messages []string
}

func (r *desktopNoticeRecorder) record(message string) {
	r.mu.Lock()
	r.messages = append(r.messages, message)
	r.mu.Unlock()
}

func (r *desktopNoticeRecorder) all() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.messages...)
}

func fakeDesktopNotice(t *testing.T) *desktopNoticeRecorder {
	t.Helper()
	recorder := &desktopNoticeRecorder{}
	previous := showDesktopNotice
	showDesktopNotice = recorder.record
	t.Cleanup(func() { showDesktopNotice = previous })
	return recorder
}

func requireNoticeContaining(t *testing.T, recorder *desktopNoticeRecorder, parts ...string) {
	t.Helper()
	notices := recorder.all()
	if len(notices) == 0 {
		t.Fatal("desktop notice was not requested")
	}
	for _, notice := range notices {
		matched := true
		for _, part := range parts {
			if !strings.Contains(notice, part) {
				matched = false
				break
			}
		}
		if matched {
			return
		}
	}
	t.Fatalf("desktop notices %q missing one containing %q", notices, parts)
}

func requireNoDesktopNotice(t *testing.T, recorder *desktopNoticeRecorder) {
	t.Helper()
	if notices := recorder.all(); len(notices) != 0 {
		t.Fatalf("unexpected desktop notice: %q", notices)
	}
}

func captureStderr(t *testing.T, fn func()) string {
	t.Helper()
	old := os.Stderr
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stderr = w
	defer func() { os.Stderr = old }()
	fn()
	_ = w.Close()
	data, _ := io.ReadAll(r)
	_ = r.Close()
	return string(data)
}

func presentTestInstance(t *testing.T, mode, vault string, presents *atomic.Int32) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/state":
			_, _ = io.WriteString(w, `{"vault":"`+vault+`","book":{"chapters":[]}}`)
		case "/api/desktop-present":
			if r.Method != http.MethodPost {
				http.Error(w, "method", http.StatusMethodNotAllowed)
				return
			}
			presents.Add(1)
			w.WriteHeader(http.StatusNoContent)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	if err := writeInstanceDescriptorState(12345, srv.URL, vault, mode); err != nil {
		t.Fatal(err)
	}
	// Sanity: descriptor readable and valid JSON.
	data, err := os.ReadFile(getInstanceDescriptorPath())
	if err != nil {
		t.Fatal(err)
	}
	var inst GUIInstance
	if err := json.Unmarshal(data, &inst); err != nil {
		t.Fatal(err)
	}
	if inst.Mode != mode || inst.Vault != vault || inst.URL != srv.URL {
		t.Fatalf("descriptor = %+v", inst)
	}
	return srv.URL
}

func waitMarker(t *testing.T, marker string) string {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for {
		if data, err := os.ReadFile(marker); err == nil && strings.TrimSpace(string(data)) != "" {
			return strings.TrimSpace(string(data))
		}
		if time.Now().After(deadline) {
			return ""
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestOpenExistingDesktopInstanceNativePresentsWithoutBrowser(t *testing.T) {
	t.Setenv("PUBCRAFT_CONFIG_DIR", t.TempDir())
	marker := fakeBrowserOpener(t)
	notices := fakeDesktopNotice(t)
	var presents atomic.Int32
	presentTestInstance(t, instanceModeNative, "/book/a", &presents)
	if !openExistingDesktopInstanceFor("/book/a", time.Second) {
		t.Fatal("second launch did not handle existing native instance")
	}
	if presents.Load() != 1 {
		t.Fatalf("native present requests = %d, want 1", presents.Load())
	}
	time.Sleep(150 * time.Millisecond)
	if data, err := os.ReadFile(marker); err == nil && strings.TrimSpace(string(data)) != "" {
		t.Fatalf("second launch opened a browser editor while native window was live: %q", data)
	}
	requireNoDesktopNotice(t, notices)
}

func TestOpenExistingDesktopInstanceNativeReportsDifferentBook(t *testing.T) {
	t.Setenv("PUBCRAFT_CONFIG_DIR", t.TempDir())
	marker := fakeBrowserOpener(t)
	notices := fakeDesktopNotice(t)
	var presents atomic.Int32
	presentTestInstance(t, instanceModeNative, "/book/a", &presents)
	var ok bool
	stderr := captureStderr(t, func() {
		ok = openExistingDesktopInstanceFor("/book/b", time.Second)
	})
	if !ok || presents.Load() != 1 {
		t.Fatalf("ok=%v presents=%d, want present once", ok, presents.Load())
	}
	for _, want := range []string{"/book/b", "/book/a", "diverso"} {
		if !strings.Contains(stderr, want) {
			t.Fatalf("different-book warning %q missing %q", stderr, want)
		}
	}
	if data, err := os.ReadFile(marker); err == nil && strings.TrimSpace(string(data)) != "" {
		t.Fatalf("different-book second launch opened browser: %q", data)
	}
	requireNoticeContaining(t, notices, "/book/b", "/book/a", "diverso")
}

func TestOpenExistingDesktopInstanceNativeWaitsUntilWindowReady(t *testing.T) {
	t.Setenv("PUBCRAFT_CONFIG_DIR", t.TempDir())
	marker := fakeBrowserOpener(t)
	notices := fakeDesktopNotice(t)
	var presents atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/state":
			_, _ = io.WriteString(w, `{"vault":"/book/a","book":{"chapters":[]}}`)
		case "/api/desktop-present":
			if r.Method != http.MethodPost {
				http.Error(w, "method", http.StatusMethodNotAllowed)
				return
			}
			if presents.Add(1) < 3 {
				http.Error(w, "window not ready", http.StatusConflict)
				return
			}
			w.WriteHeader(http.StatusNoContent)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	if err := writeInstanceDescriptorState(12345, srv.URL, "/book/a", instanceModeNative); err != nil {
		t.Fatal(err)
	}
	var ok bool
	stderr := captureStderr(t, func() {
		ok = openExistingDesktopInstanceFor("/book/a", time.Second)
	})
	if !ok {
		t.Fatal("second launch did not handle existing native instance")
	}
	if presents.Load() != 3 {
		t.Fatalf("native present requests = %d, want 3 (retry until ready)", presents.Load())
	}
	if strings.Contains(stderr, "non è stato possibile portarla in primo piano") {
		t.Fatalf("startup retry showed misleading warning: %q", stderr)
	}
	if data, err := os.ReadFile(marker); err == nil && strings.TrimSpace(string(data)) != "" {
		t.Fatalf("second launch opened a browser editor while native window was starting: %q", data)
	}
	requireNoDesktopNotice(t, notices)
}

func TestOpenExistingDesktopInstanceNativeStaysSilentWhenNeverReady(t *testing.T) {
	t.Setenv("PUBCRAFT_CONFIG_DIR", t.TempDir())
	marker := fakeBrowserOpener(t)
	notices := fakeDesktopNotice(t)
	var presents atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/state":
			_, _ = io.WriteString(w, `{"vault":"/book/a","book":{"chapters":[]}}`)
		case "/api/desktop-present":
			presents.Add(1)
			http.Error(w, "window not ready", http.StatusConflict)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	if err := writeInstanceDescriptorState(12345, srv.URL, "/book/a", instanceModeNative); err != nil {
		t.Fatal(err)
	}
	var ok bool
	stderr := captureStderr(t, func() {
		ok = openExistingDesktopInstanceFor("/book/a", 150*time.Millisecond)
	})
	if !ok {
		t.Fatal("second launch did not handle starting native instance")
	}
	if presents.Load() == 0 {
		t.Fatal("second launch did not attempt to present the starting window")
	}
	if strings.TrimSpace(stderr) != "" {
		t.Fatalf("second launch during startup was not silent: %q", stderr)
	}
	if data, err := os.ReadFile(marker); err == nil && strings.TrimSpace(string(data)) != "" {
		t.Fatalf("second launch opened a browser editor while native window was starting: %q", data)
	}
	requireNoDesktopNotice(t, notices)
}

func TestOpenExistingDesktopInstanceFallbackOpensBrowserAndReportsDifferentBook(t *testing.T) {
	t.Setenv("PUBCRAFT_CONFIG_DIR", t.TempDir())
	marker := fakeBrowserOpener(t)
	notices := fakeDesktopNotice(t)
	var presents atomic.Int32
	url := presentTestInstance(t, instanceModeBrowser, "/book/a", &presents)
	var ok bool
	stderr := captureStderr(t, func() {
		ok = openExistingDesktopInstanceFor("/book/b", time.Second)
	})
	if !ok {
		t.Fatal("second launch did not handle browser fallback instance")
	}
	if got := waitMarker(t, marker); got != url {
		t.Fatalf("browser opener got %q, want %q", got, url)
	}
	if presents.Load() != 0 {
		t.Fatalf("browser fallback should not request native present, got %d", presents.Load())
	}
	for _, want := range []string{"/book/b", "/book/a", "diverso"} {
		if !strings.Contains(stderr, want) {
			t.Fatalf("fallback different-book warning %q missing %q", stderr, want)
		}
	}
	requireNoticeContaining(t, notices, "/book/b", "/book/a", "diverso")
}

func TestOpenExistingDesktopInstanceFallbackNotifiesWhenBrowserOpenFails(t *testing.T) {
	t.Setenv("PUBCRAFT_CONFIG_DIR", t.TempDir())
	previous := openPath
	openPath = func(string) error { return fmt.Errorf("synthetic opener failure") }
	t.Cleanup(func() { openPath = previous })
	t.Setenv("DISPLAY", "")
	t.Setenv("WAYLAND_DISPLAY", "")
	notices := fakeDesktopNotice(t)
	var presents atomic.Int32
	url := presentTestInstance(t, instanceModeBrowser, "/book/a", &presents)
	var ok bool
	stderr := captureStderr(t, func() {
		ok = openExistingDesktopInstanceFor("/book/a", time.Second)
	})
	if !ok {
		t.Fatal("second launch did not handle browser fallback instance")
	}
	if !strings.Contains(stderr, "synthetic opener failure") {
		t.Fatalf("stderr missing opener failure: %q", stderr)
	}
	if all := notices.all(); len(all) != 1 {
		t.Fatalf("same-book browser failure desktop notices = %q, want exactly one", all)
	}
	requireNoticeContaining(t, notices, url, "synthetic opener failure")
}

func TestUpdateInstanceDescriptorModePreservesVault(t *testing.T) {
	t.Setenv("PUBCRAFT_CONFIG_DIR", t.TempDir())
	if err := writeInstanceDescriptorState(4567, "http://127.0.0.1:4567", "/book/a", instanceModeNative); err != nil {
		t.Fatal(err)
	}
	if err := updateInstanceDescriptorMode(instanceModeBrowser); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(getInstanceDescriptorPath())
	if err != nil {
		t.Fatal(err)
	}
	var inst GUIInstance
	if err := json.Unmarshal(data, &inst); err != nil {
		t.Fatal(err)
	}
	if inst.Mode != instanceModeBrowser || inst.Vault != "/book/a" || inst.URL != "http://127.0.0.1:4567" {
		t.Fatalf("updated descriptor = %+v", inst)
	}
}
