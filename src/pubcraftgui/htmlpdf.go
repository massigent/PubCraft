package main

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"
)

// ---------------------------------------------------------------- PDF headless

// findPDFBrowser restituisce il binario per generare PDF headless.
func findPDFBrowser() string {
	if p := os.Getenv("CHROMIUM_BIN"); p != "" && fileExists(p) {
		return p
	}
	switch runtime.GOOS {
	case "darwin":
		type cand struct{ app, bin string }
		cands := []cand{
			{"Brave Browser.app", "Brave Browser"},
			{"Google Chrome.app", "Google Chrome"},
			{"Microsoft Edge.app", "Microsoft Edge"},
			{"Chromium.app", "Chromium"},
			{"Arc.app", "Arc"},
			{"Opera.app", "Opera"},
			{"Vivaldi.app", "Vivaldi"},
		}
		dirs := []string{"/Applications", os.Getenv("HOME") + "/Applications"}
		for _, d := range dirs {
			for _, c := range cands {
				p := filepath.Join(d, c.app, "Contents", "MacOS", c.bin)
				if fileExists(p) {
					return p
				}
			}
		}
		for _, n := range []string{"brave-browser", "google-chrome", "chromium", "msedge"} {
			if p, err := exec.LookPath(n); err == nil {
				return p
			}
		}
	case "windows":
		// Cerca prima nel PATH
		for _, n := range []string{"msedge", "chrome", "brave"} {
			if p, err := exec.LookPath(n + ".exe"); err == nil {
				return p
			}
		}
		// Cerca nei percorsi di installazione standard Windows (Edge è sempre presente su Win 10/11)
		progFiles := os.Getenv("ProgramFiles")
		progFilesX86 := os.Getenv("ProgramFiles(x86)")
		localAppData := os.Getenv("LOCALAPPDATA")
		cands := []string{
			filepath.Join(progFilesX86, "Microsoft", "Edge", "Application", "msedge.exe"),
			filepath.Join(progFiles, "Microsoft", "Edge", "Application", "msedge.exe"),
			filepath.Join(progFiles, "Google", "Chrome", "Application", "chrome.exe"),
			filepath.Join(progFilesX86, "Google", "Chrome", "Application", "chrome.exe"),
			filepath.Join(localAppData, "Google", "Chrome", "Application", "chrome.exe"),
			filepath.Join(progFiles, "BraveSoftware", "Brave-Browser", "Application", "brave.exe"),
			filepath.Join(localAppData, "BraveSoftware", "Brave-Browser", "Application", "brave.exe"),
		}
		for _, c := range cands {
			if c != "" && fileExists(c) {
				return c
			}
		}
	default: // linux e altri unix
		for _, n := range []string{
			"chromium", "chromium-browser", "google-chrome", "google-chrome-stable",
			"brave-browser", "microsoft-edge",
			"/snap/bin/chromium", "/snap/bin/google-chrome", "/snap/bin/brave",
			"wkhtmltopdf", "weasyprint",
		} {
			if p, err := exec.LookPath(n); err == nil {
				return p
			}
			if fileExists(n) {
				return n
			}
		}
	}
	return ""
}

func kdpGutter(pages int) float64 {
	if pages <= 150 {
		return 0.375
	}
	if pages <= 300 {
		return 0.500
	}
	if pages <= 500 {
		return 0.625
	}
	if pages <= 700 {
		return 0.750
	}
	if pages <= 800 {
		return 0.875
	}
	return 1.0
}

func countPDFPages(pdfPath string) int {
	data, err := os.ReadFile(pdfPath)
	if err != nil || len(data) == 0 {
		return 0
	}
	pages, err := ParsePDFData(data)
	if err == nil && pages > 0 {
		return pages
	}
	return 0
}

func validatePDFStructure(path string) (int, error) {
	st, err := os.Stat(path)
	if err != nil {
		return 0, fmt.Errorf("stat fallito: %w", err)
	}
	if st.Size() < 32 {
		return 0, fmt.Errorf("file PDF troppo piccolo (%d byte)", st.Size())
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return 0, fmt.Errorf("lettura fallita: %w", err)
	}
	pages, err := ParsePDFData(data)
	if err != nil {
		return 0, fmt.Errorf("struttura PDF non valida: %w", err)
	}
	return pages, nil
}

