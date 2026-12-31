package main

import (
	"net/http"
	"path"
	"path/filepath"
	"sync"
)

// Serialize project-changing requests with project writes. A context check alone
// is insufficient if another request can switch vaults after the check.
var projectRequestMu sync.Mutex

func isProjectMutation(method, requestPath string) bool {
	if method != http.MethodPost && method != http.MethodDelete && method != http.MethodPut {
		return false
	}
	clean := path.Clean(requestPath)
	switch clean {
	case "/api/newchapter", "/api/deletechapter", "/api/forget-chapter", "/api/reorder", "/api/setstyle",
		"/api/setfont", "/api/setopening", "/api/setchapterstart", "/api/setrunningheads", "/api/setfrontmatternumbers", "/api/setscenebreak", "/api/addcover",
		"/api/delcover", "/api/useasepubcover", "/api/uploadimage", "/api/settitle",
		"/api/setchaptertitle", "/api/note-to-chapter", "/api/note", "/api/delnote":
		return true
	}
	return false
}

func projectGuard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cleanPath := path.Clean(r.URL.Path)
		structural := isProjectMutation(r.Method, cleanPath)
		guarded := structural
		switch cleanPath {
		case "/api/save", "/api/build", "/api/publication-preview", "/api/openat",
			"/api/newproject", "/api/import", "/api/importdocx", "/api/import-manuscript",
			"/api/settitle", "/api/setchaptertitle", "/api/note-to-chapter", "/api/closebook", "/api/note", "/api/delnote":
			guarded = true
		}
		if !guarded {
			next.ServeHTTP(w, r)
			return
		}
		projectRequestMu.Lock()
		defer projectRequestMu.Unlock()
		if structural {
			origin := r.Header.Get("X-PubCraft-Vault")
			active := getVaultDir()
			if origin == "" || active == "" || filepath.Clean(origin) != filepath.Clean(active) {
				jsonErr(w, http.StatusConflict, "Il progetto è cambiato: operazione rifiutata. Riapri il libro prima di modificarlo.")
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}
