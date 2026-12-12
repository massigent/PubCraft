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

// M4 (tornata 3): con piu' passate di stampa l'avviso della pagina di
// copyright segnaposto compare piu' volte nell'output mostrato all'utente.
// Le righe di avviso identiche vanno deduplicate (output GUI soltanto).
func TestDedupeWarningLines(t *testing.T) {
	avvisoCopy := "avviso: la pagina di copyright e' un segnaposto da completare prima della stampa (nessun capitolo copyright/colophon)\n"
	in := "HTML di stampa in /x/print.html\n" + avvisoCopy +
		"passata sonda\n" + avvisoCopy +
		"passata numerata\n" + avvisoCopy +
		"avviso: altro avviso diverso\n" +
		"avviso: altro avviso diverso\n" +
		"HTML di stampa in /x/print.html\n"
	got := dedupeWarningLines(in)
	if n := strings.Count(got, avvisoCopy); n != 1 {
		t.Errorf("avviso copyright atteso 1 volta, ottenuto %d:\n%s", n, got)
	}
	if n := strings.Count(got, "avviso: altro avviso diverso\n"); n != 1 {
		t.Errorf("avviso diverso atteso 1 volta, ottenuto %d:\n%s", n, got)
	}
	// le righe non di avviso non vengono toccate, anche se ripetute
	if n := strings.Count(got, "HTML di stampa in /x/print.html\n"); n != 2 {
		t.Errorf("le righe non-avviso devono restare: attese 2, ottenute %d:\n%s", n, got)
	}
	// ordine della prima occorrenza preservato
	if !strings.HasPrefix(got, "HTML di stampa in /x/print.html\n"+avvisoCopy+"passata sonda\n") {
		t.Errorf("ordine non preservato:\n%s", got)
	}
	if got := dedupeWarningLines(""); got != "" {
		t.Errorf("output vuoto deve restare vuoto, ottenuto %q", got)
	}
	// idempotente
	if again := dedupeWarningLines(got); again != got {
		t.Errorf("dedupe non idempotente:\n%q\n%q", got, again)
	}
}

// Parita' `runningheads:` tra Go e CLI (stessa semantica di bleed):
// true/false, yes/no, on/off, 1/0; vuoto, ~ o null = default false;
// qualsiasi altro valore e' un errore esplicito in entrambi.
func TestRunningHeadsParityGoAndC(t *testing.T) {
	cBin := "../../build/pubcraft"
	if _, err := os.Stat(cBin); err != nil {
		t.Skipf("binario C non trovato in %s: compila prima con make", cBin)
	}
	cases := []struct {
		name    string
		value   string // vuoto = chiave assente (tranne il caso "empty")
		want    bool
		wantErr bool
	}{
		{"true", "true", true, false},
		{"yes", "yes", true, false},
		{"on", "on", true, false},
		{"one", "1", true, false},
		{"uppercase", "ON", true, false},
		{"false", "false", false, false},
		{"off", "off", false, false},
		{"zero", "0", false, false},
		{"null", "null", false, false},
		{"tilde", "~", false, false},
		{"empty", "", false, false},
		{"absent", "", false, false},
		{"invalid-word", "forse", false, true},
		{"invalid-two", "2", false, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			line := "runningheads: " + tc.value + "\n"
			if tc.name == "absent" {
				line = ""
			}
			yaml := "title: Parity\nauthor: A\nlanguage: it\n" + line + "chapters:\n- file: 01.md\n  id: c1\n  title: Uno\n"
			if err := os.WriteFile(filepath.Join(dir, "book.yaml"), []byte(yaml), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, "01.md"), []byte("Testo.\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			goBook, goErr := decodeBookYAML([]byte(yaml))
			out, cErr := exec.Command(cBin, "info", dir).CombinedOutput()
			if tc.wantErr {
				if goErr == nil {
					t.Fatalf("Go ha accettato runningheads: %s", tc.value)
				}
				if cErr == nil {
					t.Fatalf("CLI ha accettato runningheads: %s:\n%s", tc.value, out)
				}
				return
			}
			if goErr != nil {
				t.Fatalf("Go ha rifiutato runningheads: %s: %v", tc.value, goErr)
			}
			if cErr != nil {
				t.Fatalf("CLI ha rifiutato runningheads: %s: %v\n%s", tc.value, cErr, out)
			}
			if goBook.RunningHeads != tc.want {
				t.Fatalf("Go runningheads=%t, atteso %t", goBook.RunningHeads, tc.want)
			}
			cOn := strings.Contains(string(out), "runningheads: true")
			if cOn != tc.want {
				t.Fatalf("CLI runningheads=%t, atteso %t:\n%s", cOn, tc.want, out)
			}
		})
	}
}

