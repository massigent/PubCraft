package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// containedFile risolve name dentro dir impedendo fughe dal contenitore,
// incluse quelle tramite collegamenti simbolici piantati nella cartella
// (es. book.yaml ricevuto da terzi con "file: link.md" dove link.md è un
// symlink verso /etc/passwd). Restituisce il percorso d'accesso dopo aver
// verificato che anche il percorso risolto resti dentro dir. I file assenti
// sono ammessi (verifica sulla genitrice) per permetterne la gestione.
func containedFile(dir, name string, mustMarkdown bool) (string, error) {
	if name == "" || name == "." || name == ".." || filepath.IsAbs(name) {
		return "", fmt.Errorf("nome non valido")
	}
	if strings.ContainsAny(name, `/\`) {
		return "", fmt.Errorf("nome non valido")
	}
	if mustMarkdown && !isVaultChapterName(name) {
		return "", fmt.Errorf("capitolo non valido")
	}
	if !mustMarkdown && (strings.HasPrefix(name, ".") || !strings.EqualFold(filepath.Ext(name), ".md")) {
		return "", fmt.Errorf("nome nota non valido")
	}
	full := filepath.Join(dir, name)
	if rel, err := filepath.Rel(dir, full); err != nil || rel != name {
		return "", fmt.Errorf("percorso fuori dal contenitore")
	}
	realDir, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return "", err
	}
	var real string
	if _, err := os.Lstat(full); err == nil {
		if r, err := filepath.EvalSymlinks(full); err == nil {
			real = r
		} else {
			return "", err
		}
	} else {
		real = filepath.Join(realDir, name)
	}
	if rel, err := filepath.Rel(realDir, real); err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("percorso fuori dal contenitore")
	}
	return full, nil
}

func safeChapter(w http.ResponseWriter, r *http.Request) string {
	name := filepath.Base(strings.TrimSpace(r.URL.Query().Get("file")))
	if name == "" || name == "." || !isMarkdownFile(name) {
		return ""
	}
	return name
}

func apiChapter(w http.ResponseWriter, r *http.Request) {
	name := safeChapter(w, r)
	if name == "" {
		jsonErr(w, 400, "Capitolo non valido")
		return
	}
	vDir := getVaultDir()
	if vDir == "" {
		jsonErr(w, 400, "Nessun vault aperto")
		return
	}
	full, ferr := containedFile(vDir, name, true)
	if ferr != nil {
		jsonErr(w, 400, "Capitolo non valido")
		return
	}
	data, err := os.ReadFile(full)
	if err != nil {
		jsonErr(w, 404, "Non riesco a leggere "+name)
		return
	}
	writeJSON(w, map[string]string{"file": name, "content": string(data), "version": chapterVersion(data), "vault": vDir})
}

var saveMu sync.Mutex

func chapterVersion(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func apiSave(w http.ResponseWriter, r *http.Request) {
	var req struct {
		File        string `json:"file"`
		Content     string `json:"content"`
		BaseVersion string `json:"base_version"`
		Vault       string `json:"vault"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonErrWithDiag(w, 400, "Richiesta non valida", "save", "INVALID_REQUEST", "apiSave")
		return
	}
	name := filepath.Base(strings.TrimSpace(req.File))
	if name == "" || name == "." || !isMarkdownFile(name) {
		jsonErrWithDiag(w, 400, "Capitolo non valido", "save", "INVALID_CHAPTER", "apiSave")
		return
	}
	vDir := getVaultDir()
	if vDir == "" {
		jsonErrWithDiag(w, 400, "Nessun vault aperto", "save", "NO_VAULT", "apiSave")
		return
	}
	if req.Vault == "" || filepath.Clean(req.Vault) != filepath.Clean(vDir) {
		jsonErrWithDiag(w, 409, "Vault disallineato: richiesta per altro progetto rifiutata", "save", "BOOK_CHANGED", "apiSave")
		return
	}

	fullPath, ferr := containedFile(vDir, name, true)
	if ferr != nil {
		jsonErrWithDiag(w, 400, "Capitolo non valido", "save", "INVALID_CHAPTER", "apiSave")
		return
	}
	st, err := os.Stat(fullPath)
	if err != nil || st.IsDir() {
		jsonErrWithDiag(w, 404, "Il capitolo non esiste: "+name, "save", "CHAPTER_NOT_FOUND", "apiSave")
		return
	}

	saveMu.Lock()
	defer saveMu.Unlock()

	if req.BaseVersion == "" {
		jsonErrWithDiag(w, http.StatusPreconditionRequired, "Versione di partenza mancante: ricarica il capitolo", "save", "VERSION_MISSING", "apiSave")
		return
	}
	current, err := os.ReadFile(fullPath)
	if err != nil {
		jsonErrWithDiag(w, 500, "Lettura prima del salvataggio fallita: "+err.Error(), "save", "READ_FAILED", "apiSave")
		return
	}
	if chapterVersion(current) != req.BaseVersion {
		jsonErrWithDiag(w, 409, "Il file è stato modificato da un altro editor. Conserva il testo e ricarica/confronta il capitolo prima di salvare.", "save", "VERSION_CONFLICT", "apiSave")
		return
	}
	if err := atomicWriteFile(fullPath, []byte(req.Content), st.Mode().Perm()); err != nil {
		jsonErrWithDiag(w, 500, "Scrittura atomica fallita: "+err.Error(), "save", "WRITE_FAILED", "apiSave")
		return
	}
	invalidateVaultFingerprint()
	broadcastWatchChange()
	wCount, sumText, stVal := parseChapterWordsAndSummary([]byte(req.Content))
	writeJSON(w, map[string]interface{}{
		"ok":      true,
		"version": chapterVersion([]byte(req.Content)),
		"words":   wCount,
		"summary": sumText,
		"status":  stVal,
	})
}

