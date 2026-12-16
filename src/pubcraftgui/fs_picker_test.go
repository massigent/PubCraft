package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"testing"
)

func fsPickerEnv(t *testing.T) (home, cfgDir string) {
	t.Helper()
	home = t.TempDir()
	cfgDir = t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("PUBCRAFT_CONFIG_DIR", cfgDir)
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Cleanup(func() { setVault("") })
	return home, cfgDir
}

func pickerAbs(t *testing.T, p string) string {
	t.Helper()
	abs, err := filepath.Abs(p)
	if err != nil {
		t.Fatalf("filepath.Abs(%q): %v", p, err)
	}
	return filepath.Clean(abs)
}

func writePickerConfig(t *testing.T, cfgDir, workspace string) {
	t.Helper()
	data, err := json.Marshal(UserConfig{WorkspaceDir: workspace, Recents: []RecentProject{}})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cfgDir, "config.json"), data, 0o644); err != nil {
		t.Fatal(err)
	}
}

type fsPickerResponse struct {
	Path      string            `json:"path"`
	Home      string            `json:"home"`
	Parent    string            `json:"parent"`
	Workspace string            `json:"workspace"`
	QuickDirs map[string]string `json:"quick_dirs"`
	Items     []struct {
		Name string `json:"name"`
		Dir  bool   `json:"dir"`
		Size int64  `json:"size"`
	} `json:"items"`
}

func fsPickerCall(t *testing.T, rawQuery string) fsPickerResponse {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/api/fs?"+rawQuery, nil)
	rr := httptest.NewRecorder()
	apiFS(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("apiFS(%q) status %d: %s", rawQuery, rr.Code, rr.Body.String())
	}
	var res fsPickerResponse
	if err := json.Unmarshal(rr.Body.Bytes(), &res); err != nil {
		t.Fatalf("apiFS(%q) JSON non valido: %v", rawQuery, err)
	}
	return res
}

func fsPickerItem(t *testing.T, res fsPickerResponse, name string) (dir bool, size int64, ok bool) {
	t.Helper()
	for _, it := range res.Items {
		if it.Name == name {
			return it.Dir, it.Size, true
		}
	}
	return false, 0, false
}

func TestFSPickerHomeExpansionAndDefault(t *testing.T) {
	home, cfgDir := fsPickerEnv(t)
	workspace := filepath.Join(t.TempDir(), "workspace")
	if err := os.MkdirAll(workspace, 0o755); err != nil {
		t.Fatal(err)
	}
	writePickerConfig(t, cfgDir, workspace)

	sub := filepath.Join(home, "Sottocartella")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}

	resHome := fsPickerCall(t, "mode=dirs&path="+url.QueryEscape("~"))
	if resHome.Path != pickerAbs(t, home) {
		t.Fatalf("path=~: atteso %q, trovato %q", pickerAbs(t, home), resHome.Path)
	}
	if resHome.Home != home {
		t.Fatalf("home nel JSON: atteso %q, trovato %q", home, resHome.Home)
	}

	resSub := fsPickerCall(t, "mode=dirs&path="+url.QueryEscape("~/Sottocartella"))
	if resSub.Path != pickerAbs(t, sub) {
		t.Fatalf("path=~/Sottocartella: atteso %q, trovato %q", pickerAbs(t, sub), resSub.Path)
	}

	// path vuoto: il default resta il workspace configurato.
	resDefault := fsPickerCall(t, "mode=dirs")
	if resDefault.Path != pickerAbs(t, workspace) {
		t.Fatalf("path vuoto: atteso workspace %q, trovato %q", pickerAbs(t, workspace), resDefault.Path)
	}

	// path con spazi: il trim deve comunque espandere ~.
	resSpaces := fsPickerCall(t, "mode=dirs&path="+url.QueryEscape("  ~  "))
	if resSpaces.Path != pickerAbs(t, home) {
		t.Fatalf("path con spazi: atteso %q, trovato %q", pickerAbs(t, home), resSpaces.Path)
	}
}

