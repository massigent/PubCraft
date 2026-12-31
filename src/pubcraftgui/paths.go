package main

import (
	"os"
	"path/filepath"
	"strings"
)

func getVaultDir() string {
	vaultMu.RLock()
	defer vaultMu.RUnlock()
	return vaultDir
}

func getLastPrintHTML(vDir string) string {
	lastPrintMu.RLock()
	defer lastPrintMu.RUnlock()
	if vDir == "" {
		return ""
	}
	return lastPrintMap[filepath.Clean(vDir)]
}

func setLastPrintHTML(vDir, p string) {
	lastPrintMu.Lock()
	defer lastPrintMu.Unlock()
	if vDir != "" {
		lastPrintMap[filepath.Clean(vDir)] = p
	}
}

func setVault(p string) {
	// A new project must not inherit derived data from an earlier opening.
	chapterStatsMemo.reset()
	vaultMu.Lock()
	if p == "" {
		vaultDir = ""
		vaultMu.Unlock()
		invalidateVaultFingerprint()
		broadcastWatchChange()
		return
	}
	if abs, err := filepath.Abs(p); err == nil {
		vaultDir = abs
	} else {
		vaultDir = p
	}
	cur := vaultDir
	vaultMu.Unlock()
	invalidateVaultFingerprint()
	broadcastWatchChange()

	if cur != "" {
		// Persistenza sincrona (best-effort, gli errori sono ignorati):
		// un goroutine in background scriverebbe in $HOME/.pubcraft in un
		// momento arbitrario, anche dopo che il chiamante ha cambiato HOME o
		// rimosso la cartella di configurazione (i test isolano HOME in una
		// TempDir). Il costo e' una lettura di book.yaml e la scrittura di un
		// piccolo JSON all'apertura del progetto, gia' in cache.
		recordRecentProject(cur)
	}
}

func isSpecialUserDir(dir string) bool {
	dir = filepath.Clean(dir)
	if dir == "/" || dir == "." || dir == ".." || dir == "/tmp" || dir == "/private/tmp" {
		return true
	}
	home, err := os.UserHomeDir()
	if err == nil && home != "" {
		home = filepath.Clean(home)
		if dir == home {
			return true
		}
		candidates := []string{
			filepath.Join(home, "Desktop"),
			filepath.Join(home, "Downloads"),
			filepath.Join(home, "Documents"),
			xdgUserDir("XDG_DESKTOP_DIR", "Desktop"),
			xdgUserDir("XDG_DOCUMENTS_DIR", "Documents"),
			xdgUserDir("XDG_DOWNLOAD_DIR", "Downloads"),
		}
		for _, cand := range candidates {
			if cand == "" {
				continue
			}
			if dir == filepath.Clean(cand) {
				return true
			}
		}
	}
	return false
}

// expandHomePath espande "~" e "~/..." nella home reale dell'utente.
func expandHomePath(p string) string {
	if p != "~" && !strings.HasPrefix(p, "~/") {
		return p
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return p
	}
	if p == "~" {
		return home
	}
	return filepath.Join(home, p[2:])
}

// xdgUserDirsPath restituisce il percorso di user-dirs.dirs (XDG_CONFIG_HOME
// oppure $HOME/.config). Stringa vuota se la home non è disponibile.
// Un XDG_CONFIG_HOME relativo (non conforme alla specifica XDG) viene ignorato
// e si ricade su $HOME/.config.
func xdgUserDirsPath() string {
	if cfgDir := expandHomePath(strings.TrimSpace(os.Getenv("XDG_CONFIG_HOME"))); cfgDir != "" && filepath.IsAbs(cfgDir) {
		return filepath.Join(cfgDir, "user-dirs.dirs")
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return ""
	}
	return filepath.Join(home, ".config", "user-dirs.dirs")
}

// readXDGUserDirValue legge una chiave da user-dirs.dirs ed espande $HOME/ e ~/.
func readXDGUserDirValue(key, home string) string {
	p := xdgUserDirsPath()
	if p == "" {
		return ""
	}
	data, err := os.ReadFile(p)
	if err != nil {
		return ""
	}
	content := strings.TrimPrefix(string(data), "\ufeff")
	for _, raw := range strings.Split(content, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		eq := strings.Index(line, "=")
		if eq <= 0 {
			continue
		}
		if strings.TrimSpace(line[:eq]) != key {
			continue
		}
		val := strings.TrimSpace(line[eq+1:])
		val = stripXDGInlineComment(val)
		val = strings.TrimSpace(val)
		if len(val) >= 2 {
			if (val[0] == '"' && val[len(val)-1] == '"') ||
				(val[0] == '\'' && val[len(val)-1] == '\'') {
				val = val[1 : len(val)-1]
			}
		}
		val = strings.TrimSpace(val)
		if val == "" {
			continue
		}
		if val == "$HOME" || val == "~" {
			val = home
		} else if strings.HasPrefix(val, "$HOME/") {
			val = filepath.Join(home, filepath.FromSlash(val[len("$HOME/"):]))
		} else if strings.HasPrefix(val, "~/") {
			val = filepath.Join(home, filepath.FromSlash(val[2:]))
		}
		if !filepath.IsAbs(val) {
			continue
		}
		return filepath.Clean(val)
	}
	return ""
}

// stripXDGInlineComment rimuove un eventuale commento inline (`# ...`) che
// segue il valore, rispettando le virgolette (uno `#` dentro le virgolette
// resta parte del valore).
func stripXDGInlineComment(s string) string {
	var quote byte
	for i := 0; i < len(s); i++ {
		c := s[i]
		if quote != 0 {
			if c == quote {
				quote = 0
			}
			continue
		}
		if c == '"' || c == '\'' {
			quote = c
			continue
		}
		if c == '#' {
			return strings.TrimSpace(s[:i])
		}
	}
	return s
}

// xdgUserDir risolve una cartella utente XDG (Desktop, Documents, Downloads)
// usando user-dirs.dirs se presente, altrimenti il nome inglese sotto la home.
func xdgUserDir(key, fallbackName string) string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return ""
	}
	if val := readXDGUserDirValue(key, home); val != "" {
		return val
	}
	return filepath.Join(home, fallbackName)
}
