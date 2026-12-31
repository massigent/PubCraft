// pubcraftgui — GUI locale e server web per PubCraft.
//
// Binario unico: incorpora l'interfaccia web e la serve su 127.0.0.1.
// Nessuna dipendenza esterna (solo libreria standard Go). Il vault resta
// markdown puro: Obsidian, git e `pubcraft build` funzionano perfettamente.
package main

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"mime"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
)

//go:embed web
var webFS embed.FS

type Chapter struct {
	File    string `json:"file"`
	Title   string `json:"title"`
	ID      string `json:"id"`
	Type    string `json:"type,omitempty"`
	Words   int    `json:"words,omitempty"`
	Summary string `json:"summary,omitempty"`
	Status  string `json:"status,omitempty"`
	// Missing indica che il file elencato in book.yaml non esiste (più) nella
	// cartella: la voce resta in elenco finché l'autore non decide cosa fare.
	Missing bool `json:"missing,omitempty"`
	// extra: righe YAML delle chiavi che PubCraft non usa (es. pov), da riscrivere.
	extra string
}

type Book struct {
	Title      string `json:"title"`
	Author     string `json:"author"`
	Language   string `json:"language"`
	UUID       string `json:"uuid"`
	Cover      string `json:"cover,omitempty"`
	Style      string `json:"style"`
	Opening    string `json:"opening"`
	Font       string `json:"font"`
	SceneBreak string `json:"scenebreak"`
	Trim       string `json:"trim,omitempty"`
	Pages      int    `json:"pages,omitempty"`
	Bleed      bool   `json:"bleed,omitempty"`
	// ChapterStart: "" (default, come "any") oppure "right": in stampa i
	// capitoli principali iniziano su pagina dispari (recto).
	ChapterStart string `json:"chapterstart,omitempty"`
	// RunningHeads: testatine in stampa (autore a sinistra, capitolo a
	// destra). Default false.
	RunningHeads bool `json:"runningheads,omitempty"`
	// FrontMatterNumbers: "" (default, come "none") oppure "roman": le
	// pagine iniziali sono numerate in romano e il corpo riparte da 1.
	FrontMatterNumbers string            `json:"frontmatternumbers,omitempty"`
	TotalWords         int               `json:"total_words,omitempty"`
	TOC                *TocConfig        `json:"toc,omitempty"`
	Chapters           []Chapter         `json:"chapters"`
	ExtraFields        map[string]string `json:"extra_fields,omitempty"`
	extraRaw           map[string]string `json:"-"`
	// Warnings raccoglie gli avvisi non bloccanti emersi leggendo book.yaml
	// (tipi di sezione sconosciuti, opzioni toc ignorate). Non fa parte del
	// contratto JSON: è memoria di lavoro della richiesta.
	Warnings []string `json:"-"`
}

type State struct {
	Vault        string `json:"vault"`
	Book         *Book  `json:"book"`
	HomeDir      string `json:"homeDir,omitempty"`
	DocsDir      string `json:"docsDir,omitempty"`
	DesktopDir   string `json:"desktopDir,omitempty"`
	DownloadsDir string `json:"downloadsDir,omitempty"`
	WorkspaceDir string `json:"workspaceDir,omitempty"`
	VaultModTime string `json:"vaultModTime,omitempty"`
	FileCount    int    `json:"fileCount,omitempty"`
	BookError    string `json:"book_error,omitempty"`
}

var (
	vaultMu      sync.RWMutex
	vaultDir     string
	buildMu      sync.Mutex
	toolPath     string // percorso di pubcraft trovato all'avvio
	watchMode    bool
	lastPrintMu  sync.RWMutex
	lastPrintMap = make(map[string]string) // vaultDir -> produced print.html
	watchMu      sync.Mutex
	watchClients = make(map[chan struct{}]struct{})
)

