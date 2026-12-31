package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// importSelectedFiles apre la cartella dir includendo i file specificati
// dall'utente. Se la cartella contiene già un book.yaml valido, la selezione
// NON sostituisce la lista capitoli: i capitoli esistenti restano intatti
// (ordine, ID, titoli, tipi) e gli eventuali file nuovi vengono accodati.
// Se book.yaml esiste ma è invalido, l'operazione viene rifiutata senza
// modificare nulla. L'inizializzazione è consentita solo se il file manca
// davvero (un errore di permessi/lettura non equivale all'assenza).
func importSelectedFiles(dir string, filenames []string) (*Book, error) {
	dir = strings.TrimSpace(dir)
	st, err := os.Stat(dir)
	if err != nil || !st.IsDir() {
		return nil, fmt.Errorf("cartella non trovata: %s", dir)
	}

	var validFiles []string
	seen := map[string]bool{}
	for _, fn := range filenames {
		fn = filepath.Base(strings.TrimSpace(fn))
		if fn == "" || fn == "." || fn == ".." || strings.HasPrefix(fn, ".") {
			continue
		}
		if seen[fn] {
			continue
		}
		ext := strings.ToLower(filepath.Ext(fn))
		if ext == ".md" || ext == ".markdown" {
			fullPath := filepath.Join(dir, fn)
			if fileExists(fullPath) {
				validFiles = append(validFiles, fn)
				seen[fn] = true
			}
		}
	}

	if len(validFiles) == 0 {
		return nil, fmt.Errorf("nessun file valido selezionato in %s", dir)
	}

	sortNatural(validFiles)

	yamlPath := filepath.Join(dir, "book.yaml")
	yamlInfo, yamlErr := os.Stat(yamlPath)
	switch {
	case yamlErr == nil && yamlInfo.IsDir():
		return nil, fmt.Errorf("book.yaml non è un file valido: %s", yamlPath)
	case yamlErr == nil:
		// Libro esistente: valida PRIMA di toccare qualsiasi cosa.
		bk, err := parseBookYAML(yamlPath)
		if err != nil {
			return nil, fmt.Errorf("book.yaml esiste ma non è valido; nessuna modifica effettuata: %w", err)
		}
		existing := make(map[string]bool, len(bk.Chapters))
		for _, c := range bk.Chapters {
			existing[c.File] = true
		}
		var added []Chapter
		for _, fn := range validFiles {
			if existing[fn] {
				continue
			}
			added = append(added, chapterFromMarkdownFile(dir, fn))
			existing[fn] = true
		}
		if len(added) > 0 {
			bk.Chapters = append(bk.Chapters, added...)
			if err := writeBookYAMLAt(yamlPath, bk); err != nil {
				return nil, fmt.Errorf("scrittura book.yaml fallita: %w", err)
			}
		}
		setVault(dir)
		return bk, nil
	case !os.IsNotExist(yamlErr):
		return nil, fmt.Errorf("impossibile verificare book.yaml: %w", yamlErr)
	}

	// book.yaml assente: inizializzazione esplicita della cartella.
	folderName := filepath.Base(dir)
	title := folderName
	if title == "" || title == "." || title == "/" {
		title = "Mio Libro"
	}
	title = strings.ReplaceAll(title, "-", " ")
	title = strings.ReplaceAll(title, "_", " ")
	title = strings.TrimSpace(title)
	if len(title) > 0 {
		title = capitalizeFirst(title)
	}

	var chapters []Chapter
	for _, fn := range validFiles {
		chapters = append(chapters, chapterFromMarkdownFile(dir, fn))
	}

	bookUUID, _ := newUUID()
	bk := &Book{
		Title:      title,
		Author:     "",
		Language:   "it",
		Style:      "classico",
		Opening:    "drop-cap",
		SceneBreak: "asterischi",
		UUID:       bookUUID,
		Chapters:   chapters,
	}

	if err := os.MkdirAll(filepath.Join(dir, "cover"), 0o755); err != nil {
		return nil, fmt.Errorf("creazione cover/ fallita: %w", err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "images"), 0o755); err != nil {
		return nil, fmt.Errorf("creazione images/ fallita: %w", err)
	}
	if err := writeBookYAMLAt(yamlPath, bk); err != nil {
		return nil, fmt.Errorf("scrittura book.yaml fallita: %w", err)
	}
	setVault(dir)
	return bk, nil
}

