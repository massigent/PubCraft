# PubCraft 1.0.0-beta.1 — first beta: file picker fixes and Fedora RPM

**Status: official beta release.** This is the first 1.0.0 beta: a step from the alpha prototype toward a more stable version, but **not the final 1.0.0 release**. Keep backups and review every import/export. Downloads are published as assets on the [beta.1 release page](https://github.com/massigent/PubCraft/releases/tag/v1.0.0-beta.1). The previous published version remains available as a fallback: [alpha.8](https://github.com/massigent/PubCraft/releases/tag/v1.0.0-alpha.8).

## What's changed since 1.0.0-alpha.8

### File and folder picker fixes

- **Home and `~`:** the picker understands `~` paths and the Home quick button reliably opens the real user home.
- **Localized XDG folders:** Desktop, Documents and Downloads are resolved from the XDG user directories (for example Scrivi/Scrivania, Documenti, Scaricati on localized Linux desktops), not only from the English folder names.
- **Filter reset:** navigating to another folder clears the filter so files are no longer hidden by a previous search.
- **Real parent for Up:** the Up button goes to the actual parent directory reported by the backend instead of recomputing a path.
- **Symlink directories:** symlinked folders can be browsed normally.
- **Enter in the filter:** pressing Enter in the filter field opens the only matching folder or selects the only matching file (in file mode).

### New Fedora package

A new **Fedora x86_64 RPM** package is part of the official release assets. Install it with:

```sh
sudo dnf install ./PubCraft-1.0.0-beta.1-fedora-x86_64.rpm
```

The RPM installs `pubcraft` and `pubcraftgui` in `/usr/bin`, fonts and licenses under `/usr/share`, and the desktop entry and 256×256 icon. It is built and install-tested natively in the Fedora 41 CI container.

## Downloads

| Platform | Downloads |
| --- | --- |
| **macOS Universal (Intel + Apple Silicon)** | [PubCraft.app ZIP](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.1/PubCraft-1.0.0-beta.1-macos-universal.app.zip) · [DMG app](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.1/PubCraft-1.0.0-beta.1.dmg) · [PKG installer](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.1/PubCraft-1.0.0-beta.1.pkg) · [Portable tools](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.1/PubCraft-1.0.0-beta.1-macos.tar.gz) |
| Windows x64 | [Installer](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.1/PubCraft-Setup-1.0.0-beta.1.exe) · [Portable ZIP](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.1/PubCraft-1.0.0-beta.1-windows-x64.zip) |
| Linux x64 | [AppImage](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.1/PubCraft-1.0.0-beta.1-x86_64.AppImage) · [Debian/Ubuntu](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.1/PubCraft-1.0.0-beta.1-linux-amd64.deb) · [Fedora (.rpm)](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.1/PubCraft-1.0.0-beta.1-fedora-x86_64.rpm) · [Portable archive](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.1/PubCraft-1.0.0-beta.1-linux-x64.tar.gz) |

[SHA-256 checksums](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.1/checksums-sha256.txt).

## Validation performed

- Local preparation checks: `python3 scripts/check_release_version.py`, `make check` (C core, CLI tests, uncached Go `-race` tests and release guards), `go -C src/pubcraftgui vet ./...`, JavaScript syntax checks, portable archive and DEB verification with extracted-binary smoke tests.
- Native Linux (including the Fedora RPM build, installation, verification and clean removal), Windows and Universal macOS builds and tests run in the release-build workflow.

## Honest status / limits

- Beta software, not the final 1.0.0 release. No claim of distributor (KDP/IngramSpark) compliance or perfect conversion of every manuscript.
- macOS builds are ad-hoc signed: they are **not** Developer ID signed and **not** notarized by Apple. The PKG installer and Windows installer are unsigned unless the owner supplies signing credentials. On first launch macOS may show a security warning; see the README for the quarantine-removal command.
- The Fedora package targets x86_64. Linux ARM packages are not included.

---

## Italiano

# PubCraft 1.0.0-beta.1 — prima beta: correzioni del selettore file e RPM Fedora

**Stato: release beta ufficiale.** Questa è la prima beta della 1.0.0: un passaggio dal prototipo alfa verso una versione più stabile, ma **non la versione definitiva 1.0.0**. Conserva backup e controlla ogni importazione/esportazione. I download sono pubblicati come asset della [pagina release beta 1](https://github.com/massigent/PubCraft/releases/tag/v1.0.0-beta.1). La versione precedente resta disponibile come ripiego: [alfa 8](https://github.com/massigent/PubCraft/releases/tag/v1.0.0-alpha.8).

## Cosa cambia dalla 1.0.0-alpha.8

### Correzioni del selettore di file e cartelle

- **Home e `~`:** il selettore interpreta i percorsi con `~` e il pulsante Home apre in modo affidabile la vera cartella home dell'utente.
- **Cartelle XDG localizzate:** Scrivania, Documenti e Scaricati vengono risolti dalle cartelle utente XDG (per esempio Scrivania, Documenti, Scaricati sulle interfacce Linux localizzate), non solo dai nomi inglesi.
- **Filtro azzerato:** navigando in un'altra cartella il filtro viene svuotato, così i file non restano nascosti da una ricerca precedente.
- **Genitore reale per Su:** il pulsante Su va alla vera cartella genitore riportata dal backend invece di ricalcolare il percorso.
- **Cartelle symlink:** le cartelle collegate simbolicamente si possono navigare normalmente.
- **Invio nel filtro:** premendo Invio nel campo filtro si apre l'unica cartella corrispondente o si seleziona l'unico file corrispondente (in modalità file).

### Nuovo pacchetto Fedora

Un nuovo pacchetto **Fedora x86_64 RPM** fa parte degli asset ufficiali. Si installa con:

```sh
sudo dnf install ./PubCraft-1.0.0-beta.1-fedora-x86_64.rpm
```

L'RPM installa `pubcraft` e `pubcraftgui` in `/usr/bin`, font e licenze sotto `/usr/share`, la voce desktop e l'icona 256×256. Viene costruito e testato con installazione reale nel container CI Fedora 41.

## Download

| Sistema | Download |
| --- | --- |
| **macOS Universal (Intel + Apple Silicon)** | [ZIP di PubCraft.app](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.1/PubCraft-1.0.0-beta.1-macos-universal.app.zip) · [App DMG](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.1/PubCraft-1.0.0-beta.1.dmg) · [Installer PKG](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.1/PubCraft-1.0.0-beta.1.pkg) · [Strumenti portatili](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.1/PubCraft-1.0.0-beta.1-macos.tar.gz) |
| Windows x64 | [Installer](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.1/PubCraft-Setup-1.0.0-beta.1.exe) · [ZIP portatile](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.1/PubCraft-1.0.0-beta.1-windows-x64.zip) |
| Linux x64 | [AppImage](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.1/PubCraft-1.0.0-beta.1-x86_64.AppImage) · [Debian/Ubuntu](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.1/PubCraft-1.0.0-beta.1-linux-amd64.deb) · [Fedora (.rpm)](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.1/PubCraft-1.0.0-beta.1-fedora-x86_64.rpm) · [Archivio portatile](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.1/PubCraft-1.0.0-beta.1-linux-x64.tar.gz) |

[Checksum SHA-256](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.1/checksums-sha256.txt).

## Validazione eseguita

- Controlli locali di preparazione: `python3 scripts/check_release_version.py`, `make check` (core C, test CLI, test Go `-race` senza cache e guardie di release), `go -C src/pubcraftgui vet ./...`, controllo sintassi JavaScript, verifica dell'archivio portatile e del DEB con smoke test sui binari estratti.
- Le build e i test nativi Linux (inclusi costruzione RPM Fedora, installazione, verifica e rimozione pulita), Windows e macOS Universal vengono eseguiti dal workflow di release.

## Stato onesto / limiti

- Software beta, non la versione definitiva 1.0.0. Nessuna pretesa di conformità a distributori (KDP/IngramSpark) o conversione perfetta di ogni manoscritto.
- Le build macOS hanno firma ad-hoc: **non** sono firmate Developer ID e **non** sono notarizzate da Apple. L'installer PKG e l'installer Windows non sono firmati da un editore verificato salvo credenziali fornite dal proprietario. Al primo avvio macOS può mostrare un avviso di sicurezza; vedi il README per il comando di rimozione della quarantena.
- Il pacchetto Fedora è per x86_64. Non sono inclusi pacchetti Linux ARM.
