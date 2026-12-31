package main

import (
	"bytes"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// --- Importazione immagini Markdown ---------------------------------------
// Un riferimento locale e' accettato solo se il file risolto (symlink
// inclusi) resta dentro la cartella sorgente, ha un'estensione immagine nota
// e la firma del contenuto coerente. I riferimenti rifiutati restano
// invariati: nessun file esterno viene copiato nel progetto.

// markdownImageExtOK: estensioni immagine ammesse per l'importazione.
func markdownImageExtOK(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".svg":
		return true
	}
	return false
}

// pathWithinDir dice se target (gia' risolto) sta dentro dir (gia' risolta).
func pathWithinDir(dir, target string) bool {
	rel, err := filepath.Rel(dir, target)
	if err != nil {
		return false
	}
	return rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)))
}

// markdownImageContentOK verifica la firma del contenuto: magic bytes (via
// http.DetectContentType, con controllo esplicito RIFF/WEBP che la libreria
// non rileva) per i raster, testo con "<svg" per gli SVG.
func markdownImageContentOK(path string) bool {
	ext := strings.ToLower(filepath.Ext(path))
	if ext == ".svg" {
		data, err := os.ReadFile(path)
		if err != nil {
			return false
		}
		if len(data) > 65536 {
			data = data[:65536]
		}
		return bytes.Contains(bytes.ToLower(data), []byte("<svg"))
	}
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer func() { _ = f.Close() }()
	header := make([]byte, 512)
	n, _ := f.Read(header)
	header = header[:n]
	if ext == ".webp" {
		return n >= 12 && string(header[0:4]) == "RIFF" && string(header[8:12]) == "WEBP"
	}
	ct := http.DetectContentType(header)
	switch ext {
	case ".png":
		return ct == "image/png"
	case ".jpg", ".jpeg":
		return ct == "image/jpeg"
	case ".gif":
		return ct == "image/gif"
	}
	return false
}

// copyMarkdownImageUnique copia srcPath in destImages con nome baseName. Se
// un file con quel nome esiste gia' con contenuto diverso, ne sceglie uno
// univoco (nome-2.ext, nome-3.ext, ...) e restituisce il nome usato; se il
// contenuto e' identico riusa il nome esistente.
func copyMarkdownImageUnique(srcPath, baseName, destImages string) string {
	data, err := os.ReadFile(srcPath)
	if err != nil {
		return ""
	}
	ext := filepath.Ext(baseName)
	stem := strings.TrimSuffix(baseName, ext)
	name := baseName
	for i := 2; ; i++ {
		dst := filepath.Join(destImages, name)
		existing, err := os.ReadFile(dst)
		if err != nil {
			if !os.IsNotExist(err) {
				return ""
			}
			if werr := os.WriteFile(dst, data, 0o644); werr != nil {
				return ""
			}
			return name
		}
		if bytes.Equal(existing, data) {
			return name
		}
		name = fmt.Sprintf("%s-%d%s", stem, i, ext)
	}
}

