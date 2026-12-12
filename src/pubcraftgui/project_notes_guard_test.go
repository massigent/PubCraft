package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// notesGuardHandler: gli handler reali dietro securityMiddleware(projectGuard(...)),
// come nel server vero.
func notesGuardHandler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/notes", apiListNotes)
	mux.HandleFunc("/api/note", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			apiSaveNote(w, r)
		} else {
			apiGetNote(w, r)
		}
	})
	mux.HandleFunc("/api/delnote", apiDeleteNote)
	mux.HandleFunc("/api/note-to-chapter", apiNoteToChapter)
	mux.HandleFunc("/api/forget-chapter", apiForgetChapter)
	return securityMiddleware(projectGuard(mux))
}

func notesGuardRequest(handler http.Handler, method, target, body, vaultHeader string) *httptest.ResponseRecorder {
	var rd *strings.Reader
	if body != "" {
		rd = strings.NewReader(body)
	} else {
		rd = strings.NewReader("")
	}
	req := httptest.NewRequest(method, target, rd)
	req.Host = "127.0.0.1:8765"
	if vaultHeader != "" {
		req.Header.Set("X-PubCraft-Vault", vaultHeader)
	}
	if method == http.MethodPost {
		req.Header.Set("Content-Type", "application/json")
	}
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)
	return w
}

