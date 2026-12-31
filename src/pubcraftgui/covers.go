package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

// ---------------------------------------------------------------- copertine

// Cartella cover/ nel vault: archivio ordinato dei file di copertina
// (immagini per l'EPUB, PDF per la stampa, PSD sorgente, …).
func coverDir() string { return filepath.Join(getVaultDir(), "cover") }

// estensioni che il browser sa mostrare direttamente
var renderable = map[string]bool{"jpg": true, "jpeg": true, "png": true, "gif": true, "webp": true}

type Cover struct {
	Name string `json:"name"`
	Kind string `json:"kind"` // "image" | "pdf" | "thumb" | "other"
}

func coverKind(name string) string {
	ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(name), "."))
	switch {
	case renderable[ext]:
		return "image"
	case ext == "pdf":
		return "pdf"
	case ext == "tif" || ext == "tiff" || ext == "psd" || ext == "ai" || ext == "heic":
		return "thumb"
	default:
		return "other"
	}
}

func listCovers() []Cover {
	entries, err := os.ReadDir(coverDir())
	if err != nil {
		return []Cover{}
	}
	var list []Cover
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || strings.HasPrefix(name, ".") {
			continue // niente .thumbs e file di sistema
		}
		list = append(list, Cover{Name: name, Kind: coverKind(name)})
	}
	if list == nil {
		list = []Cover{}
	}
	return list
}

func apiCovers(w http.ResponseWriter, r *http.Request) {
	if getVaultDir() == "" {
		jsonErr(w, 400, "Apri prima una cartella libro")
		return
	}
	_ = os.MkdirAll(coverDir(), 0o755)
	writeJSON(w, map[string]any{"covers": listCovers()})
}

// apiAddCover copia un file scelto dall'utente nella cartella cover/.
func apiAddCover(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Path string `json:"path"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.Path) == "" {
		jsonErr(w, 400, "Percorso mancante")
		return
	}
	src := strings.TrimSpace(req.Path)
	st, err := os.Stat(src)
	if err != nil || st.IsDir() {
		jsonErr(w, 400, "File non trovato: "+src)
		return
	}
	// Le copertine sono immagini o PDF: rifiuta eseguibili, archivi e simili,
	// con un tetto di 100 MB copiato in streaming (niente ReadFile integrale).
	const maxCoverBytes = 100 << 20
	if st.Size() > maxCoverBytes {
		jsonErr(w, http.StatusRequestEntityTooLarge, "File troppo grande per la copertina (max 100MB)")
		return
	}
	name := filepath.Base(src)
	switch strings.ToLower(strings.TrimPrefix(filepath.Ext(name), ".")) {
	case "jpg", "jpeg", "png", "gif", "webp", "tif", "tiff", "bmp", "heic", "heif", "pdf", "psd", "ai":
		// formati ammessi
	default:
		jsonErr(w, 400, "Formato non adatto a una copertina (ammessi: JPG, PNG, GIF, WEBP, TIFF, BMP, HEIC, PDF, PSD, AI)")
		return
	}
	if err := os.MkdirAll(coverDir(), 0o755); err != nil {
		jsonErr(w, 500, "Impossibile creare cover/: "+err.Error())
		return
	}
	if ext := filepath.Ext(name); ext != "" {
		base := strings.TrimSuffix(name, ext)
		for i := 2; fileExists(filepath.Join(coverDir(), name)); i++ {
			name = fmt.Sprintf("%s-%d%s", base, i, ext)
		}
	} else {
		for i := 2; fileExists(filepath.Join(coverDir(), name)); i++ {
			name = fmt.Sprintf("%s-%d", name, i)
		}
	}
	if err := copyFileLimit(src, filepath.Join(coverDir(), name), maxCoverBytes); err != nil {
		if strings.Contains(err.Error(), "troppo grande") {
			jsonErr(w, http.StatusRequestEntityTooLarge, err.Error())
		} else {
			jsonErr(w, 500, "Copia fallita: "+err.Error())
		}
		return
	}
	writeJSON(w, map[string]any{"ok": true, "name": name, "covers": listCovers()})
}

// copyFileLimit copia src in dst in streaming con un tetto massimo di byte.
func copyFileLimit(src, dst string, maxBytes int64) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	defer out.Close()
	written, err := io.Copy(out, io.LimitReader(in, maxBytes+1))
	if err != nil {
		_ = os.Remove(dst)
		return err
	}
	if written > maxBytes {
		_ = os.Remove(dst)
		return fmt.Errorf("file troppo grande (limite %d MB)", maxBytes>>20)
	}
	return out.Sync()
}

func copyFile(src, dst string) error {
	return copyFileLimit(src, dst, 1<<62)
}

// sameFileContent confronta due file per dimensione e hash (riuso copertine).
func sameFileContent(a, b string) (bool, error) {
	sta, err := os.Stat(a)
	if err != nil {
		return false, err
	}
	stb, err := os.Stat(b)
	if err != nil {
		return false, err
	}
	if sta.IsDir() || stb.IsDir() || sta.Size() != stb.Size() {
		return false, nil
	}
	ha, err := fileSHA256(a)
	if err != nil {
		return false, err
	}
	hb, err := fileSHA256(b)
	if err != nil {
		return false, err
	}
	return ha == hb, nil
}

func fileSHA256(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// apiDelCover sposta un file di copertina in .cestina (non lo elimina).
func apiDelCover(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name string `json:"name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonErr(w, 400, "Richiesta non valida")
		return
	}
	name := filepath.Base(strings.TrimSpace(req.Name))
	if name == "" || name == "." || strings.HasPrefix(name, ".") {
		jsonErr(w, 400, "File non valido")
		return
	}
	src := filepath.Join(coverDir(), name)
	if !fileExists(src) {
		jsonErr(w, 404, "File inesistente")
		return
	}
	if err := moveToTrash(getVaultDir(), name, src); err != nil {
		jsonErr(w, 500, "Impossibile spostare: "+err.Error())
		return
	}
	writeJSON(w, map[string]any{"ok": true, "covers": listCovers()})
}

