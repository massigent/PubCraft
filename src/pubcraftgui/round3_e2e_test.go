package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// --- utilita' condivise per gli E2E della tornata 3 -------------------------

func round3Book(t *testing.T, extraYAML string, chapters []struct {
	file, title, typ string
}, filler int) (string, *Book) {
	t.Helper()
	vDir := t.TempDir()
	write := func(name, content string) {
		if err := os.WriteFile(filepath.Join(vDir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	var y strings.Builder
	y.WriteString("title: Libro Tornata Tre\nauthor: Autore Prova\nlanguage: it\n")
	y.WriteString(extraYAML)
	if !strings.Contains(extraYAML, "toc:") {
		y.WriteString("toc:\n  subheads: true\n")
	}
	y.WriteString("chapters:\n")
	for i, ch := range chapters {
		y.WriteString("- file: " + ch.file + "\n  title: " + ch.title + "\n")
		if ch.typ != "" {
			y.WriteString("  type: " + ch.typ + "\n")
		}
		num := i + 1
		// il marker sta dopo le prime parole: il capolettera separa la prima
		// lettera del paragrafo, il resto del marker resta contiguo nel testo
		body := fmt.Sprintf("Testo iniziale Marker%dInizioUnivoco. ", num)
		body += strings.Repeat("Paragrafo di riempimento per la paginazione con abbastanza parole da occupare lo spazio. ", filler)
		body += fmt.Sprintf("\n\n## Sezione%dUnivoca\n\nTesto MarkerSezione%d. ", num, num)
		body += strings.Repeat("Altro riempimento per continuare il capitolo. ", filler)
		write(ch.file, body)
	}
	write("book.yaml", y.String())
	b, err := parseBookYAML(filepath.Join(vDir, "book.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	return vDir, b
}

func round3Render(t *testing.T, vDir string, b *Book) (string, string, []string) {
	t.Helper()
	if toolPath == "" {
		p, err := filepath.Abs(filepath.Join("..", "..", "build", "pubcraft"))
		if err != nil {
			t.Skip("pubcraft non trovato")
		}
		if _, err := os.Stat(p); err != nil {
			t.Skip("pubcraft non trovato")
		}
		toolPath = p
	}
	if findPDFBrowser() == "" {
		t.Skip("nessun motore PDF installato")
	}
	withCleanBuild(t, "")
	outDir := filepath.Join(vDir, "out-stampa")
	html, pdf, _, _, _, err := renderPrintCore(vDir, b, "6x9", 200, false, outDir, findPDFBrowser(), nil, true)
	if err != nil {
		t.Fatalf("renderPrintCore: %v", err)
	}
	return html, pdf, pdfPageTextsForTest(t, pdf)
}

// L'estrattore di test compatta il testo senza spazi e le margin box di
// Chrome (testatina in alto, folio in basso) sono emesse prima del corpo:
// il folio e' quindi all'inizio del testo della pagina (preceduto dalla
// testatina, se presente). Per le pagine senza testatina il folio e'
// il prefisso iniziale: cifre per gli arabi, run di lettere romane per
// i romani (prefisso canonico piu' lungo della run, per non confondere
// il folio con l'inizio della parola successiva).
func romanForTest(n int) string {
	tab := []struct {
		v int
		s string
	}{{1000, "m"}, {900, "cm"}, {500, "d"}, {400, "cd"}, {100, "c"}, {90, "xc"}, {50, "l"}, {40, "xl"}, {10, "x"}, {9, "ix"}, {5, "v"}, {4, "iv"}, {1, "i"}}
	out := ""
	for _, e := range tab {
		for n >= e.v {
			out += e.s
			n -= e.v
		}
	}
	return out
}

func folioOfPage(tx string) string {
	if tx == "" {
		return ""
	}
	if tx[0] >= '0' && tx[0] <= '9' {
		i := 0
		for i < len(tx) && tx[i] >= '0' && tx[i] <= '9' {
			i++
		}
		return tx[:i]
	}
	i := 0
	for i < len(tx) && strings.ContainsRune("ivxlcdm", rune(tx[i])) {
		i++
	}
	run := tx[:i]
	for n := len(run); n >= 1; n-- {
		cand := run[:n]
		// valore della cand per ricostruzione: canonica se romanForTest(val)==cand
		val := 0
		vals := map[byte]int{'i': 1, 'v': 5, 'x': 10, 'l': 50, 'c': 100, 'd': 500, 'm': 1000}
		for j := 0; j < len(cand); j++ {
			v := vals[cand[j]]
			if j+1 < len(cand) && vals[cand[j+1]] > v {
				val -= v
			} else {
				val += v
			}
		}
		if val > 0 && romanForTest(val) == cand {
			return cand
		}
	}
	return ""
}

// squash toglie gli spazi: l'estrattore di test compatta senza spazi.
func squash(s string) string { return strings.ReplaceAll(s, " ", "") }

// Per ogni pagina non bianca (tranne la pagina del titolo, che conta ma
// non mostra il numero): prima del corpo il folio e' il romano della
// pagina fisica; dal corpo in poi e' l'arabo sequenziale 1, 2, 3...
// (le bianche sono saltate e non interrompono ne' l'una ne' l'altra serie).
func assertRound3Folios(t *testing.T, texts []string, bodyPage int) {
	t.Helper()
	for i, tx := range texts {
		pg := i + 1
		if pg == 1 || strings.TrimSpace(tx) == "" {
			continue
		}
		if pg < bodyPage {
			if got := folioOfPage(tx); got != romanForTest(pg) {
				t.Errorf("pagina %d (frontmatter): atteso folio %s, ottenuto %q", pg, romanForTest(pg), got)
			}
		} else {
			// anche le bianche del corpo contano: dispari sempre a destra
			body := pg - bodyPage + 1
			if got := folioOfPage(tx); got != fmt.Sprint(body) {
				t.Errorf("pagina %d (corpo): atteso folio %d, ottenuto %q", pg, body, got)
			}
		}
	}
}

func round3TocEntries(t *testing.T, html string) []struct{ key, title, num string } {
	t.Helper()
	raw, err := os.ReadFile(html)
	if err != nil {
		t.Fatal(err)
	}
	re := regexp.MustCompile(`<div class="toc-item[^>]*">\s*<div class="toc-t"><a href="#([^"]+)">([^<]+)</a></div>\s*<div class="toc-p">([^<]*)</div>`)
	var out []struct{ key, title, num string }
	for _, m := range re.FindAllStringSubmatch(string(raw), -1) {
		out = append(out, struct{ key, title, num string }{m[1], m[2], m[3]})
	}
	return out
}

func round3PageWith(t *testing.T, texts []string, marker string) int {
	t.Helper()
	for i, tx := range texts {
		if strings.Contains(tx, marker) {
			return i + 1
		}
	}
	return -1
}

// --- M2: testatine -----------------------------------------------------------

// Con runningheads le pagine pari (verso) devono portare il nome
// dell'autore e quelle dispari (recto) il titolo del capitolo corrente;
// nessuna testatina (titolo del capitolo come testatina) sul frontmatter.
// La pagina di apertura di un capitolo QUANDO cade a destra mostra
// comunque la sua testatina: Chrome 159 ignora `@page ch<N>:first`
// (verificato empiricamente), quindi qui si asserisce il comportamento
// reale, non la soppressione.
func TestRenderPrintCoreRunningHeadsE2E(t *testing.T) {
	if os.Getenv("PUBCRAFT_E2E_PDF") != "1" {
		t.Skip("e2e disattivato (impostare PUBCRAFT_E2E_PDF=1)")
	}
	titles := []string{"Capitolo Alfa", "Capitolo Bravo", "Capitolo Charlie"}
	vDir, b := round3Book(t, "runningheads: true\n", []struct {
		file, title, typ string
	}{
		{"cap1.md", titles[0], ""},
		{"cap2.md", titles[1], ""},
		{"cap3.md", titles[2], ""},
	}, 90)
	if !b.RunningHeads {
		t.Fatalf("runningheads non letto dal book.yaml")
	}
	html, _, texts := round3Render(t, vDir, b)
	for i, tx := range texts {
		t.Logf("pag %d: %.80q...tail=%.80q", i+1, tx, tx[max(0, len(tx)-40):])
	}
	tocPage := -1
	// la pagina indice contiene tutti i titoli: trovala come nel test round2
	for i, tx := range texts {
		all := true
		for _, title := range titles {
			if !strings.Contains(tx, squash(title)) {
				all = false
				break
			}
		}
		if all {
			tocPage = i + 1
			break
		}
	}
	if tocPage < 0 {
		t.Fatalf("pagina indice non trovata")
	}
	// nessuna testatina-titolo sulle pagine prima dell'indice
	for i := 0; i < tocPage-1; i++ {
		for _, title := range titles {
			if strings.Contains(texts[i], squash(title)) {
				t.Errorf("pagina %d (frontmatter): trovata testatina di capitolo %q", i+1, title)
			}
		}
	}
	markers := []string{"Marker1InizioUnivoco", "Marker2InizioUnivoco", "Marker3InizioUnivoco"}
	// capitolo corrente per pagina: dall'apertura (marker) al successivo
	current := -1
	for i := tocPage; i < len(texts); i++ {
		for ci, mk := range markers {
			if strings.Contains(texts[i], mk) {
				current = ci
			}
		}
		if current < 0 {
			t.Fatalf("pagina %d senza capitolo corrente (marker assenti)", i+1)
		}
		pageNum := i + 1
		if pageNum%2 == 0 {
			// verso: autore come testatina
			if !strings.Contains(texts[i], squash("Autore Prova")) {
				t.Errorf("pagina %d (pari, %s): testatina autore assente: %.100q", pageNum, titles[current], texts[i])
			}
		} else {
			// recto: titolo del capitolo corrente come testatina
			if !strings.Contains(texts[i], squash(titles[current])) {
				t.Errorf("pagina %d (dispari, %s): testatina capitolo assente: %.100q", pageNum, titles[current], texts[i])
			}
		}
	}
	// i numeri dell'indice restano quelli fisici corretti
	entries := round3TocEntries(t, html)
	if len(entries) < 6 {
		t.Fatalf("voci indice attese >= 6, ottenute %d", len(entries))
	}
	for _, e := range entries {
		printed := 0
		if _, err := fmt.Sscanf(e.num, "%d", &printed); err != nil || printed <= 0 {
			t.Errorf("voce %s (%s): numero indice non valido %q", e.key, e.title, e.num)
			continue
		}
		// pagina reale del capitolo dal suo marker di apertura
		if strings.HasPrefix(e.key, "ch") && !strings.Contains(e.key, "-s") {
			// titolo del capitolo dopo l'indice
			found := -1
			for i := tocPage; i < len(texts); i++ {
				if strings.Contains(texts[i], markers[atoi(e.key[2:])-1]) {
					found = i + 1
					break
				}
			}
			if found != printed {
				t.Errorf("voce %s (%s): indice %d, pagina reale %d", e.key, e.title, printed, found)
			}
			continue
		}
	}
}

func atoi(s string) int {
	n := 0
	for _, c := range s {
		if c < '0' || c > '9' {
			break
		}
		n = n*10 + int(c-'0')
	}
	return n
}

// Running heads insieme a chapterstart: right: i capitoli aprono su pagina
// dispari (recto, testatina = titolo), le bianche non hanno testatina ne'
// numero, le pari di continuazione portano l'autore.
func TestRenderPrintCoreRunningHeadsChapterStartRightE2E(t *testing.T) {
	if os.Getenv("PUBCRAFT_E2E_PDF") != "1" {
		t.Skip("e2e disattivato (impostare PUBCRAFT_E2E_PDF=1)")
	}
	titles := []string{"Capitolo Alfa", "Capitolo Bravo", "Capitolo Charlie"}
	vDir, b := round3Book(t, "runningheads: true\nchapterstart: right\n", []struct {
		file, title, typ string
	}{
		{"cap1.md", titles[0], ""},
		{"cap2.md", titles[1], ""},
		{"cap3.md", titles[2], ""},
	}, 90)
	html, _, texts := round3Render(t, vDir, b)
	for i, tx := range texts {
		t.Logf("pag %d: %.80q...tail=%.80q", i+1, tx, tx[max(0, len(tx)-40):])
	}
	tocPage := -1
	for i, tx := range texts {
		all := true
		for _, title := range titles {
			if !strings.Contains(tx, squash(title)) {
				all = false
				break
			}
		}
		if all {
			tocPage = i + 1
			break
		}
	}
	if tocPage < 0 {
		t.Fatalf("pagina indice non trovata")
	}
	markers := []string{"Marker1InizioUnivoco", "Marker2InizioUnivoco", "Marker3InizioUnivoco"}
	blanks := 0
	current := -1
	for i := tocPage; i < len(texts); i++ {
		tx := texts[i]
		pageNum := i + 1
		if strings.TrimSpace(tx) == "" {
			blanks++
			if pageNum%2 != 0 {
				t.Errorf("pagina bianca %d su pagina dispari", pageNum)
			}
			continue
		}
		for ci, mk := range markers {
			if strings.Contains(tx, mk) {
				current = ci
				if pageNum%2 != 1 {
					t.Errorf("apertura %s a pagina %d (attesa dispari con chapterstart right)", titles[ci], pageNum)
				}
			}
		}
		if current < 0 {
			t.Fatalf("pagina %d senza capitolo corrente", pageNum)
		}
		if pageNum%2 == 0 {
			if !strings.Contains(tx, squash("Autore Prova")) {
				t.Errorf("pagina %d (pari): testatina autore assente: %.100q", pageNum, tx)
			}
		} else if !strings.Contains(tx, squash(titles[current])) {
			t.Errorf("pagina %d (dispari, %s): testatina capitolo assente: %.100q", pageNum, titles[current], tx)
		}
	}
	if blanks == 0 {
		t.Error("nessuna pagina bianca con chapterstart: right")
	}
	for _, e := range round3TocEntries(t, html) {
		printed := 0
		if _, err := fmt.Sscanf(e.num, "%d", &printed); err != nil || printed <= 0 {
			t.Errorf("voce %s (%s): numero indice non valido %q", e.key, e.title, e.num)
			continue
		}
		if strings.Contains(e.key, "-s") {
			continue
		}
		ci := atoi(e.key[2:]) - 1
		if ci < 0 || ci >= len(markers) {
			continue
		}
		real := round3PageWith(t, texts, markers[ci])
		if real != printed {
			t.Errorf("voce %s (%s): indice %d, pagina reale %d", e.key, e.title, printed, real)
		}
	}
}

// --- M3: numeri romani per le pagine iniziali --------------------------------

// Con frontmatternumbers: roman le pagine iniziali portano i romani
// (il titolo conta ma non mostra il numero), il corpo riparte da 1 e i
// numeri dell'indice coincidono coi numeri stampati: romano per la voce
// di frontmatter (prefazione), arabi dal primo capitolo.
func TestRenderPrintCoreFrontMatterRomanE2E(t *testing.T) {
	if os.Getenv("PUBCRAFT_E2E_PDF") != "1" {
		t.Skip("e2e disattivato (impostare PUBCRAFT_E2E_PDF=1)")
	}
	vDir, b := round3Book(t, "frontmatternumbers: roman\n", []struct {
		file, title, typ string
	}{
		{"pref.md", "Prefazione", "preface"},
		{"cap1.md", "Capitolo Alfa", ""},
		{"cap2.md", "Capitolo Bravo", ""},
	}, 90)
	if b.FrontMatterNumbers != "roman" {
		t.Fatalf("frontmatternumbers non letto: %q", b.FrontMatterNumbers)
	}
	html, _, texts := round3Render(t, vDir, b)
	for i, tx := range texts {
		t.Logf("pag %d (folio %q): %.80q", i+1, folioOfPage(tx), tx)
	}
	// pagina 1: titolo, nessun numero stampato (conta ma non mostra)
	if folioOfPage(texts[0]) != "" {
		t.Errorf("pagina del titolo deve contare ma non mostrare il numero (folio %q)", folioOfPage(texts[0]))
	}
	// pagina 2: copyright segnaposto = ii; pagina 3: indice = iii
	// (il folio e' il prefisso iniziale del testo compattato)
	if got := folioOfPage(texts[1]); got != "ii" {
		t.Errorf("pagina copyright: atteso folio ii, ottenuto %q (testo: %.140q)", got, texts[1])
	}
	if got := folioOfPage(texts[2]); got != "iii" {
		t.Errorf("pagina indice: atteso folio iii, ottenuto %q", got)
	}
	// prefazione: prima pagina di corpo-logico ma ancora frontmatter -> iv
	prefPage := round3PageWith(t, texts, "Marker1InizioUnivoco")
	if prefPage != 4 {
		t.Fatalf("prefazione: pagina fisica attesa 4, ottenuta %d", prefPage)
	}
	if got := folioOfPage(texts[prefPage-1]); got != "iv" {
		t.Errorf("prefazione: atteso folio iv, ottenuto %q", got)
	}
	// primo capitolo: corpo da 1; i folio successivi salgono di 1
	cap1Page := round3PageWith(t, texts, "Marker2InizioUnivoco")
	if cap1Page < 0 {
		t.Fatalf("marker capitolo 1 non trovato")
	}
	if got := folioOfPage(texts[cap1Page-1]); got != "1" {
		t.Errorf("primo capitolo: atteso folio 1, ottenuto %q", got)
	}
	assertRound3Folios(t, texts, cap1Page)
	// ogni voce dell'indice coincide col folio stampato sulla sua pagina
	for _, e := range round3TocEntries(t, html) {
		var marker string
		switch e.key {
		case "ch1":
			marker = "Marker1InizioUnivoco"
		case "ch1-s1":
			marker = "MarkerSezione1"
		case "ch2":
			marker = "Marker2InizioUnivoco"
		case "ch2-s1":
			marker = "MarkerSezione2"
		case "ch3":
			marker = "Marker3InizioUnivoco"
		case "ch3-s1":
			marker = "MarkerSezione3"
		default:
			continue
		}
		pg := round3PageWith(t, texts, marker)
		if pg < 0 {
			t.Errorf("voce %s (%s): marker %q non trovato nel PDF", e.key, e.title, marker)
			continue
		}
		if got := folioOfPage(texts[pg-1]); got != e.num {
			t.Errorf("voce %s (%s): indice %q, folio stampato %q (pagina %d)", e.key, e.title, e.num, got, pg)
		}
	}
}

// Roman + chapterstart: right: il primo capitolo deve cadere su pagina 1
// fisica dispari; come il frontmatter ha un numero dispari di pagine
// (qui 4 con la prefazione: titolo, copyright, indice, prefazione) serve
// una bianca prima del corpo. Le bianche contano ma non mostrano numero.
func TestRenderPrintCoreFrontMatterRomanChapterStartRightE2E(t *testing.T) {
	if os.Getenv("PUBCRAFT_E2E_PDF") != "1" {
		t.Skip("e2e disattivato (impostare PUBCRAFT_E2E_PDF=1)")
	}
	for _, heads := range []string{"false", "true"} {
		t.Run("runningheads="+heads, func(t *testing.T) {
			testRomanChapterStartRight(t, "runningheads: "+heads+"\n")
		})
	}
}

func TestRenderPrintCoreRomanRightWithoutTocPageNumbersE2E(t *testing.T) {
	if os.Getenv("PUBCRAFT_E2E_PDF") != "1" {
		t.Skip("e2e disattivato (impostare PUBCRAFT_E2E_PDF=1)")
	}
	vDir, b := round3Book(t, "frontmatternumbers: roman\nchapterstart: right\ntoc:\n  pagenumbers: false\n", []struct {
		file, title, typ string
	}{
		{"pref.md", "Prefazione", "preface"},
		{"cap1.md", "Capitolo Alfa", ""},
		{"cap2.md", "Capitolo Bravo", ""},
		{"cap3.md", "Capitolo Charlie", ""},
	}, 90)
	if toolPath == "" {
		toolPath, _ = filepath.Abs(filepath.Join("..", "..", "build", "pubcraft"))
	}
	if findPDFBrowser() == "" {
		t.Skip("nessun motore PDF installato")
	}
	withCleanBuild(t, "")
	exportDir := filepath.Join(vDir, "export-mappa")
	_, _, _, exportPages, exportMap, err := renderPrintCore(vDir, b, "6x9", 90, false, exportDir, findPDFBrowser(), nil, true)
	if err != nil {
		t.Fatalf("generazione mappa export: %v", err)
	}
	outDir := filepath.Join(vDir, "preview-anteprima")
	html, pdf, _, _, _, err := renderPrintCore(vDir, b, "6x9", exportPages, false, outDir, findPDFBrowser(), exportMap, false)
	if err != nil {
		t.Fatalf("renderPrintCore (percorso anteprima): %v", err)
	}
	if _, err := os.Stat(pdf); err != nil {
		t.Fatalf("PDF anteprima non creato: %v", err)
	}
	texts := pdfPageTextsForTest(t, pdf)
	first := round3PageWith(t, texts, "Marker2InizioUnivoco")
	if first < 1 || first%2 != 1 {
		t.Fatalf("il corpo deve iniziare su una pagina fisica dispari, ottenuto %d", first)
	}
	if got := folioOfPage(texts[first-1]); got != "1" {
		t.Fatalf("il primo folio del corpo deve ripartire da 1, ottenuto %q sulla pagina %d", got, first)
	}
	for i := 0; i < first-1; i++ {
		if strings.TrimSpace(texts[i]) == "" {
			continue
		}
		folio := folioOfPage(texts[i])
		if folio != "" && strings.Trim(folio, "ivxlcdm") != "" {
			t.Errorf("folio frontmatter non romano alla pagina fisica %d: %q", i+1, folio)
		}
	}
	for _, title := range []string{"Capitolo Alfa", "Capitolo Bravo", "Capitolo Charlie"} {
		page := -1
		for i := first - 1; i < len(texts); i++ {
			if strings.Contains(texts[i], squash(strings.ToUpper(title))) {
				page = i + 1
				break
			}
		}
		if page < 0 || page%2 != 1 {
			t.Errorf("apertura %s non a destra: pagina %d", title, page)
		}
	}
	for _, entry := range round3TocEntries(t, html) {
		if entry.num != "" {
			t.Errorf("toc.pagenumbers=false ma %s stampa numero %q", entry.title, entry.num)
		}
	}
}

func testRomanChapterStartRight(t *testing.T, extraYAML string) {
	t.Helper()
	vDir, b := round3Book(t, "frontmatternumbers: roman\nchapterstart: right\n"+extraYAML, []struct {
		file, title, typ string
	}{
		{"pref.md", "Prefazione", "preface"},
		{"cap1.md", "Capitolo Alfa", ""},
		{"cap2.md", "Capitolo Bravo", ""},
		{"cap3.md", "Capitolo Charlie", ""},
		{"cap4.md", "Capitolo Delta", ""},
	}, 90)
	html, _, texts := round3Render(t, vDir, b)
	// l'estrattore mette la testatina prima del folio: la tolgo
	for i := range texts {
		for _, h := range []string{"Autore Prova", "Prefazione", "Capitolo Alfa", "Capitolo Bravo", "Capitolo Charlie", "Capitolo Delta"} {
			if rest, ok := strings.CutPrefix(texts[i], squash(h)); ok && extraYAML == "runningheads: true\n" {
				texts[i] = rest
				break
			}
		}
	}
	for i, tx := range texts {
		t.Logf("pag %d (folio %q): %.80q", i+1, folioOfPage(tx), tx)
	}
	cap1Page := round3PageWith(t, texts, "Marker2InizioUnivoco")
	if cap1Page < 0 || cap1Page%2 != 1 {
		t.Fatalf("primo capitolo: pagina fisica attesa dispari, ottenuta %d", cap1Page)
	}
	if got := folioOfPage(texts[cap1Page-1]); got != "1" {
		t.Errorf("primo capitolo: atteso folio 1, ottenuto %q", got)
	}
	assertRound3Folios(t, texts, cap1Page)
	// ogni voce dell'indice coincide col folio stampato
	for _, e := range round3TocEntries(t, html) {
		var marker string
		switch e.key {
		case "ch1":
			marker = "Marker1InizioUnivoco"
		case "ch1-s1":
			marker = "MarkerSezione1"
		case "ch2":
			marker = "Marker2InizioUnivoco"
		case "ch2-s1":
			marker = "MarkerSezione2"
		case "ch3":
			marker = "Marker3InizioUnivoco"
		case "ch3-s1":
			marker = "MarkerSezione3"
		case "ch4":
			marker = "Marker4InizioUnivoco"
		case "ch4-s1":
			marker = "MarkerSezione4"
		default:
			continue
		}
		pg := round3PageWith(t, texts, marker)
		if pg < 0 {
			t.Errorf("voce %s (%s): marker non trovato", e.key, e.title)
			continue
		}
		if got := folioOfPage(texts[pg-1]); got != e.num {
			t.Errorf("voce %s (%s): indice %q, folio stampato %q (pagina %d)", e.key, e.title, e.num, got, pg)
		}
	}
	// almeno una bianca (senza testo ne' folio), prima del primo capitolo
	blankBefore := false
	for i := 0; i < cap1Page-1; i++ {
		if strings.TrimSpace(texts[i]) == "" {
			blankBefore = true
		}
	}
	if !blankBefore {
		t.Error("attesa una pagina bianca prima del primo capitolo con chapterstart: right")
	}
	// senza una bianca dentro il corpo il test non proverebbe nulla
	blankInside := false
	for i := cap1Page; i < len(texts)-1; i++ {
		if strings.TrimSpace(texts[i]) == "" {
			blankInside = true
		}
	}
	if !blankInside {
		t.Error("attesa una pagina bianca dentro il corpo")
	}
}
