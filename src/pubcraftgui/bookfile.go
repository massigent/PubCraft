package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"unicode"
)

// ---------------------------------------------------------------- book.yaml

func bookYAMLPath() string {
	vDir := getVaultDir()
	if vDir == "" {
		return ""
	}
	return filepath.Join(vDir, "book.yaml")
}

func cleanYAMLVal(s string) string {
	v := strings.TrimSpace(s)
	if len(v) >= 2 {
		if (v[0] == '"' && v[len(v)-1] == '"') || (v[0] == '\'' && v[len(v)-1] == '\'') {
			if v[0] == '"' {
				if decoded, err := strconv.Unquote(v); err == nil {
					return decoded
				}
			}
			v = strings.ReplaceAll(v[1:len(v)-1], "''", "'")
		}
	}
	return v
}

// capitalizeFirst rende maiuscola la prima runa senza spezzare i caratteri
// multibyte (l'indicizzazione per byte [:1]/[1:] corrompe titoli come "èra ...").
func capitalizeFirst(s string) string {
	if s == "" {
		return s
	}
	runes := []rune(s)
	runes[0] = unicode.ToUpper(runes[0])
	return string(runes)
}

func isKnownField(k string) bool {
	switch k {
	case "title", "author", "language", "style", "opening", "font", "scenebreak", "trim", "pages", "bleed", "chapterstart", "runningheads", "frontmatternumbers", "uuid", "cover", "chapters", "toc":
		return true
	default:
		return false
	}
}