// apiCoverMedia serve il file di copertina (immagine) o la sua miniatura
// generata con Quick Look (PDF, TIFF, PSD, …), con cache in cover/.thumbs.
func apiCoverMedia(w http.ResponseWriter, r *http.Request) {
	name := filepath.Base(r.URL.Query().Get("file"))
	thumb := r.URL.Query().Get("thumb") == "1"
	path := filepath.Join(coverDir(), name)
	if !fileExists(path) {
		http.Error(w, "non trovato", 404)
		return
	}
	mime := "application/octet-stream"
	switch strings.ToLower(strings.TrimPrefix(filepath.Ext(name), ".")) {
	case "jpg", "jpeg":
		mime = "image/jpeg"
	case "png":
		mime = "image/png"
	case "gif":
		mime = "image/gif"
	case "webp":
		mime = "image/webp"
	}
	if !thumb && renderable[strings.ToLower(strings.TrimPrefix(filepath.Ext(name), "."))] {
		w.Header().Set("Content-Type", mime)
		http.ServeFile(w, r, path)
		return
	}
	// Miniatura via Quick Look (qlmanage), messa in cache.
	thumbs := filepath.Join(coverDir(), ".thumbs")
	_ = os.MkdirAll(thumbs, 0o755)
	cached := filepath.Join(thumbs, name+".png")
	if !fileExists(cached) {
		exec.Command("qlmanage", "-t", "-s", "1200", "-o", thumbs, path).Run()
	}
	if !fileExists(cached) {
		http.Error(w, "miniatura non disponibile", 404)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	http.ServeFile(w, r, cached)
}

// apiUseAsEpubCover: rende un'immagine la copertina dell'EPUB. La copia in
// images/ e crea/aggiorna il capitolo 00-copertina.md con il solo riferimento:
// sendo la prima immagine del libro, pubcraft la marca cover-image.
func apiUseAsEpubCover(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name string `json:"name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonErr(w, 400, "Richiesta non valida")
		return
	}
	name := filepath.Base(strings.TrimSpace(req.Name))
	if coverKind(name) != "image" {
		jsonErr(w, 400, "Per la copertina EPUB serve un'immagine (JPEG/PNG; KDP vuole JPEG/TIFF 2560px)")
		return
	}
	b := loadBook()
	if b == nil {
		jsonErr(w, 400, "Nessun libro aperto")
		return
	}
	vDir := getVaultDir()
	if vDir == "" {
		jsonErr(w, 400, "Nessun libro aperto")
		return
	}
	images := filepath.Join(vDir, "images")
	if err := os.MkdirAll(images, 0o755); err != nil {
		jsonErr(w, 500, "Impossibile creare images/: "+err.Error())
		return
	}
	// Se lo stesso file esiste gia' in images/, riutilizzalo (niente duplicati).
	srcCover := filepath.Join(coverDir(), name)
	dst := filepath.Join(images, name)
	reuse := false
	if same, _ := sameFileContent(srcCover, dst); same {
		reuse = true
	} else if ext := filepath.Ext(name); ext != "" {
		base := strings.TrimSuffix(name, ext)
		for i := 2; fileExists(dst); i++ {
			dst = filepath.Join(images, fmt.Sprintf("%s-%d%s", base, i, ext))
		}
	}
	if !reuse {
		if err := copyFile(srcCover, dst); err != nil {
			jsonErr(w, 500, "Copia in images/ fallita: "+err.Error())
			return
		}
	}
	imgName := filepath.Base(dst)
	imgRef := "images/" + imgName
	// Capitolo 00-copertina: se esiste gia' con contenuto personalizzato,
	// aggiorna solo il riferimento all'immagine invece di sovrascriverlo.
	coverFile := "00-copertina.md"
	coverPath := filepath.Join(vDir, coverFile)
	if data, err := os.ReadFile(coverPath); err == nil {
		if updated := updateCoverImageRef(string(data), imgRef); updated != "" {
			if err := atomicWriteFile(coverPath, []byte(updated), 0o644); err != nil {
				jsonErr(w, 500, "Aggiornamento 00-copertina.md fallito: "+err.Error())
				return
			}
		}
	} else {
		id, _ := newUUID()
		md := fmt.Sprintf("---\nid: %s\ntitle: Copertina\n---\n\n![](%s)\n", id, imgRef)
		if err := atomicWriteFile(coverPath, []byte(md), 0o644); err != nil {
			jsonErr(w, 500, "Creazione 00-copertina.md fallita: "+err.Error())
			return
		}
	}
	found := false
	for _, c := range b.Chapters {
		if c.File == coverFile {
			found = true
			break
		}
	}
	if !found {
		id, _ := newUUID()
		b.Chapters = append([]Chapter{{File: coverFile, ID: id, Title: "Copertina"}}, b.Chapters...)
	}
	if err := writeBookYAML(b); err != nil {
		jsonErr(w, 500, "Aggiornamento book.yaml fallito: "+err.Error())
		return
	}
	writeJSON(w, map[string]any{"ok": true, "book": b})
}

// updateCoverImageRef sostituisce il primo riferimento immagine (markdown o
// <img>) con imgRef; se non ce n'e' uno, lo inserisce dopo il frontmatter.
// Restituisce "" se il riferimento e' gia' quello giusto (niente da fare).
func updateCoverImageRef(md, imgRef string) string {
	if strings.Contains(md, "]("+imgRef+")") {
		return ""
	}
	mdImgRe := regexp.MustCompile("!\\[[^\\]]*\\]\\(([^)\\s]+)[^)]*\\)")
	if loc := mdImgRe.FindStringIndex(md); loc != nil {
		return md[:loc[0]] + "![](" + imgRef + ")" + md[loc[1]:]
	}
	htmlImgRe := regexp.MustCompile("(?i)(<img\\s+[^>]*src=[\"'])([^\"'\\s]+)([\"'])")
	if loc := htmlImgRe.FindStringSubmatchIndex(md); loc != nil && len(loc) >= 8 {
		return md[:loc[4]] + imgRef + md[loc[5]:]
	}
	if stripped, rest, ok := splitFrontmatter(md); ok {
		sep := "\n"
		if strings.HasPrefix(rest, "\r\n") {
			sep = "\r\n"
			rest = rest[2:]
		} else {
			rest = strings.TrimPrefix(rest, "\n")
		}
		return stripped + sep + "![](" + imgRef + ")" + sep + rest
	}
	return "![](" + imgRef + ")\n\n" + md
}

// apiOpenCover apre il file di copertina con l'applicazione predefinita.
func apiOpenCover(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name string `json:"name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonErr(w, 400, "Richiesta non valida")
		return
	}
	name := filepath.Base(strings.TrimSpace(req.Name))
	path := filepath.Join(coverDir(), name)
	if !fileExists(path) {
		jsonErr(w, 404, "File inesistente")
		return
	}
	if err := openPath(path); err != nil {
		jsonErr(w, 500, "Impossibile aprire il file")
		return
	}
	writeJSON(w, map[string]bool{"ok": true})
}