// Parita' `frontmatternumbers:` tra Go e CLI (roman/none, come
// chapterstart): vuoto, ~ o null = default none; altro = errore esplicito.
func TestFrontMatterNumbersParityGoAndC(t *testing.T) {
	cBin := "../../build/pubcraft"
	if _, err := os.Stat(cBin); err != nil {
		t.Skipf("binario C non trovato in %s: compila prima con make", cBin)
	}
	cases := []struct {
		name    string
		value   string
		want    string // valore effettivo lato Go: "", "none" o "roman"
		isRoman bool
		wantErr bool
	}{
		{"roman", "roman", "roman", true, false},
		{"none", "none", "none", false, false},
		{"uppercase", "ROMAN", "roman", true, false},
		{"null", "null", "", false, false},
		{"tilde", "~", "", false, false},
		{"empty", "", "", false, false},
		{"absent", "", "", false, false},
		{"invalid-arabic", "arabic", "", false, true},
		{"invalid-word", "dispari", "", false, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			line := "frontmatternumbers: " + tc.value + "\n"
			if tc.name == "absent" {
				line = ""
			}
			yaml := "title: Parity\nauthor: A\nlanguage: it\n" + line + "chapters:\n- file: 01.md\n  id: c1\n  title: Uno\n"
			if err := os.WriteFile(filepath.Join(dir, "book.yaml"), []byte(yaml), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, "01.md"), []byte("Testo.\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			goBook, goErr := decodeBookYAML([]byte(yaml))
			out, cErr := exec.Command(cBin, "info", dir).CombinedOutput()
			if tc.wantErr {
				if goErr == nil {
					t.Fatalf("Go ha accettato frontmatternumbers: %s", tc.value)
				}
				if cErr == nil {
					t.Fatalf("CLI ha accettato frontmatternumbers: %s:\n%s", tc.value, out)
				}
				return
			}
			if goErr != nil {
				t.Fatalf("Go ha rifiutato frontmatternumbers: %s: %v", tc.value, goErr)
			}
			if cErr != nil {
				t.Fatalf("CLI ha rifiutato frontmatternumbers: %s: %v\n%s", tc.value, cErr, out)
			}
			if goBook.FrontMatterNumbers != tc.want {
				t.Fatalf("Go frontmatternumbers=%q, atteso %q", goBook.FrontMatterNumbers, tc.want)
			}
			cRoman := strings.Contains(string(out), "frontmatternumbers: roman")
			if cRoman != tc.isRoman {
				t.Fatalf("CLI frontmatter_roman=%t, atteso %t:\n%s", cRoman, tc.isRoman, out)
			}
		})
	}
}