func importVellumVault(src string) (*Book, error) {
	if toolPath == "" {
		return nil, fmt.Errorf("pubcraft non trovato. Compila con 'make' o metti pubcraft nella stessa cartella di pubcraftgui.")
	}
	base := strings.TrimSuffix(filepath.Base(src), filepath.Ext(src))
	name := slugify(base)
	if name == "" || name == "capitolo" {
		name = "libro"
	}
	dest := filepath.Join(filepath.Dir(src), name+"-md")
	for i := 2; fileExists(dest); i++ {
		dest = filepath.Join(filepath.Dir(src), fmt.Sprintf("%s-md-%d", name, i))
	}
	cmd := exec.Command(toolPath, "export-md", src, dest)
	out, err := runTool(cmd)
	if err != nil {
		return nil, fmt.Errorf("%w: %s", err, out)
	}
	setVault(dest)
	b := loadBook()
	if b == nil {
		return nil, fmt.Errorf("import completato ma il vault non contiene un book.yaml valido")
	}
	return b, nil
}

func copyDirFiles(srcDir, dstDir string) {
	entries, err := os.ReadDir(srcDir)
	if err != nil {
		return
	}
	_ = os.MkdirAll(dstDir, 0o755)
	for _, e := range entries {
		if e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		srcFile := filepath.Join(srcDir, e.Name())
		dstFile := filepath.Join(dstDir, e.Name())
		if isSameFile(srcFile, dstFile) {
			continue
		}
		data, err := os.ReadFile(srcFile)
		if err == nil {
			_ = os.WriteFile(dstFile, data, 0o644)
		}
	}
}

func isSameFile(path1, path2 string) bool {
	st1, err1 := os.Stat(path1)
	st2, err2 := os.Stat(path2)
	if err1 != nil || err2 != nil {
		return false
	}
	return os.SameFile(st1, st2)
}

func importAnyManuscript(src string) (*Book, error) {
	src = filepath.Clean(strings.TrimSpace(src))
	st, err := os.Stat(src)
	if err != nil {
		return nil, fmt.Errorf("file non trovato: %s", src)
	}
	if st.IsDir() {
		if strings.HasSuffix(strings.ToLower(src), ".scriv") {
			return importScrivenerVault(src)
		}
		yamlPath := filepath.Join(src, "book.yaml")
		if _, statErr := os.Stat(yamlPath); statErr == nil {
			b, err := parseBookYAML(yamlPath)
			if err != nil {
				return nil, fmt.Errorf("book.yaml esiste ma non è valido; nessuna modifica effettuata: %w", err)
			}
			setVault(src)
			populateChapterStats(b, src)
			return b, nil
		} else if !os.IsNotExist(statErr) {
			return nil, fmt.Errorf("impossibile verificare book.yaml: %w", statErr)
		}
		if auto := autoInitVaultFromMarkdown(src); auto != nil {
			setVault(src)
			populateChapterStats(auto, src)
			return auto, nil
		}
		if entries, rErr := os.ReadDir(src); rErr == nil {
			var manus []string
			for _, e := range entries {
				le := strings.ToLower(filepath.Ext(e.Name()))
				if e.IsDir() {
					if le == ".scriv" {
						manus = append(manus, filepath.Join(src, e.Name()))
					}
					continue
				}
				if strings.HasPrefix(e.Name(), ".") {
					continue
				}
				if le == ".docx" || le == ".odt" || le == ".pdf" || le == ".vellum" || le == ".scriv" || le == ".scrivx" || le == ".scrivtemplate" {
					manus = append(manus, filepath.Join(src, e.Name()))
				}
			}
			if len(manus) == 1 {
				return importAnyManuscript(manus[0])
			}
		}
		return nil, fmt.Errorf("cartella non valida: nessun manoscritto o book.yaml trovato in %s", src)
	}

	ext := strings.ToLower(filepath.Ext(src))
	var b *Book
	switch ext {
	case ".docx":
		b, err = importDocxVault(src)
	case ".vellum":
		b, err = importVellumVault(src)
	case ".md", ".markdown":
		b, err = importMarkdownVault(src)
	case ".odt":
		b, err = importOdtVault(src)
	case ".pdf":
		b, err = importPdfVault(src)
	case ".scriv", ".scrivx", ".scrivtemplate":
		b, err = importScrivenerVault(src)
	case ".zip":
		if isScrivenerZip(src) {
			b, err = importScrivenerVault(src)
		} else {
			return nil, fmt.Errorf("archivio zip non riconosciuto (deve contenere un progetto Scrivener)")
		}
	default:
		return nil, fmt.Errorf("formato '%s' non supportato. Formati supportati: .docx, .scriv, .vellum, .md, .odt, .pdf", ext)
	}
	if err != nil {
		return nil, err
	}
	if b != nil {
		vDir := getVaultDir()
		if vDir != "" {
			populateChapterStats(b, vDir)
		}
	}
	return b, nil
}