// htmlToPDF genera un PDF da una pagina HTML con il motore disponibile con timeout e verifica.
func htmlToPDF(browser, html, pdf string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	absHtml, err := filepath.Abs(html)
	if err != nil {
		absHtml = html
	}
	absPdf, err := filepath.Abs(pdf)
	if err != nil {
		absPdf = pdf
	}

	// Usa un file temporaneo univoco nella stessa cartella per garantire scrittura atomica
	tmpPdf := filepath.Join(filepath.Dir(absPdf), fmt.Sprintf(".tmp-%d-%d.pdf", os.Getpid(), time.Now().UnixNano()))
	defer os.Remove(tmpPdf)

	base := strings.ToLower(filepath.Base(browser))

	// 1. Motore nativo macOS WebKit
	if strings.Contains(base, "html2pdf") {
		cmd := exec.CommandContext(ctx, browser, absHtml, tmpPdf)
		out, err := cmd.CombinedOutput()
		if err != nil {
			return fmt.Errorf("pubcraft-html2pdf fallito: %v (%s)", err, strings.TrimSpace(string(out)))
		}
	} else if strings.Contains(base, "wkhtmltopdf") {
		// 2. wkhtmltopdf con dimensioni pagina lette dal CSS
		var pw, ph string
		if data, err := os.ReadFile(absHtml); err == nil {
			re := regexp.MustCompile(`size:\s*([0-9.]+)in\s+([0-9.]+)in`)
			if m := re.FindSubmatch(data); len(m) >= 3 {
				pw = string(m[1]) + "in"
				ph = string(m[2]) + "in"
			}
		}
		args := []string{"--enable-local-file-access", "-T", "0", "-B", "0", "-L", "0", "-R", "0"}
		if pw != "" && ph != "" {
			args = append(args, "--page-width", pw, "--page-height", ph)
		}
		args = append(args, absHtml, tmpPdf)
		cmd := exec.CommandContext(ctx, browser, args...)
		sanitizeLinuxEnv(cmd)
		out, err := cmd.CombinedOutput()
		if err != nil {
			return fmt.Errorf("wkhtmltopdf fallito: %v (%s)", err, strings.TrimSpace(string(out)))
		}
	} else if strings.Contains(base, "weasyprint") {
		// 3. weasyprint
		cmd := exec.CommandContext(ctx, browser, absHtml, tmpPdf)
		sanitizeLinuxEnv(cmd)
		out, err := cmd.CombinedOutput()
		if err != nil {
			return fmt.Errorf("weasyprint fallito: %v (%s)", err, strings.TrimSpace(string(out)))
		}
	} else {
		// 4. Browser Chromium-based (Chrome, Chromium, Edge, Brave)
		filePath := filepath.ToSlash(absHtml)
		if runtime.GOOS == "windows" {
			filePath = "/" + filePath
		}
		u := (&url.URL{Scheme: "file", Path: filePath}).String()

		cmd := exec.CommandContext(ctx, browser,
			"--headless=new",
			"--disable-gpu",
			"--no-sandbox",
			"--disable-dev-shm-usage",
			"--no-pdf-header-footer",
			"--run-all-compositor-stages-before-draw",
			"--virtual-time-budget=5000",
			"--print-to-pdf="+tmpPdf,
			u,
		)
		sanitizeLinuxEnv(cmd)
		out, err := cmd.CombinedOutput()
		if err != nil || !fileExists(tmpPdf) {
			isValid := false
			if fileExists(tmpPdf) {
				if _, valErr := validatePDFStructure(tmpPdf); valErr == nil {
					isValid = true
				}
			}
			if !isValid {
				cmdOld := exec.CommandContext(ctx, browser,
					"--headless",
					"--disable-gpu",
					"--no-sandbox",
					"--disable-dev-shm-usage",
					"--no-pdf-header-footer",
					"--print-to-pdf="+tmpPdf,
					u,
				)
				sanitizeLinuxEnv(cmdOld)
				out2, err2 := cmdOld.CombinedOutput()
				if err2 != nil || !fileExists(tmpPdf) {
					errMsg := strings.TrimSpace(string(out))
					if errMsg == "" {
						errMsg = strings.TrimSpace(string(out2))
					}
					return fmt.Errorf("browser headless fallito (%s)", errMsg)
				}
			}
		}
	}

	if _, err := validatePDFStructure(tmpPdf); err != nil {
		return fmt.Errorf("validazione PDF fallita: %w", err)
	}

	return os.Rename(tmpPdf, absPdf)
}