func resolveAndCopyMarkdownImages(rawContent, parentDir, destDir string) string {
	destImages := filepath.Join(destDir, "images")
	_ = os.MkdirAll(destImages, 0o755)

	realParent, err := filepath.EvalSymlinks(parentDir)
	if err != nil {
		return rawContent
	}

	// Copia preliminare di images/ gia' filtrata: solo file dentro la
	// sorgente, con estensione e firma valide (niente symlink in uscita).
	srcImages := filepath.Join(parentDir, "images")
	if realSrcImages, err := filepath.EvalSymlinks(srcImages); err == nil && pathWithinDir(realParent, realSrcImages) {
		if entries, err := os.ReadDir(srcImages); err == nil {
			for _, e := range entries {
				if e.IsDir() || !markdownImageExtOK(e.Name()) {
					continue
				}
				real, err := filepath.EvalSymlinks(filepath.Join(srcImages, e.Name()))
				if err != nil || !pathWithinDir(realParent, real) {
					continue
				}
				if !markdownImageContentOK(real) {
					continue
				}
				_ = copyMarkdownImageUnique(real, e.Name(), destImages)
			}
		}
	}

	locateLocalImage := func(ref string) (string, string) {
		cleanRef := strings.TrimSpace(ref)
		if cleanRef == "" || isExternalURL(cleanRef) || strings.HasPrefix(cleanRef, "#") {
			return "", ""
		}
		cleanRef = strings.Split(strings.Split(cleanRef, "?")[0], "#")[0]
		baseName := filepath.Base(cleanRef)
		if baseName == "." || baseName == "/" || !markdownImageExtOK(baseName) {
			return "", baseName
		}
		candidates := []string{
			filepath.Join(parentDir, cleanRef),
			filepath.Join(parentDir, filepath.Clean(cleanRef)),
			filepath.Join(parentDir, "images", baseName),
			filepath.Join(parentDir, baseName),
		}
		for _, cand := range candidates {
			st, err := os.Stat(cand)
			if err != nil || st.IsDir() {
				continue
			}
			real, err := filepath.EvalSymlinks(cand)
			if err != nil || !pathWithinDir(realParent, real) {
				continue
			}
			if !markdownImageContentOK(real) {
				continue
			}
			return real, baseName
		}
		return "", baseName
	}

	mdImgRe := regexp.MustCompile(`!\[([^\]]*)\]\(([^)\s]+)([^)]*)\)`)
	content := mdImgRe.ReplaceAllStringFunc(rawContent, func(m string) string {
		sub := mdImgRe.FindStringSubmatch(m)
		if len(sub) < 4 {
			return m
		}
		alt := sub[1]
		ref := sub[2]
		extra := sub[3]
		srcPath, baseName := locateLocalImage(ref)
		if srcPath != "" {
			if destName := copyMarkdownImageUnique(srcPath, baseName, destImages); destName != "" {
				return fmt.Sprintf("![%s](images/%s%s)", alt, destName, extra)
			}
		}
		return m
	})

	htmlImgRe := regexp.MustCompile(`(?i)(<img\s+[^>]*src=["'])([^"'\s]+)(["'][^>]*>)`)
	content = htmlImgRe.ReplaceAllStringFunc(content, func(m string) string {
		sub := htmlImgRe.FindStringSubmatch(m)
		if len(sub) < 4 {
			return m
		}
		prefix := sub[1]
		ref := sub[2]
		suffix := sub[3]
		srcPath, baseName := locateLocalImage(ref)
		if srcPath != "" {
			if destName := copyMarkdownImageUnique(srcPath, baseName, destImages); destName != "" {
				return prefix + "images/" + destName + suffix
			}
		}
		return m
	})

	return content
}

