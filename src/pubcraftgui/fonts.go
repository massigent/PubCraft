package main

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
)

var fontFacesCache = make(map[string]string)
var fontFacesMu sync.Mutex

func getFontFace(family, filename string, weights ...string) string {
	fontFacesMu.Lock()
	defer fontFacesMu.Unlock()
	key := family + ":" + filename
	if ff, ok := fontFacesCache[key]; ok {
		return ff
	}
	data, err := webFS.ReadFile("web/static/fonts/" + filename)
	if err == nil && len(data) > 0 {
		b64 := base64.StdEncoding.EncodeToString(data)
		wList := weights
		if len(wList) == 0 {
			wList = []string{"normal"}
		}
		// formato e mime in base all'estensione (ttf o woff2)
		mime, format := "font/truetype", "truetype"
		if strings.HasSuffix(strings.ToLower(filename), ".woff2") {
			mime, format = "font/woff2", "woff2"
		}
		var b strings.Builder
		for _, w := range wList {
			b.WriteString(fmt.Sprintf("@font-face {\n  font-family: '%s';\n  src: url('data:%s;charset=utf-8;base64,%s') format('%s'),\n       url('/static/fonts/%s') format('%s');\n  font-weight: %s;\n  font-style: normal;\n}\n", family, mime, b64, format, filename, format, w))
		}
		ff := b.String()
		fontFacesCache[key] = ff
		return ff
	}
	return ""
}

// ---------------------------------------------------- font del corpo (body)

// Font per il testo del libro: solo open (Google Fonts, OFL/Apache),
// incorporati nel binario così la resa è identica ovunque (Atticus-style:
// lista curata, non 1500 font). "" = Georgia di sistema.
type BodyFont struct{ ID, Family, Label string }

var bodyFonts = []BodyFont{
	{"ebgaramond", "EB Garamond", "EB Garamond"},
	{"librebaskerville", "Libre Baskerville", "Libre Baskerville"},
	{"lora", "Lora", "Lora"},
	{"crimsonpro", "Crimson Pro", "Crimson Pro"},
	{"spectral", "Spectral", "Spectral"},
}

var bodyFontCache = map[string]string{}

// fontCSSFor: @font-face (400/700, normale+italic) + regola font-family.
func fontCSSFor(id string) (string, bool) {
	if id == "" || id == "georgia" {
		return "", true
	}
	var def *BodyFont
	for i := range bodyFonts {
		if bodyFonts[i].ID == id {
			def = &bodyFonts[i]
			break
		}
	}
	if def == nil {
		return "", false
	}
	fontFacesMu.Lock()
	if c, ok := bodyFontCache[id]; ok {
		fontFacesMu.Unlock()
		return c, true
	}
	fontFacesMu.Unlock()
	css := getFontFace(def.Family, id+"-400.woff2", "400") +
		getFontFace(def.Family, id+"-700.woff2", "700")
	// variante italic (file separato, peso 400)
	if data, err := webFS.ReadFile("web/static/fonts/" + id + "-i400.woff2"); err == nil && len(data) > 0 {
		b64 := base64.StdEncoding.EncodeToString(data)
		css += fmt.Sprintf("@font-face {\n  font-family: '%s';\n  src: url('data:font/woff2;charset=utf-8;base64,%s') format('woff2');\n  font-weight: 400;\n  font-style: italic;\n}\n", def.Family, b64)
	}
	css += fmt.Sprintf("body, .preview, .chapter, .chapter p, p, blockquote, li { font-family: '%s', Georgia, serif !important; }\n", def.Family)
	fontFacesMu.Lock()
	bodyFontCache[id] = css
	fontFacesMu.Unlock()
	return css, true
}

func apiFontCSS(w http.ResponseWriter, r *http.Request) {
	css, ok := fontCSSFor(strings.TrimSpace(r.URL.Query().Get("family")))
	if !ok {
		http.Error(w, "font sconosciuto", 404)
		return
	}
	w.Header().Set("Content-Type", "text/css; charset=utf-8")
	w.Header().Set("Cache-Control", "max-age=3600")
	w.Write([]byte(css))
}

func apiBodyFonts(w http.ResponseWriter, r *http.Request) {
	list := []map[string]string{{"id": "", "name": "Georgia (sistema)"}}
	for _, f := range bodyFonts {
		list = append(list, map[string]string{"id": f.ID, "name": f.Label})
	}
	writeJSON(w, map[string]any{"fonts": list})
}

func apiSetFont(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Font string `json:"font"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonErr(w, 400, "Richiesta non valida")
		return
	}
	if _, ok := fontCSSFor(req.Font); !ok {
		jsonErr(w, 400, "Font sconosciuto: "+req.Font)
		return
	}
	b := loadBook()
	if b == nil {
		jsonErr(w, 400, "Nessun libro aperto")
		return
	}
	b.Font = req.Font
	if err := writeBookYAML(b); err != nil {
		jsonErr(w, 500, "Aggiornamento book.yaml fallito: "+err.Error())
		return
	}
	writeJSON(w, map[string]any{"ok": true, "book": b})
}