func TestFSPickerXDGUserDirs(t *testing.T) {
	t.Run("cartelle localizzate", func(t *testing.T) {
		home, _ := fsPickerEnv(t)
		desktop := filepath.Join(home, "Scrivania")
		docs := filepath.Join(home, "Documenti")
		downloads := filepath.Join(home, "Scaricati")
		for _, d := range []string{desktop, docs, downloads} {
			if err := os.MkdirAll(d, 0o755); err != nil {
				t.Fatal(err)
			}
		}
		cfgPath := filepath.Join(home, ".config", "user-dirs.dirs")
		if err := os.MkdirAll(filepath.Dir(cfgPath), 0o755); err != nil {
			t.Fatal(err)
		}
		content := "# commento\n\nXDG_DESKTOP_DIR=\"$HOME/Scrivania\"\nXDG_DOCUMENTS_DIR=\"$HOME/Documenti\"\nXDG_DOWNLOAD_DIR=\"$HOME/Scaricati\"\n"
		if err := os.WriteFile(cfgPath, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}

		req := httptest.NewRequest(http.MethodGet, "/api/state", nil)
		rr := httptest.NewRecorder()
		apiState(rr, req)
		if rr.Code != http.StatusOK {
			t.Fatalf("apiState status %d: %s", rr.Code, rr.Body.String())
		}
		var st State
		if err := json.Unmarshal(rr.Body.Bytes(), &st); err != nil {
			t.Fatalf("apiState JSON non valido: %v", err)
		}
		if st.DesktopDir != desktop {
			t.Errorf("desktopDir: atteso %q, trovato %q", desktop, st.DesktopDir)
		}
		if st.DocsDir != docs {
			t.Errorf("docsDir: atteso %q, trovato %q", docs, st.DocsDir)
		}
		if st.DownloadsDir != downloads {
			t.Errorf("downloadsDir: atteso %q, trovato %q", downloads, st.DownloadsDir)
		}

		quick := getQuickDirs("")
		if quick["home"] != home {
			t.Errorf("quick home: atteso %q, trovato %q", home, quick["home"])
		}
		if quick["desktop"] != desktop {
			t.Errorf("quick desktop: atteso %q, trovato %q", desktop, quick["desktop"])
		}
		if quick["documents"] != docs {
			t.Errorf("quick documents: atteso %q, trovato %q", docs, quick["documents"])
		}
		if quick["downloads"] != downloads {
			t.Errorf("quick downloads: atteso %q, trovato %q", downloads, quick["downloads"])
		}

		for _, d := range []string{desktop, docs, downloads} {
			if !isSpecialUserDir(d) {
				t.Errorf("isSpecialUserDir(%q) deve essere true", d)
			}
		}

		res := fsPickerCall(t, "mode=dirs&path="+url.QueryEscape("~/Scrivania"))
		if res.Path != pickerAbs(t, desktop) {
			t.Fatalf("apiFS ~/Scrivania: atteso %q, trovato %q", pickerAbs(t, desktop), res.Path)
		}
	})

	t.Run("fallback inglese senza user-dirs.dirs", func(t *testing.T) {
		home, _ := fsPickerEnv(t)
		desktop := filepath.Join(home, "Desktop")
		docs := filepath.Join(home, "Documents")
		downloads := filepath.Join(home, "Downloads")
		for _, d := range []string{desktop, docs, downloads} {
			if err := os.MkdirAll(d, 0o755); err != nil {
				t.Fatal(err)
			}
		}

		req := httptest.NewRequest(http.MethodGet, "/api/state", nil)
		rr := httptest.NewRecorder()
		apiState(rr, req)
		if rr.Code != http.StatusOK {
			t.Fatalf("apiState status %d: %s", rr.Code, rr.Body.String())
		}
		var st State
		if err := json.Unmarshal(rr.Body.Bytes(), &st); err != nil {
			t.Fatalf("apiState JSON non valido: %v", err)
		}
		if st.DesktopDir != desktop || st.DocsDir != docs || st.DownloadsDir != downloads {
			t.Errorf("fallback apiState errato: desktop=%q docs=%q downloads=%q", st.DesktopDir, st.DocsDir, st.DownloadsDir)
		}

		quick := getQuickDirs("")
		if quick["desktop"] != desktop || quick["documents"] != docs || quick["downloads"] != downloads {
			t.Errorf("fallback getQuickDirs errato: %+v", quick)
		}

		for _, d := range []string{desktop, docs, downloads} {
			if !isSpecialUserDir(d) {
				t.Errorf("isSpecialUserDir(%q) deve essere true anche col fallback inglese", d)
			}
		}
		if isSpecialUserDir(filepath.Join(home, "Scrivania")) {
			t.Errorf("senza user-dirs.dirs, Scrivania non deve essere considerata cartella speciale")
		}

		resDocs := fsPickerCall(t, "mode=dirs&path="+url.QueryEscape("~/Documents"))
		if resDocs.Path != pickerAbs(t, docs) {
			t.Fatalf("apiFS ~/Documents: atteso %q, trovato %q", pickerAbs(t, docs), resDocs.Path)
		}
		resDefault := fsPickerCall(t, "mode=dirs")
		if resDefault.Path != pickerAbs(t, docs) {
			t.Fatalf("default senza workspace: atteso Documents %q, trovato %q", pickerAbs(t, docs), resDefault.Path)
		}
	})
}

