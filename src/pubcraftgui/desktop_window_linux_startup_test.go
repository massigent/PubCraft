//go:build webview && linux

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

type lockedBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *lockedBuffer) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

func (l *lockedBuffer) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.String()
}

func TestAllowedDesktopPreviewDownloadURLOnlyKnownArtifact(t *testing.T) {
	id := "prev-known-export"
	file := filepath.Join(t.TempDir(), "book.epub")
	if err := os.WriteFile(file, []byte("synthetic export"), 0o600); err != nil {
		t.Fatal(err)
	}
	registerPreviewArtifact(&PreviewArtifact{
		ID:          id,
		Vault:       t.TempDir(),
		Target:      "ebook",
		FilePath:    file,
		Filename:    "book.epub",
		ContentType: "application/epub+zip",
		GeneratedAt: time.Now(),
	})
	t.Cleanup(func() {
		previewRegistry.Lock()
		delete(previewRegistry.items, id)
		previewRegistry.Unlock()
	})
	app := "http://127.0.0.1:4567"
	good := app + "/api/publication-preview/" + id + "/download"
	for _, tc := range []struct {
		name string
		url  string
		want bool
	}{
		{"known artifact", good, true},
		{"relative known artifact", "/api/publication-preview/" + id + "/download", true},
		{"unknown artifact", app + "/api/publication-preview/prev-missing/download", false},
		{"artifact endpoint", app + "/api/publication-preview/" + id + "/artifact", false},
		{"manifest endpoint", app + "/api/publication-preview/" + id + "/manifest", false},
		{"query", good + "?x=1", false},
		{"fragment", good + "#x", false},
		{"extra segment", good + "/extra", false},
		{"other origin", "http://127.0.0.1:4568/api/publication-preview/" + id + "/download", false},
		{"https", strings.Replace(good, "http://", "https://", 1), false},
		{"userinfo", strings.Replace(good, "http://", "http://user@", 1), false},
		{"scheme relative", "//127.0.0.1:4567/api/publication-preview/" + id + "/download", false},
		{"same origin api", app + "/api/state", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := allowedDesktopPreviewDownloadURL(tc.url, app); got != tc.want {
				t.Fatalf("allowedDesktopPreviewDownloadURL(%q) = %v, want %v", tc.url, got, tc.want)
			}
		})
	}
}

func TestServeLinuxDesktopApplicationStartupFailureFallsBackToBrowser(t *testing.T) {
	marker := nativeTestOpenScript(t)
	t.Setenv("DISPLAY", "")
	t.Setenv("WAYLAND_DISPLAY", "")

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "served:"+r.URL.Path)
	})}
	// A non-canonical origin fails before any native window is created, taking
	// the same startup-failure fallback path as a missing GTK/WebKit stack.
	appURL := "http://localhost:" + fmt.Sprint(listener.Addr().(*net.TCPAddr).Port) + "/"
	done := make(chan error, 1)
	go func() {
		done <- serveLinuxDesktopApplication(server, listener, appURL, true, func() {
			ctx, cancel := context.WithTimeout(context.Background(), time.Second)
			defer cancel()
			_ = server.Shutdown(ctx)
		})
	}()
	deadline := time.Now().Add(5 * time.Second)
	for {
		data, _ := os.ReadFile(marker)
		if strings.TrimSpace(string(data)) == appURL {
			break
		}
		if time.Now().After(deadline) {
			_ = server.Close()
			t.Fatalf("browser fallback not opened: %q", string(data))
		}
		time.Sleep(30 * time.Millisecond)
	}
	client := &http.Client{Timeout: 2 * time.Second}
	resp, err := client.Get("http://" + listener.Addr().String() + "/probe")
	if err != nil {
		_ = server.Close()
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if string(body) != "served:/probe" || resp.StatusCode != http.StatusOK {
		_ = server.Close()
		t.Fatalf("fallback server response = %d %q", resp.StatusCode, body)
	}
	_ = server.Close()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("service returned %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("fallback service did not stop")
	}
}

func fallbackEnv(home, config, bin, marker string) []string {
	env := make([]string, 0, len(os.Environ())+8)
	for _, kv := range os.Environ() {
		name, _, _ := strings.Cut(kv, "=")
		switch name {
		case "DISPLAY", "WAYLAND_DISPLAY", "PUBCRAFTGUI_LISTEN", "PUBCRAFTGUI_NO_BROWSER",
			"PUBCRAFTGUI_LAUNCHER_CHILD", "PUBCRAFT_CONFIG_DIR", "HOME", "XDG_CONFIG_HOME",
			"PATH", "PUBCRAFT_OPEN_MARKER":
			continue
		}
		env = append(env, kv)
	}
	env = append(env,
		"HOME="+home,
		"XDG_CONFIG_HOME="+config,
		"PUBCRAFT_CONFIG_DIR="+config,
		"PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"),
		"PUBCRAFT_OPEN_MARKER="+marker,
	)
	return env
}

