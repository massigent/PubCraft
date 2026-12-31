package main

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

func TestStaticAppJSRecomposesPieces(t *testing.T) {
	mux := http.NewServeMux()
	registerStaticRoutes(mux)
	handler := securityMiddleware(projectGuard(mux))

	req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8765/static/app.js", nil)
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("/static/app.js: atteso 200, ottenuto %d (%s)", w.Code, w.Body.String())
	}
	if ct := w.Header().Get("Content-Type"); !strings.Contains(ct, "javascript") {
		t.Fatalf("/static/app.js: Content-Type non JavaScript: %q", ct)
	}

	dir := filepath.Join("web", "static", "app")
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".js") {
			names = append(names, entry.Name())
		}
	}
	sort.Strings(names)
	if len(names) == 0 {
		t.Fatal("nessun pezzo in web/static/app")
	}
	var want []byte
	for _, name := range names {
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		want = append(want, data...)
	}
	if !bytes.Equal(w.Body.Bytes(), want) {
		t.Fatalf("/static/app.js: corpo diverso dalla concatenazione dei pezzi (%d byte vs %d)", w.Body.Len(), len(want))
	}
}