var reservedFiles = map[string]bool{"book.md": true, "book.markdown": true}

// copyrightTexts sono i testi della pagina di copyright creata da
// apiNewChapter, per lingua del libro (parte base del codice, come
// LOCALIZED_STRINGS nella CLI). Lingua assente: ripiego sull'italiano.
type copyrightTexts struct {
	by       string // prefisso prima del nome dell'autore ("di", "by", ...)
	author   string // nome usato quando il libro non dichiara un autore
	rights   string
	noRepro  string
	firstEd  string
	composed string
}

var copyrightTextsByLang = map[string]copyrightTexts{
	"it": {"di ", "l'autore", "Tutti i diritti riservati.", "Nessuna parte di questa pubblicazione può essere riprodotta, memorizzata o trasmessa in alcuna forma o con alcun mezzo senza il preventivo consenso scritto dell'editore.", "Prima edizione", "Composto e impaginato con PubCraft."},
	"en": {"by ", "the author", "All rights reserved.", "No part of this publication may be reproduced, stored, or transmitted in any form or by any means without the prior written consent of the publisher.", "First edition", "Typeset with PubCraft."},
	"fr": {"par ", "l'auteur", "Tous droits réservés.", "Aucune partie de cette publication ne peut être reproduite, stockée ou transmise sous quelque forme ou par quelque moyen que ce soit sans le consentement écrit préalable de l'éditeur.", "Première édition", "Composé et mis en page avec PubCraft."},
	"de": {"von ", "der Autor", "Alle Rechte vorbehalten.", "Kein Teil dieser Veröffentlichung darf ohne vorherige schriftliche Zustimmung des Herausgebers in irgendeiner Form oder mit irgendwelchen Mitteln reproduziert, gespeichert oder übertragen werden.", "Erste Auflage", "Mit PubCraft gesetzt und gestaltet."},
	"es": {"de ", "el autor", "Todos los derechos reservados.", "Ninguna parte de esta publicación puede reproducirse, almacenarse ni transmitirse en ninguna forma ni por ningún medio sin el consentimiento previo por escrito del editor.", "Primera edición", "Compuesto y maquetado con PubCraft."},
	"ar": {"بقلم ", "المؤلف", "جميع الحقوق محفوظة.", "لا يجوز إعادة إنتاج أي جزء من هذا المنشور أو تخزينه أو نقله بأي شكل أو بأي وسيلة دون إذن كتابي مسبق من الناشر.", "الطبعة الأولى", "تم إعداد هذا الكتاب وتنسيقه باستخدام PubCraft."},
	"ja": {"著者：", "著者", "無断転載を禁じます。", "この出版物の一部または全部を、発行者の書面による事前の同意なしに、いかなる形式でも、いかなる手段によっても複製、保存、送信することはできません。", "初版", "PubCraft で組み版されました。"},
}

