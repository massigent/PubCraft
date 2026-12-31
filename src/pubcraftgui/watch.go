package main

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

func broadcastWatchChange() {
	watchMu.Lock()
	defer watchMu.Unlock()
	for ch := range watchClients {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
}

// VaultFingerprint calcola un'impronta FNV-1a a 64 bit basata sui metadati del filesystem
// (percorsi relativi, dimensioni dei file e timestamp di modifica mtime al nanosecondo).
//
// NOTA BENE SULLA DOCUMENTAZIONE DEI LIMITI:
// Il fingerprint composito si basa esclusivamente su metadati del filesystem (percorsi, dimensioni, mtime)
// e non rileva cambiamenti che preservano questi metadati. Non viene introdotto un hashing completo continuo
// dei manoscritti per evitare I/O intensivo continuo su disco e preservare la massima reattività.
type VaultFingerprint struct {
	MaxModTime time.Time
	FileCount  int
	TotalSize  int64
	Hash       string
}

var (
	vaultFingerprintMu     sync.RWMutex
	vaultScanMu            sync.Mutex
	vaultScans             = make(map[string]chan struct{})
	cachedVaultDir         string
	cachedFingerprint      VaultFingerprint
	cachedFingerprintValid bool
	vaultFingerprintEpoch  uint64
)

func computeVaultFingerprint(dir string) VaultFingerprint {
	var maxT time.Time
	count := 0
	var totalSize int64
	var h uint64 = 14695981039346656037
	_ = filepath.Walk(dir, func(p string, info os.FileInfo, err error) error {
		if err != nil || info == nil {
			return nil
		}
		name := info.Name()
		if strings.HasPrefix(name, ".") || name == "build" || strings.HasPrefix(name, "out-stampa") || name == "notes" {
			if info.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil {
			rel = p
		}
		if info.IsDir() {
			if p == dir {
				return nil
			}
			for i := 0; i < len(rel); i++ {
				h ^= uint64(rel[i])
				h *= 1099511628211
			}
			return nil
		}
		count++
		sz := info.Size()
		totalSize += sz
		mt := info.ModTime()
		if mt.After(maxT) {
			maxT = mt
		}
		for i := 0; i < len(rel); i++ {
			h ^= uint64(rel[i])
			h *= 1099511628211
		}
		h ^= uint64(sz)
		h *= 1099511628211
		h ^= uint64(mt.UnixNano())
		h *= 1099511628211
		return nil
	})
	hexHash := ""
	if count > 0 {
		hexHash = fmt.Sprintf("%016x", h)
	}
	return VaultFingerprint{
		MaxModTime: maxT,
		FileCount:  count,
		TotalSize:  totalSize,
		Hash:       hexHash,
	}
}

func getCachedVaultFingerprint(dir string) VaultFingerprint {
	return refreshVaultFingerprint(dir, false)
}

func refreshVaultFingerprint(dir string, force bool) VaultFingerprint {
	return scanVaultFingerprint(dir, force, computeVaultFingerprint)
}

func scanVaultFingerprint(dir string, force bool, compute func(string) VaultFingerprint) VaultFingerprint {
	if dir == "" {
		return VaultFingerprint{}
	}
	if !force {
		vaultFingerprintMu.RLock()
		valid := cachedVaultDir == dir && cachedFingerprintValid
		fp := cachedFingerprint
		vaultFingerprintMu.RUnlock()
		if valid {
			return fp
		}
	}
	// Deduplicate per directory, not under one global I/O lock: a stalled
	// network vault must not block reading a different, local project.
	var done chan struct{}
	var epoch uint64
	for {
		vaultScanMu.Lock()
		vaultFingerprintMu.RLock()
		valid := cachedVaultDir == dir && cachedFingerprintValid
		fp := cachedFingerprint
		epoch = vaultFingerprintEpoch
		vaultFingerprintMu.RUnlock()
		if !force && valid {
			vaultScanMu.Unlock()
			return fp
		}
		if pending := vaultScans[dir]; pending != nil {
			vaultScanMu.Unlock()
			<-pending
			force = false // Recheck validity: invalidation may have raced the scan.
			continue
		}
		done = make(chan struct{})
		vaultScans[dir] = done
		vaultScanMu.Unlock()
		break
	}
	defer func() {
		vaultScanMu.Lock()
		delete(vaultScans, dir)
		close(done)
		vaultScanMu.Unlock()
	}()
	fp := compute(dir)
	vaultFingerprintMu.Lock()
	// A save/project transition during the walk invalidates its result.
	if epoch == vaultFingerprintEpoch {
		cachedVaultDir = dir
		cachedFingerprint = fp
		cachedFingerprintValid = true
	}
	vaultFingerprintMu.Unlock()
	return fp
}

func invalidateVaultFingerprint() {
	vaultFingerprintMu.Lock()
	cachedFingerprint = VaultFingerprint{}
	cachedFingerprintValid = false
	vaultFingerprintEpoch++
	vaultFingerprintMu.Unlock()
	wakeVaultWatcher()
}

func getVaultModTime(dir string) (time.Time, int) {
	fp := getCachedVaultFingerprint(dir)
	return fp.MaxModTime, fp.FileCount
}

func apiVaultFingerprint(w http.ResponseWriter, r *http.Request) {
	vDir := getVaultDir()
	if vDir == "" {
		writeJSON(w, map[string]any{"vault": "", "vaultModTime": "", "fileCount": 0})
		return
	}
	fp := getCachedVaultFingerprint(vDir)
	writeJSON(w, map[string]any{
		"vault":        vDir,
		"vaultModTime": fp.Hash,
		"fileCount":    fp.FileCount,
	})
}

func apiWatchEvents(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "SSE non supportato", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("Access-Control-Allow-Origin", "*")

	ch := make(chan struct{}, 1)
	watchMu.Lock()
	watchClients[ch] = struct{}{}
	watchMu.Unlock()
	wakeVaultWatcher()

	if _, err := fmt.Fprintf(w, "event: connected\ndata: {}\n\n"); err != nil {
		watchMu.Lock()
		delete(watchClients, ch)
		watchMu.Unlock()
		return
	}
	flusher.Flush()

	defer func() {
		watchMu.Lock()
		delete(watchClients, ch)
		watchMu.Unlock()
	}()

	heartbeat := time.NewTicker(15 * time.Second)
	defer heartbeat.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-heartbeat.C:
			if _, err := fmt.Fprint(w, ": keepalive\n\n"); err != nil {
				return
			}
			flusher.Flush()
		case <-ch:
			if _, err := fmt.Fprintf(w, "event: change\ndata: {\"timestamp\": %d}\n\n", time.Now().UnixMilli()); err != nil {
				return
			}
			flusher.Flush()
		}
	}
}

