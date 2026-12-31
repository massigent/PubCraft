package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPrintViewSandboxHeaders(t *testing.T) {
	vault := t.TempDir()
	out := t.TempDir()
	setVault(vault)
	t.Cleanup(func() { setLastPrintHTML(vault, ""); setVault("") })
	for _, name := range []string{"print.html", "other.html", "style.css"} {
		if err := os.WriteFile(filepath.Join(out, name), []byte("synthetic"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	setLastPrintHTML(vault, filepath.Join(out, "print.html"))
	for _, path := range []string{"/api/viewprint/", "/api/viewprint/other.html", "/api/viewprint/style.css", "/api/viewprint/missing.html"} {
		t.Run(path, func(t *testing.T) {
			w := httptest.NewRecorder()
			apiViewPrint(w, httptest.NewRequest(http.MethodGet, path, nil))
			csp := w.Header().Get("Content-Security-Policy")
			if !strings.Contains(csp, "sandbox") || !strings.Contains(csp, "default-src 'none'") || strings.Contains(csp, "allow-scripts") || strings.Contains(csp, "allow-same-origin") {
				t.Fatalf("unsafe print CSP %q", csp)
			}
			if got := w.Header().Get("X-Content-Type-Options"); got != "nosniff" {
				t.Fatalf("nosniff header = %q", got)
			}
		})
	}
}