func TestFSPickerSymlinkDirectories(t *testing.T) {
	home, _ := fsPickerEnv(t)
	base := filepath.Join(home, "base")
	realDir := filepath.Join(base, "CartellaReale")
	if err := os.MkdirAll(realDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(realDir, "dentro.txt"), []byte("contenuto"), 0o644); err != nil {
		t.Fatal(err)
	}
	targetTxt := filepath.Join(base, "bersaglio.txt")
	if err := os.WriteFile(targetTxt, []byte("testo"), 0o644); err != nil {
		t.Fatal(err)
	}
	targetBin := filepath.Join(base, "bersaglio.bin")
	if err := os.WriteFile(targetBin, []byte("binario"), 0o644); err != nil {
		t.Fatal(err)
	}
	linkDir := filepath.Join(base, "LinkCartella")
	if err := os.Symlink(realDir, linkDir); err != nil {
		t.Skipf("symlink non supportato su questo sistema: %v", err)
	}
	linkTxt := filepath.Join(base, "link.txt")
	if err := os.Symlink(targetTxt, linkTxt); err != nil {
		t.Skipf("symlink non supportato su questo sistema: %v", err)
	}
	linkBin := filepath.Join(base, "link.bin")
	if err := os.Symlink(targetBin, linkBin); err != nil {
		t.Skipf("symlink non supportato su questo sistema: %v", err)
	}
	scrivDir := filepath.Join(base, "Progetto.scriv")
	if err := os.MkdirAll(scrivDir, 0o755); err != nil {
		t.Fatal(err)
	}
	linkScriv := filepath.Join(base, "Link.scriv")
	if err := os.Symlink(scrivDir, linkScriv); err != nil {
		t.Skipf("symlink non supportato su questo sistema: %v", err)
	}

	filesRes := fsPickerCall(t, "mode=files&exts=.txt&path="+url.QueryEscape(base))
	if dir, _, ok := fsPickerItem(t, filesRes, "LinkCartella"); !ok || !dir {
		t.Fatalf("mode=files: symlink a directory deve essere presente con dir:true (ok=%v dir=%v)", ok, dir)
	}
	if dir, _, ok := fsPickerItem(t, filesRes, "link.txt"); !ok || dir {
		t.Fatalf("mode=files: symlink a file .txt deve essere presente con dir:false (ok=%v dir=%v)", ok, dir)
	}
	if _, _, ok := fsPickerItem(t, filesRes, "link.bin"); ok {
		t.Fatalf("mode=files: symlink a file .bin deve seguire il filtro estensioni")
	}

	dirsRes := fsPickerCall(t, "mode=dirs&path="+url.QueryEscape(base))
	if dir, _, ok := fsPickerItem(t, dirsRes, "LinkCartella"); !ok || !dir {
		t.Fatalf("mode=dirs: symlink a directory deve essere presente con dir:true (ok=%v dir=%v)", ok, dir)
	}
	if dir, _, ok := fsPickerItem(t, dirsRes, "link.txt"); !ok || dir {
		t.Fatalf("mode=dirs: symlink a file deve essere presente con dir:false (ok=%v dir=%v)", ok, dir)
	}

	// Le cartelle .scriv (reali o symlink a directory) in mode=files con
	// l'estensione .scriv tra quelle ammesse restano selezionabili come file,
	// mentre in mode=dirs sono directory navigabili.
	scrivFilesRes := fsPickerCall(t, "mode=files&exts=.txt,.scriv&path="+url.QueryEscape(base))
	if dir, _, ok := fsPickerItem(t, scrivFilesRes, "Progetto.scriv"); !ok || dir {
		t.Fatalf("mode=files: cartella .scriv reale deve essere dir:false (ok=%v dir=%v)", ok, dir)
	}
	if dir, _, ok := fsPickerItem(t, scrivFilesRes, "Link.scriv"); !ok || dir {
		t.Fatalf("mode=files: symlink a cartella .scriv deve essere dir:false (ok=%v dir=%v)", ok, dir)
	}
	if dir, _, ok := fsPickerItem(t, dirsRes, "Progetto.scriv"); !ok || !dir {
		t.Fatalf("mode=dirs: cartella .scriv reale deve essere dir:true (ok=%v dir=%v)", ok, dir)
	}
	if dir, _, ok := fsPickerItem(t, dirsRes, "Link.scriv"); !ok || !dir {
		t.Fatalf("mode=dirs: symlink a cartella .scriv deve essere dir:true (ok=%v dir=%v)", ok, dir)
	}

	inside := fsPickerCall(t, "mode=dirs&path="+url.QueryEscape(linkDir))
	if inside.Path != pickerAbs(t, linkDir) {
		t.Fatalf("apiFS su symlink dir: atteso %q, trovato %q", pickerAbs(t, linkDir), inside.Path)
	}
	if _, _, ok := fsPickerItem(t, inside, "dentro.txt"); !ok {
		t.Fatalf("apiFS su symlink dir: atteso il contenuto della cartella reale")
	}
}