type WatchChapter struct {
	File    string `json:"file"`
	Title   string `json:"title"`
	ID      string `json:"id"`
	Type    string `json:"type"`
	Content string `json:"content"`
}

type WatchBookResponse struct {
	Vault         string         `json:"vault"`
	Book          *Book          `json:"book"`
	StyleCSS      string         `json:"styleCSS"`
	FontCSS       string         `json:"fontCSS"`
	SceneBreakCSS string         `json:"sceneBreakCSS"`
	Chapters      []WatchChapter `json:"chapters"`
}

func apiWatchBook(w http.ResponseWriter, r *http.Request) {
	vDir := getVaultDir()
	if vDir == "" {
		jsonErr(w, 400, "Nessun vault aperto")
		return
	}
	b := loadBook()
	if b == nil {
		jsonErr(w, 404, "book.yaml non trovato")
		return
	}
	resp := WatchBookResponse{
		Vault: vDir,
		Book:  b,
	}
	if b.Style != "" {
		if css, ok := cssFor(b.Style); ok {
			resp.StyleCSS = css
		}
	} else if css, ok := cssFor("classic"); ok {
		resp.StyleCSS = css
	}
	if b.Font != "" {
		if css, ok := fontCSSFor(b.Font); ok {
			resp.FontCSS = css
		}
	}
	if sb, ok := sceneBreakCSSFor(b.SceneBreak); ok {
		resp.SceneBreakCSS = sb
	}
	for _, c := range b.Chapters {
		body := ""
		if full, ferr := containedFile(vDir, c.File, true); ferr == nil {
			if data, err := os.ReadFile(full); err == nil {
				body = string(data)
			}
		}
		resp.Chapters = append(resp.Chapters, WatchChapter{
			File:    c.File,
			Title:   c.Title,
			ID:      c.ID,
			Type:    c.Type,
			Content: body,
		})
	}
	writeJSON(w, resp)
}