func importMarkdownVault(src string) (*Book, error) {
	parentDir := filepath.Dir(src)
	// Se la cartella è già un libro, aprilo con i suoi metadati. Un book.yaml
	// invalido va rifiutato: non deve essere rigenerato/sovrascritto.
	if _, err := os.Stat(filepath.Join(parentDir, "book.yaml")); err == nil {
		b, perr := parseBookYAML(filepath.Join(parentDir, "book.yaml"))
		if perr != nil {
			return nil, fmt.Errorf("book.yaml esiste ma non è valido; nessuna modifica effettuata: %w", perr)
		}
		setVault(parentDir)
		populateChapterStats(b, parentDir)
		return b, nil
	} else if !os.IsNotExist(err) {
		return nil, fmt.Errorf("impossibile verificare book.yaml: %w", err)
	}

	// Se la cartella del file contiene più capitoli markdown (o è la cartella del libro),
	// apri l'intera cartella con tutti i capitoli anziché isolare il singolo file selezionato.
	if !isSpecialUserDir(parentDir) {
		if auto := autoInitVaultFromMarkdown(parentDir); auto != nil && len(auto.Chapters) > 1 {
			setVault(parentDir)
			populateChapterStats(auto, parentDir)
			return auto, nil
		}
	}

	data, err := os.ReadFile(src)
	if err != nil {
		return nil, fmt.Errorf("lettura file markdown fallita: %w", err)
	}

	raw := string(data)
	lines := strings.Split(raw, "\n")
	var frontmatterTitle, frontmatterAuthor string

	bodyStartLine := 0
	if len(lines) > 0 && strings.TrimSpace(lines[0]) == "---" {
		inFM := true
		for idx := 1; idx < len(lines); idx++ {
			line := strings.TrimSpace(lines[idx])
			if line == "---" {
				inFM = false
				bodyStartLine = idx + 1
				break
			}
			if k, v, ok := cutKV(line); ok {
				v = strings.Trim(v, `"'`)
				if k == "title" && frontmatterTitle == "" {
					frontmatterTitle = v
				} else if k == "author" && frontmatterAuthor == "" {
					frontmatterAuthor = v
				}
			}
		}
		if inFM {
			bodyStartLine = 0
		}
	}

	base := strings.TrimSuffix(filepath.Base(src), filepath.Ext(src))
	title := frontmatterTitle
	if title == "" {
		title = strings.ReplaceAll(base, "-", " ")
		title = strings.ReplaceAll(title, "_", " ")
		title = strings.TrimSpace(title)
		if len(title) > 0 {
			title = capitalizeFirst(title)
		}
	}

	name := slugify(base)
	if name == "" {
		name = "libro"
	}
	dest := filepath.Join(filepath.Dir(src), name+"-md")
	for i := 2; fileExists(dest); i++ {
		dest = filepath.Join(filepath.Dir(src), fmt.Sprintf("%s-md-%d", name, i))
	}
	if err := os.MkdirAll(dest, 0o755); err != nil {
		return nil, err
	}
	_ = os.MkdirAll(filepath.Join(dest, "cover"), 0o755)
	_ = os.MkdirAll(filepath.Join(dest, "images"), 0o755)
	if srcCover := filepath.Join(parentDir, "cover"); fileExists(srcCover) {
		copyDirFiles(srcCover, filepath.Join(dest, "cover"))
	}
	raw = resolveAndCopyMarkdownImages(raw, parentDir, dest)
	lines = strings.Split(raw, "\n")

	type chData struct {
		title string
		lines []string
	}
	var chapters []chData
	currentCh := chData{title: "", lines: []string{}}

	hasNonEmptyLines := func(ls []string) bool {
		for _, l := range ls {
			if strings.TrimSpace(l) != "" {
				return true
			}
		}
		return false
	}

	for i := bodyStartLine; i < len(lines); i++ {
		line := lines[i]
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "# ") {
			chTitle := strings.TrimSpace(strings.TrimPrefix(trimmed, "# "))
			if hasNonEmptyLines(currentCh.lines) || currentCh.title != "" {
				chapters = append(chapters, currentCh)
			}
			currentCh = chData{title: chTitle, lines: []string{}}
			continue
		}
		if currentCh.title == "" && len(currentCh.lines) == 0 && trimmed == "" {
			continue
		}
		currentCh.lines = append(currentCh.lines, line)
	}
	if hasNonEmptyLines(currentCh.lines) || currentCh.title != "" {
		chapters = append(chapters, currentCh)
	}
	if len(chapters) == 0 {
		chapters = append(chapters, chData{title: title, lines: lines[bodyStartLine:]})
	}

	bookUUID, _ := newUUID()
	book := &Book{
		Title:      title,
		Author:     frontmatterAuthor,
		Language:   "it",
		Style:      "classico",
		Opening:    "drop-cap",
		SceneBreak: "asterischi",
		UUID:       bookUUID,
	}

	for i, c := range chapters {
		t := c.title
		if t == "" {
			t = fmt.Sprintf("Capitolo %d", i+1)
		}
		file := fmt.Sprintf("%02d-%s.md", i+1, slugify(t))
		id, _ := newUUID()
		body := strings.Join(c.lines, "\n")
		md := fmt.Sprintf("---\nid: %s\ntitle: %s\n---\n\n%s", id, yamlScalar(t), strings.TrimSpace(body))
		if err := os.WriteFile(filepath.Join(dest, file), []byte(md), 0o644); err != nil {
			return nil, err
		}
		book.Chapters = append(book.Chapters, Chapter{File: file, ID: id, Title: t, Type: "chapter"})
	}

	setVault(dest)
	if err := writeBookYAML(book); err != nil {
		return nil, err
	}
	return loadBook(), nil
}