// parseBookYAML legge il file book.yaml preservando eventuali campi extra.
func parseBookYAML(path string) (*Book, error) {
	if path == "" {
		return nil, errors.New("nessun percorso specificato")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	b, err := decodeBookYAML(data)
	if err != nil {
		return nil, fmt.Errorf("metadati non validi in %s: %w", path, err)
	}
	// Resolve metadata in the same order as the CLI before persisting inferred types.
	for i := range b.Chapters {
		ch := &b.Chapters[i]
		var fmTitle, fmType string
		var fmTitleSet bool
		if ch.Title == "" || ch.Type == "" {
			if p, err := containedFile(filepath.Dir(path), ch.File, true); err == nil {
				if data, err := os.ReadFile(p); err == nil {
					if head, _, ok := splitFrontmatter(stripBOM(string(data))); ok {
						for _, line := range strings.Split(head, "\n")[1:] {
							// Come load_vault in C: le chiavi sono riconosciute solo
							// all'inizio della riga e senza spazi prima di ':'.
							switch {
							case strings.HasPrefix(line, "title:"):
								fmTitle, _ = frontmatterScalar(line[len("title:"):])
								fmTitleSet = true
							case strings.HasPrefix(line, "type:"):
								fmType, _ = frontmatterScalar(line[len("type:"):])
							}
						}
					}
				}
			}
		}
		if ch.Title == "" {
			ch.Title = fmTitle
			if ch.Title == "" && !fmTitleSet {
				ext := filepath.Ext(ch.File)
				ch.Title = strings.TrimSuffix(ch.File, ext)
			}
		}
		if ch.Type == "" {
			ch.Type = fmType
			if ch.Type == "" {
				ch.Type = inferChapterType(ch.File, ch.Title)
			}
		}
	}
	// Tipi espliciti non riconosciuti: avvisa senza toccare i contenuti.
	b.Warnings = append(b.Warnings, unknownBookTypeWarnings(b)...)
	reportBookWarnings(path, b)
	return b, nil
}

// parseChapterWordsAndSummary estrae il conteggio parole dal corpo Markdown,
// l'eventuale sinossi/promemoria (campo summary o synopsis) e lo stato del capitolo (campo status o stato).
func parseChapterWordsAndSummary(data []byte) (int, string, string) {
	s := stripBOM(string(data))
	body := s
	var summary string
	var status string

	if head, rest, ok := splitFrontmatter(s); ok {
		body = rest
		lines := strings.Split(head, "\n")
		// lines[0] e lines[len-1] sono le recinzioni "---"
		for _, line := range lines[1:] {
			line = strings.TrimSpace(line)
			if line == "---" {
				break
			}
			low := strings.ToLower(line)
			if strings.HasPrefix(low, "summary:") {
				val := strings.TrimSpace(line[len("summary:"):])
				val = strings.Trim(val, `"\'`)
				summary = val
			} else if strings.HasPrefix(low, "synopsis:") {
				val := strings.TrimSpace(line[len("synopsis:"):])
				val = strings.Trim(val, `"\'`)
				summary = val
			} else if strings.HasPrefix(low, "status:") || strings.HasPrefix(low, "stato:") {
				colonIdx := strings.Index(line, ":")
				if colonIdx != -1 {
					val := strings.TrimSpace(line[colonIdx+1:])
					val = strings.ToLower(strings.Trim(val, `"\' `))
					status = val
				}
			}
		}
	}

	words := len(strings.Fields(body))
	return words, summary, status
}

// populateChapterStats revalidates each chapter's containment and metadata,
// reading/parsing only changed or expired entries, then sums the book's words.
func populateChapterStats(b *Book, vDir string) {
	if b == nil || vDir == "" {
		return
	}
	total := 0
	for i := range b.Chapters {
		p, ferr := containedFile(vDir, b.Chapters[i].File, true)
		var stats chapterStats
		var err error
		if ferr == nil {
			stats, err = chapterStatsMemo.load(p)
		} else {
			err = ferr
		}
		if err != nil {
			b.Chapters[i].Words = 0
			b.Chapters[i].Summary = ""
			b.Chapters[i].Status = ""
			b.Chapters[i].Missing = !chapterFileExists(vDir, b.Chapters[i].File)
			continue
		}
		b.Chapters[i].Missing = false
		b.Chapters[i].Words = stats.words
		b.Chapters[i].Summary = stats.summary
		b.Chapters[i].Status = stats.status
		total += stats.words
	}
	b.TotalWords = total
}

func writeBookYAML(b *Book) error {
	return writeBookYAMLAt(bookYAMLPath(), b)
}

// bookWriteMu serializza tutte le scritture di book.yaml (azioni utente e
// riconciliazione automatica con la cartella) per non perdere aggiornamenti.
var bookWriteMu sync.Mutex

func writeBookYAMLAt(p string, b *Book) error {
	bookWriteMu.Lock()
	defer bookWriteMu.Unlock()
	return writeBookYAMLAtLocked(p, b)
}

func writeBookYAMLAtLocked(p string, b *Book) error {
	if p == "" {
		return errors.New("nessun vault aperto")
	}
	if strings.TrimSpace(b.UUID) == "" {
		if id, err := newUUID(); err == nil {
			b.UUID = id
		}
	}
	var header strings.Builder
	existingRaw := make(map[string]string)
	if orig, err := os.ReadFile(p); err == nil {
		if previous, err := decodeBookYAML(orig); err == nil {
			existingRaw = previous.extraRaw
		}
		for _, line := range strings.Split(string(orig), "\n") {
			t := strings.TrimSpace(line)
			if strings.HasPrefix(t, "#") {
				header.WriteString(line + "\n")
			} else if t == "chapters:" {
				break
			}
		}
	}
	var s strings.Builder
	s.WriteString(header.String())
	if b.Title != "" {
		fmt.Fprintf(&s, "title: %s\n", yamlScalar(b.Title))
	}
	if b.Author != "" {
		fmt.Fprintf(&s, "author: %s\n", yamlScalar(b.Author))
	}
	if b.Language == "" {
		b.Language = "it"
	}
	fmt.Fprintf(&s, "language: %s\n", b.Language)
	if b.Style != "" {
		fmt.Fprintf(&s, "style: %s\n", b.Style)
	}
	if b.Opening != "" {
		fmt.Fprintf(&s, "opening: %s\n", b.Opening)
	}
	if b.Font != "" {
		fmt.Fprintf(&s, "font: %s\n", b.Font)
	}
	if b.SceneBreak != "" {
		fmt.Fprintf(&s, "scenebreak: %s\n", b.SceneBreak)
	}
	if b.Trim != "" {
		fmt.Fprintf(&s, "trim: %s\n", b.Trim)
	}
	if b.Pages > 0 {
		fmt.Fprintf(&s, "pages: %d\n", b.Pages)
	}
	if b.Bleed {
		fmt.Fprintf(&s, "bleed: true\n")
	}
	if b.ChapterStart != "" {
		fmt.Fprintf(&s, "chapterstart: %s\n", b.ChapterStart)
	}
	if b.RunningHeads {
		fmt.Fprint(&s, "runningheads: true\n")
	}
	if b.FrontMatterNumbers != "" {
		fmt.Fprintf(&s, "frontmatternumbers: %s\n", b.FrontMatterNumbers)
	}
	if b.UUID != "" {
		fmt.Fprintf(&s, "uuid: %s\n", yamlScalar(b.UUID))
	}
	if b.Cover != "" {
		fmt.Fprintf(&s, "cover: %s\n", yamlScalar(b.Cover))
	}
	if b.TOC != nil && (b.TOC.Subheads != nil || b.TOC.PageNumbers != nil) {
		s.WriteString("toc:\n")
		if b.TOC.Subheads != nil {
			fmt.Fprintf(&s, "  subheads: %t\n", *b.TOC.Subheads)
		}
		if b.TOC.PageNumbers != nil {
			fmt.Fprintf(&s, "  pagenumbers: %t\n", *b.TOC.PageNumbers)
		}
	}
	// Scrivi campi extra unificati e ordinati determinisicamente, senza duplicati.
	// I valori già letti dal file vengono riemessi alla lettera (extraRaw);
	// quelli nuovi/creati a mano passano per yamlScalar.
	mergedRaw := make(map[string]string)
	for k, v := range existingRaw {
		if !isKnownField(k) {
			mergedRaw[k] = v
		}
	}
	if b.ExtraFields != nil {
		for k, v := range b.ExtraFields {
			if !isKnownField(k) {
				if raw, ok := b.extraRaw[k]; ok {
					mergedRaw[k] = raw
				} else {
					mergedRaw[k] = yamlScalar(v)
				}
			}
		}
	}
	var extraKeys []string
	for k := range mergedRaw {
		extraKeys = append(extraKeys, k)
	}
	sort.Strings(extraKeys)
	for _, k := range extraKeys {
		fmt.Fprintf(&s, "%s: %s\n", yamlScalar(k), mergedRaw[k])
	}
	s.WriteString("chapters:\n")
	for _, c := range b.Chapters {
		fmt.Fprintf(&s, "- file: %s\n", yamlScalar(c.File))
		if c.ID != "" {
			fmt.Fprintf(&s, "  id: %s\n", yamlScalar(c.ID))
		}
		fmt.Fprintf(&s, "  title: %s\n", yamlScalar(c.Title))
		if c.Type != "" {
			fmt.Fprintf(&s, "  type: %s\n", yamlScalar(c.Type))
		}
		s.WriteString(c.extra)
	}
	return atomicWriteFile(p, []byte(s.String()), 0o644)
}

func cutKV(s string) (string, string, bool) {
	k, v, ok := cutKVRaw(s)
	if !ok {
		return "", "", false
	}
	return k, cleanYAMLVal(v), true
}

// cutKVRaw splits only at the first colon without decoding the value.
func cutKVRaw(s string) (string, string, bool) {
	i := strings.Index(s, ":")
	if i < 0 {
		return "", "", false
	}
	k := strings.TrimSpace(s[:i])
	if k == "" {
		return "", "", false
	}
	return k, strings.TrimSpace(s[i+1:]), true
}

func extractMarkdownTitle(path, fallbackFileName string) string {
	data, err := os.ReadFile(path)
	if err == nil {
		s := stripBOM(string(data))
		// Solo il frontmatter a inizio documento conta: le righe "---" nel
		// corpo (separatori orizzontali) non devono cambiare stato.
		if head, _, ok := splitFrontmatter(s); ok {
			for _, l := range strings.Split(head, "\n")[1:] {
				l = strings.TrimSpace(l)
				if l == "---" {
					break
				}
				if k, v, ok := cutKV(l); ok && k == "title" {
					v = strings.Trim(v, `"'`)
					if v != "" {
						return v
					}
				}
			}
		} else {
			for _, l := range strings.Split(s, "\n") {
				l = strings.TrimSpace(l)
				if strings.HasPrefix(l, "# ") {
					t := strings.TrimSpace(strings.TrimPrefix(l, "# "))
					if t != "" {
						return t
					}
				}
			}
		}
	}
	base := strings.TrimSuffix(fallbackFileName, filepath.Ext(fallbackFileName))
	base = strings.ReplaceAll(base, "-", " ")
	base = strings.ReplaceAll(base, "_", " ")
	base = strings.TrimSpace(base)
	if len(base) > 0 {
		base = capitalizeFirst(base)
	}
	return base
}

func isDigit(c byte) bool {
	return c >= '0' && c <= '9'
}

func naturalLess(s1, s2 string) bool {
	i, j := 0, 0
	for i < len(s1) && j < len(s2) {
		c1, c2 := s1[i], s2[j]
		if isDigit(c1) && isDigit(c2) {
			start1, start2 := i, j
			for i < len(s1) && isDigit(s1[i]) {
				i++
			}
			for j < len(s2) && isDigit(s2[j]) {
				j++
			}
			num1 := s1[start1:i]
			num2 := s2[start2:j]
			trim1 := strings.TrimLeft(num1, "0")
			trim2 := strings.TrimLeft(num2, "0")
			if len(trim1) != len(trim2) {
				return len(trim1) < len(trim2)
			}
			if trim1 != trim2 {
				return trim1 < trim2
			}
			if len(num1) != len(num2) {
				return len(num1) < len(num2)
			}
			continue
		}
		lower1 := unicode.ToLower(rune(c1))
		lower2 := unicode.ToLower(rune(c2))
		if lower1 != lower2 {
			return lower1 < lower2
		}
		i++
		j++
	}
	return len(s1) < len(s2)
}

func sortNatural(list []string) {
	sort.Slice(list, func(i, j int) bool {
		return naturalLess(list[i], list[j])
	})
}

func autoInitVaultFromMarkdown(dir string) *Book {
	// L'auto-inizializzazione è ammessa solo se book.yaml manca davvero.
	// Un file esistente (anche invalido) e un errore di permessi/lettura non
	// devono mai essere interpretati come "cartella nuova".
	if _, err := os.Stat(filepath.Join(dir, "book.yaml")); err == nil || !os.IsNotExist(err) {
		return nil
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var mdFiles []string
	hasOtherThanReadme := false
	for _, e := range entries {
		if e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		ext := strings.ToLower(filepath.Ext(e.Name()))
		if ext == ".md" || ext == ".markdown" {
			mdFiles = append(mdFiles, e.Name())
			base := strings.ToLower(strings.TrimSuffix(e.Name(), filepath.Ext(e.Name())))
			if base != "readme" {
				hasOtherThanReadme = true
			}
		}
	}
	if len(mdFiles) == 0 {
		return nil
	}
	if hasOtherThanReadme {
		filtered := make([]string, 0, len(mdFiles))
		for _, f := range mdFiles {
			base := strings.ToLower(strings.TrimSuffix(f, filepath.Ext(f)))
			if base != "readme" {
				filtered = append(filtered, f)
			}
		}
		mdFiles = filtered
	}
	sortNatural(mdFiles)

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

	bookUUID, _ := newUUID()
	var chapters []Chapter
	for _, fn := range mdFiles {
		chapters = append(chapters, chapterFromMarkdownFile(dir, fn))
	}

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
	_ = os.MkdirAll(filepath.Join(dir, "cover"), 0o755)
	_ = os.MkdirAll(filepath.Join(dir, "images"), 0o755)
	// Ricontrolla l'assenza subito prima della scrittura: se nel frattempo il
	// file è comparso, non lo sovrascriviamo.
	if _, statErr := os.Stat(filepath.Join(dir, "book.yaml")); statErr == nil || !os.IsNotExist(statErr) {
		return nil
	}
	if err := writeBookYAMLAt(filepath.Join(dir, "book.yaml"), bk); err != nil {
		return nil
	}
	return bk
}

// extractMarkdownID legge il campo id del front-matter di un capitolo. Serve a
// riconoscere un file rinominato fuori da PubCraft senza perdere la posizione.
func extractMarkdownID(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	s := stripBOM(string(data))
	head, _, ok := splitFrontmatter(s)
	if !ok {
		return ""
	}
	for _, l := range strings.Split(head, "\n")[1:] {
		l = strings.TrimSpace(l)
		if l == "---" {
			break
		}
		if k, v, ok := cutKV(l); ok && k == "id" {
			return strings.Trim(v, `"'`)
		}
	}
	return ""
}

func chapterFileExists(vDir, name string) bool {
	p, err := containedFile(vDir, name, true)
	if err != nil {
		return false
	}
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}

// vaultChapterFiles elenca i .md di primo livello che possono essere capitoli:
// esclude i file riservati (book.md), i nascosti, le sottocartelle (.cestina,
// images, ...) e il README quando ci sono altri capitoli.
func vaultChapterFiles(vDir string) []string {
	entries, err := os.ReadDir(vDir)
	if err != nil {
		return nil
	}
	var files []string
	hasOther := false
	for _, e := range entries {
		if e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		if !isMarkdownFile(e.Name()) || reservedFiles[strings.ToLower(e.Name())] {
			continue
		}
		files = append(files, e.Name())
		base := strings.ToLower(strings.TrimSuffix(e.Name(), filepath.Ext(e.Name())))
		if base != "readme" {
			hasOther = true
		}
	}
	if hasOther {
		filtered := make([]string, 0, len(files))
		for _, f := range files {
			base := strings.ToLower(strings.TrimSuffix(f, filepath.Ext(f)))
			if base != "readme" {
				filtered = append(filtered, f)
			}
		}
		files = filtered
	}
	sortNatural(files)
	return files
}

// reconcileVaultChapters allinea l'elenco capitoli di book.yaml con i file
// realmente presenti nella cartella, senza mai eliminare voci:
//   - un file nuovo il cui id front-matter corrisponde a un capitolo il cui
//     file non esiste più viene trattato come una rinomina (stessa posizione,
//     stesso id, stesso titolo se assente);
//   - gli altri file nuovi vengono accodati in fondo, in ordine naturale;
//   - i capitoli con file mancante restano in elenco e vengono marcati come
//     tali (nessun dato perso: l'autore decide se rimuovere la voce).
//
// Restituisce true se l'elenco è cambiato e va riscritto book.yaml.
func reconcileVaultChapters(b *Book, vDir string) bool {
	if b == nil || vDir == "" {
		return false
	}
	diskFiles := vaultChapterFiles(vDir)
	if len(diskFiles) == 0 {
		return false
	}
	known := make(map[string]bool, len(b.Chapters))
	for _, c := range b.Chapters {
		known[c.File] = true
	}

	changed := false

	// 1) Rinomine riconosciute tramite id del front-matter.
	for _, f := range diskFiles {
		if known[f] {
			continue
		}
		id := extractMarkdownID(filepath.Join(vDir, f))
		if id == "" {
			continue
		}
		for i := range b.Chapters {
			c := &b.Chapters[i]
			if known[f] || c.ID != id || c.File == f {
				continue
			}
			if chapterFileExists(vDir, c.File) {
				continue // id duplicato, ma il file originale è ancora al suo posto
			}
			c.File = f
			if title := extractMarkdownTitle(filepath.Join(vDir, f), f); title != "" {
				c.Title = title
			}
			known[f] = true
			changed = true
			break
		}
	}

	// 2) File nuovi: accodati in fondo, in ordine naturale.
	for _, f := range diskFiles {
		if known[f] {
			continue
		}
		ch := chapterFromMarkdownFile(vDir, f)
		if id := extractMarkdownID(filepath.Join(vDir, f)); id != "" {
			ch.ID = id
		}
		b.Chapters = append(b.Chapters, ch)
		known[f] = true
		changed = true
	}

	return changed
}

func loadBook() *Book {
	vDir := getVaultDir()
	if vDir == "" {
		return nil
	}
	p := bookYAMLPath()
	if p == "" {
		return nil
	}
	b, err := parseBookYAML(p)
	if err == nil && b != nil {
		// Riconciliazione con la cartella: i .md aggiunti o rinominati fuori da
		// PubCraft entrano nell'elenco capitoli (i mancanti vengono solo marcati).
		if reconcileVaultChapters(b, vDir) {
			if werr := writeBookYAMLAt(p, b); werr != nil {
				fmt.Fprintf(os.Stderr, "book.yaml non aggiornato dopo la sincronizzazione: %v\n", werr)
			}
		}
		populateChapterStats(b, vDir)
		return b
	}
	// book.yaml esiste ma non è valido: non rigenerarlo mai (perdita di
	// metadati). L'auto-inizializzazione scatta solo se il file manca.
	if err != nil && !os.IsNotExist(err) {
		return nil
	}
	if auto := autoInitVaultFromMarkdown(vDir); auto != nil {
		populateChapterStats(auto, vDir)
		return auto
	}
	return nil
}

// deriveChapterType mantiene la stessa inferenza usata da autoInit/import.
func deriveChapterType(fileName string) string {
	lower := strings.ToLower(fileName)
	switch {
	case strings.Contains(lower, "dedic"):
		return "dedication"
	case strings.Contains(lower, "epigr"):
		return "epigraph"
	case strings.Contains(lower, "pref"), strings.Contains(lower, "prolog"), strings.Contains(lower, "intro"):
		return "prologue"
	case strings.Contains(lower, "epilog"), strings.Contains(lower, "conclus"):
		return "epilogue"
	case strings.Contains(lower, "ringraz"), strings.Contains(lower, "acknowledg"):
		return "acknowledgments"
	case strings.Contains(lower, "autore"), strings.Contains(lower, "author"):
		return "about-author"
	}
	return "chapter"
}

// chapterFromMarkdownFile costruisce una voce capitolo nuova (ID canonical).
func chapterFromMarkdownFile(dir, fileName string) Chapter {
	chUUID, _ := newUUID()
	return Chapter{
		File:  fileName,
		Title: extractMarkdownTitle(filepath.Join(dir, fileName), fileName),
		ID:    chUUID,
		Type:  deriveChapterType(fileName),
	}
}

func loadBookOrNull() *Book {
	if getVaultDir() == "" {
		return nil
	}
	return loadBook()
}

func isMarkdownFile(name string) bool {
	ext := strings.ToLower(filepath.Ext(name))
	return ext == ".md" || ext == ".markdown"
}

// splitFrontmatter divide "---...---" iniziale dal corpo. Riconosce solo il
// frontmatter a inizio documento (le righe --- nel corpo non contano).
func splitFrontmatter(s string) (head, body string, ok bool) {
	rest := s
	if strings.HasPrefix(rest, "\xef\xbb\xbf") {
		rest = rest[3:]
	}
	var inner string
	if strings.HasPrefix(rest, "---\r\n") {
		inner = rest[len("---\r\n"):]
	} else if strings.HasPrefix(rest, "---\n") {
		inner = rest[len("---\n"):]
	} else {
		return "", "", false
	}
	idx := strings.Index(inner, "\n---")
	if idx == -1 {
		return "", "", false
	}
	end := idx + len("\n---")
	return rest[:len(rest)-len(inner)+end], inner[end:], true
}

// stripBOM rimuove l'eventuale Byte Order Mark a inizio testo.
func stripBOM(s string) string {
	return strings.TrimPrefix(s, "\xef\xbb\xbf")
}
