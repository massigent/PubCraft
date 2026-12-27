package main

import (
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func TestGUIBookTitleSavePreservesCommentedChapterFrontmatter(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", t.TempDir())
	for name, text := range map[string]string{
		"book.yaml": "title: Libro\nchapters:\n- file: c.md\n",
		"c.md":      "---\ntitle: \"Dedica\" # titolo\ntype: dedication # per due persone\n---\n\nTesto sintetico.\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	setVault(dir)
	t.Cleanup(func() { setVault("") })
	w := httptest.NewRecorder()
	apiSetTitle(w, httptest.NewRequest("POST", "/api/settitle", strings.NewReader(`{"title":"Libro aggiornato"}`)))
	if w.Code != 200 {
		t.Fatalf("salvataggio GUI: %d %s", w.Code, w.Body.String())
	}
	b, err := parseBookYAML(filepath.Join(dir, "book.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if b.Chapters[0].Title != "Dedica" || b.Chapters[0].Type != "dedication" {
		t.Fatalf("metadati capitolo dopo salvataggio: title=%q type=%q", b.Chapters[0].Title, b.Chapters[0].Type)
	}
	assertCLIChapterClass(t, dir, "dedication")
}

func TestFrontmatterValuesMatchCLILoaderForBookYamlFileOnly(t *testing.T) {
	cases := []struct {
		name, title, typeLine, wantTitle, wantType string
	}{
		{"colon", "Parte I: La partenza", "type: chapter", "Parte I: La partenza", "chapter"},
		{"quoted-hash", `"Titolo # interno"`, `type: chapter # commento`, "Titolo # interno", "chapter"},
		{"apostrophe", `'L''autore'`, `type: chapter # commento`, "L'autore", "chapter"},
		{"plain-comment", `Titolo semplice # commento`, `type: dedication # fuori virgolette`, "Titolo semplice", "dedication"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, "book.yaml"), []byte("title: Libro\nchapters:\n- file: c.md\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			md := "---\ntitle: " + tc.title + "\n" + tc.typeLine + "\n---\n\nTesto sintetico.\n"
			if err := os.WriteFile(filepath.Join(dir, "c.md"), []byte(md), 0o600); err != nil {
				t.Fatal(err)
			}
			b, err := parseBookYAML(filepath.Join(dir, "book.yaml"))
			if err != nil {
				t.Fatal(err)
			}
			if b.Chapters[0].Title != tc.wantTitle || b.Chapters[0].Type != tc.wantType {
				t.Fatalf("GUI title/type=%q/%q, atteso %q/%q", b.Chapters[0].Title, b.Chapters[0].Type, tc.wantTitle, tc.wantType)
			}
			out := filepath.Join(dir, "print")
			bin, err := filepath.Abs(filepath.Join("..", "..", "build", "pubcraft"))
			if err != nil {
				t.Fatal(err)
			}
			if output, err := exec.Command(bin, "build-print", dir, out).CombinedOutput(); err != nil {
				t.Fatalf("build-print CLI: %v\n%s", err, output)
			}
			html, err := os.ReadFile(filepath.Join(out, "print.html"))
			if err != nil {
				t.Fatal(err)
			}
			if tc.wantType != "dedication" && !strings.Contains(string(html), "<h2>"+tc.wantTitle+"</h2>") {
				t.Fatalf("CLI non ha mantenuto il titolo frontmatter %q:\n%s", tc.wantTitle, html)
			}
			if tc.wantType == "dedication" && !strings.Contains(string(html), `class="dedication"`) {
				t.Fatalf("CLI non ha mantenuto type: dedication:\n%s", html)
			}
		})
	}
}

func TestFrontmatterScalarCLIParityLegacyForms(t *testing.T) {
	cases := []struct {
		name, title, chapterType, wantTitle, wantType string
	}{
		{"plain-null", `null`, `null`, "null", "null"},
		{"plain-tilde", `~`, `~`, "~", "~"},
		{"plain-empty", ``, `chapter`, "", "chapter"},
		{"quoted-empty", `""`, `chapter`, "", "chapter"},
		{"tab-hash-not-comment", "Titolo\t# testo", `chapter`, "Titolo\t# testo", "chapter"},
		{"unknown-escape", `"Titolo \q"`, `"pref\qace"`, "Titolo q", "prefqace"},
		{"quoted-trailing", `"Due punti: # interni" resto # fuori`, `'chapter' testo`, "Due punti: # interni", "chapter"},
		{"single-apostrophe-trailing", `'L''autore' ignorato`, `"dedication" extra`, "L'autore", "dedication"},
		{"hex-and-unicode", `"Titolo \x41 \u00E8"`, `"chapter"`, "Titolo A è", "chapter"},
		{"unknown-hex-escape", `"Testo \xZZ"`, `chapter`, "Testo xZZ", "chapter"},
		{"invalid-signed-hex", `"Testo \x+1"`, `chapter`, "Testo x+1", "chapter"},
		{"unclosed-quote", `"Titolo aperto # commento`, `chapter`, `"Titolo aperto`, "chapter"},
		{"duplicate-keys", "Primo\ntitle: \"Secondo \\q\"", "preface\ntype: null", "Secondo q", "null"},
		{"duplicate-empty", "Primo\ntitle: \"\"", `chapter`, "", "chapter"},
	}
	bin, err := filepath.Abs(filepath.Join("..", "..", "build", "pubcraft"))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			book := []byte("title: Libro sintetico\nchapters:\n- file: c.md\n")
			chapter := []byte("---\ntitle: " + tc.title + "\ntype: " + tc.chapterType + "\n---\n\nTesto sintetico.\n")
			if err := os.WriteFile(filepath.Join(dir, "book.yaml"), book, 0o600); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, "c.md"), chapter, 0o600); err != nil {
				t.Fatal(err)
			}
			output, err := exec.Command(bin, "info", dir).CombinedOutput()
			if err != nil {
				t.Fatalf("CLI info: %v\n%s", err, output)
			}
			wantCLI := " | title=" + tc.wantTitle + " | type=" + tc.wantType + "\n"
			if !strings.Contains(string(output), wantCLI) {
				t.Fatalf("loader C: atteso %q, ottenuto:\n%s", wantCLI, output)
			}
			b, err := parseBookYAML(filepath.Join(dir, "book.yaml"))
			if err != nil {
				t.Fatal(err)
			}
			if b.Chapters[0].Title != tc.wantTitle || b.Chapters[0].Type != tc.wantType {
				t.Fatalf("GUI title/type=%q/%q; loader C=%q/%q", b.Chapters[0].Title, b.Chapters[0].Type, tc.wantTitle, tc.wantType)
			}
		})
	}
}

