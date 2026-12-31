package main

import (
	"io/fs"
	"net/http"
	"strings"
)

const appSourceDir = "web/static/app"

// appJSSource ricompone i pezzi web/static/app/*.js in ordine di nome, senza
// separatori né intestazioni: la concatenazione è l'app.js servita al browser.
func appJSSource() ([]byte, error) {
	entries, err := fs.ReadDir(webFS, appSourceDir)
	if err != nil {
		return nil, err
	}
	var out []byte
	found := false
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".js") {
			continue
		}
		data, err := webFS.ReadFile(appSourceDir + "/" + entry.Name())
		if err != nil {
			return nil, err
		}
		out = append(out, data...)
		found = true
	}
	if !found {
		return nil, fs.ErrNotExist
	}
	return out, nil
}

func setNoCacheHeaders(w http.ResponseWriter) {
	w.Header().Set("Cache-Control", "no-cache, no-store, must-revalidate")
	w.Header().Set("Pragma", "no-cache")
	w.Header().Set("Expires", "0")
}

func serveAppJS(w http.ResponseWriter, r *http.Request) {
	data, err := appJSSource()
	if err != nil {
		http.Error(w, "app.js non disponibile", http.StatusInternalServerError)
		return
	}
	setNoCacheHeaders(w)
	w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
	w.Write(data)
}

// registerStaticRoutes registra gli asset statici incorporati: /static/app.js
// (rotta esatta, prevale su /static/) è l'app ricomposta dai pezzi.
func registerStaticRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/static/app.js", serveAppJS)
	static, _ := fs.Sub(webFS, "web/static")
	fileServer := http.FileServer(http.FS(static))
	mux.HandleFunc("/static/", func(w http.ResponseWriter, r *http.Request) {
		setNoCacheHeaders(w)
		http.StripPrefix("/static/", fileServer).ServeHTTP(w, r)
	})
}
