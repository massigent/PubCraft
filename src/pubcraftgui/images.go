package main

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Vault files are untrusted content, even when reached through an internal
// link. In particular HTML and SVG must not execute with the editor's origin.
func serveVaultImage(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Security-Policy", "sandbox; default-src 'none'; style-src 'unsafe-inline'; img-src data:")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	vDir := getVaultDir()
	if vDir == "" {
		http.NotFound(w, r)
		return
	}
	name := filepath.Base(r.URL.Path)
	http.ServeFile(w, r, filepath.Join(vDir, "images", name))
}

func cleanImageSlug(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	var sb strings.Builder
	lastDash := false
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			sb.WriteRune(r)
			lastDash = false
		} else if r == '-' || r == '_' || r == ' ' || r == '.' {
			if !lastDash && sb.Len() > 0 {
				sb.WriteByte('-')
				lastDash = true
			}
		}
	}
	res := strings.Trim(sb.String(), "-.")
	if len(res) > 50 {
		res = res[:50]
	}
	return res
}

// apiUploadImage carica o salva un'immagine nella cartella images/ del libro corrente.
func apiUploadImage(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Metodo non consentito", http.StatusMethodNotAllowed)
		return
	}
	vDir := getVaultDir()
	if vDir == "" {
		jsonErr(w, http.StatusBadRequest, "Nessun progetto aperto")
		return
	}
	imagesDir := filepath.Join(vDir, "images")
	if err := os.MkdirAll(imagesDir, 0o755); err != nil {
		jsonErr(w, http.StatusInternalServerError, "Impossibile creare la cartella images/: "+err.Error())
		return
	}

	const maxImageBytes = 25 << 20 // 25 MiB decoded image, excluding transport overhead
	ct := r.Header.Get("Content-Type")
	maxBodyBytes := int64(base64.StdEncoding.EncodedLen(maxImageBytes) + 4096)
	if strings.HasPrefix(ct, "multipart/form-data") {
		maxBodyBytes = int64(maxImageBytes) + (64 << 10)
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)

	var filename string
	var fileData []byte
	if strings.HasPrefix(ct, "multipart/form-data") {
		if err := r.ParseMultipartForm(maxImageBytes); err != nil {
			jsonErr(w, http.StatusRequestEntityTooLarge, "File troppo grande o richiesta non valida (max 25MB)")
			return
		}
		if r.MultipartForm != nil {
			defer r.MultipartForm.RemoveAll()
		}
		file, header, err := r.FormFile("image")
		if err != nil {
			jsonErr(w, http.StatusBadRequest, "File immagine mancante nel form")
			return
		}
		defer file.Close()
		filename = header.Filename
		data, err := io.ReadAll(io.LimitReader(file, int64(maxImageBytes)+1))
		if err != nil {
			jsonErr(w, http.StatusInternalServerError, "Errore durante la lettura del file: "+err.Error())
			return
		}
		if len(data) > maxImageBytes {
			jsonErr(w, http.StatusRequestEntityTooLarge, "File troppo grande (max 25MB)")
			return
		}
		fileData = data
	} else {
		// JSON con base64 o path
		var req struct {
			Name string `json:"name"`
			Data string `json:"data"`
			Path string `json:"path"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			var sizeErr *http.MaxBytesError
			if errors.As(err, &sizeErr) {
				jsonErr(w, http.StatusRequestEntityTooLarge, "Richiesta troppo grande (max 25MB per immagine)")
			} else {
				jsonErr(w, http.StatusBadRequest, "Richiesta JSON non valida")
			}
			return
		}
		filename = req.Name
		if req.Path != "" {
			src := strings.TrimSpace(req.Path)
			st, err := os.Stat(src)
			if err != nil || st.IsDir() {
				jsonErr(w, http.StatusBadRequest, "File non trovato: "+src)
				return
			}
			if st.Size() > int64(maxImageBytes) {
				jsonErr(w, http.StatusRequestEntityTooLarge, "File troppo grande (max 25MB)")
				return
			}
			data, err := os.ReadFile(src)
			if err != nil {
				jsonErr(w, http.StatusInternalServerError, "Impossibile leggere il file: "+err.Error())
				return
			}
			fileData = data
			if filename == "" {
				filename = filepath.Base(src)
			}
		} else if req.Data != "" {
			raw := req.Data
			if idx := strings.Index(raw, ","); idx != -1 && strings.Contains(raw[:idx], "base64") {
				raw = raw[idx+1:]
			}
			if len(raw) > (maxImageBytes*4/3)+1024 {
				jsonErr(w, http.StatusRequestEntityTooLarge, "Immagine troppo grande (max 25MB)")
				return
			}
			data, err := base64.StdEncoding.DecodeString(raw)
			if err != nil {
				jsonErr(w, http.StatusBadRequest, "Codifica base64 non valida")
				return
			}
			if len(data) > maxImageBytes {
				jsonErr(w, http.StatusRequestEntityTooLarge, "Immagine troppo grande (max 25MB)")
				return
			}
			fileData = data
		} else {
			jsonErr(w, http.StatusBadRequest, "Dati immagine mancanti")
			return
		}
	}

	if len(fileData) == 0 {
		jsonErr(w, http.StatusBadRequest, "Il file immagine è vuoto")
		return
	}

	// Controllo rigoroso del contenuto effettivo (sniffing dei magic bytes)
	sniffedMime := http.DetectContentType(fileData)
	var canonicalExt string
	switch sniffedMime {
	case "image/jpeg":
		canonicalExt = ".jpg"
	case "image/png":
		canonicalExt = ".png"
	case "image/gif":
		canonicalExt = ".gif"
	case "image/webp":
		canonicalExt = ".webp"
	default:
		jsonErr(w, http.StatusBadRequest, "Il file non è un'immagine valida (supportati: PNG, JPEG, GIF, WEBP)")
		return
	}

	ext := strings.ToLower(filepath.Ext(filename))
	if ext != canonicalExt && !(canonicalExt == ".jpg" && ext == ".jpeg") {
		ext = canonicalExt
	}

	base := strings.TrimSuffix(filepath.Base(filename), filepath.Ext(filename))
	base = cleanImageSlug(base)
	if base == "" {
		base = "image-" + time.Now().Format("20060102-150405")
	}

	finalName := base + ext
	for i := 2; fileExists(filepath.Join(imagesDir, finalName)); i++ {
		finalName = fmt.Sprintf("%s-%d%s", base, i, ext)
	}

	destPath := filepath.Join(imagesDir, finalName)
	if err := atomicWriteFile(destPath, fileData, 0o644); err != nil {
		jsonErr(w, http.StatusInternalServerError, "Impossibile salvare l'immagine: "+err.Error())
		return
	}

	writeJSON(w, map[string]any{
		"ok":       true,
		"filename": finalName,
		"rel_path": "images/" + finalName,
		"url":      "/images/" + finalName,
	})
}
