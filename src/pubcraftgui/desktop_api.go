package main

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

// -------------------------------------------------------------------- triggerPrintBuild

// -------------------------------------------------------------------- main

func apiDiagStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		jsonErr(w, http.StatusMethodNotAllowed, "Metodo non consentito")
		return
	}
	writeJSON(w, GetDiagStatusSummary())
}

func apiDiagEvents(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		jsonErr(w, http.StatusMethodNotAllowed, "Metodo non consentito")
		return
	}
	limit := 50
	if lStr := r.URL.Query().Get("limit"); lStr != "" {
		if l, err := strconv.Atoi(lStr); err == nil && l > 0 {
			limit = l
		}
	}
	comp := r.URL.Query().Get("component")
	events := GetRecentDiagEvents(limit, comp)
	writeJSON(w, map[string]interface{}{"events": events})
}

func apiDiagReport(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		jsonErr(w, http.StatusMethodNotAllowed, "Metodo non consentito")
		return
	}
	var req struct {
		ErrorIDs    []string `json:"error_ids"`
		Description string   `json:"description"`
		Expected    string   `json:"expected"`
		Observed    string   `json:"observed"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonErr(w, http.StatusBadRequest, "Richiesta non valida")
		return
	}
	rep, err := PrepareBugReport(req.ErrorIDs, req.Description, req.Expected, req.Observed)
	if err != nil {
		jsonErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, rep)
}

func apiDiagExport(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		jsonErr(w, http.StatusMethodNotAllowed, "Metodo non consentito")
		return
	}
	var req struct {
		ReportID    string `json:"report_id"`
		Destination string `json:"destination"`
		Overwrite   bool   `json:"overwrite"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.ReportID) == "" {
		jsonErr(w, http.StatusBadRequest, "Report ID mancante")
		return
	}
	path, err := ExportBugReport(req.ReportID, req.Destination, req.Overwrite)
	if err != nil {
		if strings.Contains(err.Error(), "OUTPUT_EXISTS") {
			jsonErr(w, http.StatusConflict, err.Error())
			return
		}
		jsonErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, map[string]interface{}{"ok": true, "path": path})
}

type clientDirtyEntry struct {
	Dirty       bool      `json:"dirty"`
	Description string    `json:"description"`
	Vault       string    `json:"vault"`
	UpdatedAt   time.Time `json:"updated_at"`
}

const clientHeartbeatTimeout = 6 * time.Second

var (
	clientDirtyMu sync.Mutex
	dirtyClients  = make(map[string]clientDirtyEntry)
)

func getAnyClientDirty() (bool, string, string) {
	return getAnyClientDirtyExcept("")
}

func getAnyClientDirtyExcept(excludeClientID string) (bool, string, string) {
	clientDirtyMu.Lock()
	defer clientDirtyMu.Unlock()
	now := time.Now()
	for id, st := range dirtyClients {
		if now.Sub(st.UpdatedAt) > clientHeartbeatTimeout {
			delete(dirtyClients, id)
		}
	}
	for id, st := range dirtyClients {
		if id == excludeClientID {
			continue
		}
		if st.Dirty {
			return true, st.Description, st.Vault
		}
	}
	return false, "", ""
}

func apiDesktopReady(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Metodo non consentito", http.StatusMethodNotAllowed)
		return
	}
	signalDesktopEditorReady()
	w.WriteHeader(http.StatusNoContent)
}

func apiDesktopPresent(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Metodo non consentito", http.StatusMethodNotAllowed)
		return
	}
	if !requestNativeDesktopPresent() {
		jsonErr(w, http.StatusConflict, "Finestra nativa non disponibile")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func apiClientDirty(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		dirty, desc, vault := getAnyClientDirty()
		writeJSON(w, map[string]interface{}{"dirty": dirty, "description": desc, "vault": vault})
		return
	}
	if r.Method == http.MethodPost {
		var req struct {
			ClientID    string `json:"client_id"`
			Dirty       bool   `json:"dirty"`
			Description string `json:"description"`
			Vault       string `json:"vault"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			jsonErr(w, http.StatusBadRequest, "Richiesta non valida")
			return
		}
		cid := strings.TrimSpace(req.ClientID)
		if cid == "" {
			cid = "default"
		}
		clientDirtyMu.Lock()
		if req.Dirty {
			dirtyClients[cid] = clientDirtyEntry{
				Dirty:       true,
				Description: req.Description,
				Vault:       req.Vault,
				UpdatedAt:   time.Now(),
			}
		} else {
			delete(dirtyClients, cid)
		}
		clientDirtyMu.Unlock()
		writeJSON(w, map[string]interface{}{"ok": true})
		return
	}
	jsonErr(w, http.StatusMethodNotAllowed, "Metodo non consentito")
}