func main() {
	args := os.Args[1:]
	for _, a := range args {
		a = strings.TrimSpace(a)
		if a == "--mcp" {
			RunMCPServer()
			return
		}
		if a == "--watch" || a == "-w" {
			watchMode = true
			continue
		}
		// Freedesktop .desktop spec: %u, %U, %f, %F o stringhe vuote
		if a == "" || a == "%u" || a == "%U" || a == "%f" || a == "%F" {
			continue
		}
		clean := a
		if strings.HasPrefix(clean, "file://") {
			clean = strings.TrimPrefix(clean, "file://")
			if u, err := url.PathUnescape(clean); err == nil {
				clean = u
			}
		}
		if fileExists(clean) {
			setVault(clean)
		}
	}
	if vDir := getVaultDir(); vDir != "" {
		if abs, err := filepath.Abs(vDir); err == nil {
			setVault(abs)
		}
	}
	// Indirizzo di ascolto: di default solo localhost (App locale).
	// Per un server: PUBCRAFTGUI_LISTEN=0.0.0.0:8080 (vedi README, sezione server).
	listenAddr := os.Getenv("PUBCRAFTGUI_LISTEN")
	launcherChild := os.Getenv("PUBCRAFTGUI_LAUNCHER_CHILD") == "1"
	interactiveDesktop := !launcherChild && os.Getenv("PUBCRAFTGUI_LISTEN") == "" && os.Getenv("PUBCRAFTGUI_NO_BROWSER") != "1"
	if interactiveDesktop {
		if warning := nativeDesktopSafetyWarning(); warning != "" {
			fmt.Fprintln(os.Stderr, "Avviso:", warning)
			showDesktopNotice(warning)
		}
	}
	desktopLaunch := nativeDesktopEnabled() && interactiveDesktop
	if desktopLaunch {
		release, acquired, lockErr := acquireDesktopInstance()
		if lockErr != nil {
			fmt.Fprintf(os.Stderr, "Avviso: lock finestra desktop non disponibile; uso il browser: %v\n", lockErr)
			desktopLaunch = false
		} else if !acquired {
			if openExistingDesktopInstanceFor(getVaultDir(), 2*time.Second) {
				return
			}
			message := "PubCraft è già in esecuzione, ma l'istanza attiva non è raggiungibile. Chiudi l'eventuale finestra esistente prima di avviare un'altra istanza."
			fmt.Fprintln(os.Stderr, message)
			showDesktopNotice(message)
			return
		} else {
			defer release()
		}
	}
	if launcherChild || listenAddr == "" {
		listenAddr = "127.0.0.1:0"
	}
	cleanOrphanedPreviewDirs()
	defer cleanAllPreviews()
	toolPath = findTool()

	stopVaultWatcher := startVaultWatcher()
	defer stopVaultWatcher()

	mux := http.NewServeMux()
	mux.HandleFunc("/api/state", apiState)
	mux.HandleFunc("/api/vault-fingerprint", apiVaultFingerprint)
	mux.HandleFunc("/api/newproject", apiNewProject)
	mux.HandleFunc("/api/openat", apiOpenAt)
	mux.HandleFunc("/api/mkdir", apiMkdir)
	mux.HandleFunc("/api/fs", apiFS)
	mux.HandleFunc("/api/import", apiImport)
	mux.HandleFunc("/api/covers", apiCovers)
	mux.HandleFunc("/api/addcover", apiAddCover)
	mux.HandleFunc("/api/delcover", apiDelCover)
	mux.HandleFunc("/api/covermedia", apiCoverMedia)
	mux.HandleFunc("/api/opencover", apiOpenCover)
	mux.HandleFunc("/api/useasepubcover", apiUseAsEpubCover)
	mux.HandleFunc("/api/styles", apiStyles)
	mux.HandleFunc("/api/stylecss", apiStyleCSS)
	mux.HandleFunc("/api/setstyle", apiSetStyle)
	mux.HandleFunc("/api/fontcss", apiFontCSS)
	mux.HandleFunc("/api/bodyfonts", apiBodyFonts)
	mux.HandleFunc("/api/setfont", apiSetFont)
	mux.HandleFunc("/api/scenebreakcss", apiSceneBreakCSS)
	mux.HandleFunc("/api/setscenebreak", apiSetSceneBreak)
	mux.HandleFunc("/api/stats", apiStats)
	mux.HandleFunc("/api/importdocx", apiImportDocx)
	mux.HandleFunc("/api/import-manuscript", apiImportManuscript)
	mux.HandleFunc("/api/setopening", apiSetOpening)
	mux.HandleFunc("/api/setchapterstart", apiSetChapterStart)
	mux.HandleFunc("/api/setrunningheads", apiSetRunningHeads)
	mux.HandleFunc("/api/setfrontmatternumbers", apiSetFrontMatterNumbers)
	mux.HandleFunc("/api/uploadimage", apiUploadImage)
	mux.HandleFunc("/api/recents", apiRecents)
	mux.HandleFunc("/api/recents/remove", apiRemoveRecent)
	mux.HandleFunc("/api/recents/clear", apiClearRecents)
	mux.HandleFunc("/api/recents/prune", apiPruneRecents)
	mux.HandleFunc("/api/workspace", apiSetWorkspace)
	mux.HandleFunc("/api/workspace/books", apiWorkspaceBooks)
	mux.HandleFunc("/api/recents/cover", apiRecentCover)
	mux.HandleFunc("/api/settitle", apiSetTitle)
	mux.HandleFunc("/api/setchaptertitle", apiSetChapterTitle)
	mux.HandleFunc("/api/notes", apiListNotes)
	mux.HandleFunc("/api/note", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			apiSaveNote(w, r)
		} else {
			apiGetNote(w, r)
		}
	})
	mux.HandleFunc("/api/delnote", apiDeleteNote)
	mux.HandleFunc("/api/note-to-chapter", apiNoteToChapter)
	mux.HandleFunc("/api/closebook", apiCloseBook)
	mux.HandleFunc("/api/diagnostics/status", apiDiagStatus)
	mux.HandleFunc("/api/diagnostics/events", apiDiagEvents)
	mux.HandleFunc("/api/diagnostics/report", apiDiagReport)
	mux.HandleFunc("/api/diagnostics/export", apiDiagExport)
	mux.HandleFunc("/api/desktop-ready", apiDesktopReady)
	mux.HandleFunc("/api/desktop-present", apiDesktopPresent)
	mux.HandleFunc("/api/client-dirty", apiClientDirty)

	// Watch Mode endpoints
	mux.HandleFunc("/api/watch/events", apiWatchEvents)
	mux.HandleFunc("/api/watch/book", apiWatchBook)
	mux.HandleFunc("/watch", func(w http.ResponseWriter, r *http.Request) {
		data, err := fs.ReadFile(webFS, "web/watch.html")
		if err != nil {
			http.Error(w, "watch.html non trovato", 500)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:; font-src 'self' data:; connect-src 'self';")
		w.Write(data)
	})

	// Immagini del vault (per l'anteprima dei capitoli): sempre dinamiche,
	// perché vaultDir cambia quando si apre un altro libro.
	mux.HandleFunc("/images/", serveVaultImage)
	mux.HandleFunc("/api/chapter", apiChapter)
	mux.HandleFunc("/api/save", apiSave)
	mux.HandleFunc("/api/newchapter", apiNewChapter)
	mux.HandleFunc("/api/reorder", apiReorder)
	mux.HandleFunc("/api/forget-chapter", apiForgetChapter)
	mux.HandleFunc("/api/deletechapter", apiDeleteChapter)
	mux.HandleFunc("/api/build", apiBuild)
	mux.HandleFunc("/api/publication-preview", apiPublicationPreview)
	mux.HandleFunc("/api/publication-preview/", apiPublicationPreviewRoute)
	mux.HandleFunc("/api/printconfig", apiPrintConfig)
	mux.HandleFunc("/api/reveal", apiReveal)
	mux.HandleFunc("/api/openpath", apiOpenPath)
	mux.HandleFunc("/api/viewprint", apiViewPrint)
	mux.HandleFunc("/api/viewprint/", apiViewPrint)
	mux.HandleFunc("/api/obsidian", apiObsidian)

	// Endpoint PDF per Live Watch e anteprima reale
	mux.HandleFunc("/api/watch/pdf", apiWatchPDF)

	// Statici incorporati: /static/* → web/static/*.
	static, _ := fs.Sub(webFS, "web/static")
	fileServer := http.FileServer(http.FS(static))
	mux.HandleFunc("/static/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache, no-store, must-revalidate")
		w.Header().Set("Pragma", "no-cache")
		w.Header().Set("Expires", "0")
		http.StripPrefix("/static/", fileServer).ServeHTTP(w, r)
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		data, err := fs.ReadFile(webFS, "web/index.html")
		if err != nil {
			http.Error(w, "index missing", 500)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:; font-src 'self' data:; connect-src 'self';")
		w.Header().Set("Cache-Control", "no-cache, no-store, must-revalidate")
		w.Header().Set("Pragma", "no-cache")
		w.Header().Set("Expires", "0")
		w.Write(data)
	})

	ln, err := net.Listen("tcp", listenAddr)
	if err != nil {
		fmt.Fprintln(os.Stderr, "Impossibile avviare il server:", err)
		os.Exit(1)
	}
	port := 0
	if tcpAddr, ok := ln.Addr().(*net.TCPAddr); ok {
		port = tcpAddr.Port
	}
	url := fmt.Sprintf("http://%s", ln.Addr().String())
	if port > 0 && (strings.HasPrefix(url, "http://0.0.0.0") || strings.HasPrefix(url, "http://[::]")) {
		url = fmt.Sprintf("http://127.0.0.1:%d", port)
	}
	instanceMode := instanceModeBrowser
	if desktopLaunch {
		instanceMode = instanceModeNative
	}
	if err := writeInstanceDescriptorState(port, url, getVaultDir(), instanceMode); err != nil {
		fmt.Fprintf(os.Stderr, "Avviso: impossibile salvare descrittore istanza: %v\n", err)
	}
	defer removeInstanceDescriptor()
	fmt.Println("PubCraft GUI:", url)
	vDir := getVaultDir()
	if vDir != "" {
		fmt.Println("Vault:", vDir)
		if watchMode {
			fmt.Printf("Modalità Live Watch attiva: %s/watch\n", url)
		}
	}
	if toolPath == "" {
		fmt.Println("Nota: pubcraft non trovato — le azioni di pubblicazione sono disattivate.")
	}
	// Desktop builds launch a native window on Linux/Windows. Explicit server
	// mode and the macOS launcher child retain the existing browser/launcher flow.
	launchUI := !launcherChild && isLocalListen(ln.Addr().String()) && os.Getenv("PUBCRAFTGUI_NO_BROWSER") != "1"
	if watchMode && getVaultDir() != "" && launchUI {
		url += "/watch"
	}
	fmt.Fprintln(os.Stderr, "Ctrl-C per uscire.")
	srv := &http.Server{
		Handler: securityMiddleware(projectGuard(mux)),
	}
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(sigChan)
	parentGone := make(chan struct{})
	if launcherChild {
		go func() {
			_, _ = io.Copy(io.Discard, os.Stdin)
			close(parentGone)
		}()
	}
	go func() {
		for {
			select {
			case <-sigChan:
				if desktopLaunch && requestNativeDesktopClose() {
					// Keep HTTP and the editor alive until the native close path has
					// checked the drafts and offered explicit confirmation when
					// needed. If the user keeps the window open, a later close or
					// signal can try again.
					continue
				}
			case <-parentGone:
			}
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			_ = srv.Shutdown(ctx)
			cancel()
			removeInstanceDescriptor()
			return
		}
	}()
	shutdown := func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = srv.Shutdown(ctx)
	}
	if err := serveApplication(srv, ln, url, launchUI, desktopLaunch, shutdown); err != nil && !errors.Is(err, http.ErrServerClosed) {
		fmt.Fprintf(os.Stderr, "Server error: %v\n", err)
	}
	removeInstanceDescriptor()
	cleanAllPreviews()
}