func apiImportManuscript(w http.ResponseWriter, r *http.Request) {
	if !requireNoDirtyClient(w) {
		return
	}
	var req struct {
		File  string   `json:"file"`
		Dir   string   `json:"dir"`
		Files []string `json:"files"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonErrWithDiag(w, 400, "Richiesta non valida", "import", "INVALID_REQUEST", "apiImportManuscript")
		return
	}
	req.File = strings.TrimSpace(req.File)
	req.Dir = strings.TrimSpace(req.Dir)

	if len(req.Files) > 0 && req.Dir != "" {
		if len(req.Files) == 1 {
			singleExt := strings.ToLower(filepath.Ext(req.Files[0]))
			if singleExt != ".md" && singleExt != ".markdown" {
				fullSingle := filepath.Join(req.Dir, filepath.Base(req.Files[0]))
				b, err := importAnyManuscript(fullSingle)
				if err != nil {
					jsonErrWithDiag(w, 500, err.Error(), "import", "IMPORT_FAILED", "apiImportManuscript")
					return
				}
				writeJSON(w, State{Vault: getVaultDir(), Book: b})
				return
			}
		}
		b, err := importSelectedFiles(req.Dir, req.Files)
		if err != nil {
			jsonErrWithDiag(w, 500, err.Error(), "import", "IMPORT_FAILED", "apiImportManuscript")
			return
		}
		writeJSON(w, State{Vault: getVaultDir(), Book: b})
		return
	}

	target := req.File
	if target == "" {
		target = req.Dir
	}
	if target == "" {
		jsonErrWithDiag(w, 400, "File o cartella mancante", "import", "MISSING_PATH", "apiImportManuscript")
		return
	}
	b, err := importAnyManuscript(target)
	if err != nil {
		jsonErrWithDiag(w, 500, err.Error(), "import", "IMPORT_FAILED", "apiImportManuscript")
		return
	}
	writeJSON(w, State{Vault: getVaultDir(), Book: b})
}

func apiImportDocx(w http.ResponseWriter, r *http.Request) {
	if !requireNoDirtyClient(w) {
		return
	}
	var req struct {
		File string `json:"file"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.File) == "" {
		jsonErr(w, 400, "File .docx mancante")
		return
	}
	src := strings.TrimSpace(req.File)
	if _, err := os.Stat(src); err != nil {
		jsonErr(w, 400, "File non trovato: "+src)
		return
	}
	b, err := importAnyManuscript(src)
	if err != nil {
		jsonErr(w, 500, err.Error())
		return
	}
	writeJSON(w, State{Vault: getVaultDir(), Book: b})
}

func apiImport(w http.ResponseWriter, r *http.Request) {
	if !requireNoDirtyClient(w) {
		return
	}
	var req struct {
		File string `json:"file"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.File) == "" {
		jsonErr(w, 400, "File sorgente mancante")
		return
	}
	src := strings.TrimSpace(req.File)
	if _, err := os.Stat(src); err != nil {
		jsonErr(w, 400, "File non trovato: "+src)
		return
	}
	b, err := importAnyManuscript(src)
	if err != nil {
		jsonErr(w, 500, err.Error())
		return
	}
	writeJSON(w, State{Vault: getVaultDir(), Book: b})
}
