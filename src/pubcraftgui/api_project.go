package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// ---------------------------------------------------------------------- API

func jsonErr(w http.ResponseWriter, code int, msg string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(map[string]string{"error": msg})
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(v)
}

func apiState(w http.ResponseWriter, r *http.Request) {
	vDir := getVaultDir()
	st := State{Vault: vDir}
	if home, err := os.UserHomeDir(); err == nil {
		st.HomeDir = home
		docs := xdgUserDir("XDG_DOCUMENTS_DIR", "Documents")
		if fileExists(docs) {
			st.DocsDir = docs
		} else {
			st.DocsDir = home
		}
		desktop := xdgUserDir("XDG_DESKTOP_DIR", "Desktop")
		if fileExists(desktop) {
			st.DesktopDir = desktop
		}
		downloads := xdgUserDir("XDG_DOWNLOAD_DIR", "Downloads")
		if fileExists(downloads) {
			st.DownloadsDir = downloads
		}
	}
	cfg := loadUserConfig()
	st.WorkspaceDir = cfg.WorkspaceDir
	if vDir != "" {
		if b := loadBook(); b != nil {
			st.Book = b
		} else if p := bookYAMLPath(); p != "" {
			if _, err := parseBookYAML(p); err != nil && !os.IsNotExist(err) {
				st.BookError = err.Error()
			}
		}
		fp := getCachedVaultFingerprint(vDir)
		st.VaultModTime = fp.Hash
		st.FileCount = fp.FileCount
	}
	writeJSON(w, st)
}