func TestNotesDirSymlinkOutsideProjectRejected(t *testing.T) {
	tmp := t.TempDir()
	vault := filepath.Join(tmp, "progetto")
	outside := filepath.Join(tmp, "fuori")
	for _, d := range []string{vault, outside} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	outsideNote := filepath.Join(outside, "segreto.md")
	if err := os.WriteFile(outsideNote, []byte("---\ntitle: Nota Fuori\n---\n\ncontenuto segreto\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(vault, "notes")); err != nil {
		t.Skipf("symlink non disponibile: %v", err)
	}
	setVault(vault)
	handler := notesGuardHandler()

	// Elenco: errore, nessun accesso alla cartella fuori.
	w := notesGuardRequest(handler, "GET", "/api/notes", "", "")
	if w.Code != http.StatusBadRequest {
		t.Errorf("elenco notes con symlink fuori: atteso 400, ottenuto %d (%s)", w.Code, w.Body.String())
	}
	if strings.Contains(w.Body.String(), "Nota Fuori") {
		t.Errorf("elenco notes ha esposto il contenuto fuori dal progetto: %s", w.Body.String())
	}
	// Lettura singola.
	w = notesGuardRequest(handler, "GET", "/api/note?file=segreto.md", "", "")
	if w.Code != http.StatusBadRequest {
		t.Errorf("lettura nota con symlink fuori: atteso 400, ottenuto %d (%s)", w.Code, w.Body.String())
	}
	// Scrittura.
	w = notesGuardRequest(handler, "POST", "/api/note", `{"title":"Nuova","content":"x"}`, vault)
	if w.Code != http.StatusBadRequest {
		t.Errorf("salvataggio nota con symlink fuori: atteso 400, ottenuto %d (%s)", w.Code, w.Body.String())
	}
	entries, _ := os.ReadDir(outside)
	if len(entries) != 1 {
		t.Errorf("la scrittura ha toccato la cartella fuori: %v elementi", len(entries))
	}
	// Cancellazione.
	w = notesGuardRequest(handler, "POST", "/api/delnote", `{"file":"segreto.md"}`, vault)
	if w.Code != http.StatusBadRequest {
		t.Errorf("cancellazione nota con symlink fuori: atteso 400, ottenuto %d (%s)", w.Code, w.Body.String())
	}
	if !fileExists(outsideNote) {
		t.Error("la cancellazione ha rimosso il file fuori dal progetto")
	}
	// Conversione in capitolo.
	w = notesGuardRequest(handler, "POST", "/api/note-to-chapter", `{"file":"segreto.md"}`, vault)
	if w.Code != http.StatusBadRequest {
		t.Errorf("conversione nota con symlink fuori: atteso 400, ottenuto %d (%s)", w.Code, w.Body.String())
	}
}

func TestNotesDirSymlinkInsideProjectAccepted(t *testing.T) {
	tmp := t.TempDir()
	vault := filepath.Join(tmp, "progetto")
	realNotes := filepath.Join(vault, "archivio-note")
	if err := os.MkdirAll(realNotes, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(realNotes, "dentro.md"), []byte("---\ntitle: Nota Dentro\n---\n\ncontenuto\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(realNotes, filepath.Join(vault, "notes")); err != nil {
		t.Skipf("symlink non disponibile: %v", err)
	}
	bk := &Book{Title: "Libro", Language: "it", Chapters: []Chapter{{File: "01.md", ID: "id1", Title: "Cap 1"}}}
	setVault(vault)
	if err := writeBookYAML(bk); err != nil {
		t.Fatal(err)
	}
	handler := notesGuardHandler()

	w := notesGuardRequest(handler, "GET", "/api/notes", "", "")
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "Nota Dentro") {
		t.Fatalf("elenco notes con symlink dentro: atteso 200 con la nota, ottenuto %d (%s)", w.Code, w.Body.String())
	}
	w = notesGuardRequest(handler, "POST", "/api/note", `{"title":"Da Creare","content":"testo"}`, vault)
	if w.Code != http.StatusOK {
		t.Fatalf("salvataggio nota con symlink dentro: atteso 200, ottenuto %d (%s)", w.Code, w.Body.String())
	}
	if !fileExists(filepath.Join(realNotes, "da-creare.md")) {
		t.Error("la nota creata non e' finita nella cartella reale dentro il progetto")
	}
	w = notesGuardRequest(handler, "POST", "/api/delnote", `{"file":"da-creare.md"}`, vault)
	if w.Code != http.StatusOK {
		t.Fatalf("cancellazione nota con symlink dentro: atteso 200, ottenuto %d (%s)", w.Code, w.Body.String())
	}
	if fileExists(filepath.Join(realNotes, "da-creare.md")) {
		t.Error("la nota non e' stata cancellata dalla cartella reale")
	}
}

func TestForgetChapterRequiresMatchingVaultHeader(t *testing.T) {
	vault := t.TempDir()
	other := t.TempDir()
	bk := &Book{
		Title: "Libro", Language: "it",
		Chapters: []Chapter{
			{File: "01-esiste.md", ID: "id1", Title: "Esiste"},
			{File: "02-mancante.md", ID: "id2", Title: "Mancante"},
		},
	}
	setVault(vault)
	if err := writeBookYAML(bk); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(vault, "01-esiste.md"), []byte("testo\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	yamlPath := filepath.Join(vault, "book.yaml")
	before, err := os.ReadFile(yamlPath)
	if err != nil {
		t.Fatal(err)
	}
	handler := notesGuardHandler()
	body := `{"file":"02-mancante.md"}`

	// Header mancante: 409 e book.yaml invariato.
	w := notesGuardRequest(handler, "POST", "/api/forget-chapter", body, "")
	if w.Code != http.StatusConflict {
		t.Fatalf("senza header: atteso 409, ottenuto %d (%s)", w.Code, w.Body.String())
	}
	// Header di un altro progetto: 409 e book.yaml invariato.
	w = notesGuardRequest(handler, "POST", "/api/forget-chapter", body, other)
	if w.Code != http.StatusConflict {
		t.Fatalf("con header di altro progetto: atteso 409, ottenuto %d (%s)", w.Code, w.Body.String())
	}
	after, _ := os.ReadFile(yamlPath)
	if string(after) != string(before) {
		t.Fatal("book.yaml modificato nonostante il rifiuto della guardia")
	}
	// Header corretto: 200 e voce rimossa.
	w = notesGuardRequest(handler, "POST", "/api/forget-chapter", body, vault)
	if w.Code != http.StatusOK {
		t.Fatalf("con header corretto: atteso 200, ottenuto %d (%s)", w.Code, w.Body.String())
	}
	loaded := loadBook()
	if loaded == nil || len(loaded.Chapters) != 1 || loaded.Chapters[0].File != "01-esiste.md" {
		t.Fatalf("voce mancante non rimossa come atteso: %+v", loaded)
	}
}