func TestFSPickerParentIsRealParent(t *testing.T) {
	home, _ := fsPickerEnv(t)
	parentDir := filepath.Join(home, "Genitore")
	childDir := filepath.Join(parentDir, "Figlia")
	if err := os.MkdirAll(childDir, 0o755); err != nil {
		t.Fatal(err)
	}

	res := fsPickerCall(t, "mode=dirs&path="+url.QueryEscape(childDir))
	if res.Parent != pickerAbs(t, parentDir) {
		t.Fatalf("parent: atteso %q, trovato %q", pickerAbs(t, parentDir), res.Parent)
	}
	if res.Path != pickerAbs(t, childDir) {
		t.Fatalf("path: atteso %q, trovato %q", pickerAbs(t, childDir), res.Path)
	}
}

func TestFSPickerExpandHomePath(t *testing.T) {
	home, _ := fsPickerEnv(t)
	cases := []struct{ in, want string }{
		{"~", home},
		{"~/", home},
		{"~/a/b", filepath.Join(home, "a", "b")},
		{"relativo", "relativo"},
		{"/abs/path", "/abs/path"},
		{"~altro", "~altro"},
		{"", ""},
	}
	for _, c := range cases {
		if got := expandHomePath(c.in); got != c.want {
			t.Errorf("expandHomePath(%q): atteso %q, trovato %q", c.in, c.want, got)
		}
	}
}