// apiOpenAt apre un vault con percorso esplicito (da file browser web).
// Politica A: se cartella vuota o non valida rifiuta. Se contiene file .md auto-inizializza.
// Se l'utente seleziona un file manoscritto (.docx, .vellum, .md, .odt, .pdf), lo apre/importa.
func apiOpenAt(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Path  string   `json:"path"`
		Files []string `json:"files"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.Path) == "" {
		jsonErrWithDiag(w, 400, "Percorso mancante", "connection", "CONNECTION_ERROR", "apiOpenAt")
		return
	}
	dirty, dirtyDesc, _ := getAnyClientDirty()
	if dirty {
		jsonErrWithDiag(w, http.StatusConflict, fmt.Sprintf("Impossibile aprire un altro libro: modifiche non salvate in corso (%s)", dirtyDesc), "app", "CLIENT_DIRTY", "apiOpenAt")
		return
	}
	p := strings.TrimSpace(req.Path)
	if len(req.Files) > 0 {
		if len(req.Files) == 1 {
			singleExt := strings.ToLower(filepath.Ext(req.Files[0]))
			if singleExt != ".md" && singleExt != ".markdown" {
				fullSingle := filepath.Join(p, filepath.Base(req.Files[0]))
				b, err := importAnyManuscript(fullSingle)
				if err != nil {
					jsonErrWithDiag(w, 400, err.Error(), "import", "IMPORT_FAILED", "apiOpenAt")
					return
				}
				if b != nil {
					populateChapterStats(b, getVaultDir())
				}
				writeJSON(w, State{Vault: getVaultDir(), Book: b})
				return
			}
		}
		b, err := importSelectedFiles(p, req.Files)
		if err != nil {
			jsonErrWithDiag(w, 400, err.Error(), "import", "IMPORT_FAILED", "apiOpenAt")
			return
		}
		if b != nil {
			populateChapterStats(b, getVaultDir())
		}
		writeJSON(w, State{Vault: getVaultDir(), Book: b})
		return
	}
	st, err := os.Stat(p)
	if err != nil {
		jsonErrWithDiag(w, 400, "Percorso non trovato: "+p, "connection", "CONNECTION_ERROR", "apiOpenAt")
		return
	}
	if !st.IsDir() || strings.HasSuffix(strings.ToLower(p), ".scriv") || strings.HasSuffix(strings.ToLower(p), ".scrivtemplate") {
		b, err := importAnyManuscript(p)
		if err != nil {
			jsonErrWithDiag(w, 400, err.Error(), "import", "IMPORT_FAILED", "apiOpenAt")
			return
		}
		if b != nil {
			populateChapterStats(b, getVaultDir())
		}
		writeJSON(w, State{Vault: getVaultDir(), Book: b})
		return
	}
	yamlPath := filepath.Join(p, "book.yaml")
	book, err := parseBookYAML(yamlPath)
	if err != nil || book == nil {
		if os.IsNotExist(err) {
			if autoBook := autoInitVaultFromMarkdown(p); autoBook != nil {
				book = autoBook
			} else {
				jsonErrWithDiag(w, 400, "Cartella non valida: book.yaml assente in "+p, "connection", "CONNECTION_ERROR", "apiOpenAt")
				return
			}
		} else {
			jsonErrWithDiag(w, 400, "Metadati del libro non validi o malformati in "+yamlPath, "connection", "CONNECTION_ERROR", "apiOpenAt")
			return
		}
	}
	setVault(p)
	if book != nil {
		populateChapterStats(book, p)
	}
	writeJSON(w, State{Vault: getVaultDir(), Book: book})
}

// apiNewProject crea un nuovo progetto libro (vault con book.yaml, capitolo iniziale, cover/ e images/)
// requireNoDirtyClient rifiuta i cambi di progetto quando un client dichiara
// modifiche non salvate (stessa protezione già usata da apiOpenAt).
func requireNoDirtyClient(w http.ResponseWriter) bool {
	if dirty, dirtyDesc, _ := getAnyClientDirty(); dirty {
		jsonErrWithDiag(w, http.StatusConflict, fmt.Sprintf("Impossibile cambiare progetto: modifiche non salvate in corso (%s)", dirtyDesc), "app", "CLIENT_DIRTY", "apiChangeProject")
		return false
	}
	return true
}

func apiNewProject(w http.ResponseWriter, r *http.Request) {
	if !requireNoDirtyClient(w) {
		return
	}
	var req struct {
		ParentDir string `json:"parentDir"`
		Folder    string `json:"folder"`
		Title     string `json:"title"`
		Author    string `json:"author"`
		Style     string `json:"style"`
		Opening   string `json:"opening"`
		Language  string `json:"language"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonErr(w, 400, "Richiesta non valida")
		return
	}
	req.Title = strings.TrimSpace(req.Title)
	if req.Title == "" {
		req.Title = "Nuovo Libro"
	}
	req.Author = strings.TrimSpace(req.Author)
	req.Folder = strings.TrimSpace(req.Folder)
	if req.Folder == "" {
		req.Folder = slugify(req.Title)
	}
	if req.Folder == "." || req.Folder == ".." || filepath.Base(req.Folder) != req.Folder || strings.ContainsAny(req.Folder, `/\\`) {
		jsonErr(w, http.StatusBadRequest, "Nome cartella non valido")
		return
	}
	req.ParentDir = strings.TrimSpace(req.ParentDir)
	if req.ParentDir == "" {
		home, _ := os.UserHomeDir()
		docs := xdgUserDir("XDG_DOCUMENTS_DIR", "Documents")
		if docs != "" && fileExists(docs) {
			req.ParentDir = docs
		} else {
			req.ParentDir = home
		}
	}
	if !fileExists(req.ParentDir) {
		jsonErr(w, 400, "La cartella di destinazione non esiste: "+req.ParentDir)
		return
	}

	targetDir := filepath.Join(req.ParentDir, req.Folder)
	for i := 1; fileExists(targetDir); i++ {
		targetDir = filepath.Join(req.ParentDir, fmt.Sprintf("%s-%d", req.Folder, i+1))
	}
	if err := os.MkdirAll(targetDir, 0o755); err != nil {
		jsonErr(w, 500, "Impossibile creare la cartella: "+err.Error())
		return
	}
	_ = os.MkdirAll(filepath.Join(targetDir, "cover"), 0o755)
	_ = os.MkdirAll(filepath.Join(targetDir, "images"), 0o755)

	if req.Language == "" {
		req.Language = "it"
	}
	if req.Style == "" {
		req.Style = "classic"
	}
	if req.Opening == "" {
		req.Opening = "dropcap"
	}

	chUUID, _ := newUUID()
	bookUUID, _ := newUUID()
	ch1File := "01-capitolo-1.md"
	ch1Title := "Capitolo 1"

	ch1Content := fmt.Sprintf("---\nid: %s\ntitle: %s\n---\n\nInizia a scrivere qui il tuo libro...\n", chUUID, ch1Title)
	if err := os.WriteFile(filepath.Join(targetDir, ch1File), []byte(ch1Content), 0o644); err != nil {
		jsonErr(w, 500, "Errore creazione primo capitolo: "+err.Error())
		return
	}

	book := &Book{
		Title:    req.Title,
		Author:   req.Author,
		Language: req.Language,
		Style:    req.Style,
		Opening:  req.Opening,
		UUID:     bookUUID,
		Chapters: []Chapter{
			{File: ch1File, ID: chUUID, Title: ch1Title, Type: "chapter"},
		},
	}

	if err := writeBookYAMLAt(filepath.Join(targetDir, "book.yaml"), book); err != nil {
		jsonErr(w, 500, "Errore scrittura book.yaml: "+err.Error())
		return
	}
	setVault(targetDir)
	writeJSON(w, State{Vault: getVaultDir(), Book: book})
}