func TestFallbackKeepsLockAndDescriptorAndSecondLaunchReopensBrowser(t *testing.T) {
	binDir := t.TempDir()
	binary := filepath.Join(binDir, "pubcraftgui")
	build := exec.Command("go", "build", "-tags", "webview", "-trimpath", "-o", binary, ".")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build pubcraftgui: %v\n%s", err, out)
	}
	home := t.TempDir()
	config := filepath.Join(home, "config")
	bin := filepath.Join(home, "bin")
	marker := filepath.Join(home, "opened.txt")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	script := "#!/bin/sh\nprintf '%s\\n' \"$1\" >> \"$PUBCRAFT_OPEN_MARKER\"\n"
	if err := os.WriteFile(filepath.Join(bin, "xdg-open"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	env := fallbackEnv(home, config, bin, marker)

	first := exec.Command(binary)
	first.Env = env
	var firstOut, firstErr lockedBuffer
	first.Stdout = &firstOut
	first.Stderr = &firstErr
	if err := first.Start(); err != nil {
		t.Fatal(err)
	}
	exited := make(chan error, 1)
	go func() { exited <- first.Wait() }()
	defer func() {
		_ = first.Process.Kill()
	}()

	markerDeadline := time.Now().Add(10 * time.Second)
	for {
		data, _ := os.ReadFile(marker)
		if strings.TrimSpace(string(data)) != "" {
			break
		}
		select {
		case err := <-exited:
			exited <- err
			t.Fatalf("first launch exited early: %v\nstdout=%s\nstderr=%s", err, firstOut.String(), firstErr.String())
		default:
		}
		if time.Now().After(markerDeadline) {
			t.Fatalf("browser fallback was not opened\nstdout=%s\nstderr=%s", firstOut.String(), firstErr.String())
		}
		time.Sleep(40 * time.Millisecond)
	}
	published := strings.TrimSpace(readFileForTest(t, marker))
	if !strings.HasPrefix(published, "http://127.0.0.1:") {
		t.Fatalf("fallback URL = %q", published)
	}
	if !strings.Contains(firstErr.String(), "Finestra nativa non disponibile") {
		t.Fatalf("missing fallback warning: %s", firstErr.String())
	}
	descPath := filepath.Join(config, "instance.json")
	descData := readFileForTest(t, descPath)
	var desc GUIInstance
	if err := json.Unmarshal([]byte(descData), &desc); err != nil {
		t.Fatalf("instance descriptor: %v (%q)", err, descData)
	}
	if desc.PID != first.Process.Pid {
		t.Fatalf("descriptor pid = %d, want %d", desc.PID, first.Process.Pid)
	}
	if desc.Mode != instanceModeBrowser {
		t.Fatalf("fallback descriptor mode = %q, want %q", desc.Mode, instanceModeBrowser)
	}
	if _, err := os.Stat(filepath.Join(config, "desktop-window.lock")); err != nil {
		t.Fatalf("lock file missing during fallback: %v", err)
	}
	client := &http.Client{Timeout: 2 * time.Second}
	resp, err := client.Get(published + "/api/state")
	if err != nil {
		t.Fatalf("fallback server not serving: %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("fallback server status = %d", resp.StatusCode)
	}

	beforeSecond := readFileForTest(t, marker)
	second := exec.Command(binary)
	second.Env = env
	var secondOut, secondErr lockedBuffer
	second.Stdout = &secondOut
	second.Stderr = &secondErr
	if err := second.Start(); err != nil {
		t.Fatal(err)
	}
	secondDone := make(chan error, 1)
	go func() { secondDone <- second.Wait() }()
	select {
	case err := <-secondDone:
		if err != nil {
			t.Fatalf("second launch failed: %v\nstderr=%s", err, secondErr.String())
		}
	case <-time.After(5 * time.Second):
		_ = second.Process.Kill()
		t.Fatal("second launch did not exit while fallback server was active")
	}
	time.Sleep(500 * time.Millisecond)
	if strings.Contains(secondOut.String(), "PubCraft GUI:") {
		t.Fatalf("second launch started a server: %q", secondOut.String())
	}
	if !strings.Contains(secondErr.String(), "già in esecuzione") {
		t.Fatalf("second launch warning = %q", secondErr.String())
	}
	if !strings.Contains(secondErr.String(), published) {
		t.Fatalf("second launch did not report existing URL %q: %q", published, secondErr.String())
	}
	wantMarker := beforeSecond + published + "\n"
	markerDeadline = time.Now().Add(4 * time.Second)
	for readFileForTest(t, marker) != wantMarker {
		if time.Now().After(markerDeadline) {
			t.Fatalf("second launch did not reopen existing URL in browser: marker=%q want %q", readFileForTest(t, marker), wantMarker)
		}
		time.Sleep(40 * time.Millisecond)
	}
	if got := readFileForTest(t, descPath); got != descData {
		t.Fatalf("descriptor changed during second launch")
	}

	if err := first.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-exited:
		if err != nil {
			t.Fatalf("first launch exit: %v\nstderr=%s", err, firstErr.String())
		}
	case <-time.After(5 * time.Second):
		_ = first.Process.Kill()
		t.Fatal("fallback server did not stop on SIGTERM")
	}
	if _, err := os.Stat(descPath); !os.IsNotExist(err) {
		t.Fatalf("descriptor remained after exit: %v", err)
	}
}

func readFileForTest(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(data)
}
