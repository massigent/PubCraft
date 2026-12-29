# PubCraft 1.0.0-beta.3 — native macOS app window

**Status: beta release, not the final 1.0.0.** Keep backups and review every import/export. The previous version remains available as a fallback: [beta.2](https://github.com/massigent/PubCraft/releases/tag/v1.0.0-beta.2).

## What's new since beta.2

### macOS app

- `PubCraft.app` now opens its editor in a native AppKit window containing the existing editor, rather than launching a browser window.
- The app provides normal Dock/menu-bar presence, app menus and standard keyboard commands, and routes project-open requests to the resident editor.
- Secondary editor views, downloads, external links, and startup or save/close failures are handled by the native app window.
- The GUI child is tied to the launcher lifetime and is expected to stop cleanly when the app exits.
- Universal 2 architecture and macOS 13 minimum-version checks remain mandatory for every shipped executable and package.

Automated Universal 2 builds, native launches on Intel and Apple Silicon CI runners, package checks and launcher lifecycle smokes run for this release. The full manual Mac GUI checklist is not replaced by an automated editor-load marker.

### Other platforms

The Linux and Windows application workflows are unchanged by the native macOS window. They still require their normal CI build, package, and test jobs for this release.

## Downloads

| Platform | Download |
| --- | --- |
| **macOS Universal (Intel + Apple Silicon)** | [PubCraft.app ZIP](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.3/PubCraft-1.0.0-beta.3-macos-universal.app.zip) · [DMG app](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.3/PubCraft-1.0.0-beta.3.dmg) · [PKG installer](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.3/PubCraft-1.0.0-beta.3.pkg) · [Portable tools](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.3/PubCraft-1.0.0-beta.3-macos.tar.gz) |
| Windows x64 | [Installer](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.3/PubCraft-Setup-1.0.0-beta.3.exe) · [Portable ZIP](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.3/PubCraft-1.0.0-beta.3-windows-x64.zip) |
| Linux x64 | [AppImage](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.3/PubCraft-1.0.0-beta.3-x86_64.AppImage) · [Debian/Ubuntu](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.3/PubCraft-1.0.0-beta.3-linux-amd64.deb) · [Fedora (.rpm)](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.3/PubCraft-1.0.0-beta.3-fedora-x86_64.rpm) · [Portable archive](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.3/PubCraft-1.0.0-beta.3-linux-x64.tar.gz) |

[SHA-256 checksums](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.3/checksums-sha256.txt).

## Known limitations

- Footnotes (`[^1]`) are not supported yet and print as written.
- An image inside bold or italic text stays as text.
- Manuscript import does not copy images whose path contains parentheses.
- macOS builds are ad-hoc signed, not Developer ID signed or notarized by Apple. PKG and Windows installers are unsigned unless separately signed.
- Linux ARM packages are not included.

---

# PubCraft 1.0.0-beta.3 — finestra macOS nativa

**Stato: release beta, non la 1.0.0 definitiva.** Conserva backup e controlla ogni importazione/esportazione. La versione precedente resta disponibile come ripiego: [beta 2](https://github.com/massigent/PubCraft/releases/tag/v1.0.0-beta.2).

## Novità dalla beta 2

### App macOS

- `PubCraft.app` apre ora l'editor in una finestra nativa AppKit che contiene l'editor esistente, invece di avviare una finestra del browser.
- L'app compare normalmente nel Dock e nella barra dei menu, offre i menu dell'app e le scorciatoie standard e invia le richieste di apertura progetto all'editor già avviato.
- Viste secondarie dell'editor, download, link esterni e problemi di avvio o salvataggio/chiusura sono gestiti dalla finestra nativa.
- Il processo GUI figlio è legato alla durata del launcher e dovrebbe terminare correttamente quando si chiude l'app.
- I controlli Universal 2 e il requisito minimo macOS 13 restano obbligatori per ogni eseguibile e pacchetto distribuito.

Per questa release vengono eseguite build Universal 2 automatiche, avvii nativi su runner CI Intel e Apple Silicon, controlli dei pacchetti e smoke sul ciclo di vita del launcher. Il marcatore automatico di caricamento dell'editor non sostituisce la checklist manuale completa della GUI Mac.

### Altre piattaforme

I flussi applicativi Linux e Windows non cambiano con la finestra macOS nativa. Per questa release restano necessari i normali job CI di compilazione, pacchettizzazione e test.

## Download

| Sistema | Download |
| --- | --- |
| **macOS Universal (Intel + Apple Silicon)** | [ZIP di PubCraft.app](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.3/PubCraft-1.0.0-beta.3-macos-universal.app.zip) · [App DMG](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.3/PubCraft-1.0.0-beta.3.dmg) · [Installer PKG](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.3/PubCraft-1.0.0-beta.3.pkg) · [Strumenti portatili](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.3/PubCraft-1.0.0-beta.3-macos.tar.gz) |
| Windows x64 | [Installer](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.3/PubCraft-Setup-1.0.0-beta.3.exe) · [ZIP portatile](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.3/PubCraft-1.0.0-beta.3-windows-x64.zip) |
| Linux x64 | [AppImage](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.3/PubCraft-1.0.0-beta.3-x86_64.AppImage) · [Debian/Ubuntu](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.3/PubCraft-1.0.0-beta.3-linux-amd64.deb) · [Fedora (.rpm)](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.3/PubCraft-1.0.0-beta.3-fedora-x86_64.rpm) · [Archivio portatile](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.3/PubCraft-1.0.0-beta.3-linux-x64.tar.gz) |

[Checksum SHA-256](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.3/checksums-sha256.txt).

## Limiti noti

- Le note a piè di pagina (`[^1]`) non sono ancora supportate e vengono stampate come sono scritte.
- Un'immagine dentro grassetto o corsivo resta testo.
- L'importazione di manoscritti non copia le immagini con parentesi nel percorso.
- Le build macOS hanno firma ad-hoc, non Developer ID e non notarizzazione Apple. PKG e installer Windows sono non firmati se non firmati separatamente.
- Non sono inclusi pacchetti Linux ARM.
