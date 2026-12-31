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

type NoteInfo struct {
	ID        string `json:"id"`
	File      string `json:"file"`
	Title     string `json:"title"`
	Preview   string `json:"preview"`
	UpdatedAt int64  `json:"updatedAt"`
}

func getNotesDir() (string, error) {
	vDir := getVaultDir()
	if vDir == "" {
		return "", fmt.Errorf("nessun libro aperto")
	}
	// La cartella notes risolta (symlink inclusi) deve stare dentro il
	// progetto risolto: un notes/ -> fuori non deve dare accesso in lettura,
	// scrittura o cancellazione a file esterni tramite gli handler note.
	// Un symlink che resta dentro il progetto e' invece accettato.
	realVault, err := filepath.EvalSymlinks(vDir)
	if err != nil {
		return "", err
	}
	nd := filepath.Join(vDir, "notes")
	if _, err := os.Lstat(nd); err != nil {
		if !os.IsNotExist(err) {
			return "", err
		}
		if err := os.MkdirAll(nd, 0o755); err != nil {
			return "", err
		}
	}
	if st, err := os.Stat(nd); err == nil && !st.IsDir() {
		return "", fmt.Errorf("notes non e' una cartella")
	}
	realNotes, err := filepath.EvalSymlinks(nd)
	if err != nil {
		return "", err
	}
	if !pathWithinDir(realVault, realNotes) {
		return "", fmt.Errorf("cartella notes fuori dal progetto")
	}
	return nd, nil
}

func parseNoteContent(raw string, fallbackFileName string) (string, string) {
	text := stripBOM(strings.ReplaceAll(raw, "\r\n", "\n"))
	text = strings.ReplaceAll(text, "\r", "\n")

	// Riconosciamo il blocco frontmatter solo se inizia con riga isolata "---"
	if strings.HasPrefix(text, "---\n") || text == "---" {
		lines := strings.Split(text, "\n")
		closingIdx := -1
		for i := 1; i < len(lines); i++ {
			if strings.TrimRight(lines[i], " \t") == "---" {
				closingIdx = i
				break
			}
		}

		if closingIdx != -1 {
			var title string
			for _, line := range lines[1:closingIdx] {
				trimmed := strings.TrimSpace(line)
				if strings.HasPrefix(trimmed, "title:") {
					val := strings.TrimSpace(strings.TrimPrefix(trimmed, "title:"))
					title = cleanYAMLVal(val)
					break
				}
			}
			if title == "" {
				base := strings.TrimSuffix(fallbackFileName, filepath.Ext(fallbackFileName))
				title = strings.TrimSpace(base)
			}
			body := strings.Join(lines[closingIdx+1:], "\n")
			body = strings.TrimPrefix(body, "\n")
			body = strings.TrimRight(body, "\r\n")
			return title, body
		}
	}

	// Nessun frontmatter valido con riga di chiusura "---"
	base := strings.TrimSuffix(fallbackFileName, filepath.Ext(fallbackFileName))
	title := strings.TrimSpace(base)
	lines := strings.Split(text, "\n")
	for _, l := range lines {
		l = strings.TrimSpace(l)
		if strings.HasPrefix(l, "# ") {
			t := strings.TrimSpace(strings.TrimPrefix(l, "# "))
			if t != "" {
				title = t
				break
			}
		}
	}
	return title, strings.TrimRight(text, "\r\n")
}

func formatNoteContent(title, body string) string {
	t := strings.TrimSpace(title)
	if t == "" {
		t = "Nota senza titolo"
	}
	titleYAML := yamlScalar(t)
	b := strings.TrimSpace(body)
	if b == "" {
		return fmt.Sprintf("---\ntitle: %s\n---\n\n", titleYAML)
	}
	return fmt.Sprintf("---\ntitle: %s\n---\n\n%s\n", titleYAML, b)
}

