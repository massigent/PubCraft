package main

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// apiImport scompatta un archivio in un vault markdown con `pubcraft export-md`
// e lo apre. La cartella viene creata accanto al file, col nome del file.
// ----------------------------------------------------------- import .docx

// Converte un manoscritto Word (.docx) in un vault markdown nuovo.
// Heading1/Title → nuovo capitolo (file NN-titolo.md), Heading2/3 → "## "
// nel capitolo, corsivo/grassetto dei run → *x* / **x**. Le immagini
// esistono ma pubcraft le gestisce dal vault: qui si importa solo il testo
// (la regola di Atticus: mai portare media dentro il manoscritto).

// Parser docx a token (xml.Decoder): controllo totale su run, hyperlink,
// stili paragrafo — encoding/xml su struct con ",any" è insidioso coi
// namespace di OOXML, qui niente sorprese.

type docxRunData struct {
	text string
	bold bool
	ital bool
	link string // rId del hyperlink che lo contiene ("" = nessuno)
}

type docxParaData struct {
	style string
	runs  []docxRunData
}

// docxParseParas estrae i paragrafi con stili, flag di run e id-link.
func docxParseParas(data []byte) []docxParaData {
	type fw struct {
		bold, ital bool
		link       string
	}
	var paras []docxParaData
	var p *docxParaData
	var run *docxRunData
	// stack di contesto: cosa stiamo attraversando
	inBody, inPPr, inRPr := false, false, false
	// delDepth>0: dentro testo eliminato (revisioni Word) da non importare.
	// brType: tipo di <w:br/> in corso ("page", "column", "textWrapping").
	delDepth := 0
	linkID := ""
	dec := xml.NewDecoder(bytes.NewReader(data))
	dec.Strict = false
	var text strings.Builder
	flushText := func() {
		if run != nil && text.Len() > 0 {
			run.text += text.String()
			text.Reset()
		}
	}
	local := func(name xml.Name) string { return name.Local }
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch local(t.Name) {
			case "body":
				inBody = true
			case "p":
				if inBody {
					paras = append(paras, docxParaData{})
					p = &paras[len(paras)-1]
				}
			case "pPr":
				if p != nil {
					inPPr = true
				}
			case "pStyle":
				if inPPr && p != nil {
					for _, a := range t.Attr {
						if local(a.Name) == "val" {
							p.style = a.Value
						}
					}
				}
			case "r":
				if p != nil && delDepth == 0 {
					flushText()
					p.runs = append(p.runs, docxRunData{link: linkID})
					run = &p.runs[len(p.runs)-1]
				}
			case "rPr":
				if run != nil {
					inRPr = true
				}
			case "b":
				if inRPr && run != nil {
					run.bold = true
					for _, a := range t.Attr {
						if local(a.Name) == "val" {
							v := strings.ToLower(a.Value)
							if v == "false" || v == "0" || v == "off" {
								run.bold = false
							}
						}
					}
				}
			case "i":
				if inRPr && run != nil {
					run.ital = true
					for _, a := range t.Attr {
						if local(a.Name) == "val" {
							v := strings.ToLower(a.Value)
							if v == "false" || v == "0" || v == "off" {
								run.ital = false
							}
						}
					}
				}
			case "t":
				// il testo arriva come chardata nel caso "default" qui sotto
			case "del", "moveFrom":
				delDepth++
			case "br":
				brType := ""
				for _, a := range t.Attr {
					if local(a.Name) == "type" {
						brType = strings.ToLower(a.Value)
					}
				}
				switch brType {
				case "page", "column":
					// Interruzione di pagina/colonna: separatore di scena,
					// altrimenti andrebbe persa nell'import.
					if p != nil && delDepth == 0 {
						flushText()
						p.runs = append(p.runs, docxRunData{link: linkID})
						run = &p.runs[len(p.runs)-1]
						run.text += "\n\n* * *\n\n"
					}
				default:
					// A capo semplice.
					if p != nil && run != nil && delDepth == 0 {
						text.WriteString("\n")
					}
				}
			case "tab":
				if p != nil && run != nil && delDepth == 0 {
					text.WriteString("\t")
				}
			case "noBreakHyphen":
				if p != nil && run != nil && delDepth == 0 {
					text.WriteString("\u2011")
				}
			case "hyperlink":
				if p != nil {
					for _, a := range t.Attr {
						if local(a.Name) == "id" {
							linkID = a.Value
						}
					}
				}
			}
		case xml.CharData:
			if run != nil && delDepth == 0 {
				text.Write(t)
			}
		case xml.EndElement:
			switch local(t.Name) {
			case "t":
				flushText()
			case "rPr":
				inRPr = false
			case "r":
				flushText()
				run = nil
			case "del", "moveFrom":
				if delDepth > 0 {
					delDepth--
				}
			case "pPr":
				inPPr = false
			case "hyperlink":
				linkID = ""
			case "p":
				run = nil
				text.Reset()
				p = nil
			case "body":
				inBody = false
			}
		}
	}
	return paras
}

