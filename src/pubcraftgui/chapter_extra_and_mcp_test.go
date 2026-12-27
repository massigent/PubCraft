package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestChapterExtraFieldsSurviveRewrite(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "book.yaml")
	src := "title: T\nchapters:\n- file: a.md\n  title: A\n  type: chapter\n  pov: Anna\n  draft: yes\n  order: 5\n  empty: ~\n  note: \"due: punti # qui\"\n- file: b.md\n  title: B\n  rating: !!float 5\n  <<: {inherited: Anna, title: ignorato}\n"
	if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		b, err := parseBookYAML(p)
		if err != nil {
			t.Fatal(err)
		}
		b.Chapters[0], b.Chapters[1] = b.Chapters[1], b.Chapters[0]
		if err := writeBookYAMLAt(p, b); err != nil {
			t.Fatal(err)
		}
	}
	out, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	want := "- file: a.md\n  title: A\n  type: chapter\n  pov: Anna\n  draft: yes\n  order: 5\n  empty: null\n  note: 'due: punti # qui'\n"
	got := strings.ReplaceAll(string(out), `"due: punti # qui"`, `'due: punti # qui'`)
	if !strings.Contains(got, want) {
		t.Fatalf("campi extra persi o alterati:\n%s", out)
	}
	if !strings.Contains(got, "- file: b.md\n  title: B\n  type: chapter\n  rating: !!float \"5\"\n  inherited: Anna\n") {
		t.Fatalf("tag o chiavi ereditate persi:\n%s", out)
	}
}

func TestChapterTypeCommentSurvivesGUIRewrite(t *testing.T) {
	p := filepath.Join(t.TempDir(), "book.yaml")
	src := "title: T\nchapters:\n- file: c.md\n  title: Dedica # annotazione\n  type: dedication # due persone\n"
	if err := os.WriteFile(p, []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}
	b, err := parseBookYAML(p)
	if err != nil {
		t.Fatal(err)
	}
	if b.Chapters[0].Type != "dedication" {
		t.Fatalf("tipo iniziale letto male: %q", b.Chapters[0].Type)
	}
	b.Title = "Titolo aggiornato"
	if err := writeBookYAMLAt(p, b); err != nil {
		t.Fatal(err)
	}
	reloaded, err := parseBookYAML(p)
	if err != nil {
		t.Fatal(err)
	}
	if reloaded.Chapters[0].Type != "dedication" {
		t.Fatalf("la riscrittura GUI ha perso type: dedication: %#v", reloaded.Chapters[0])
	}
}

func TestTopLevelTaggedExtraFieldSurvivesRewrite(t *testing.T) {
	p := filepath.Join(t.TempDir(), "book.yaml")
	src := "title: T\nperson: !<tag:example.org,2026:person> Anna\nchapters:\n- file: c.md\n  title: C\n"
	if err := os.WriteFile(p, []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}
	b, err := parseBookYAML(p)
	if err != nil {
		t.Fatal(err)
	}
	if err := writeBookYAMLAt(p, b); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(got), "person: !<tag:example.org,2026:person> Anna") {
		t.Fatalf("tag YAML perso durante la riscrittura:\n%s", got)
	}
}

func TestMCPNotificationsAndExportSchema(t *testing.T) {
	var buf bytes.Buffer
	w := bufio.NewWriter(&buf)
	for _, m := range []string{"notifications/cancelled", "notifications/initialized", "sconosciuto"} {
		handleMCPRequest(w, &mcpRequest{JSONRPC: "2.0", Method: m, MethodPresent: true})
	}
	if buf.Len() != 0 {
		t.Fatalf("risposta a una notifica: %s", buf.String())
	}
	// Ingresso JSON newline-delimited reale: method vuoto con id assente è
	// una notifica senza risposta; method proprio assente è richiesta malformata.
	processMCPJSONLine(w, []byte(`{"jsonrpc":"2.0","method":""}`))
	if buf.Len() != 0 {
		t.Fatalf("risposta alla notifica senza method: %q", buf.String())
	}
	processMCPJSONLine(w, []byte(`{"jsonrpc":"2.0"}`))
	if !strings.Contains(buf.String(), `"code":-32600`) || !strings.Contains(buf.String(), `"id":null`) {
		t.Fatalf("richiesta JSON senza method: attesa risposta -32600 id:null, ottenuto %q", buf.String())
	}
	buf.Reset()
	processMCPJSONLine(w, []byte(`{"jsonrpc":"2.0","id":9}`))
	if !strings.Contains(buf.String(), `"code":-32600`) || !strings.Contains(buf.String(), `"id":9`) {
		t.Fatalf("richiesta JSON con id e senza method: %q", buf.String())
	}
	buf.Reset()
	handleMCPRequest(w, &mcpRequest{JSONRPC: "2.0", ID: 1, Method: "tools/list", MethodPresent: true})
	var resp struct {
		Result struct {
			Tools []struct {
				Name        string
				InputSchema struct {
					Properties map[string]map[string]any
				}
			}
		}
	}
	if err := json.Unmarshal(buf.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	for _, tool := range resp.Result.Tools {
		if tool.Name == "pubcraft_export_bug_report" {
			p := tool.InputSchema.Properties
			if p["overwrite"]["type"] != "boolean" || p["destination"]["overwrite"] != nil {
				t.Fatalf("schema errato: %v", p)
			}
			return
		}
	}
	t.Fatal("strumento di export assente")
}