func apiListNotes(w http.ResponseWriter, r *http.Request) {
	nd, err := getNotesDir()
	if err != nil {
		jsonErr(w, 400, err.Error())
		return
	}
	entries, err := os.ReadDir(nd)
	if err != nil {
		writeJSON(w, map[string]any{"notes": []NoteInfo{}})
		return
	}
	notes := []NoteInfo{}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(strings.ToLower(e.Name()), ".md") {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		filePath, ferr := containedFile(nd, e.Name(), false)
		if ferr != nil {
			continue
		}
		data, err := os.ReadFile(filePath)
		if err != nil {
			continue
		}
		raw := string(data)
		noteTitle, previewText := parseNoteContent(raw, e.Name())
		previewText = strings.ReplaceAll(previewText, "\n", " ")
		if r := []rune(previewText); len(r) > 80 {
			previewText = string(r[:80]) + "…"
		}
		notes = append(notes, NoteInfo{
			ID:        e.Name(),
			File:      e.Name(),
			Title:     noteTitle,
			Preview:   previewText,
			UpdatedAt: info.ModTime().Unix(),
		})
	}
	sort.Slice(notes, func(i, j int) bool {
		return notes[i].UpdatedAt > notes[j].UpdatedAt
	})
	writeJSON(w, map[string]any{"notes": notes})
}

func apiGetNote(w http.ResponseWriter, r *http.Request) {
	fileName := filepath.Base(strings.TrimSpace(r.URL.Query().Get("file")))
	if fileName == "" || !strings.EqualFold(filepath.Ext(fileName), ".md") {
		jsonErr(w, 400, "Nome file nota non valido")
		return
	}
	nd, err := getNotesDir()
	if err != nil {
		jsonErr(w, 400, err.Error())
		return
	}
	filePath, ferr := containedFile(nd, fileName, false)
	if ferr != nil {
		jsonErr(w, 400, "Nome file nota non valido")
		return
	}
	data, err := os.ReadFile(filePath)
	if err != nil {
		jsonErr(w, 404, "Nota non trovata: "+fileName)
		return
	}
	raw := string(data)
	title, body := parseNoteContent(raw, fileName)
	writeJSON(w, map[string]any{
		"file":    fileName,
		"title":   title,
		"content": body,
		"version": chapterVersion(data),
	})
}

func apiSaveNote(w http.ResponseWriter, r *http.Request) {
	var req struct {
		File        string `json:"file"`
		Title       string `json:"title"`
		Content     string `json:"content"`
		BaseVersion string `json:"base_version"`
		Force       bool   `json:"force"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonErr(w, 400, "Richiesta non valida")
		return
	}
	nd, err := getNotesDir()
	if err != nil {
		jsonErr(w, 400, err.Error())
		return
	}
	title := strings.TrimSpace(req.Title)
	if title == "" {
		title = "Nota senza titolo"
	}
	fileName := filepath.Base(strings.TrimSpace(req.File))
	isNew := false
	if fileName == "" || fileName == "." || !strings.EqualFold(filepath.Ext(fileName), ".md") {
		isNew = true
		slug := slugify(title)
		if slug == "" {
			slug = "nota"
		}
		fileName = slug + ".md"
		for i := 2; fileExists(filepath.Join(nd, fileName)); i++ {
			fileName = fmt.Sprintf("%s-%d.md", slug, i)
		}
	}
	filePath, ferr := containedFile(nd, fileName, false)
	if ferr != nil {
		jsonErr(w, 400, "Nome file nota non valido")
		return
	}

	// Creazione e aggiornamento sono distinti: un salvataggio versionato
	// (aggiornamento di una nota esistente, es. un autosave partito prima
	// della cancellazione) per un file che non esiste più viene rifiutato
	// invece di ricreare il file. La creazione esplicita (file vuoto o
	// senza versione, come fa il client per le note nuove) resta valida.
	if !isNew && strings.TrimSpace(req.BaseVersion) != "" && !fileExists(filePath) {
		jsonErrWithDiag(w, http.StatusNotFound, "La nota non esiste più: il salvataggio è stato rifiutato per non ricrearla", "note", "NOTE_NOT_FOUND", "apiSaveNote")
		return
	}
	// Controllo conflitti di concorrenza se il file esiste già. Come per i
	// capitoli, la versione di partenza è obbligatoria: senza, una seconda
	// scheda o un editor esterno verrebbero sovrascritti in silenzio.
	if !isNew && fileExists(filePath) {
		if !req.Force && strings.TrimSpace(req.BaseVersion) == "" {
			jsonErrWithDiag(w, http.StatusPreconditionRequired, "Versione di partenza mancante: ricarica la nota", "note", "VERSION_MISSING", "apiSaveNote")
			return
		}
		current, err := os.ReadFile(filePath)
		if err == nil {
			curVer := chapterVersion(current)
			if !req.Force && curVer != req.BaseVersion {
				jsonErrWithDiag(w, http.StatusConflict, "La nota è stata modificata da un'altra scheda o da un editor esterno.", "note", "NOTE_CONFLICT", "apiSaveNote")
				return
			}
		}
	}

	fullText := formatNoteContent(title, req.Content)
	dataBytes := []byte(fullText)
	if err := atomicWriteFile(filePath, dataBytes, 0o644); err != nil {
		jsonErr(w, 500, "Salvataggio nota fallito: "+err.Error())
		return
	}
	writeJSON(w, map[string]any{
		"ok":      true,
		"file":    fileName,
		"title":   title,
		"content": req.Content,
		"version": chapterVersion(dataBytes),
	})
}

func apiDeleteNote(w http.ResponseWriter, r *http.Request) {
	var req struct {
		File string `json:"file"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonErr(w, 400, "Richiesta non valida")
		return
	}
	fileName := filepath.Base(strings.TrimSpace(req.File))
	if fileName == "" || !strings.EqualFold(filepath.Ext(fileName), ".md") {
		jsonErr(w, 400, "Nome file nota non valido")
		return
	}
	nd, err := getNotesDir()
	if err != nil {
		jsonErr(w, 400, err.Error())
		return
	}
	filePath, ferr := containedFile(nd, fileName, false)
	if ferr != nil {
		jsonErr(w, 400, "Nome file nota non valido")
		return
	}
	_ = os.Remove(filePath)
	writeJSON(w, map[string]any{"ok": true})
}

