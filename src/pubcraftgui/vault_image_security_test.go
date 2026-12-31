package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestVaultImageResponsesAreSandboxed(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "images"), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"book.html", "picture.svg", "photo.png"} {
		if err := os.WriteFile(filepath.Join(dir, "images", name), []byte("synthetic"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	setVault(dir)
	t.Cleanup(func() { setVault("") })
	for _, name := range []string{"book.html", "picture.svg", "photo.png", "missing.html"} {
		t.Run(name, func(t *testing.T) {
			w := httptest.NewRecorder()
			serveVaultImage(w, httptest.NewRequest(http.MethodGet, "/images/"+name, nil))
			csp := w.Header().Get("Content-Security-Policy")
			if !strings.Contains(csp, "sandbox") || !strings.Contains(csp, "default-src 'none'") || strings.Contains(csp, "allow-scripts") || strings.Contains(csp, "allow-same-origin") {
				t.Fatalf("unsafe CSP: %q", csp)
			}
			if got := w.Header().Get("X-Content-Type-Options"); got != "nosniff" {
				t.Fatalf("X-Content-Type-Options = %q", got)
			}
		})
	}
}
