# PubCraft 1.0.0-beta.4 — native Linux app window

**Status: beta release candidate, not the final 1.0.0.** Keep backups and keep a separate copy of your book. The download links below point to tag `v1.0.0-beta.4` and will work once the release is published. The previous release remains available as a fallback: [beta.3](https://github.com/massigent/PubCraft/releases/tag/v1.0.0-beta.3).

## What's new since beta.3

### Linux app

- The Linux GUI now opens the editor in a native **GTK 3 + WebKitGTK** window instead of launching a browser window.
- The native window starts hidden and becomes interactive only after the editor reports ready; startup errors, an unresponsive renderer or a missing display/GTK/WebKit runtime fall back to the system browser on the same local server.
- Navigation is confined to the local editor origin. External links use the system browser, page-initiated WebKit downloads are cancelled, and the publication-preview download opens through the system browser.
- Closing with unsaved drafts asks for confirmation, defaulting to keeping the window open; a crashed renderer can still close.
- Linux builds with the `webview` tag enable the window; the DEB/RPM packages declare GTK 3/WebKitGTK runtime dependencies, while the portable archive and AppImage use a compatible host runtime.

The Linux native window has been exercised with synthetic automated tests under **Xvfb only**. It has not been verified on a physical Linux desktop (X11 or Wayland/GTK 4) or in the distributed DEB/RPM/AppImage packages. Treat it as beta software: save your work and keep a separate copy of the book.

### Other platforms

- **Windows:** the native window remains disabled; Windows builds still open the editor in the browser.
- **macOS:** unchanged from beta.3, including the native AppKit/WKWebView app window, Universal 2 binaries and macOS 13 minimum.

Linux, Fedora, Windows and Universal macOS packages still require their normal CI build, package and test jobs for this release.

## Downloads

| Platform | Download |
| --- | --- |
| **macOS Universal (Intel + Apple Silicon)** | [PubCraft.app ZIP](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.4/PubCraft-1.0.0-beta.4-macos-universal.app.zip) · [DMG app](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.4/PubCraft-1.0.0-beta.4.dmg) · [PKG installer](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.4/PubCraft-1.0.0-beta.4.pkg) · [Portable tools](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.4/PubCraft-1.0.0-beta.4-macos.tar.gz) |
| Windows x64 | [Installer](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.4/PubCraft-Setup-1.0.0-beta.4.exe) · [Portable ZIP](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.4/PubCraft-1.0.0-beta.4-windows-x64.zip) |
| Linux x64 | [AppImage](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.4/PubCraft-1.0.0-beta.4-x86_64.AppImage) · [Debian/Ubuntu](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.4/PubCraft-1.0.0-beta.4-linux-amd64.deb) · [Fedora (.rpm)](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.4/PubCraft-1.0.0-beta.4-fedora-x86_64.rpm) · [Portable archive](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.4/PubCraft-1.0.0-beta.4-linux-x64.tar.gz) |

[SHA-256 checksums](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.4/checksums-sha256.txt).

## Known limitations

- The Linux native window is new beta code, tested under Xvfb only and not yet on a physical X11/Wayland desktop or in installed packages. It requires a compatible GTK/WebKit runtime; without one it falls back to the browser.
- In the native Linux window, links inside the sandboxed preview iframe still do not open: the preview stays sandboxed without script execution (`allow-same-origin` only), and the sandbox was not relaxed for this beta.
- Footnotes (`[^1]`) are not supported yet and print as written.
- An image inside bold or italic text stays as text.
- Manuscript import does not copy images whose path contains parentheses.
- macOS builds are ad-hoc signed, not Developer ID signed or notarized by Apple. PKG and Windows installers are unsigned unless separately signed.
- Linux ARM packages are not included.

---

# PubCraft 1.0.0-beta.4 — finestra nativa Linux

**Stato: release candidata beta, non la 1.0.0 definitiva.** Conserva backup e tieni una copia separata del libro. I link di download qui sotto puntano al tag `v1.0.0-beta.4` e saranno attivi dopo la pubblicazione della release. La versione precedente resta disponibile come ripiego: [beta 3](https://github.com/massigent/PubCraft/releases/tag/v1.0.0-beta.3).

## Novità dalla beta 3

### App Linux

- La GUI Linux apre ora l'editor in una finestra nativa **GTK 3 + WebKitGTK** invece di avviare una finestra del browser.
- La finestra nativa parte nascosta e diventa interattiva solo dopo il segnale di editor pronto; errori di avvio, un renderer bloccato o l'assenza di display/GTK/WebKit fanno ricadere sul browser di sistema sullo stesso server locale.
- La navigazione è confinata all'origine locale dell'editor. I link esterni usano il browser di sistema, i download WebKit avviati dalla pagina vengono annullati e il download dell'anteprima di pubblicazione si apre tramite il browser di sistema.
- La chiusura con bozze non salvate chiede conferma, proponendo per impostazione predefinita di tenere aperta la finestra; un renderer terminato può comunque chiudere.
- Le build Linux con il tag `webview` abilitano la finestra; i pacchetti DEB/RPM dichiarano le dipendenze runtime GTK 3/WebKitGTK, mentre l'archivio portatile e l'AppImage usano il runtime compatibile dell'host.

La finestra nativa Linux è stata provata con test automatici sintetici **solo sotto Xvfb**. Non è ancora stata verificata su un desktop Linux reale (X11 o Wayland/GTK 4) né nei pacchetti distribuiti DEB/RPM/AppImage. Trattala come software beta: salva il lavoro e tieni una copia separata del libro.

### Altre piattaforme

- **Windows:** la finestra nativa resta disabilitata; le build Windows continuano ad aprire l'editor nel browser.
- **macOS:** invariato rispetto alla beta 3, inclusi la finestra nativa AppKit/WKWebView, i binari Universal 2 e il minimo macOS 13.

Per questa release restano necessari i normali job CI di compilazione, pacchettizzazione e test per Linux, Fedora, Windows e macOS Universal.

## Download

| Sistema | Download |
| --- | --- |
| **macOS Universal (Intel + Apple Silicon)** | [ZIP di PubCraft.app](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.4/PubCraft-1.0.0-beta.4-macos-universal.app.zip) · [App DMG](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.4/PubCraft-1.0.0-beta.4.dmg) · [Installer PKG](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.4/PubCraft-1.0.0-beta.4.pkg) · [Strumenti portatili](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.4/PubCraft-1.0.0-beta.4-macos.tar.gz) |
| Windows x64 | [Installer](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.4/PubCraft-Setup-1.0.0-beta.4.exe) · [ZIP portatile](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.4/PubCraft-1.0.0-beta.4-windows-x64.zip) |
| Linux x64 | [AppImage](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.4/PubCraft-1.0.0-beta.4-x86_64.AppImage) · [Debian/Ubuntu](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.4/PubCraft-1.0.0-beta.4-linux-amd64.deb) · [Fedora (.rpm)](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.4/PubCraft-1.0.0-beta.4-fedora-x86_64.rpm) · [Archivio portatile](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.4/PubCraft-1.0.0-beta.4-linux-x64.tar.gz) |

[Checksum SHA-256](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.4/checksums-sha256.txt).

## Limiti noti

- La finestra nativa Linux è nuovo codice beta, provato solo sotto Xvfb e non ancora su un desktop fisico X11/Wayland o nei pacchetti installati. Richiede un runtime GTK/WebKit compatibile; senza di esso ricade sul browser.
- Nella finestra nativa Linux i link dentro l'iframe di anteprima confinato non si aprono ancora: l'anteprima resta in sandbox senza esecuzione di script (solo `allow-same-origin`) e la sandbox non è stata allentata per questa beta.
- Le note a piè di pagina (`[^1]`) non sono ancora supportate e vengono stampate come sono scritte.
- Un'immagine dentro grassetto o corsivo resta testo.
- L'importazione di manoscritti non copia le immagini con parentesi nel percorso.
- Le build macOS hanno firma ad-hoc, non Developer ID e non notarizzazione Apple. PKG e installer Windows sono non firmati se non firmati separatamente.
- Non sono inclusi pacchetti Linux ARM.
