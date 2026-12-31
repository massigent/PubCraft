package main

import (
	"context"
	"encoding/json"
	"net/http"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// apiBuild esegue le azioni di pubblicazione con serializzazione e blocco delle concorrenze.
func apiBuild(w http.ResponseWriter, r *http.Request) {
	if !buildMu.TryLock() {
		jsonErrWithDiag(w, 409, "Un'altra operazione di pubblicazione è già in corso. Attendi che termini.", "export", "BUILD_BUSY", "apiBuild")
		return
	}
	defer buildMu.Unlock()

	var req struct {
		Kind   string `json:"kind"` // "kindle" | "print"
		Trim   string `json:"trim"`
		Pages  int    `json:"pages"`
		Bleed  *bool  `json:"bleed"`
		OutDir string `json:"outdir"` // cartella di destinazione scelta dall'utente
		Vault  string `json:"vault"`  // vault di origine per prevenire build su progetto disallineato
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonErrWithDiag(w, 400, "Richiesta non valida", "export", "INVALID_REQUEST", "apiBuild")
		return
	}
	vDir := getVaultDir()
	if vDir == "" {
		jsonErrWithDiag(w, 400, "Apri prima una cartella libro", "export", "NO_VAULT", "apiBuild")
		return
	}
	if req.Vault != "" && filepath.Clean(req.Vault) != filepath.Clean(vDir) {
		jsonErrWithDiag(w, 409, "Vault disallineato: richiesta di build per altro progetto rifiutata", "export", "BOOK_CHANGED", "apiBuild")
		return
	}
	if toolPath == "" {
		jsonErrWithDiag(w, 500, "pubcraft non trovato. Compila con 'make && sudo make install' "+
			"o metti pubcraft nella stessa cartella di pubcraftgui.", "export", "TOOL_NOT_FOUND", "apiBuild")
		return
	}
	b, bookErr := parseBookYAML(filepath.Join(vDir, "book.yaml"))
	if bookErr != nil {
		jsonErrWithDiag(w, 400, "Metadati del libro non validi", "export", "INVALID_BOOK", "apiBuild")
		return
	}
	// L'identificatore di pubblicazione deve essere persistito prima di ogni
	// build (EPUB o stampa) ed essere stabile tra build e anteprime.
	if err := ensureBookUUID(vDir, b); err != nil {
		jsonErrWithDiag(w, 500, "Impossibile rendere stabile l'identificatore del libro: "+err.Error(), "export", "UUID_PERSIST_FAILED", "apiBuild")
		return
	}
	name := printName(b)
	var produced string // file/dir da mostrare nel Finder a fine build
	var cmd *exec.Cmd
	switch req.Kind {
	case "kindle":
		dest := req.OutDir
		if dest == "" {
			dest = vDir
		}
		epub := filepath.Join(dest, name+".epub")
		produced = epub
		cmd = exec.Command(toolPath, "build", vDir, epub, "--kindle")
	case "print":
		cfg := loadPrintConfig(vDir, b)
		if req.Trim != "" {
			cfg.Trim = req.Trim
		}
		if req.Pages > 0 {
			cfg.Pages = req.Pages
		}
		if req.Bleed != nil {
			cfg.Bleed = *req.Bleed
		}
		if req.OutDir != "" {
			cfg.OutDir = req.OutDir
		}
		html, pdf, out, err := buildPrint(vDir, b, cfg)
		resp := map[string]any{"ok": err == nil, "pdf_created": err == nil, "path": pdf, "output": out, "view_print_url": "/api/viewprint/"}
		if err != nil {
			ev := RecordDiagError("export", "PRINT_BUILD_FAILED", "buildPrint", err.Error(), out, "")
			resp["error"] = err.Error()
			resp["error_id"] = ev.ErrorID
			resp["path"] = html
			resp["html_path"] = html
		}
		writeJSON(w, resp)
		return
	default:
		jsonErrWithDiag(w, 400, "Azione non riconosciuta", "export", "INVALID_ACTION", "apiBuild")
		return
	}
	out, err := runTool(cmd)
	resp := map[string]any{"ok": err == nil, "output": out, "path": produced}
	if err != nil {
		ev := RecordDiagError("export", "KINDLE_BUILD_FAILED", "buildKindle", err.Error(), out, "")
		resp["error"] = err.Error()
		resp["error_id"] = ev.ErrorID
		writeJSON(w, resp)
		return
	}
	writeJSON(w, resp)
}

// Budget per le invocazioni della CLI pubcraft: i libri grandi con molte
// immagini possono superare i due minuti su dischi lenti.
var runToolTimeout = 5 * time.Minute

func runTool(c *exec.Cmd) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), runToolTimeout)
	defer cancel()
	cmdWithCtx := exec.CommandContext(ctx, c.Path, c.Args[1:]...)
	cmdWithCtx.Dir = c.Dir
	cmdWithCtx.Env = c.Env
	out, err := cmdWithCtx.CombinedOutput()
	s := string(out)
	if strings.TrimSpace(s) == "" {
		s = "(nessun output)"
	}
	return s, err
}
