package main

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

func extractSimplePDFText(data []byte) string {
	var buf strings.Builder
	btIdx := 0
	for {
		bt := bytes.Index(data[btIdx:], []byte("BT"))
		if bt < 0 {
			break
		}
		start := btIdx + bt + 2
		et := bytes.Index(data[start:], []byte("ET"))
		if et < 0 {
			break
		}
		chunk := data[start : start+et]
		btIdx = start + et + 2

		inParen := false
		var curStr []byte
		for i := 0; i < len(chunk); i++ {
			c := chunk[i]
			if c == '(' && (i == 0 || chunk[i-1] != '\\') {
				inParen = true
				curStr = nil
			} else if c == ')' && inParen && (i == 0 || chunk[i-1] != '\\') {
				inParen = false
				if len(curStr) > 0 {
					buf.Write(curStr)
					buf.WriteByte(' ')
				}
			} else if inParen {
				curStr = append(curStr, c)
			}
		}
		buf.WriteByte('\n')
	}
	return buf.String()
}

func importPdfVault(src string) (*Book, error) {
	var rawText string
	pdftotextPath, err := exec.LookPath("pdftotext")
	if err != nil {
		for _, candidate := range []string{"/usr/local/bin/pdftotext", "/opt/homebrew/bin/pdftotext"} {
			if fileExists(candidate) {
				pdftotextPath = candidate
				break
			}
		}
	}
	if pdftotextPath != "" {
		cmd := exec.Command(pdftotextPath, "-layout", src, "-")
		out, err := cmd.Output()
		if err == nil && len(out) > 0 {
			rawText = string(out)
		}
	}
	if strings.TrimSpace(rawText) == "" {
		data, rErr := os.ReadFile(src)
		if rErr != nil {
			return nil, rErr
		}
		extracted := extractSimplePDFText(data)
		if strings.TrimSpace(extracted) == "" {
			return nil, fmt.Errorf("impossibile estrarre testo dal PDF (nessun testo vettoriale o pdftotext assente)")
		}
		rawText = extracted
	}

	pages := strings.Split(rawText, "\x0c")
	type chData struct {
		title string
		paras []string
	}
	var chapters []chData
	currentCh := chData{title: "", paras: []string{}}

	chapterHeadingRe := regexp.MustCompile(`(?i)^(?:#+\s+|capitolo\s+\d+|chapter\s+\d+)`)

	for _, page := range pages {
		pLines := strings.Split(page, "\n")
		var curPara []string
		for _, line := range pLines {
			trimmed := strings.TrimSpace(line)
			if trimmed == "" {
				if len(curPara) > 0 {
					pText := strings.Join(curPara, " ")
					if chapterHeadingRe.MatchString(pText) && len(pText) < 80 {
						if len(currentCh.paras) > 0 || currentCh.title != "" {
							chapters = append(chapters, currentCh)
						}
						currentCh = chData{title: strings.TrimPrefix(pText, "# "), paras: []string{}}
					} else {
						currentCh.paras = append(currentCh.paras, pText)
					}
					curPara = nil
				}
				continue
			}
			curPara = append(curPara, trimmed)
		}
		if len(curPara) > 0 {
			pText := strings.Join(curPara, " ")
			if chapterHeadingRe.MatchString(pText) && len(pText) < 80 {
				if len(currentCh.paras) > 0 || currentCh.title != "" {
					chapters = append(chapters, currentCh)
				}
				currentCh = chData{title: strings.TrimPrefix(pText, "# "), paras: []string{}}
			} else {
				currentCh.paras = append(currentCh.paras, pText)
			}
		}
	}
	if len(currentCh.paras) > 0 || currentCh.title != "" {
		chapters = append(chapters, currentCh)
	}

	if len(chapters) == 0 {
		return nil, fmt.Errorf("nessun capitolo o paragrafo estratto dal PDF")
	}

	base := strings.TrimSuffix(filepath.Base(src), filepath.Ext(src))
	title := strings.ReplaceAll(base, "-", " ")
	title = strings.ReplaceAll(title, "_", " ")
	title = strings.TrimSpace(title)
	if len(title) > 0 {
		title = capitalizeFirst(title)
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
		Author:     "",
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