func isAllowedHost(host string) bool {
	h := host
	if strings.Contains(h, ":") {
		if sh, _, err := net.SplitHostPort(h); err == nil {
			h = sh
		}
	}
	h = strings.TrimSpace(strings.ToLower(h))
	if h == "localhost" || h == "127.0.0.1" || h == "::1" || h == "[::1]" || h == "0.0.0.0" {
		return true
	}
	ip := net.ParseIP(h)
	return ip != nil && ip.IsLoopback()
}

func securityMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// 1. Controllo Host contro DNS Rebinding
		if !isAllowedHost(r.Host) {
			http.Error(w, "Accesso rifiutato: host non consentito", http.StatusForbidden)
			return
		}

		// 2. Controllo Origin contro CSRF
		origin := r.Header.Get("Origin")
		if origin != "" {
			if u, err := url.Parse(origin); err == nil {
				if !isAllowedHost(u.Host) || !strings.EqualFold(u.Host, r.Host) {
					http.Error(w, "Accesso rifiutato: origine non consentita", http.StatusForbidden)
					return
				}
			} else {
				http.Error(w, "Origine non valida", http.StatusForbidden)
				return
			}
		}

		// 3. Controllo Metodo e Content-Type per endpoint di modifica
		mutatingPrefixes := []string{
			"/api/save", "/api/newproject", "/api/openat", "/api/mkdir",
			"/api/desktop-ready",
			"/api/desktop-present",
			"/api/import", "/api/addcover", "/api/delcover", "/api/useasepubcover",
			"/api/setstyle", "/api/setfont", "/api/setscenebreak", "/api/setopening", "/api/setchapterstart", "/api/setrunningheads", "/api/setfrontmatternumbers",
			"/api/importdocx", "/api/import-manuscript", "/api/newchapter", "/api/reorder", "/api/deletechapter",
			"/api/forget-chapter",
			"/api/settitle", "/api/setchaptertitle", "/api/note", "/api/delnote", "/api/note-to-chapter",
			"/api/build", "/api/obsidian", "/api/openpath", "/api/opencover", "/api/reveal",
			"/api/publication-preview", "/api/recents/remove", "/api/recents/clear",
			"/api/recents/prune", "/api/workspace",
		}
		isMutating := false
		for _, p := range mutatingPrefixes {
			if r.URL.Path == p {
				if p == "/api/note" && r.Method != http.MethodPost {
					continue
				}
				isMutating = true
				break
			}
		}

		if isMutating {
			if r.Method != http.MethodPost {
				http.Error(w, "Metodo non consentito: richiesto POST", http.StatusMethodNotAllowed)
				return
			}
			rawCt := r.Header.Get("Content-Type")
			mediaType, _, _ := mime.ParseMediaType(rawCt)
			if mediaType != "application/json" && mediaType != "multipart/form-data" {
				http.Error(w, "Content-Type non valido: richiesto application/json", http.StatusUnsupportedMediaType)
				return
			}
		}

		// 4. Unica GET con effetti collaterali: la rigenerazione PDF. Le
		// richieste cross-site via <img> non portano Origin, quindi si usa
		// Sec-Fetch-Site. Se l'header manca (browser molto vecchi o client
		// non-browser) si consente: la protezione attiva richiede un browser
		// recente che invii Sec-Fetch-Site.
		if r.Method == http.MethodGet && r.URL.Path == "/api/watch/pdf" && r.URL.Query().Get("rebuild") == "1" {
			if site := r.Header.Get("Sec-Fetch-Site"); site != "" {
				switch site {
				case "same-origin", "same-site", "none":
				default:
					http.Error(w, "Accesso rifiutato: richiesta cross-site non consentita per la rigenerazione", http.StatusForbidden)
					return
				}
			}
		}

		// 5. Header protettivi
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "SAMEORIGIN")

		next.ServeHTTP(w, r)
	})
}

func isLocalListen(addr string) bool {
	host := addr
	if i := strings.LastIndex(addr, ":"); i >= 0 {
		host = addr[:i]
	}
	ip := net.ParseIP(host)
	return ip == nil || ip.IsLoopback()
}