func copyrightTextsFor(language string) copyrightTexts {
	base := strings.ToLower(language)
	if i := strings.IndexByte(base, '-'); i >= 0 {
		base = base[:i]
	}
	if t, ok := copyrightTextsByLang[base]; ok {
		return t
	}
	return copyrightTextsByLang["it"]
}

func apiNewChapter(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Title    string `json:"title"`
		Type     string `json:"type"`
		Position string `json:"position"` // "start" | "end" | "after-current"
		After    string `json:"after"`    // capitolo attivo dopo cui inserire
		Summary  string `json:"summary"`  // sinossi/promemoria capitolo
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.Title) == "" {
		jsonErr(w, 400, "Serve un titolo")
		return
	}
	title := strings.TrimSpace(req.Title)
	// Frontmatter needs the same scalar escaping as book.yaml: punctuation
	// or newlines in a user title must not become YAML comments/fields.
	frontmatterTitle := yamlScalar(title)
	chType := strings.TrimSpace(req.Type)
	if chType == "" {
		chType = "chapter"
	}
	vDir := getVaultDir()
	if vDir == "" {
		jsonErr(w, 400, "Nessun vault aperto")
		return
	}
	b := loadBook()
	if b == nil {
		jsonErr(w, 400, "Apri prima una cartella libro (con book.yaml)")
		return
	}
	slug := slugify(title)
	if slug == "" {
		slug = "sezione"
	}
	var file string
	var md string
	id, _ := newUUID()
	summary := strings.TrimSpace(req.Summary)
	var summaryLine string
	if summary != "" {
		summaryLine = fmt.Sprintf("summary: %s\n", yamlScalar(summary))
	}

	switch chType {
	case "copyright":
		file = "00-colophon.md"
		for i := 0; fileExists(filepath.Join(vDir, file)); i++ {
			file = fmt.Sprintf("00-colophon-%d.md", i+2)
		}
		year := time.Now().Year()
		ct := copyrightTextsFor(b.Language)
		author := b.Author
		if author == "" {
			author = ct.author
		}
		bookTitle := b.Title
		if bookTitle == "" {
			bookTitle = "Titolo Opera"
		}
		md = fmt.Sprintf(`---
id: %s
title: %s
type: copyright
%s---

<div class="colophon">

**%s**  
%s%s

© %d %s. %s

%s

%s: %d  
ISBN: 978-0-000000-0-0  
%s

</div>
`, id, frontmatterTitle, summaryLine, bookTitle, ct.by, author, year, author, ct.rights, ct.noRepro, ct.firstEd, year, ct.composed)
	case "dedication":
		file = "00-dedica.md"
		for i := 0; fileExists(filepath.Join(vDir, file)); i++ {
			file = fmt.Sprintf("00-dedica-%d.md", i+2)
		}
		md = fmt.Sprintf("---\nid: %s\ntitle: %s\ntype: dedication\n%s---\n\n*A chi crede nella forza delle parole.*\n", id, frontmatterTitle, summaryLine)
	case "epigraph":
		file = "00-epigrafe.md"
		for i := 0; fileExists(filepath.Join(vDir, file)); i++ {
			file = fmt.Sprintf("00-epigrafe-%d.md", i+2)
		}
		md = fmt.Sprintf("---\nid: %s\ntitle: %s\ntype: epigraph\n%s---\n\n> Non c'è vento favorevole per il marinaio che non sa dove andare.\n> — Lucio Anneo Seneca\n", id, frontmatterTitle, summaryLine)
	case "prologue":
		file = "00-prologo.md"
		for i := 0; fileExists(filepath.Join(vDir, file)); i++ {
			file = fmt.Sprintf("00-prologo-%d.md", i+2)
		}
		md = fmt.Sprintf("---\nid: %s\ntitle: %s\ntype: prologue\n%s---\n\nTutto ebbe inizio prima che il tempo stesso ne conservasse memoria...\n", id, frontmatterTitle, summaryLine)
	case "epilogue":
		file = "90-epilogo.md"
		for i := 0; fileExists(filepath.Join(vDir, file)); i++ {
			file = fmt.Sprintf("90-epilogo-%d.md", i+2)
		}
		md = fmt.Sprintf("---\nid: %s\ntitle: %s\ntype: epilogue\n%s---\n\nQuando la polvere si posò, restava soltanto il silenzio.\n", id, frontmatterTitle, summaryLine)
	case "about-author":
		file = "99-sull-autore.md"
		for i := 0; fileExists(filepath.Join(vDir, file)); i++ {
			file = fmt.Sprintf("99-sull-autore-%d.md", i+2)
		}
		md = fmt.Sprintf("---\nid: %s\ntitle: %s\ntype: about-author\n%s---\n\n**Nome Autore** è scrittore e divulgatore.\n\nVive e lavora tra la scrittura e la ricerca.\n", id, frontmatterTitle, summaryLine)
	case "acknowledgments":
		file = "98-ringraziamenti.md"
		for i := 0; fileExists(filepath.Join(vDir, file)); i++ {
			file = fmt.Sprintf("98-ringraziamenti-%d.md", i+2)
		}
		md = fmt.Sprintf("---\nid: %s\ntitle: %s\ntype: acknowledgments\n%s---\n\nDesidero ringraziare di cuore tutti coloro che hanno reso possibile la nascita di questo libro.\n", id, frontmatterTitle, summaryLine)
	case "preface":
		file = "00-prefazione.md"
		for i := 0; fileExists(filepath.Join(vDir, file)); i++ {
			file = fmt.Sprintf("00-prefazione-%d.md", i+2)
		}
		md = fmt.Sprintf("---\nid: %s\ntitle: %s\ntype: preface\n%s---\n\nQuesto testo nasce dall'esigenza di esplorare...\n", id, frontmatterTitle, summaryLine)
	default:
		// Capitolo ordinario: prossimo numero 01, 02, …
		max := 0
		for _, c := range b.Chapters {
			var n int
			if _, err := fmt.Sscanf(c.File, "%d", &n); err == nil && n > max && n < 90 {
				max = n
			}
		}
		file = fmt.Sprintf("%02d-%s.md", max+1, slug)
		for i := 0; fileExists(filepath.Join(vDir, file)); i++ {
			file = fmt.Sprintf("%02d-%s-%d.md", max+1, slug, i+2)
		}
		md = fmt.Sprintf("---\nid: %s\ntitle: %s\nstatus: bozza\n%s---\n\n", id, frontmatterTitle, summaryLine)
	}

	if err := os.WriteFile(filepath.Join(vDir, file), []byte(md), 0o644); err != nil {
		jsonErr(w, 500, "Creazione fallita: "+err.Error())
		return
	}
	newCh := Chapter{File: file, ID: id, Title: title, Type: chType, Summary: summary, Status: "bozza"}

	pos := req.Position
	if pos == "" {
		if chType == "copyright" || chType == "dedication" || chType == "epigraph" || chType == "preface" || chType == "prologue" {
			pos = "start"
		} else if chType == "about-author" || chType == "acknowledgments" || chType == "epilogue" {
			pos = "end"
		} else if req.After != "" {
			pos = "after-current"
		} else {
			pos = "end"
		}
	}

	switch pos {
	case "start":
		b.Chapters = append([]Chapter{newCh}, b.Chapters...)
	case "after-current":
		idx := -1
		if req.After != "" {
			for i, c := range b.Chapters {
				if c.File == req.After {
					idx = i
					break
				}
			}
		}
		if idx >= 0 {
			b.Chapters = append(b.Chapters[:idx+1], append([]Chapter{newCh}, b.Chapters[idx+1:]...)...)
		} else {
			b.Chapters = append(b.Chapters, newCh)
		}
	default: // "end"
		b.Chapters = append(b.Chapters, newCh)
	}

	if err := writeBookYAML(b); err != nil {
		jsonErr(w, 500, "Aggiornamento book.yaml fallito: "+err.Error())
		return
	}
	populateChapterStats(b, vDir)
	invalidateVaultFingerprint()
	broadcastWatchChange()
	writeJSON(w, map[string]any{"ok": true, "file": file, "book": b})
}