func assertCLIChapterClass(t *testing.T, dir, class string) {
	t.Helper()
	bin, err := filepath.Abs(filepath.Join("..", "..", "build", "pubcraft"))
	if err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "print")
	if output, err := exec.Command(bin, "build-print", dir, out).CombinedOutput(); err != nil {
		t.Fatalf("build-print CLI: %v\n%s", err, output)
	}
	html, err := os.ReadFile(filepath.Join(out, "print.html"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(html), `class="`+class+`"`) {
		t.Fatalf("la CLI non riconosce la classe %s dopo il salvataggio GUI", class)
	}
}

func TestFrontmatterScalarCommentsAndQuotedHashes(t *testing.T) {
	for _, tc := range []struct{ raw, want string }{
		{`Parte I: La partenza`, "Parte I: La partenza"},
		{`"Titolo # interno" # esterno`, "Titolo # interno"},
		{`'L''autore # qui' # commento`, "L'autore # qui"},
		{`Titolo#parte`, "Titolo#parte"},
		{`dedication # commento fuori virgolette`, "dedication"},
		{`"A\nB\tC\rD"`, "A\nB\tC\rD"},
		{`"Prima\x00dopo"`, "Prima"},
		{`"Prima\u0000dopo"`, "Prima"},
		{`"A\xC3\xA8"`, "Aè"},
		{`'A''B' testo`, "A'B"},
	} {
		got, ok := frontmatterScalar(tc.raw)
		if !ok || got != tc.want {
			t.Errorf("frontmatterScalar(%q) = %q, %v; atteso %q", tc.raw, got, ok, tc.want)
		}
	}
}

func TestChapterTaggedRenderFieldSurvivesGUIRewrite(t *testing.T) {
	p := filepath.Join(t.TempDir(), "book.yaml")
	src := "title: T\nchapters:\n- file: c.md\n  render: !<tag:example.org,2026:persona%20secondaria> Anna\n"
	if err := os.WriteFile(p, []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		b, err := parseBookYAML(p)
		if err != nil {
			t.Fatalf("parse pass %d: %v", i, err)
		}
		b.Title = "Libro modificato"
		if err := writeBookYAMLAt(p, b); err != nil {
			t.Fatal(err)
		}
		raw, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		var doc yaml.Node
		if err := yaml.Unmarshal(raw, &doc); err != nil {
			t.Fatalf("YAML invalido: %v\n%s", err, raw)
		}
		root := doc.Content[0]
		found := false
		for j := 0; j+1 < len(root.Content); j += 2 {
			if root.Content[j].Value != "chapters" {
				continue
			}
			ch := root.Content[j+1].Content[0]
			for k := 0; k+1 < len(ch.Content); k += 2 {
				if ch.Content[k].Value == "render" {
					v := ch.Content[k+1]
					if v.Tag != "tag:example.org,2026:persona secondaria" || v.Value != "Anna" || !strings.Contains(string(raw), "persona%20secondaria") {
						t.Fatalf("render alterato: tag=%q valore=%q\n%s", v.Tag, v.Value, raw)
					}
					found = true
				}
			}
		}
		if !found {
			t.Fatalf("render mancante:\n%s", raw)
		}
	}
}