// TestFSPickerXDGParsingEdgeCases copre le forme meno comuni di
// user-dirs.dirs: CRLF, virgolette (doppie/singole/assenti), valori con
// spazi, commenti inline, BOM, valori vuoti/relativi ignorati, file
// malformato e precedenze di XDG_CONFIG_HOME.
func TestFSPickerXDGParsingEdgeCases(t *testing.T) {
	setup := func(t *testing.T) (home string) {
		t.Helper()
		home = t.TempDir()
		t.Setenv("HOME", home)
		t.Setenv("USERPROFILE", home)
		t.Setenv("PUBCRAFT_CONFIG_DIR", t.TempDir())
		t.Cleanup(func() { setVault("") })
		return home
	}
	writeDefaultDirs := func(t *testing.T, home, content string) {
		t.Helper()
		p := filepath.Join(home, ".config", "user-dirs.dirs")
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	t.Run("CRLF, virgolette, spazi e commento inline", func(t *testing.T) {
		home := setup(t)
		t.Setenv("XDG_CONFIG_HOME", "")
		writeDefaultDirs(t, home, "# commento\r\n"+
			"XDG_DESKTOP_DIR=\"$HOME/Mia Scrivania\" # desktop\r\n"+
			"XDG_DOCUMENTS_DIR='$HOME/Documenti'\r\n"+
			"XDG_DOWNLOAD_DIR=$HOME/Scaricati\r\n")
		if got := xdgUserDir("XDG_DESKTOP_DIR", "Desktop"); got != filepath.Join(home, "Mia Scrivania") {
			t.Errorf("desktop con spazi/commento inline: %q", got)
		}
		if got := xdgUserDir("XDG_DOCUMENTS_DIR", "Documents"); got != filepath.Join(home, "Documenti") {
			t.Errorf("documents con apici singoli: %q", got)
		}
		if got := xdgUserDir("XDG_DOWNLOAD_DIR", "Downloads"); got != filepath.Join(home, "Scaricati") {
			t.Errorf("downloads senza virgolette: %q", got)
		}
	})

	t.Run("BOM, prefisso tilde, assoluto letterale e $HOME nuda", func(t *testing.T) {
		home := setup(t)
		t.Setenv("XDG_CONFIG_HOME", "")
		absDocs := filepath.Join(home, "DocsAssoluti")
		writeDefaultDirs(t, home, "\ufeffXDG_DESKTOP_DIR=\"~/DaTilde\"\n"+
			fmt.Sprintf("XDG_DOCUMENTS_DIR=\"%s\"\n", absDocs)+
			"XDG_DOWNLOAD_DIR=\"$HOME\"\n")
		if got := xdgUserDir("XDG_DESKTOP_DIR", "Desktop"); got != filepath.Join(home, "DaTilde") {
			t.Errorf("desktop ~/...: %q", got)
		}
		if got := xdgUserDir("XDG_DOCUMENTS_DIR", "Documents"); got != absDocs {
			t.Errorf("documents assoluto letterale: %q", got)
		}
		if got := xdgUserDir("XDG_DOWNLOAD_DIR", "Downloads"); got != home {
			t.Errorf("downloads $HOME nuda: %q", got)
		}
	})

	t.Run("valori vuoti o relativi ignorati con fallback inglese", func(t *testing.T) {
		home := setup(t)
		t.Setenv("XDG_CONFIG_HOME", "")
		writeDefaultDirs(t, home, "XDG_DESKTOP_DIR=\"\"\nXDG_DOCUMENTS_DIR=\"relativo/Doc\"\nXDG_DOWNLOAD_DIR='   '\n")
		if got := xdgUserDir("XDG_DESKTOP_DIR", "Desktop"); got != filepath.Join(home, "Desktop") {
			t.Errorf("desktop vuoto deve cadere sul fallback inglese: %q", got)
		}
		if got := xdgUserDir("XDG_DOCUMENTS_DIR", "Documents"); got != filepath.Join(home, "Documents") {
			t.Errorf("documents relativo deve cadere sul fallback inglese: %q", got)
		}
		if got := xdgUserDir("XDG_DOWNLOAD_DIR", "Downloads"); got != filepath.Join(home, "Downloads") {
			t.Errorf("downloads di soli spazi deve cadere sul fallback inglese: %q", got)
		}
	})

	t.Run("chiave duplicata: primo valore invalido, secondo valido", func(t *testing.T) {
		home := setup(t)
		t.Setenv("XDG_CONFIG_HOME", "")
		writeDefaultDirs(t, home, "XDG_DESKTOP_DIR=\"relativo\"\nXDG_DESKTOP_DIR=\"$HOME/Scrivania2\"\n")
		if got := xdgUserDir("XDG_DESKTOP_DIR", "Desktop"); got != filepath.Join(home, "Scrivania2") {
			t.Errorf("desktop duplicato: %q", got)
		}
	})

	t.Run("file malformato: nessun panic, fallback inglese", func(t *testing.T) {
		home := setup(t)
		t.Setenv("XDG_CONFIG_HOME", "")
		writeDefaultDirs(t, home, "\x00\xff garbage\nsenza-segnale\n=chiave-vuota\nXDG_DESKTOP_DIR=\"$HOME/MaiChiuso\n")
		for key, fb := range map[string]string{"XDG_DESKTOP_DIR": "Desktop", "XDG_DOCUMENTS_DIR": "Documents", "XDG_DOWNLOAD_DIR": "Downloads"} {
			if got := xdgUserDir(key, fb); got != filepath.Join(home, fb) {
				t.Errorf("%s su file malformato: atteso fallback %q, trovato %q", key, filepath.Join(home, fb), got)
			}
		}
	})

	t.Run("XDG_CONFIG_HOME assoluto ha precedenza su ~/.config", func(t *testing.T) {
		home := setup(t)
		writeDefaultDirs(t, home, "XDG_DESKTOP_DIR=\"$HOME/ScrivaniaHome\"\n")
		xdgHome := t.TempDir()
		if err := os.WriteFile(filepath.Join(xdgHome, "user-dirs.dirs"), []byte("XDG_DESKTOP_DIR=\"$HOME/ScrivaniaXDG\"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		t.Setenv("XDG_CONFIG_HOME", xdgHome)
		want := filepath.Join(home, "ScrivaniaXDG")
		if got := xdgUserDir("XDG_DESKTOP_DIR", "Desktop"); got != want {
			t.Errorf("desktop da XDG_CONFIG_HOME: atteso %q, trovato %q", want, got)
		}
		if err := os.MkdirAll(want, 0o755); err != nil {
			t.Fatal(err)
		}
		if got := getQuickDirs("")["desktop"]; got != want {
			t.Errorf("quick desktop da XDG_CONFIG_HOME: atteso %q, trovato %q", want, got)
		}
	})

	t.Run("XDG_CONFIG_HOME relativo ignorato, vale ~/.config", func(t *testing.T) {
		home := setup(t)
		writeDefaultDirs(t, home, "XDG_DESKTOP_DIR=\"$HOME/Scrivania\"\n")
		t.Setenv("XDG_CONFIG_HOME", "relativo/non-usare")
		if got := xdgUserDir("XDG_DESKTOP_DIR", "Desktop"); got != filepath.Join(home, "Scrivania") {
			t.Errorf("desktop con XDG_CONFIG_HOME relativo: %q", got)
		}
	})
}
