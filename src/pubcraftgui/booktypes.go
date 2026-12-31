package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"unicode"
)

// Vocabolario dei tipi editoriali di sezione. Deve restare identico a
// src/cli/03-model.inc (type_is_known / type_is_copyright): una modifica qui va
// fatta anche lì, altrimenti la GUI e la CLI classificano diversamente gli
// stessi capitoli.
//
// `colophon` è un alias editoriale di `copyright`: in stampa è la stessa
// pagina di frontmatter (nessun titolo di capitolo, nessun capolettera, fuori
// dall'indice stampato). In book.yaml il valore scritto dall'autore non viene
// riscritto: si conserva com'è, cambia solo il comportamento.
var knownBookTypes = map[string]bool{
	"chapter":         true,
	"dedication":      true,
	"epigraph":        true,
	"copyright":       true,
	"about-author":    true,
	"acknowledgments": true,
	"prologue":        true,
	"epilogue":        true,
	"preface":         true,
}

var chapterTypeNames = map[string][]string{
	"copyright":       {"copyright", "colophon", "pagina copyright", "copyright page"},
	"dedication":      {"dedica", "dedication"},
	"epigraph":        {"epigrafe", "epigraph", "esergo"},
	"prologue":        {"prologo", "prologue"},
	"epilogue":        {"epilogo", "epilogue"},
	"about-author":    {"autore", "l autore", "sull autore", "nota sull autore", "about", "about author", "about the author"},
	"acknowledgments": {"ringraziamenti", "ringraziamento", "acknowledgments", "acknowledgements"},
	"preface":         {"prefazione", "preface", "foreword"},
}

func normalizeChapterName(s string) string {
	var b strings.Builder
	space := true
	for _, r := range s {
		if r >= 'A' && r <= 'Z' {
			b.WriteRune(r + ('a' - 'A'))
			space = false
		} else if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			b.WriteRune(r)
			space = false
		} else if r >= 128 && unicode.IsLetter(r) {
			// Names in the vocabulary are ASCII; retain non-ASCII letters as
			// a non-matching word character rather than dropping them.
			b.WriteByte(1)
			space = false
		} else if !space {
			b.WriteByte(' ')
			space = true
		}
	}
	return strings.TrimSpace(b.String())
}

func chapterFileName(file string) string {
	file = strings.ReplaceAll(file, `\`, `/`)
	base := strings.TrimSuffix(filepath.Base(file), filepath.Ext(file))
	i := 0
	for i < len(base) && base[i] >= '0' && base[i] <= '9' {
		i++
	}
	if i > 0 && i < len(base) && (base[i] == '-' || base[i] == '_' || base[i] == ' ') {
		for i < len(base) && (base[i] == '-' || base[i] == '_' || base[i] == ' ') {
			i++
		}
		base = base[i:]
	}
	return base
}

var chapterTypePrefixes = []struct{ typ, name string }{
	{"preface", "prefazione"},
	{"preface", "preface"},
	{"preface", "foreword"},
	{"prologue", "prologo"},
	{"prologue", "prologue"},
	{"epilogue", "epilogo"},
	{"epilogue", "epilogue"},
	{"acknowledgments", "ringraziamenti"},
	{"acknowledgments", "acknowledgments"},
	{"acknowledgments", "acknowledgements"},
	{"dedication", "dedica a"},
	{"dedication", "dedica ai"},
	{"dedication", "dedica al"},
	{"dedication", "dedica alla"},
	{"dedication", "dedica alle"},
	{"dedication", "dedica agli"},
	{"dedication", "dedica per"},
	{"dedication", "dedication to"},
	{"dedication", "dedication for"},
}

// inferChapterType matches normalized full names, then the listed leading
// phrases, in title or file base.
func inferChapterType(file, title string) string {
	fileName := normalizeChapterName(chapterFileName(file))
	titleName := normalizeChapterName(title)
	for _, typ := range []string{"copyright", "dedication", "epigraph", "prologue", "epilogue", "about-author", "acknowledgments", "preface"} {
		for _, name := range chapterTypeNames[typ] {
			if fileName == name || titleName == name {
				return typ
			}
		}
	}
	// Titoli lunghi che iniziano con il nome della sezione.
	for _, p := range chapterTypePrefixes {
		if strings.HasPrefix(fileName, p.name+" ") || strings.HasPrefix(titleName, p.name+" ") {
			return p.typ
		}
	}
	return "chapter"
}

// canonicalBookType normalizza un tipo di sezione al nome usato dal
// comportamento (alias compresi), senza toccare il valore salvato.
func canonicalBookType(t string) string {
	switch strings.ToLower(strings.TrimSpace(t)) {
	case "colophon":
		return "copyright"
	}
	return strings.ToLower(strings.TrimSpace(t))
}

// isKnownBookType indica se il tipo è riconosciuto (l'alias colophon lo è).
func isKnownBookType(t string) bool {
	t = strings.TrimSpace(t)
	if t == "" {
		return true
	}
	return knownBookTypes[canonicalBookType(t)]
}

// unknownBookTypeWarnings elenca i tipi di sezione non riconosciuti, una voce
// per tipo, con i capitoli interessati (numerazione 1-based come nell'indice).
func unknownBookTypeWarnings(b *Book) []string {
	if b == nil {
		return nil
	}
	byType := map[string][]int{}
	for i, ch := range b.Chapters {
		t := strings.ToLower(strings.TrimSpace(ch.Type))
		if t == "" || isKnownBookType(t) {
			continue
		}
		byType[t] = append(byType[t], i+1)
	}
	if len(byType) == 0 {
		return nil
	}
	keys := make([]string, 0, len(byType))
	for k := range byType {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make([]string, 0, len(keys))
	for _, k := range keys {
		out = append(out, fmt.Sprintf(
			"tipo di sezione '%s' non riconosciuto (capitolo %s): impaginato come capitolo normale. "+
				"Tipi supportati: chapter, dedication, epigraph, copyright, colophon, about-author, "+
				"acknowledgments, prologue, epilogue, preface.",
			k, joinInts(byType[k])))
	}
	return out
}

func joinInts(v []int) string {
	parts := make([]string, len(v))
	for i, n := range v {
		parts[i] = fmt.Sprint(n)
	}
	return strings.Join(parts, ", ")
}

// Avvisi già emessi in questo processo, per non riscrivere il registro
// diagnostico a ogni lettura di book.yaml.
var bookWarningOnce = struct {
	mu   sync.Mutex
	seen map[string]bool
}{seen: map[string]bool{}}

// reportBookWarnings registra una sola volta per processo e per progetto gli
// avvisi di metadati (tipi sconosciuti, opzioni toc ignorate). Non interrompe
// nulla: i contenuti restano e il progetto si apre normalmente.
func reportBookWarnings(vDir string, b *Book) {
	if b == nil || len(b.Warnings) == 0 {
		return
	}
	for _, w := range b.Warnings {
		key := vDir + "\x00" + w
		bookWarningOnce.mu.Lock()
		already := bookWarningOnce.seen[key]
		if !already {
			bookWarningOnce.seen[key] = true
		}
		bookWarningOnce.mu.Unlock()
		if already {
			continue
		}
		RecordDiagEvent("warning", "metadata", "BOOK_METADATA_WARNING", "parseBookYAML",
			w, "progetto: "+vDir, "", "")
		fmt.Fprintf(os.Stderr, "avviso: %s\n", w)
	}
}
