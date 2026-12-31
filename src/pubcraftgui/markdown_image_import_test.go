package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// pngBytesForTest: firma PNG valida + payload distinto.
func pngBytesForTest(payload string) []byte {
	return append([]byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}, []byte(payload)...)
}

func TestResolveMarkdownImagesRejectsOutsideSymlinkAndNonImages(t *testing.T) {
	tmp := t.TempDir()
	parent := filepath.Join(tmp, "sorgente")
	outside := filepath.Join(tmp, "fuori")
	dest := filepath.Join(tmp, "destinazione")
	for _, d := range []string{filepath.Join(parent, "sub"), outside} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	// Fuori dalla sorgente: testo e PNG valido (entrambi devono restare fuori).
	if err := os.WriteFile(filepath.Join(outside, "secret.txt"), []byte("segreto"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(outside, "secret.png"), pngBytesForTest("fuori"), 0o644); err != nil {
		t.Fatal(err)
	}
	// Symlink dentro la sorgente che punta al PNG fuori.
	if err := os.Symlink(filepath.Join(outside, "secret.png"), filepath.Join(parent, "link.png")); err != nil {
		t.Skipf("symlink non supportato su questo sistema: %v", err)
	}
	// Dentro la sorgente ma con contenuto non immagine.
	if err := os.WriteFile(filepath.Join(parent, "fake.png"), []byte("questo non e' un png"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(parent, "fake.svg"), []byte("testo senza svg"), 0o644); err != nil {
		t.Fatal(err)
	}
	// Immagini valide dentro la sorgente (sottocartella e SVG vero).
	okPNG := pngBytesForTest("dentro")
	if err := os.WriteFile(filepath.Join(parent, "sub", "ok.png"), okPNG, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(parent, "icon.svg"), []byte(`<svg xmlns="http://www.w3.org/2000/svg"></svg>`), 0o644); err != nil {
		t.Fatal(err)
	}

	content := "![txt](../fuori/secret.txt)\n" +
		"![pngfuori](../fuori/secret.png)\n" +
		"![link](link.png)\n" +
		"![fake](fake.png)\n" +
		"![fakesvg](fake.svg)\n" +
		"![ok](sub/ok.png)\n" +
		"![svg](icon.svg)\n"
	got := resolveAndCopyMarkdownImages(content, parent, dest)

	// Riferimenti rifiutati: invariati, nessun file copiato.
	for _, ref := range []string{"![txt](../fuori/secret.txt)", "![pngfuori](../fuori/secret.png)", "![link](link.png)", "![fake](fake.png)", "![fakesvg](fake.svg)"} {
		if !strings.Contains(got, ref) {
			t.Errorf("riferimento rifiutato doveva restare invariato: %s\noutput:\n%s", ref, got)
		}
	}
	for _, name := range []string{"secret.txt", "secret.png", "link.png", "fake.png", "fake.svg"} {
		if fileExists(filepath.Join(dest, "images", name)) {
			t.Errorf("file rifiutato copiato in destinazione: images/%s", name)
		}
	}
	// Immagini valide accettate e riscritte.
	if !strings.Contains(got, "![ok](images/ok.png)") {
		t.Errorf("immagine valida in sottocartella non riscritta:\n%s", got)
	}
	data, err := os.ReadFile(filepath.Join(dest, "images", "ok.png"))
	if err != nil || string(data) != string(okPNG) {
		t.Errorf("images/ok.png mancante o diverso: err=%v", err)
	}
	if !strings.Contains(got, "![svg](images/icon.svg)") {
		t.Errorf("svg valido non riscritto:\n%s", got)
	}
}

func TestResolveMarkdownImagesNameCollision(t *testing.T) {
	tmp := t.TempDir()
	parent := filepath.Join(tmp, "sorgente")
	dest := filepath.Join(tmp, "destinazione")
	for _, d := range []string{"a", "b", "c"} {
		if err := os.MkdirAll(filepath.Join(parent, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	uno := pngBytesForTest("foto uno")
	due := pngBytesForTest("foto due, contenuto diverso")
	if err := os.WriteFile(filepath.Join(parent, "a", "foto.png"), uno, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(parent, "b", "foto.png"), due, 0o644); err != nil {
		t.Fatal(err)
	}
	// Terza foto.png con lo stesso contenuto della prima: riuso del nome.
	if err := os.WriteFile(filepath.Join(parent, "c", "foto.png"), uno, 0o644); err != nil {
		t.Fatal(err)
	}

	content := "![uno](a/foto.png)\n![due](b/foto.png)\n![tre](c/foto.png)\n"
	got := resolveAndCopyMarkdownImages(content, parent, dest)

	if !strings.Contains(got, "![uno](images/foto.png)") {
		t.Errorf("primo riferimento atteso images/foto.png:\n%s", got)
	}
	if !strings.Contains(got, "![due](images/foto-2.png)") {
		t.Errorf("secondo riferimento (contenuto diverso) atteso images/foto-2.png:\n%s", got)
	}
	if !strings.Contains(got, "![tre](images/foto.png)") {
		t.Errorf("terzo riferimento (stesso contenuto) atteso images/foto.png:\n%s", got)
	}
	d1, err := os.ReadFile(filepath.Join(dest, "images", "foto.png"))
	if err != nil || string(d1) != string(uno) {
		t.Errorf("images/foto.png errato: err=%v", err)
	}
	d2, err := os.ReadFile(filepath.Join(dest, "images", "foto-2.png"))
	if err != nil || string(d2) != string(due) {
		t.Errorf("images/foto-2.png errato: err=%v", err)
	}
}
