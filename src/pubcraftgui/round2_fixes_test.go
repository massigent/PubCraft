package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// La pagina di copyright creata da apiNewChapter deve usare la lingua del
// libro aperto (fallback italiano per lingue non in tabella).
func TestNewChapterCopyrightLocalized(t *testing.T) {
	cases := []struct {
		lang    string
		must    []string
		mustNot []string
	}{
		{"en", []string{"All rights reserved.", "First edition:", "No part of this publication"}, []string{"Tutti i diritti riservati.", "Prima edizione:"}},
		{"en-US", []string{"All rights reserved.", "First edition:"}, []string{"Tutti i diritti"}},
		{"fr", []string{"Tous droits réservés.", "Première édition:"}, []string{"Tutti i diritti"}},
		{"de", []string{"Alle Rechte vorbehalten.", "Erste Auflage:"}, []string{"Tutti i diritti"}},
		{"it", []string{"Tutti i diritti riservati.", "Prima edizione:", "Composto e impaginato con PubCraft."}, []string{"All rights reserved."}},
		{"xx", []string{"Tutti i diritti riservati.", "Prima edizione:"}, []string{"All rights reserved."}},
	}
	for _, tc := range cases {
		t.Run(tc.lang, func(t *testing.T) {
			dir := t.TempDir()
			setVault(dir)
			writeTestFile(t, filepath.Join(dir, "book.yaml"),
				"title: Libro Test\nauthor: Jane Doe\nlanguage: "+tc.lang+"\nchapters: []\n")
			body, _ := json.Marshal(map[string]string{"title": "Copyright", "type": "copyright"})
			w := httptest.NewRecorder()
			apiNewChapter(w, httptest.NewRequest("POST", "/api/newchapter", bytes.NewReader(body)))
			if w.Code != 200 {
				t.Fatalf("create: %d %s", w.Code, w.Body.String())
			}
			var resp struct {
				File string `json:"file"`
			}
			if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
				t.Fatal(err)
			}
			raw, err := os.ReadFile(filepath.Join(dir, resp.File))
			if err != nil {
				t.Fatal(err)
			}
			text := string(raw)
			for _, want := range tc.must {
				if !strings.Contains(text, want) {
					t.Errorf("lingua %s: manca %q in:\n%s", tc.lang, want, text)
				}
			}
			for _, unwanted := range tc.mustNot {
				if strings.Contains(text, unwanted) {
					t.Errorf("lingua %s: presente testo non localizzato %q in:\n%s", tc.lang, unwanted, text)
				}
			}
		})
	}
}

// setchapterstart: endpoint analogo a setopening, con la stessa protezione
// (mutation di progetto serializzata in projectguard).
func TestApiSetChapterStartAndGuard(t *testing.T) {
	if !isProjectMutation(http.MethodPost, "/api/setchapterstart") {
		t.Fatal("/api/setchapterstart deve essere una mutation di progetto")
	}
	dir := t.TempDir()
	setVault(dir)
	writeTestFile(t, filepath.Join(dir, "book.yaml"), "title: Libro\nauthor: A\nlanguage: it\nchapters:\n- file: 01.md\n  title: Uno\n")
	writeTestFile(t, filepath.Join(dir, "01.md"), "Testo.\n")

	body, _ := json.Marshal(map[string]string{"chapterstart": "right"})
	w := httptest.NewRecorder()
	apiSetChapterStart(w, httptest.NewRequest("POST", "/api/setchapterstart", bytes.NewReader(body)))
	if w.Code != 200 {
		t.Fatalf("setchapterstart right: atteso 200, ottenuto %d (%s)", w.Code, w.Body.String())
	}
	raw, _ := os.ReadFile(filepath.Join(dir, "book.yaml"))
	if !strings.Contains(string(raw), "chapterstart: right") {
		t.Errorf("book.yaml non aggiornato:\n%s", raw)
	}
	if b := loadBook(); b == nil || b.ChapterStart != "right" {
		t.Errorf("libro ricaricato senza chapterstart right: %+v", b)
	}

	body, _ = json.Marshal(map[string]string{"chapterstart": "left"})
	w = httptest.NewRecorder()
	apiSetChapterStart(w, httptest.NewRequest("POST", "/api/setchapterstart", bytes.NewReader(body)))
	if w.Code != http.StatusBadRequest {
		t.Errorf("valore non valido: atteso 400, ottenuto %d", w.Code)
	}
}

