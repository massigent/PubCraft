package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode"
)

// Il vocabolario di booktypes.go deve restare allineato a src/cli/03-model.inc
// (type_is_known / type_is_copyright): questa tabella è il contratto condiviso.
func TestChapterTypeInferenceSharedCases(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "tests", "fixtures", "chapter_type_inference.tsv"))
	if err != nil {
		t.Fatal(err)
	}
	for n, line := range strings.Split(string(data), "\n") {
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Split(line, "\t")
		if len(fields) != 3 {
			t.Fatalf("fixture line %d has %d fields", n+1, len(fields))
		}
		if got := inferChapterType(fields[0], fields[1]); got != fields[2] {
			t.Errorf("line %d: inferChapterType(%q, %q) = %q, want %q", n+1, fields[0], fields[1], got, fields[2])
		}
	}
}

// Fail on toolchain Unicode changes rather than silently diverging from C.
func TestChapterUnicodeTableParity(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "chapter_unicode_letters.h"))
	if err != nil {
		t.Fatal(err)
	}
	type interval struct{ lo, hi rune }
	var ranges []interval
	for _, line := range strings.Split(string(data), "\n") {
		var lo, hi uint32
		if n, _ := fmt.Sscanf(strings.TrimSpace(line), "{0x%X, 0x%X},", &lo, &hi); n == 2 {
			if lo < 128 || hi < lo || len(ranges) > 0 && lo <= uint32(ranges[len(ranges)-1].hi) {
				t.Fatalf("invalid range: %s", line)
			}
			ranges = append(ranges, interval{rune(lo), rune(hi)})
		}
	}
	i := 0
	for r := rune(128); r <= unicode.MaxRune; r++ {
		for i < len(ranges) && ranges[i].hi < r {
			i++
		}
		got := i < len(ranges) && ranges[i].lo <= r
		if got != unicode.IsLetter(r) {
			t.Fatalf("C Unicode table differs at U+%04X", r)
		}
	}
}

