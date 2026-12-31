//go:build linux && webview

package main

import (
	"fmt"
	"net"
	"net/http"
	"os"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/crgimenes/glaze"
)

// Exercise the actual synopsis functions in WebKit without a JS-to-Go bridge.
// This does not test the complete PubCraft editor or native close handling.
func TestNativeSynopsisFailureRetainsDraft(t *testing.T) {
	if os.Getenv("PUBCRAFT_NATIVE_SMOKE") != "1" {
		t.Skip("requires Xvfb and WebKitGTK")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	js, err := webFS.ReadFile("web/static/app.js")
	if err != nil {
		t.Fatal(err)
	}
	start := strings.Index(string(js), "let targetSynopsisChapterFile = null;")
	end := strings.Index(string(js), "\nfunction updateWordCount(")
	if start < 0 || end <= start {
		t.Fatal("synopsis functions missing")
	}
	result := make(chan string, 1)
	mux := http.NewServeMux()
	mux.HandleFunc("/result", func(w http.ResponseWriter, r *http.Request) {
		select {
		case result <- r.URL.Query().Get("value"):
		default:
		}
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, `<!doctype html><textarea id="synopsisInput"></textarea><div id="synopsisModal" class="hidden"></div><script>
const $ = id => document.getElementById(id);
let currentFile = 'current.md';
let state = {vault:'/synthetic',book:{chapters:[{file:'other.md',summary:'old'}]}};
const t = s => s; function showModal() {} function hideModal() {} function renderBook() {}
async function api(p) { if (p.startsWith('/api/chapter')) return {content:'body',version:'v1'}; throw Error('conflict'); }
`)
		fmt.Fprint(w, string(js[start:end]))
		fmt.Fprint(w, `
(async () => {
openSynopsisModal('other.md'); $('synopsisInput').value='synthetic draft';
await saveSynopsisFromModal();
const ok = !$('synopsisModal').classList.contains('hidden') && $('synopsisInput').value === 'synthetic draft' && state.book.chapters[0].summary === 'old' && hasUnsavedSynopsis();
fetch('/result?value=' + (ok ? 'pass' : 'fail'));
})().catch(() => fetch('/result?value=exception'));
</script>`)
	})
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	server := &http.Server{Handler: mux}
	go server.Serve(ln)
	defer server.Close()
	w, err := glaze.NewWithOptions(glaze.Options{NoBridge: true})
	if err != nil {
		t.Fatal(err)
	}
	defer w.Destroy()
	done := make(chan string, 1)
	go func() {
		defer w.Terminate()
		select {
		case r := <-result:
			done <- r
		case <-time.After(15 * time.Second):
			done <- "timeout"
		}
	}()
	w.Navigate("http://" + ln.Addr().String() + "/")
	w.Run()
	if got := <-done; got != "pass" {
		t.Fatalf("WebKit synopsis draft test: %s", got)
	}
}