// apiMkdir crea una sottocartella (per le destinazioni di esportazione).
func apiMkdir(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Path string `json:"path"`
		Name string `json:"name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.Name) == "" {
		jsonErr(w, 400, "Nome mancante")
		return
	}
	dir := filepath.Join(strings.TrimSpace(req.Path), filepath.Base(strings.TrimSpace(req.Name)))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		jsonErr(w, 500, "Creazione fallita: "+err.Error())
		return
	}
	writeJSON(w, map[string]any{"ok": true, "path": dir})
}

// apiFS: navigazione di cartelle per il file browser della webapp.
// Strumento pensato per uso locale/personale: mostra l'intero disco.
func apiFS(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimSpace(r.URL.Query().Get("path"))
	home, _ := os.UserHomeDir()
	cfg := loadUserConfig()
	if path == "" {
		if cfg.WorkspaceDir != "" && fileExists(cfg.WorkspaceDir) {
			path = cfg.WorkspaceDir
		} else if home != "" {
			docs := xdgUserDir("XDG_DOCUMENTS_DIR", "Documents")
			if fileExists(docs) {
				path = docs
			} else {
				path = home
			}
		} else {
			path = "."
		}
	} else {
		path = expandHomePath(path)
	}
	st, err := os.Stat(path)
	if err != nil || !st.IsDir() {
		jsonErr(w, 400, "Cartella non trovata: "+path)
		return
	}
	if abs, err := filepath.Abs(path); err == nil {
		path = abs
	}
	mode := r.URL.Query().Get("mode")
	if mode != "files" {
		mode = "dirs"
	}
	var exts map[string]bool
	if e := strings.TrimSpace(r.URL.Query().Get("exts")); e != "" {
		exts = map[string]bool{}
		for _, x := range strings.Split(e, ",") {
			exts[strings.ToLower(strings.TrimSpace(x))] = true
		}
	}
	entries, err := os.ReadDir(path)
	if err != nil {
		jsonErr(w, 400, "Lettura fallita: "+err.Error())
		return
	}
	type item struct {
		Name string `json:"name"`
		Dir  bool   `json:"dir"`
		Size int64  `json:"size"`
	}
	items := []item{}
	for _, e := range entries {
		name := e.Name()
		if strings.HasPrefix(name, ".") {
			continue
		}
		isDir := e.IsDir()
		if !isDir && e.Type()&os.ModeSymlink != 0 {
			if info, err2 := os.Stat(filepath.Join(path, name)); err2 == nil && info.IsDir() {
				isDir = true
			}
		}
		if isDir {
			lowExt := strings.ToLower(filepath.Ext(name))
			if mode == "files" && exts != nil && exts[lowExt] && (lowExt == ".scriv" || lowExt == ".scrivtemplate") {
				if info, err2 := e.Info(); err2 == nil {
					items = append(items, item{name, false, info.Size()})
					continue
				}
			}
			items = append(items, item{name, true, 0})
			continue
		}
		if mode == "files" {
			ok := exts == nil || exts[strings.ToLower(filepath.Ext(name))]
			if ok {
				if info, err2 := e.Info(); err2 == nil {
					items = append(items, item{name, false, info.Size()})
				}
			}
		} else {
			// In modalità "dirs", mostriamo comunque i file presenti nella cartella
			// (così l'utente vede i file .md / documenti e sa di essere nella cartella giusta).
			if info, err2 := e.Info(); err2 == nil {
				items = append(items, item{name, false, info.Size()})
			}
		}
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].Dir != items[j].Dir {
			return items[i].Dir
		}
		return items[i].Name < items[j].Name
	})
	parent := filepath.Dir(path)
	if parent == path {
		parent = ""
	}
	writeJSON(w, map[string]any{
		"path":       path,
		"home":       home,
		"parent":     parent,
		"workspace":  cfg.WorkspaceDir,
		"quick_dirs": getQuickDirs(cfg.WorkspaceDir),
		"items":      items,
	})
}

func apiSetTitle(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Title string `json:"title"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonErr(w, 400, "Richiesta non valida")
		return
	}
	newTitle := strings.TrimSpace(req.Title)
	if newTitle == "" {
		jsonErr(w, 400, "Il titolo non può essere vuoto")
		return
	}
	vDir := getVaultDir()
	if vDir == "" {
		jsonErr(w, 400, "Nessun libro aperto")
		return
	}
	b := loadBook()
	if b == nil {
		jsonErr(w, 400, "Nessun libro aperto")
		return
	}
	b.Title = newTitle
	if err := writeBookYAML(b); err != nil {
		jsonErr(w, 500, "Salvataggio book.yaml fallito: "+err.Error())
		return
	}
	invalidateVaultFingerprint()
	broadcastWatchChange()
	updateRecentTitle(vDir, newTitle)
	writeJSON(w, map[string]any{"ok": true, "book": b})
}