// apiReorder riordina i capitoli in book.yaml in base all'ordine trascinato dall'utente.
func apiReorder(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Files []string `json:"files"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonErr(w, 400, "Richiesta non valida")
		return
	}
	// Allineamento al progetto corrente, come apiSave: il frontend invia
	// X-PubCraft-Vault per tutte le mutation. Senza header si procede
	// (compatibilità con client non-GUI).
	if hv := r.Header.Get("X-PubCraft-Vault"); hv != "" {
		if filepath.Clean(hv) != filepath.Clean(getVaultDir()) {
			jsonErrWithDiag(w, 409, "Vault disallineato: richiesta per altro progetto rifiutata", "reorder", "BOOK_CHANGED", "apiReorder")
			return
		}
	}
	b := loadBook()
	if b == nil {
		jsonErr(w, 400, "Nessun libro aperto")
		return
	}
	chMap := make(map[string]Chapter, len(b.Chapters))
	for _, c := range b.Chapters {
		chMap[c.File] = c
	}
	var reordered []Chapter
	seen := make(map[string]bool)
	for _, f := range req.Files {
		if c, ok := chMap[f]; ok && !seen[f] {
			reordered = append(reordered, c)
			seen[f] = true
		}
	}
	// Per sicurezza, preserviamo eventuali capitoli non inclusi nella lista
	for _, c := range b.Chapters {
		if !seen[c.File] {
			reordered = append(reordered, c)
		}
	}
	b.Chapters = reordered
	if err := writeBookYAML(b); err != nil {
		jsonErr(w, 500, "Salvataggio book.yaml fallito: "+err.Error())
		return
	}
	populateChapterStats(b, getVaultDir())
	invalidateVaultFingerprint()
	broadcastWatchChange()
	writeJSON(w, map[string]any{"ok": true, "book": b})
}

func moveToTrash(vDir, name, srcPath string) error {
	dst := filepath.Join(vDir, ".cestina")
	if err := os.MkdirAll(dst, 0o755); err != nil {
		return err
	}
	trashPath := filepath.Join(dst, name)
	if fileExists(trashPath) {
		ext := filepath.Ext(name)
		base := strings.TrimSuffix(name, ext)
		for i := 2; ; i++ {
			cand := filepath.Join(dst, fmt.Sprintf("%s-%d%s", base, i, ext))
			if !fileExists(cand) {
				trashPath = cand
				break
			}
		}
	}
	return os.Rename(srcPath, trashPath)
}

// apiForgetChapter rimuove da book.yaml la sola voce di un capitolo il cui file
// non esiste più (rinominato o cancellato fuori da PubCraft). Non tocca il
// disco: se il file è ancora presente la richiesta viene rifiutata.
func apiForgetChapter(w http.ResponseWriter, r *http.Request) {
	var req struct {
		File string `json:"file"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonErr(w, 400, "Richiesta non valida")
		return
	}
	name := filepath.Base(strings.TrimSpace(req.File))
	if name == "" || name == "." || !isMarkdownFile(name) {
		jsonErr(w, 400, "Capitolo non valido")
		return
	}
	b := loadBook()
	if b == nil {
		jsonErr(w, 400, "Nessun libro aperto")
		return
	}
	vDir := getVaultDir()
	if chapterFileExists(vDir, name) {
		jsonErr(w, 409, "Il file esiste ancora: usa l'eliminazione (cestina) invece di rimuovere solo la voce")
		return
	}
	idx := -1
	for i, c := range b.Chapters {
		if c.File == name {
			idx = i
			break
		}
	}
	if idx == -1 {
		jsonErr(w, 404, "Capitolo non presente in book.yaml")
		return
	}
	b.Chapters = append(b.Chapters[:idx], b.Chapters[idx+1:]...)
	if err := writeBookYAML(b); err != nil {
		jsonErr(w, 500, "Salvataggio book.yaml fallito: "+err.Error())
		return
	}
	populateChapterStats(b, vDir)
	invalidateVaultFingerprint()
	broadcastWatchChange()
	writeJSON(w, map[string]any{"ok": true, "book": b})
}