func TestChapterFrontmatterTypePrecedence(t *testing.T) {
	dir := t.TempDir()
	for name, content := range map[string]string{
		"a.md": "---\ntitle: Colophon\ntype: dedication\n---\nBody\n",
		"b.md": "---\ntitle: Colophon\n---\nBody\n",
		"c.md": "---\ntitle: Colophon\ntype: dedication\n---\nBody\n",
		"d.md": "---\ntitle: Colophon\n---\nBody\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	path := filepath.Join(dir, "book.yaml")
	yaml := "title: Test\nchapters:\n- file: a.md\n- file: b.md\n- file: c.md\n  type: epigraph\n- file: d.md\n  title: Ordinary\n"
	if err := os.WriteFile(path, []byte(yaml), 0600); err != nil {
		t.Fatal(err)
	}
	b, err := parseBookYAML(path)
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range []string{"dedication", "copyright", "epigraph", "chapter"} {
		if b.Chapters[i].Type != want {
			t.Errorf("chapter %d: got %q, want %q", i, b.Chapters[i].Type, want)
		}
	}
	if err := writeBookYAMLAtLocked(path, b); err != nil {
		t.Fatal(err)
	}
	b, err = parseBookYAML(path)
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range []string{"dedication", "copyright", "epigraph", "chapter"} {
		if b.Chapters[i].Type != want {
			t.Errorf("round trip %d: got %q, want %q", i, b.Chapters[i].Type, want)
		}
	}
}

func TestChapterTypeVocabulary(t *testing.T) {
	known := []string{"chapter", "dedication", "epigraph", "copyright", "colophon",
		"about-author", "acknowledgments", "prologue", "epilogue", "preface", ""}
	for _, ty := range known {
		if !isKnownBookType(ty) {
			t.Errorf("tipo %q dovrebbe essere riconosciuto", ty)
		}
	}
	for _, ty := range []string{"part", "parts", "volume", "half-title", "toc", "copyrightt"} {
		if isKnownBookType(ty) {
			t.Errorf("tipo %q non dovrebbe essere riconosciuto", ty)
		}
	}
	// colophon è un alias di copyright, in qualunque forma/case
	for _, in := range []string{"colophon", "Colophon", " COLOPHON "} {
		if got := canonicalBookType(in); got != "copyright" {
			t.Errorf("canonicalBookType(%q) = %q, atteso copyright", in, got)
		}
	}
	if got := canonicalBookType("Dedication"); got != "dedication" {
		t.Errorf("canonicalBookType(Dedication) = %q, atteso dedication", got)
	}
}

// Un tipo sconosciuto non deve bloccare il progetto né perdere contenuti: viene
// solo segnalato, e book.yaml resta invariato (round-trip fedele).
func TestUnknownBookTypeWarnsAndRoundTrips(t *testing.T) {
	dir := t.TempDir()
	src := "title: Tipi\nauthor: A\nlanguage: it\nchapters:\n" +
		"- file: 01.md\n  id: c1\n  title: Uno\n  type: colophon\n" +
		"- file: 02.md\n  id: c2\n  title: Due\n  type: parties\n" +
		"- file: 03.md\n  id: c3\n  title: Tre\n"
	in := filepath.Join(dir, "book.yaml")
	if err := os.WriteFile(in, []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}
	b, err := parseBookYAML(in)
	if err != nil {
		t.Fatalf("un tipo sconosciuto non deve bloccare il progetto: %v", err)
	}
	if len(b.Chapters) != 3 {
		t.Fatalf("capitoli persi: %d", len(b.Chapters))
	}
	if b.Chapters[0].Type != "colophon" {
		t.Errorf("il tipo colophon non deve essere riscritto, trovato %q", b.Chapters[0].Type)
	}
	// colophon = alias noto: non deve generare avvisi su colophon
	for _, w := range b.Warnings {
		if strings.Contains(w, "'colophon'") {
			t.Errorf("colophon non deve essere segnalato come sconosciuto: %s", w)
		}
	}
	var unknown []string
	for _, w := range b.Warnings {
		if strings.Contains(w, "'parties'") {
			unknown = append(unknown, w)
		}
	}
	if len(unknown) != 1 {
		t.Fatalf("atteso un avviso per il tipo 'parties', avvisi: %v", b.Warnings)
	}
	if !strings.Contains(unknown[0], "capitolo 2") {
		t.Errorf("l'avviso deve indicare il capitolo interessato: %s", unknown[0])
	}
	if !strings.Contains(unknown[0], "impaginato come capitolo normale") {
		t.Errorf("l'avviso deve dire come viene trattato: %s", unknown[0])
	}

	// round-trip: il file riscritto conserva tipi e contenuti non riconosciuti
	out := filepath.Join(dir, "out.yaml")
	if err := writeBookYAMLAtLocked(out, b); err != nil {
		t.Fatalf("scrittura fallita: %v", err)
	}
	b2, err := parseBookYAML(out)
	if err != nil {
		t.Fatalf("rilettura fallita: %v", err)
	}
	if len(b2.Chapters) != 3 || b2.Chapters[0].Type != "colophon" || b2.Chapters[1].Type != "parties" || b2.Chapters[2].Type != "chapter" {
		t.Fatalf("round-trip non fedele: %+v", b2.Chapters)
	}
	rawOut, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(rawOut), "  type: chapter") {
		t.Fatal("il writer deve salvare anche il tipo chapter esplicito")
	}
}

// Un valore toc non valido resta un errore esplicito anche lato GUI, con lo
// stesso vocabolario della CLI.
func TestTocInvalidValueIsAnError(t *testing.T) {
	yaml := "title: X\nchapters:\n- file: 01.md\n  title: Uno\ntoc:\n  subheads: forse\n"
	if _, err := decodeBookYAML([]byte(yaml)); err == nil {
		t.Fatal("un valore toc non valido deve produrre un errore")
	} else if !strings.Contains(err.Error(), "toc.subheads") {
		t.Fatalf("messaggio poco esplicito: %v", err)
	}
	// opzione sconosciuta: avviso non bloccante, valore noto applicato
	b, err := decodeBookYAML([]byte("title: X\nchapters:\n- file: 01.md\n  title: Uno\ntoc:\n  depth: 3\n  subheads: on\n"))
	if err != nil {
		t.Fatalf("un'opzione toc sconosciuta non deve bloccare il progetto: %v", err)
	}
	if b.TOC == nil || b.TOC.Subheads == nil || !*b.TOC.Subheads {
		t.Fatalf("subheads: on non applicato: %+v", b.TOC)
	}
	found := false
	for _, w := range b.Warnings {
		if strings.Contains(w, "'depth'") {
			found = true
		}
	}
	if !found {
		t.Fatalf("atteso un avviso per l'opzione 'depth', avvisi: %v", b.Warnings)
	}
}
