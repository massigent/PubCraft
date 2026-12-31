package main

import (
	cryptorand "crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

func apiReveal(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Path string `json:"path"`
	}
	json.NewDecoder(r.Body).Decode(&req)
	if strings.TrimSpace(req.Path) == "" {
		jsonErr(w, 400, "Percorso mancante")
		return
	}
	if err := revealPath(req.Path); err != nil {
		jsonErr(w, 500, "Impossibile mostrare il file: "+err.Error())
		return
	}
	writeJSON(w, map[string]bool{"ok": true})
}

func apiOpenPath(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Path string `json:"path"`
	}
	json.NewDecoder(r.Body).Decode(&req)
	if strings.TrimSpace(req.Path) == "" {
		jsonErr(w, 400, "Percorso mancante")
		return
	}
	if err := openPath(req.Path); err != nil {
		jsonErr(w, 500, err.Error())
		return
	}
	writeJSON(w, map[string]bool{"ok": true})
}

func apiObsidian(w http.ResponseWriter, r *http.Request) {
	vDir := getVaultDir()
	if vDir == "" {
		jsonErr(w, 400, "Apri prima una cartella libro")
		return
	}
	if err := obsidianCmd().Run(); err != nil {
		if err2 := openPath(vDir); err2 != nil {
			jsonErr(w, 500, "Non riesco ad aprire la cartella")
			return
		}
	}
	writeJSON(w, map[string]bool{"ok": true})
}

// ------------------------------------------------ apertura neutra per piattaforma

func sanitizeLinuxEnv(cmd *exec.Cmd) {
	if runtime.GOOS != "linux" {
		return
	}
	env := os.Environ()
	filtered := make([]string, 0, len(env))
	for _, e := range env {
		if strings.HasPrefix(e, "LD_LIBRARY_PATH=") ||
			strings.HasPrefix(e, "LD_PRELOAD=") ||
			strings.HasPrefix(e, "PYTHONPATH=") ||
			strings.HasPrefix(e, "PERLLIB=") {
			continue
		}
		filtered = append(filtered, e)
	}
	cmd.Env = filtered
}

// openPath apre un file con l'applicazione predefinita del sistema. È un
// riferimento sostituibile nei test per verificare il lancio del browser senza
// dipendere dagli strumenti di apertura della piattaforma.
var openPath = openPathWithSystem

func openPathWithSystem(path string) error {
	switch runtime.GOOS {
	case "darwin":
		return exec.Command("open", path).Run()
	case "windows":
		return exec.Command("rundll32", "url.dll,FileProtocolHandler", path).Run()
	default: // linux e altri unix
		cmd := exec.Command("xdg-open", path)
		sanitizeLinuxEnv(cmd)
		if err := cmd.Start(); err == nil {
			return nil
		}
		for _, alt := range []string{"gio", "gnome-open", "kde-open", "sensible-browser", "x-www-browser", "firefox", "chromium"} {
			var altCmd *exec.Cmd
			if alt == "gio" {
				altCmd = exec.Command("gio", "open", path)
			} else {
				altCmd = exec.Command(alt, path)
			}
			sanitizeLinuxEnv(altCmd)
			if err := altCmd.Start(); err == nil {
				return nil
			}
		}
		return errors.New("impossibile aprire il percorso (nessun browser o gestore file trovato)")
	}
}

// revealPath mostra il file nel file manager (Finder su macOS).
func revealPath(path string) error {
	switch runtime.GOOS {
	case "darwin":
		return exec.Command("open", "-R", path).Run()
	case "windows":
		return exec.Command("explorer", "/select,", path).Run()
	default:
		cmd := exec.Command("xdg-open", filepath.Dir(path))
		sanitizeLinuxEnv(cmd)
		return cmd.Start()
	}
}

func obsidianCmd() *exec.Cmd {
	vDir := getVaultDir()
	if runtime.GOOS == "darwin" {
		return exec.Command("open", "-a", "Obsidian", vDir)
	}
	// Linux/Windows: URI Obsidian
	u := "obsidian://open?path=" + strings.ReplaceAll(vDir, "\\", "/")
	if runtime.GOOS == "windows" {
		return exec.Command("rundll32", "url.dll,FileProtocolHandler", u)
	}
	cmd := exec.Command("xdg-open", u)
	sanitizeLinuxEnv(cmd)
	return cmd
}

func slugify(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == 'à':
			b.WriteByte('a')
		case r == 'è', r == 'é':
			b.WriteByte('e')
		case r == 'ì':
			b.WriteByte('i')
		case r == 'ò':
			b.WriteByte('o')
		case r == 'ù':
			b.WriteByte('u')
		case r == ' ' || r == '-' || r == '_' || r == '.':
			b.WriteByte('-')
		}
	}
	out := strings.Trim(b.String(), "-")
	if out == "" {
		out = "capitolo"
	}
	return out
}

func fileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

func newUUID() (string, error) {
	var b [16]byte
	if _, err := cryptorand.Read(b[:]); err != nil {
		return "", err
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	// UUID canonico 8-4-4-4-12, versione 4 e variant RFC 4122. Niente prefisso
	// "id": il valore deve essere valido dopo "urn:uuid:" nell'OPF. Gli ID
	// già presenti nei progetti esistenti non vengono riscritti.
	h := fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
	return h, nil
}

func findTool() string {
	if p := os.Getenv("PUBCRAFT_BIN"); p != "" {
		return p
	}
	if p := os.Getenv("PUBCRAFTC"); p != "" {
		return p
	}
	exe, _ := os.Executable()
	dir := filepath.Dir(exe)
	binNames := []string{"pubcraft"}
	if runtime.GOOS == "windows" {
		binNames = []string{"pubcraft.exe", "pubcraft"}
	}
	for _, name := range binNames {
		for _, c := range []string{
			filepath.Join(dir, name),
			filepath.Join(dir, "build", name),
			filepath.Join(dir, "..", "build", name),
			filepath.Join(dir, "..", "..", "build", name),
			filepath.Join(dir, "..", "MacOS", name), // bundle macOS (.app/Contents/MacOS)
			"/usr/local/bin/" + name,
			"/usr/bin/" + name,
		} {
			if p, err := filepath.Abs(c); err == nil && fileExists(p) {
				return p
			}
		}
		if _, err := exec.LookPath(name); err == nil {
			return name
		}
	}
	return ""
}