func isExternalURL(s string) bool {
	return strings.HasPrefix(s, "http://") || strings.HasPrefix(s, "https://") ||
		strings.HasPrefix(s, "mailto:")
}

// docxParaMarkdown: paragrafo → riga markdown (grassetto/corsivo/link).
// Gli spazi di chiusura di Word restano fuori dai delimitatori.
func docxParaMarkdown(p docxParaData, rels map[string]string) string {
	emph := func(t, m string) string {
		lead, trail := "", ""
		for strings.HasPrefix(t, " ") {
			lead += " "
			t = t[1:]
		}
		for strings.HasSuffix(t, " ") {
			trail += " "
			t = t[:len(t)-1]
		}
		if t == "" {
			return lead + trail
		}
		return lead + m + t + m + trail
	}
	markers := func(b, i bool) string {
		switch {
		case b && i:
			return "***"
		case b:
			return "**"
		case i:
			return "*"
		}
		return ""
	}
	var out strings.Builder
	// raggruppa i run consecutivi con lo stesso link
	seg := func(runs []docxRunData) {}
	_ = seg
	i := 0
	for i < len(p.runs) {
		if p.runs[i].link != "" {
			target := rels[p.runs[i].link]
			var ltxt strings.Builder
			j := i
			for j < len(p.runs) && p.runs[j].link == p.runs[i].link {
				m := markers(p.runs[j].bold, p.runs[j].ital)
				t := p.runs[j].text
				if m != "" {
					ltxt.WriteString(emph(t, m))
				} else {
					ltxt.WriteString(t)
				}
				j++
			}
			if isExternalURL(target) {
				out.WriteString("[" + strings.TrimSpace(ltxt.String()) + "](" + target + ")")
			} else {
				out.WriteString(ltxt.String())
			}
			i = j
			continue
		}
		m := markers(p.runs[i].bold, p.runs[i].ital)
		if m != "" {
			out.WriteString(emph(p.runs[i].text, m))
		} else {
			out.WriteString(p.runs[i].text)
		}
		i++
	}
	return out.String()
}

func mdEscapeLine(s string) string {
	s = strings.TrimSpace(s)
	// non far scambiare la riga per markdown
	if strings.HasPrefix(s, "#") || strings.HasPrefix(s, "-") || strings.HasPrefix(s, ">") ||
		strings.HasPrefix(s, "!") || strings.HasPrefix(s, "|") {
		return "\\" + s
	}
	return s
}

func isHeading1Style(s string) bool {
	s = strings.ToLower(s)
	return s == "heading1" || s == "titolo1" || s == "title" || s == "titolo"
}

func isHeading2Style(s string) bool {
	s = strings.ToLower(s)
	return s == "heading2" || s == "titolo2"
}

func docxReadZip(r *zip.Reader, name string) ([]byte, error) {
	for _, f := range r.File {
		if f.Name == name {
			rc, err := f.Open()
			if err != nil {
				return nil, err
			}
			defer rc.Close()
			return io.ReadAll(rc)
		}
	}
	return nil, fmt.Errorf("%s non trovato nel docx", name)
}