func apiNoteToChapter(w http.ResponseWriter, r *http.Request) {
	var req struct {
		File     string `json:"file"`
		KeepNote bool   `json:"keepNote"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonErr(w, 400, "Richiesta non valida")
		return
	}
	fileName := filepath.Base(strings.TrimSpace(req.File))
	if fileName == "" || !strings.EqualFold(filepath.Ext(fileName), ".md") {
		jsonErr(w, 400, "Nome file nota non valido")
		return
	}
	vDir := getVaultDir()
	if vDir == "" {
		jsonErr(w, 400, "Nessun libro aperto")
		return
	}
	nd, nerr := getNotesDir()
	if nerr != nil {
		jsonErr(w, 400, nerr.Error())
		return
	}
	notePath, ferr := containedFile(nd, fileName, false)
	if ferr != nil {
		jsonErr(w, 400, "Nome file nota non valido")
		return
	}
	data, err := os.ReadFile(notePath)
	if err != nil {
		jsonErr(w, 404, "Nota non trovata: "+fileName)
		return
	}
	noteTitle, body := parseNoteContent(string(data), fileName)
	book := loadBook()
	if book == nil {
		jsonErr(w, 400, "Nessun libro aperto")
		return
	}
	chNum := len(book.Chapters) + 1
	slug := slugify(noteTitle)
	if slug == "" {
		slug = fmt.Sprintf("capitolo-%d", chNum)
	}
	chFile := fmt.Sprintf("%02d-%s.md", chNum, slug)
	for i := 2; fileExists(filepath.Join(vDir, chFile)); i++ {
		chFile = fmt.Sprintf("%02d-%s-%d.md", chNum, slug, i)
	}
	chUUID, _ := newUUID()
	chContent := fmt.Sprintf("---\nid: %s\ntitle: %s\n---\n\n%s\n", chUUID, yamlScalar(noteTitle), body)
	if err := atomicWriteFile(filepath.Join(vDir, chFile), []byte(chContent), 0o644); err != nil {
		jsonErr(w, 500, "Creazione capitolo fallita: "+err.Error())
		return
	}
	book.Chapters = append(book.Chapters, Chapter{
		File:  chFile,
		ID:    chUUID,
		Title: noteTitle,
		Type:  "chapter",
	})
	if err := writeBookYAML(book); err != nil {
		jsonErr(w, 500, "Salvataggio book.yaml fallito: "+err.Error())
		return
	}
	invalidateVaultFingerprint()
	broadcastWatchChange()

	if !req.KeepNote {
		_ = os.Remove(notePath)
	}
	writeJSON(w, map[string]any{
		"ok":           true,
		"book":         book,
		"chapterFile":  chFile,
		"chapterTitle": noteTitle,
	})
}
