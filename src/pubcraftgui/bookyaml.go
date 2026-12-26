package main

import (
	"bytes"
	"fmt"
	"io"
	"path/filepath"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// yamlBool interpreta i booleani di `toc:` con la stessa semantica della CLI
// (yaml_bool_parse in pubcraft.c): true/false, yes/no, on/off, 1/0 senza
// distinzione di maiuscole. Un valore assente, vuoto, `~` o `null` significa
// "non impostato" (set=false): resta il default. Qualsiasi altro valore è un
// errore esplicito in entrambe le implementazioni.
func yamlBool(v any, field string) (val bool, set bool, err error) {
	switch t := v.(type) {
	case nil:
		return false, false, nil
	case bool:
		return t, true, nil
	case string:
		switch strings.ToLower(strings.TrimSpace(t)) {
		case "true", "yes", "on", "1":
			return true, true, nil
		case "false", "no", "off", "0":
			return false, true, nil
		case "", "~", "null":
			return false, false, nil
		}
	case int:
		// La CLI legge il testo grezzo e accetta solo 1/0: un intero diverso
		// (es. 2) è un errore anche qui, per non divergere.
		if t == 0 || t == 1 {
			return t == 1, true, nil
		}
	case float64:
		// Testo grezzo come 1.0 o 2.5 non è un booleano accettato dalla CLI.
		return false, false, fmt.Errorf("%s non valido (atteso true/false, yes/no, on/off, 1/0)", field)
	}
	return false, false, fmt.Errorf("%s non valido (atteso true/false, yes/no, on/off, 1/0)", field)
}

// Validate YAML syntax and the supported book schema before changing projects.
// Decoding via a map also detects duplicate keys; unknown scalar metadata is
// retained rather than silently discarded on the next write.
// TocConfig sono le opzioni dell'indice automatico in book.yaml:
//
//	toc:
//	  subheads: true      # sottocapi (h3) annidati nell'indice (default false)
//	  pagenumbers: false  # numeri di pagina nell'indice di stampa (default true)
//
// I puntatori distinguono "non impostato" (conservato com'è nel file) dai
// valori espliciti: i default sono applicati dalla CLI.
type TocConfig struct {
	Subheads    *bool `json:"subheads,omitempty"`
	PageNumbers *bool `json:"pagenumbers,omitempty"`
}

func decodeBookYAML(data []byte) (*Book, error) {
	// Un book.yaml legacy può contenere chiavi uuid duplicate (bug delle
	// versioni precedenti). Le normalizziamo prima della decodifica, senza
	// toccare il file: il rewrite avviene solo tramite ensureBookUUID.
	data, err := collapseUUIDDuplicatesForRead(data)
	if err != nil {
		return nil, err
	}
	var fields map[string]yaml.Node
	decoder := yaml.NewDecoder(bytes.NewReader(data))
	if err := decoder.Decode(&fields); err != nil {
		return nil, err
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		return nil, fmt.Errorf("book.yaml deve contenere un solo documento YAML")
	}
	b := &Book{Language: "it", Chapters: []Chapter{}, ExtraFields: make(map[string]string), extraRaw: make(map[string]string)}
	for key, node := range fields {
		if key == "chapters" {
			if node.Tag == "!!null" {
				continue
			}
			if node.Kind != yaml.SequenceNode {
				return nil, fmt.Errorf("chapters deve essere una lista")
			}
			for _, item := range node.Content {
				if item.Kind != yaml.MappingNode {
					return nil, fmt.Errorf("capitolo non valido")
				}
				// La decodifica in mappa rifiuta anche le chiavi duplicate.
				var chapter map[string]string
				if err := item.Decode(&chapter); err != nil {
					return nil, err
				}
				fileName := strings.TrimSpace(chapter["file"])
				if fileName == "" {
					return nil, fmt.Errorf("capitolo privo di file")
				}
				// Contenimento del vault: il capitolo deve essere un semplice nome
				// di file nella cartella del libro. Percorsi assoluti, contenenti
				// separatori o ".." permetterebbero lettura e pubblicazione di file
				// arbitrari fuori dal progetto (es. da book.yaml ricevuti da terzi).
				if !isVaultChapterName(fileName) {
					return nil, fmt.Errorf("capitolo con percorso non consentito: %q (deve essere un nome file nella cartella del libro)", fileName)
				}
				b.Chapters = append(b.Chapters, Chapter{File: fileName, Title: chapter["title"], ID: chapter["id"], Type: chapter["type"], extra: chapterExtraFields(item)})
			}
			continue
		}
		if key == "toc" {
			if node.Tag == "!!null" {
				continue
			}
			if node.Kind != yaml.MappingNode {
				return nil, fmt.Errorf("toc deve essere una mappa di opzioni (subheads, pagenumbers)")
			}
			var opts map[string]any
			if err := node.Decode(&opts); err != nil {
				return nil, fmt.Errorf("toc non valido: %w", err)
			}
			tc := &TocConfig{}
			if v, ok := opts["subheads"]; ok {
				bv, set, err := yamlBool(v, "toc.subheads")
				if err != nil {
					return nil, err
				}
				if set {
					tc.Subheads = &bv
				}
			}
			if v, ok := opts["pagenumbers"]; ok {
				bv, set, err := yamlBool(v, "toc.pagenumbers")
				if err != nil {
					return nil, err
				}
				if set {
					tc.PageNumbers = &bv
				}
			}
			for k := range opts {
				if k != "subheads" && k != "pagenumbers" {
					// Stessa politica della CLI: avvisa e ignora, senza
					// rendere il progetto inutilizzabile.
					b.Warnings = append(b.Warnings,
						fmt.Sprintf("opzione toc sconosciuta '%s' ignorata (supportate: subheads, pagenumbers)", k))
				}
			}
			b.TOC = tc
			continue
		}
		if node.Kind != yaml.ScalarNode {
			return nil, fmt.Errorf("il campo %s deve essere scalare", key)
		}
		value := node.Value
		switch key {
		case "title":
			b.Title = value
		case "author":
			b.Author = value
		case "language":
			b.Language = value
		case "uuid":
			// Chiave assente, vuota o null (~/null) sono equivalenti: solo un
			// valore scalare non nullo è un identificatore persistente.
			if node.Tag == "!!null" {
				b.UUID = ""
			} else {
				b.UUID = value
			}
		case "cover":
			b.Cover = value
		case "style":
			b.Style = value
		case "opening":
			b.Opening = value
		case "font":
			b.Font = value
		case "scenebreak":
			b.SceneBreak = value
		case "trim":
			b.Trim = value
		case "pages":
			if err := node.Decode(&b.Pages); err != nil {
				return nil, fmt.Errorf("pages non valido: %w", err)
			}
		case "bleed":
			// Stessa semantica della CLI (yaml_bool_parse in pubcraft.c):
			// true/false, yes/no, on/off, 1/0; vuoto, ~ o null = default
			// false; qualsiasi altro valore e' un errore esplicito.
			var bv any
			if err := node.Decode(&bv); err != nil {
				return nil, fmt.Errorf("bleed non valido: %w", err)
			}
			val, set, err := yamlBool(bv, "bleed")
			if err != nil {
				return nil, err
			}
			b.Bleed = set && val
		case "chapterstart":
			// `chapterstart: right` fa iniziare capitoli e sezioni principali
			// su pagina dispari (recto) in stampa; `any` e il default (vuoto,
			// ~ o null = non impostato). Un altro valore e' un errore
			// esplicito, come per toc/bleed, in GUI e CLI.
			if node.Tag == "!!null" {
				b.ChapterStart = ""
				break
			}
			switch strings.ToLower(strings.TrimSpace(value)) {
			case "", "~", "null", "any":
				if strings.ToLower(strings.TrimSpace(value)) == "any" {
					b.ChapterStart = "any"
				} else {
					b.ChapterStart = ""
				}
			case "right":
				b.ChapterStart = "right"
			default:
				return nil, fmt.Errorf("chapterstart non valido (%q): atteso right oppure any", value)
			}
		case "runningheads":
			// Stessa semantica della CLI (yaml_bool_parse in pubcraft.c):
			// true/false, yes/no, on/off, 1/0; vuoto, ~ o null = default
			// false; qualsiasi altro valore e' un errore esplicito.
			var bv any
			if err := node.Decode(&bv); err != nil {
				return nil, fmt.Errorf("runningheads non valido: %w", err)
			}
			val, set, err := yamlBool(bv, "runningheads")
			if err != nil {
				return nil, err
			}
			b.RunningHeads = set && val
		case "frontmatternumbers":
			// `frontmatternumbers: roman` numera le pagine iniziali in romano
			// e fa ripartire il corpo da 1; `none` (e il default: vuoto, ~ o
			// null) lascia il comportamento attuale. Un altro valore e' un
			// errore esplicito, come per chapterstart, in GUI e CLI.
			if node.Tag == "!!null" {
				b.FrontMatterNumbers = ""
				break
			}
			switch strings.ToLower(strings.TrimSpace(value)) {
			case "", "~", "null":
				b.FrontMatterNumbers = ""
			case "none":
				b.FrontMatterNumbers = "none"
			case "roman":
				b.FrontMatterNumbers = "roman"
			default:
				return nil, fmt.Errorf("frontmatternumbers non valido (%q): atteso roman oppure none", value)
			}
		default:
			// ExtraFields conserva il valore decodificato; extraRaw il testo
			// YAML originale così che numeri e booleani ("5", "yes") non
			// diventino stringhe quotate al rewrite (P3-21).
			b.ExtraFields[key] = value
			b.extraRaw[key] = rawScalarText(node)
		}
	}
	if strings.TrimSpace(b.Title) == "" && len(b.Chapters) == 0 {
		return nil, fmt.Errorf("book.yaml privo di titolo o capitoli")
	}
	return b, nil
}

// chapterExtraFields conserva, nell'ordine del file, le chiavi che PubCraft non
// usa. I valori sono scalari: la decodifica del capitolo rifiuta gli altri.
// Le chiavi ereditate con "<<" vengono scritte per esteso.
func chapterExtraFields(item *yaml.Node) string {
	var out strings.Builder
	seen := map[string]bool{"file": true, "id": true, "title": true, "type": true}
	var walk func(*yaml.Node)
	walk = func(node *yaml.Node) {
		if node.Kind == yaml.AliasNode {
			node = node.Alias
		}
		if node.Kind == yaml.SequenceNode {
			for _, child := range node.Content {
				walk(child)
			}
			return
		}
		// Prima le chiavi esplicite, che prevalgono su quelle ereditate.
		var merged []*yaml.Node
		for i := 0; i+1 < len(node.Content); i += 2 {
			key, value := node.Content[i], node.Content[i+1]
			if key.ShortTag() == "!!merge" {
				merged = append(merged, value)
				continue
			}
			if seen[key.Value] {
				continue
			}
			seen[key.Value] = true
			if value.Kind == yaml.AliasNode {
				value = value.Alias
			}
			raw := "null"
			if value.Style&yaml.TaggedStyle != 0 {
				raw = value.ShortTag() + " " + strconv.Quote(value.Value)
			} else if value.ShortTag() != "!!null" {
				raw = rawScalarText(*value)
			}
			fmt.Fprintf(&out, "  %s: %s\n", yamlScalar(key.Value), raw)
		}
		for _, value := range merged {
			walk(value)
		}
	}
	walk(item)
	return out.String()
}

// isVaultChapterName verifica che il riferimento al capitolo sia un semplice
// nome di file contenuto nella cartella del libro (niente percorsi assoluti,
// separatori di directory, componenti ".." o nomi riservati).
func isVaultChapterName(name string) bool {
	if name == "" || name == "." || name == ".." {
		return false
	}
	if filepath.IsAbs(name) {
		return false
	}
	if strings.ContainsAny(name, `/\`) {
		return false
	}
	if name != filepath.Clean(name) {
		return false
	}
	if strings.HasPrefix(name, ".") {
		return false
	}
	return isMarkdownFile(name)
}

// rawScalarText restituisce il testo da riscrivere per un metadato extra:
// gli scalari plain su singola riga vengono preservati alla lettera così che
// numeri ("5") e booleani ("yes") non diventino stringhe quotate al rewrite.
// La riscrittura verbatim è ammessa solo se riletta produce la stessa stringa
// (esclude commenti troncati come "a #b", mappe come "a: b", ecc.).
func rawScalarText(node yaml.Node) string {
	if node.Style == 0 && node.Value != "" && !strings.ContainsAny(node.Value, "\n\r") {
		var probe string
		if err := yaml.Unmarshal([]byte(node.Value), &probe); err == nil && probe == node.Value {
			return node.Value
		}
	}
	if node.Value == "" {
		return `""`
	}
	return yamlScalar(node.Value)
}

// Keep simple values unchanged for CLI compatibility, but quote values whose
// punctuation/newlines would otherwise turn user-entered titles into invalid YAML.
func yamlScalar(value string) string {
	// Normalizza eventuali byte non UTF-8 (es. file legacy latin-1): senza
	// questo, strconv.Quote emette escape \xNN che YAML interpreta come
	// codepoint Unicode, corrompendo il testo al successivo caricamento.
	value = strings.ToValidUTF8(value, "\uFFFD")
	data, _ := yaml.Marshal(value)
	encoded := strings.TrimSpace(string(data))
	if encoded == value && !strings.ContainsAny(value, "\n\r\t") {
		return value
	}
	return strconv.Quote(value)
}