// setrunningheads / setfrontmatternumbers: endpoint dedicati protetti come
// setchapterstart (mutation di progetto), con preservazione al rewrite.
func TestApiSetRunningHeadsAndFrontMatterNumbers(t *testing.T) {
	for _, p := range []string{"/api/setrunningheads", "/api/setfrontmatternumbers"} {
		if !isProjectMutation(http.MethodPost, p) {
			t.Fatalf("%s deve essere una mutation di progetto", p)
		}
	}
	dir := t.TempDir()
	setVault(dir)
	writeTestFile(t, filepath.Join(dir, "book.yaml"), "title: Libro\nauthor: A\nlanguage: it\nchapters:\n- file: 01.md\n  title: Uno\n")
	writeTestFile(t, filepath.Join(dir, "01.md"), "Testo.\n")

	body, _ := json.Marshal(map[string]bool{"runningheads": true})
	w := httptest.NewRecorder()
	apiSetRunningHeads(w, httptest.NewRequest("POST", "/api/setrunningheads", bytes.NewReader(body)))
	if w.Code != 200 {
		t.Fatalf("setrunningheads true: atteso 200, ottenuto %d (%s)", w.Code, w.Body.String())
	}
	raw, _ := os.ReadFile(filepath.Join(dir, "book.yaml"))
	if !strings.Contains(string(raw), "runningheads: true") {
		t.Errorf("book.yaml non aggiornato (runningheads):\n%s", raw)
	}
	if b := loadBook(); b == nil || !b.RunningHeads {
		t.Errorf("libro ricaricato senza runningheads: %+v", b)
	}
	// spegnere rimuove la chiave al rewrite (default), senza perdere il resto
	body, _ = json.Marshal(map[string]bool{"runningheads": false})
	w = httptest.NewRecorder()
	apiSetRunningHeads(w, httptest.NewRequest("POST", "/api/setrunningheads", bytes.NewReader(body)))
	if w.Code != 200 {
		t.Fatalf("setrunningheads false: atteso 200, ottenuto %d (%s)", w.Code, w.Body.String())
	}
	raw, _ = os.ReadFile(filepath.Join(dir, "book.yaml"))
	if strings.Contains(string(raw), "runningheads:") {
		t.Errorf("runningheads: false non deve restare nel book.yaml:\n%s", raw)
	}
	if b := loadBook(); b == nil || b.RunningHeads {
		t.Errorf("libro ricaricato con runningheads attivo: %+v", b)
	}

	bodyS, _ := json.Marshal(map[string]string{"frontmatternumbers": "roman"})
	w = httptest.NewRecorder()
	apiSetFrontMatterNumbers(w, httptest.NewRequest("POST", "/api/setfrontmatternumbers", bytes.NewReader(bodyS)))
	if w.Code != 200 {
		t.Fatalf("setfrontmatternumbers roman: atteso 200, ottenuto %d (%s)", w.Code, w.Body.String())
	}
	raw, _ = os.ReadFile(filepath.Join(dir, "book.yaml"))
	if !strings.Contains(string(raw), "frontmatternumbers: roman") {
		t.Errorf("book.yaml non aggiornato (frontmatternumbers):\n%s", raw)
	}
	if b := loadBook(); b == nil || b.FrontMatterNumbers != "roman" {
		t.Errorf("libro ricaricato senza frontmatternumbers roman: %+v", b)
	}

	bodyS, _ = json.Marshal(map[string]string{"frontmatternumbers": "arabic"})
	w = httptest.NewRecorder()
	apiSetFrontMatterNumbers(w, httptest.NewRequest("POST", "/api/setfrontmatternumbers", bytes.NewReader(bodyS)))
	if w.Code != http.StatusBadRequest {
		t.Errorf("valore non valido: atteso 400, ottenuto %d", w.Code)
	}
}

// Regola generale (tornata 3): con le nuove opzioni disattivate (chiavi
// assenti o ai valori di default) il print.html deve essere identico a
// prima: nessuna nuova regola CSS ne' attributi page:.
func TestPrintHTMLDefaultsUnchangedRound3(t *testing.T) {
	bin := pubcraftBinary(t)
	dir := t.TempDir()
	writeTestFile(t, filepath.Join(dir, "01.md"), "Testo del capitolo.\n")
	writeTestFile(t, filepath.Join(dir, "02.md"), "Altro testo.\n")
	outDir := filepath.Join(dir, "out")
	writeTestFile(t, filepath.Join(dir, "book.yaml"),
		"title: Libro Default\nauthor: Autore\nlanguage: it\nchapters:\n- file: 01.md\n  id: c1\n  title: Uno\n- file: 02.md\n  id: c2\n  title: Due\n")
	runCLI(t, bin, "build-print", dir, outDir)
	html1, err := os.ReadFile(filepath.Join(outDir, "print.html"))
	if err != nil {
		t.Fatal(err)
	}
	for _, frag := range []string{"titlenone", "bodymatter", "bodypage", "counter-increment", "lower-roman", "@top-center", "@page ch", "page: ch", "page: bodymatter"} {
		if strings.Contains(string(html1), frag) {
			t.Errorf("senza le nuove chiavi il print.html non deve contenere %q", frag)
		}
	}
	// stessi default scritti esplicitamente: HTML identico byte per byte
	writeTestFile(t, filepath.Join(dir, "book.yaml"),
		"title: Libro Default\nauthor: Autore\nlanguage: it\nrunningheads: false\nfrontmatternumbers: none\nchapters:\n- file: 01.md\n  id: c1\n  title: Uno\n- file: 02.md\n  id: c2\n  title: Due\n")
	runCLI(t, bin, "build-print", dir, outDir)
	html2, err := os.ReadFile(filepath.Join(outDir, "print.html"))
	if err != nil {
		t.Fatal(err)
	}
	if string(html1) != string(html2) {
		t.Errorf("print.html diverso con i default espliciti:\n--- senza chiavi ---\n%s\n--- default espliciti ---\n%s", html1, html2)
	}
}
