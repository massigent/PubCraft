package main

import (
	"archive/zip"
	"encoding/xml"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

func importOdtVault(src string) (*Book, error) {
	zr, err := zip.OpenReader(src)
	if err != nil {
		return nil, fmt.Errorf("non è un file .odt valido (zip): %w", err)
	}
	defer zr.Close()

	var title, author string
	if mf, err := zr.Open("meta.xml"); err == nil {
		dec := xml.NewDecoder(mf)
		var curElement string
		for {
			tok, err := dec.Token()
			if err != nil {
				break
			}
			switch t := tok.(type) {
			case xml.StartElement:
				curElement = t.Name.Local
			case xml.CharData:
				txt := strings.TrimSpace(string(t))
				if txt != "" {
					if curElement == "title" && title == "" {
						title = txt
					} else if curElement == "creator" && author == "" {
						author = txt
					}
				}
			case xml.EndElement:
				curElement = ""
			}
		}
		_ = mf.Close()
	}

	cf, err := zr.Open("content.xml")
	if err != nil {
		return nil, fmt.Errorf("content.xml non trovato nel file .odt: %w", err)
	}
	defer cf.Close()

	type chData struct {
		title string
		paras []string
	}
	var chapters []chData
	currentCh := chData{title: "", paras: []string{}}

	dec := xml.NewDecoder(cf)
	var inHeading, inPara bool
	delDepth := 0
	var currentText strings.Builder

	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if t.Name.Local == "h" {
				inHeading = true
				currentText.Reset()
			} else if t.Name.Local == "p" {
				inPara = true
				currentText.Reset()
			} else if t.Name.Local == "deletion" {
				// Testo eliminato (revisioni): non importarlo.
				delDepth++
			} else if (inHeading || inPara) && delDepth == 0 {
				switch t.Name.Local {
				case "line-break":
					currentText.WriteString("\n")
				case "tab":
					currentText.WriteString("\t")
				case "s":
					nspaces := 1
					for _, a := range t.Attr {
						if a.Name.Local == "c" {
							if n, err := strconv.Atoi(a.Value); err == nil && n > 0 {
								nspaces = n
							}
						}
					}
					if nspaces > 64 {
						nspaces = 64
					}
					currentText.WriteString(strings.Repeat(" ", nspaces))
				}
			}
		case xml.CharData:
			if (inHeading || inPara) && delDepth == 0 {
				currentText.WriteString(string(t))
			}
		case xml.EndElement:
			if t.Name.Local == "deletion" {
				if delDepth > 0 {
					delDepth--
				}
			} else if t.Name.Local == "h" && inHeading {
				inHeading = false
				hText := strings.TrimSpace(currentText.String())
				if hText != "" {
					if len(currentCh.paras) > 0 || currentCh.title != "" {
						chapters = append(chapters, currentCh)
					}
					currentCh = chData{title: hText, paras: []string{}}
				}
				currentText.Reset()
			} else if t.Name.Local == "p" && inPara {
				inPara = false
				pText := strings.TrimSpace(currentText.String())
				if pText != "" {
					currentCh.paras = append(currentCh.paras, pText)
				}
				currentText.Reset()
			}
		}
	}
	if len(currentCh.paras) > 0 || currentCh.title != "" {
		chapters = append(chapters, currentCh)
	}

	if len(chapters) == 0 {
		return nil, fmt.Errorf("il file .odt non contiene capitoli o paragrafi leggibili")
	}

	base := strings.TrimSuffix(filepath.Base(src), filepath.Ext(src))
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
		body := joinMarkdownParas(c.paras) + "\n"
		md := fmt.Sprintf("---\nid: %s\ntitle: %s\n---\n\n%s", id, yamlScalar(t), body)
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