// importDocxVault converte src (.docx) in un vault nuovo e ne restituisce il Book.
// Heading1/Title → nuovo capitolo, Heading2/3 → "## " nel capitolo.
// Le immagini non vengono portate dentro (media separati dal manoscritto).
// joinMarkdownParas unisce i paragrafi con righe vuote preservando i blocchi
// di codice recintati (``` / ~~~), le cui righe vanno unite con un solo \n.
func joinMarkdownParas(paras []string) string {
	var out strings.Builder
	inFence := false
	for _, ln := range paras {
		trimmed := strings.TrimSpace(ln)
		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			if out.Len() > 0 && !inFence {
				out.WriteString("\n\n")
			} else if out.Len() > 0 {
				out.WriteString("\n")
			}
			out.WriteString(ln)
			inFence = !inFence
			continue
		}
		if out.Len() > 0 {
			if inFence {
				out.WriteString("\n")
			} else {
				out.WriteString("\n\n")
			}
		}
		out.WriteString(ln)
	}
	return out.String()
}

func importDocxVault(src string) (*Book, error) {
	zr, err := zip.OpenReader(src)
	if err != nil {
		return nil, fmt.Errorf("non è un .docx valido (zip): %w", err)
	}
	defer zr.Close()
	zrReader := &zr.Reader
	docData, err := docxReadZip(zrReader, "word/document.xml")
	if err != nil {
		return nil, err
	}
	paras := docxParseParas(docData)
	// metadati (se ci sono)
	title, author := "", ""
	if core, err2 := docxReadZip(zrReader, "docProps/core.xml"); err2 == nil {
		type coreProps struct {
			Title   string `xml:"title"`
			Creator string `xml:"creator"`
		}
		var cp coreProps
		if xml.Unmarshal(core, &cp) == nil {
			title, author = strings.TrimSpace(cp.Title), strings.TrimSpace(cp.Creator)
		}
	}
	// rels dei link: rId → target
	rels := map[string]string{}
	if rd, err2 := docxReadZip(zrReader, "word/_rels/document.xml.rels"); err2 == nil {
		type rel struct {
			Id     string `xml:"Id,attr"`
			Target string `xml:"Target,attr"`
		}
		type relsDoc struct {
			R []rel `xml:"Relationship"`
		}
		var rd2 relsDoc
		if xml.Unmarshal(rd, &rd2) == nil {
			for _, x := range rd2.R {
				rels[x.Id] = x.Target
			}
		}
	}

	// impacchetta in capitoli
	type ch struct {
		title string
		lines []string
	}
	chapters := []ch{}
	cur := (*ch)(nil)
	addLine := func(s string) {
		if s == "" {
			return
		}
		if cur == nil {
			chapters = append(chapters, ch{title: "Manoscritto"})
			cur = &chapters[len(chapters)-1]
		}
		cur.lines = append(cur.lines, s)
	}
	for _, p := range paras {
		style := strings.ToLower(p.style)
		line := mdEscapeLine(docxParaMarkdown(p, rels))
		switch {
		case isHeading1Style(style):
			if line != "" {
				chapters = append(chapters, ch{title: strings.TrimPrefix(line, "\\")})
				cur = &chapters[len(chapters)-1]
			}
		case isHeading2Style(style):
			if line != "" {
				addLine("## " + strings.TrimPrefix(line, "\\"))
			}
		default:
			addLine(line)
		}
	}
	if len(chapters) == 0 {
		return nil, fmt.Errorf("il docx non contiene paragrafi leggibili")
	}
	if title == "" {
		title = strings.TrimSuffix(filepath.Base(src), filepath.Ext(src))
	}

	// cartella vault accanto al docx
	name := slugify(strings.TrimSuffix(filepath.Base(src), filepath.Ext(src)))
	if name == "" || name == "capitolo" {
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
	bookUUID, _ := newUUID()
	book := &Book{
		Title:      title,
		Author:     author,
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
		body := ""
		if len(c.lines) > 0 {
			body = joinMarkdownParas(c.lines) + "\n"
		}
		md := fmt.Sprintf("---\nid: %s\ntitle: %s\n---\n\n%s", id, yamlScalar(t), body)
		if err := os.WriteFile(filepath.Join(dest, file), []byte(md), 0o644); err != nil {
			return nil, err
		}
		book.Chapters = append(book.Chapters, Chapter{File: file, ID: id, Title: t})
	}
	setVault(dest)
	if err := writeBookYAML(book); err != nil {
		return nil, err
	}
	return loadBook(), nil
}