func apiDeleteChapter(w http.ResponseWriter, r *http.Request) {
	var req struct {
		File string `json:"file"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonErr(w, 400, "Richiesta non valida")
		return
	}
	name := filepath.Base(strings.TrimSpace(req.File))
	if name == "" || name == "." || !isMarkdownFile(name) {
		jsonErr(w, 400, "Capitolo non valido")
		return
	}
	b := loadBook()
	if b == nil {
		jsonErr(w, 400, "Nessun libro aperto")
		return
	}
	vDir := getVaultDir()
	if vDir == "" {
		jsonErr(w, 400, "Nessun vault aperto")
		return
	}
	// Conferma lato client: qui eliminiamo davvero (file nella "cestina").
	del, ferr := containedFile(vDir, name, true)
	if ferr != nil {
		jsonErr(w, 400, "Capitolo non valido")
		return
	}
	st, err := os.Stat(del)
	if err == nil && !st.IsDir() {
		// Sposto nel cestino locale .cestina evitando sovrascritture di file eliminati in precedenza.
		if err := moveToTrash(vDir, name, del); err != nil {
			jsonErr(w, 500, "Impossibile spostare: "+err.Error())
			return
		}
	} else if err == nil && st.IsDir() {
		jsonErr(w, 400, "Capitolo non valido")
		return
	}
	// Se il file manca già dal disco, rimuovi comunque la voce da book.yaml.
	for i, c := range b.Chapters {
		if c.File == name {
			b.Chapters = append(b.Chapters[:i], b.Chapters[i+1:]...)
			break
		}
	}
	if err := writeBookYAML(b); err != nil {
		jsonErr(w, 500, "Aggiornamento book.yaml fallito: "+err.Error())
		return
	}
	populateChapterStats(b, vDir)
	invalidateVaultFingerprint()
	broadcastWatchChange()
	writeJSON(w, map[string]any{"ok": true, "book": b})
}

// apiStats: parole totali del libro (per stimare le pagine di stampa).
func apiStats(w http.ResponseWriter, r *http.Request) {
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
	// Usa gli stessi conteggi di populateChapterStats (sidebar): una logica
	// separata di stripping del frontmatter divergeva (es. HR scambiate per
	// chiusura frontmatter).
	words := 0
	for _, c := range b.Chapters {
		words += c.Words
	}
	// 6x9 @11pt ≈ 300 parole/pagina + ~5 pagine di apparato (front/indice)
	pages := words/300 + 5
	writeJSON(w, map[string]any{"words": words, "pages_est": pages})
}

func updateMarkdownTitleInContent(content, newTitle string) string {
	bom := ""
	if strings.HasPrefix(content, "\xef\xbb\xbf") {
		bom = "\xef\xbb\xbf"
		content = content[3:]
	}
	out := updateMarkdownTitleNoBOM(content, newTitle)
	return bom + out
}

func updateMarkdownTitleNoBOM(content, newTitle string) string {
	lines := strings.Split(content, "\n")
	firstNonEmpty := -1
	for idx, l := range lines {
		if strings.TrimSpace(l) != "" {
			firstNonEmpty = idx
			break
		}
	}
	if firstNonEmpty >= 0 && strings.TrimSpace(lines[firstNonEmpty]) == "---" {
		fmTitleFound := false
		for i := firstNonEmpty + 1; i < len(lines); i++ {
			trimmed := strings.TrimSpace(lines[i])
			if trimmed == "---" {
				if !fmTitleFound {
					var newLines []string
					newLines = append(newLines, lines[:i]...)
					newLines = append(newLines, fmt.Sprintf("title: %q", newTitle))
					newLines = append(newLines, lines[i:]...)
					return strings.Join(newLines, "\n")
				}
				return strings.Join(lines, "\n")
			}
			if k, _, ok := cutKV(trimmed); ok && k == "title" {
				lines[i] = fmt.Sprintf("title: %q", newTitle)
				fmTitleFound = true
			}
		}
	}
	// Se non c'è frontmatter (o non è chiuso), aggiorna il primo heading # a inizio documento
	for i, l := range lines {
		trimmed := strings.TrimSpace(l)
		if strings.HasPrefix(trimmed, "# ") {
			lines[i] = "# " + newTitle
			return strings.Join(lines, "\n")
		}
		if trimmed != "" {
			break
		}
	}
	return content
}

func apiSetChapterTitle(w http.ResponseWriter, r *http.Request) {
	var req struct {
		File  string `json:"file"`
		Title string `json:"title"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonErr(w, 400, "Richiesta non valida")
		return
	}
	req.File = filepath.Base(strings.TrimSpace(req.File))
	req.Title = strings.TrimSpace(req.Title)
	if req.File == "" || !isMarkdownFile(req.File) {
		jsonErr(w, 400, "Nome file capitolo non valido")
		return
	}
	if req.Title == "" {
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
	found := false
	for i := range b.Chapters {
		if b.Chapters[i].File == req.File {
			b.Chapters[i].Title = req.Title
			found = true
			break
		}
	}
	if !found {
		jsonErr(w, 404, "Capitolo non trovato nel libro")
		return
	}
	if err := writeBookYAML(b); err != nil {
		jsonErr(w, 500, "Salvataggio book.yaml fallito: "+err.Error())
		return
	}
	fullPath, ferr := containedFile(vDir, req.File, true)
	if ferr != nil {
		jsonErr(w, 400, "Nome file capitolo non valido")
		return
	}
	var newVersion string
	var newContent string
	if data, err := os.ReadFile(fullPath); err == nil {
		updated := updateMarkdownTitleInContent(string(data), req.Title)
		if updated != string(data) {
			if st, err := os.Stat(fullPath); err == nil {
				_ = atomicWriteFile(fullPath, []byte(updated), st.Mode().Perm())
			}
			newContent = updated
			newVersion = chapterVersion([]byte(updated))
		} else {
			newContent = string(data)
			newVersion = chapterVersion(data)
		}
	}
	populateChapterStats(b, vDir)
	invalidateVaultFingerprint()
	broadcastWatchChange()
	writeJSON(w, map[string]any{
		"ok":      true,
		"book":    b,
		"file":    req.File,
		"version": newVersion,
		"content": newContent,
	})
}