// Avviso KDP oltre 828 pagine (il gutter resta invariato: qui si verifica
// solo la soglia e il testo dell'avviso).
func TestKdpPageLimitWarning(t *testing.T) {
	if got := kdpPageLimitWarning(828); got != "" {
		t.Errorf("828 pagine non deve avvisare, ottenuto %q", got)
	}
	got := kdpPageLimitWarning(829)
	if !strings.Contains(got, "828") || !strings.Contains(got, "KDP") {
		t.Errorf("829 pagine deve avvisare KDP/828, ottenuto %q", got)
	}
	if kdpGutter(829) != kdpGutter(810) {
		t.Error("il gutter oltre 800 pagine non deve cambiare banda")
	}
}

// Le etichette landmark della nav.xhtml EPUB seguono la lingua del libro.
func TestEpubNavLandmarksLocalized(t *testing.T) {
	bin := pubcraftBinary(t)
	for _, tc := range []struct{ lang, title, begin string }{
		{"en", "Information", "Start"},
		{"it", "Informazioni", "Inizio"},
	} {
		dir := t.TempDir()
		t.Setenv("HOME", t.TempDir())
		writeTestFile(t, filepath.Join(dir, "book.yaml"), "title: Libro\nauthor: Test\nlanguage: "+tc.lang+"\nchapters:\n- file: cap1.md\n  title: Capitolo Uno\n")
		writeTestFile(t, filepath.Join(dir, "cap1.md"), "Testo del capitolo.\n")
		epub := filepath.Join(dir, "book.epub")
		runCLI(t, bin, "build", dir, epub)
		nav := unzipEntry(t, epub, "OEBPS/nav.xhtml")
		if !strings.Contains(nav, "<h2>"+tc.title+"</h2>") {
			t.Errorf("lingua %s: landmark %q assente in nav.xhtml:\n%s", tc.lang, tc.title, nav)
		}
		if !strings.Contains(nav, ">"+tc.begin+"</a>") {
			t.Errorf("lingua %s: etichetta bodymatter %q assente in nav.xhtml:\n%s", tc.lang, tc.begin, nav)
		}
	}
}

// Ordine delle pagine iniziali in stampa: copyright iniziale, dedica,
// epigrafe, indice, poi il resto. Un capitolo di quel tipo piu' avanti nel
// libro resta al suo posto. Gli id ch%zu non cambiano.
func TestPrintFrontmatterOrderBeforeToc(t *testing.T) {
	bin := pubcraftBinary(t)
	dir := t.TempDir()
	t.Setenv("HOME", t.TempDir())
	writeTestFile(t, filepath.Join(dir, "book.yaml"), `title: Ordine
author: Test
language: it
chapters:
- file: dedica.md
  title: Dedica
  type: dedication
- file: epigrafe.md
  title: Epigrafe
  type: epigraph
- file: diritti.md
  title: Diritti
  type: copyright
- file: cap1.md
  title: Capitolo Uno
- file: dedica2.md
  title: Dedica Tardia
  type: dedication
- file: cap2.md
  title: Capitolo Due
`)
	writeTestFile(t, filepath.Join(dir, "dedica.md"), "---\ntitle: Dedica\ntype: dedication\n---\n\nTESTO_DEDICA_INIZIALE\n")
	writeTestFile(t, filepath.Join(dir, "epigrafe.md"), "---\ntitle: Epigrafe\ntype: epigraph\n---\n\nTESTO_EPIGRAFE_INIZIALE\n")
	writeTestFile(t, filepath.Join(dir, "diritti.md"), "---\ntitle: Diritti\ntype: copyright\n---\n\nTESTO_DIRITTI_INIZIALE\n")
	writeTestFile(t, filepath.Join(dir, "cap1.md"), "Testo capitolo uno.\n")
	writeTestFile(t, filepath.Join(dir, "dedica2.md"), "---\ntitle: Dedica Tardia\ntype: dedication\n---\n\nTESTO_DEDICA_TARDIA\n")
	writeTestFile(t, filepath.Join(dir, "cap2.md"), "Testo capitolo due.\n")
	out := filepath.Join(dir, "out")
	if _, stderr, err := runPubcraft(t, bin, "build-print", dir, out); err != nil {
		t.Fatalf("build-print: %v %s", err, stderr)
	}
	data, err := os.ReadFile(filepath.Join(out, "print.html"))
	if err != nil {
		t.Fatal(err)
	}
	html := string(data)
	pos := map[string]int{
		"copyright(ch3)":  strings.Index(html, `id="ch3"`),
		"dedication(ch1)": strings.Index(html, `id="ch1"`),
		"epigraph(ch2)":   strings.Index(html, `id="ch2"`),
		"toc":             strings.Index(html, `<div class="toc">`),
		"chapter1(ch4)":   strings.Index(html, `id="ch4"`),
		"lateDed(ch5)":    strings.Index(html, `id="ch5"`),
		"chapter2(ch6)":   strings.Index(html, `id="ch6"`),
	}
	for name, p := range pos {
		if p < 0 {
			t.Fatalf("%s non trovato nel print.html", name)
		}
	}
	order := []string{"copyright(ch3)", "dedication(ch1)", "epigraph(ch2)", "toc", "chapter1(ch4)", "lateDed(ch5)", "chapter2(ch6)"}
	for i := 1; i < len(order); i++ {
		if pos[order[i-1]] >= pos[order[i]] {
			t.Errorf("ordine errato: %s (%d) deve precedere %s (%d)", order[i-1], pos[order[i-1]], order[i], pos[order[i]])
		}
	}
	if strings.Contains(html, "Completa questa pagina prima della stampa") {
		t.Error("con un capitolo copyright iniziale non deve esserci il segnaposto")
	}
}