// injectStyle appende l'override CSS del preset dentro print.html (sostituendo stili precedenti).
// injectCSS: inserisce/aggiorna un blocco <style> marcato (id). Usato per
// stile del libro e font del corpo: a ogni build il blocco precedente con
// lo stesso marcatore viene rimosso e reinserito.
func injectCSS(htmlPath, markerID, css string) {
	data, err := os.ReadFile(htmlPath)
	if err != nil || strings.TrimSpace(css) == "" {
		return
	}
	s := string(data)
	tag := "<!-- pubcraft-css: " + markerID + " -->"
	if i := strings.Index(s, tag); i >= 0 {
		if end := strings.Index(s[i:], "</style>"); end >= 0 {
			s = s[:i] + strings.TrimLeft(s[i+end+len("</style>"):], "\r\n \t")
		}
	}
	block := tag + "\n<style>\n" + css + "\n</style>\n</head>"
	s = strings.Replace(s, "</head>", block, 1)
	_ = os.WriteFile(htmlPath, []byte(s), 0o644)
}

// stripInjectedCSS rimuove TUTTI i blocchi iniettati da build precedenti
// (qualunque stile/font): evita l'accumulo e i conflitti tra fogli.
func stripInjectedCSS(htmlPath string) {
	data, err := os.ReadFile(htmlPath)
	if err != nil {
		return
	}
	s := string(data)
	for _, prefix := range []string{"<!-- pubcraft-css: ", "<!-- pubcraft-style: "} {
		for {
			i := strings.Index(s, prefix)
			if i < 0 {
				break
			}
			end := strings.Index(s[i:], "</style>")
			if end < 0 {
				// blocco malformato: taglio fino a fine commento
				if j := strings.Index(s[i:], "-->"); j >= 0 {
					s = s[:i] + s[i+j+3:]
					continue
				}
				break
			}
			s = s[:i] + strings.TrimLeft(s[i+end+len("</style>"):], "\r\n \t")
		}
	}
	_ = os.WriteFile(htmlPath, []byte(s), 0o644)
}

func injectStyle(htmlPath, id, css string) {
	injectCSS(htmlPath, "style-"+id, css)
}

func apiViewPrint(w http.ResponseWriter, r *http.Request) {
	// Print artifacts can contain book-supplied HTML/SVG. Never run them in
	// the editor's origin, including HTML served as a secondary resource.
	w.Header().Set("Content-Security-Policy", "sandbox; default-src 'none'; script-src 'none'; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:; font-src 'self' data:")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	vDir := getVaultDir()
	if vDir == "" {
		http.Error(w, "Nessun vault aperto", 404)
		return
	}
	lp := getLastPrintHTML(vDir)
	if lp == "" || !fileExists(lp) {
		cand := filepath.Join(loadPrintConfig(vDir, nil).OutDir, "print.html")
		if fileExists(cand) {
			lp = cand
		} else {
			http.Error(w, "Nessun file print.html generato per questo progetto. Compila prima da Stampa / PDF.", 404)
			return
		}
	}
	// lp is registered by this project's build (or its persisted manifest).
	// The output directory may legitimately be outside the vault.
	dir := filepath.Dir(lp)
	rel := strings.TrimPrefix(r.URL.Path, "/api/viewprint")
	rel = strings.TrimPrefix(rel, "/")
	if rel == "" || rel == "index.html" || rel == "print.html" {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		http.ServeFile(w, r, lp)
		return
	}
	target := filepath.Join(dir, filepath.Clean(rel))
	if tRel, err := filepath.Rel(dir, target); err != nil || strings.HasPrefix(tRel, "..") {
		http.Error(w, "Accesso negato", 403)
		return
	}
	http.ServeFile(w, r, target)
}