// La mappa in cache e' valida solo se il gutter della sonda coincide con
// la banda del conteggio finale persistito (Pages).
func TestPageMapValidGutterCoherence(t *testing.T) {
	id := renderIdentity{Known: true, Stamp: "stamp"}
	base := printConfig{
		CacheSchema: cacheSchema, RenderStamp: "stamp", SourceStamp: "src",
		Trim: "6x9", Bleed: false, Pages: 158, PageMapGutter: 0.500,
		PageMap: tocPageMap{"ch1": 5},
	}
	base.PageMapStamp = pageMapStampOf(base)
	if !pageMapValid(base, id, "src", "6x9", false) {
		t.Fatal("gutter coerente col finale (158 -> 0.500): la mappa deve essere valida")
	}
	c := base
	c.PageMapGutter = 0.375 // sonda misurata sotto la soglia 150, finale sopra
	if pageMapValid(c, id, "src", "6x9", false) {
		t.Error("gutter sonda 0.375 con finale 158 (banda 0.500): la mappa NON deve essere valida")
	}
	c = base
	c.Pages = 149 // banda 0.375, gutter salvato 0.500
	if pageMapValid(c, id, "src", "6x9", false) {
		t.Error("gutter sonda 0.500 con finale 149 (banda 0.375): la mappa NON deve essere valida")
	}
	c = base
	c.PageMapGutter = 0 // cache legacy: il controllo resta ai chiamanti right
	if !pageMapValid(c, id, "src", "6x9", false) {
		t.Error("gutter assente (legacy): comportamento precedente invariato")
	}
}

// CLI con --toc-pagemap --pdf: se il ricalcolo interno del gutter cambia
// banda, la CLI deve avvisare su stderr che numeri/pagine bianche possono
// non essere piu' validi (la mappa era stata misurata con l'altro gutter).
func TestPrintCLIWarnsWhenGutterRecalcChangesBandWithPagemap(t *testing.T) {
	bin := pubcraftBinary(t)
	dir := t.TempDir()
	t.Setenv("HOME", t.TempDir())
	vDir := filepath.Join(dir, "vault")
	outDir := filepath.Join(dir, "out")
	writeTestFile(t, filepath.Join(vDir, "book.yaml"), "title: Soglia\nauthor: A\nlanguage: it\nchapterstart: right\nchapters:\n- file: cap1.md\n  title: Capitolo Uno\n")
	writeTestFile(t, filepath.Join(vDir, "cap1.md"), "Testo.\n")
	mapPath := filepath.Join(dir, "pagemap.json")
	writeTestFile(t, mapPath, `{"ch1":4}`)
	// Motore finto: produce sempre un PDF da 160 pagine (banda 0.500), mentre
	// --pages 100 impone alla CLI il gutter 0.375: il ricalcolo scatta.
	fakePdf := filepath.Join(dir, "fake.pdf")
	writeTestFile(t, fakePdf, string(buildFakeRenderPDF(t, 160, 432, 648, "")))
	engine := filepath.Join(dir, "fake-engine")
	writeExecutableScript(t, engine, `#!/bin/sh
set -eu
out=""
for a in "$@"; do case "$a" in --print-to-pdf=*) out=${a#--print-to-pdf=} ;; esac; done
cp "$FAKE_PDF_SRC" "$out"
`)
	cmd := exec.Command(bin, "build-print", vDir, outDir, "--trim", "6x9", "--pages", "100", "--toc-pagemap", mapPath, "--pdf")
	cmd.Env = append(os.Environ(), "CHROMIUM_BIN="+engine, "FAKE_PDF_SRC="+fakePdf)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("build-print CLI: %v\n%s", err, out)
	}
	if !strings.Contains(string(out), "possono non essere piu") || !strings.Contains(string(out), "gutter") {
		t.Errorf("atteso avviso stderr su mappa/gutter non piu' validi, output:\n%s", out)
	}
}
