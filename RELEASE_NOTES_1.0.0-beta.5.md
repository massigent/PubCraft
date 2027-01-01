# PubCraft 1.0.0-beta.5 — Linux preview links and safer close handling

**Status: beta release, not the final 1.0.0.** Keep backups and keep a separate copy of your book. The previous release remains available as a fallback: [beta.4](https://github.com/massigent/PubCraft/releases/tag/v1.0.0-beta.4).

## What's new since beta.4

### Internal refactoring

- The Go GUI `main.go`, shared editor `app.js`, and C CLI `pubcraft.c` have been split into focused source files. This is an internal organization change with no intended behaviour change.

### Linux native window

- Preview links with `target="_blank"` now open from the native Linux window while keeping the preview iframe sandboxed.
- If the web process stops while another tab still reports unsaved drafts, the native window no longer closes without confirmation. This allows the other tab to save or the user to explicitly confirm closing.

Windows continues to use the browser. The macOS app remains ad-hoc signed and is not notarized by Apple; the macOS manual GUI checklist has not been completed for beta.5. Validation is recorded separately and checks not yet run are marked **PENDING**.

## Downloads

| Platform | Download |
| --- | --- |
| **macOS Universal (Intel + Apple Silicon)** | [PubCraft.app ZIP](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.5/PubCraft-1.0.0-beta.5-macos-universal.app.zip) · [DMG app](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.5/PubCraft-1.0.0-beta.5.dmg) · [PKG installer](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.5/PubCraft-1.0.0-beta.5.pkg) · [Portable tools](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.5/PubCraft-1.0.0-beta.5-macos.tar.gz) |
| Windows x64 | [Installer](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.5/PubCraft-Setup-1.0.0-beta.5.exe) · [Portable ZIP](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.5/PubCraft-1.0.0-beta.5-windows-x64.zip) |
| Linux x64 | [AppImage](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.5/PubCraft-1.0.0-beta.5-x86_64.AppImage) · [Debian/Ubuntu](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.5/PubCraft-1.0.0-beta.5-linux-amd64.deb) · [Fedora (.rpm)](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.5/PubCraft-1.0.0-beta.5-fedora-x86_64.rpm) · [Portable archive](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.5/PubCraft-1.0.0-beta.5-linux-x64.tar.gz) |

[SHA-256 checksums](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.5/checksums-sha256.txt).

## Known limitations

- The automated native Linux window test crashed once (Go runtime `unknown caller pc`) in a beta.5 CI run and did not reproduce in 125 local runs; the cause is not established. The native window code is unchanged from beta.4. If the app closes unexpectedly, please report it.
- Windows uses the browser; it does not provide the native Linux window.
- The macOS manual GUI checklist has not been completed for beta.5.
- macOS builds are ad-hoc signed, not Developer ID signed or notarized by Apple. PKG and Windows installers are unsigned unless separately signed.
- Other product limitations from earlier releases remain; see the [beta.4 notes](RELEASE_NOTES_1.0.0-beta.4.md) and [changelog](CHANGELOG.md).

---

# PubCraft 1.0.0-beta.5 — link di anteprima Linux e chiusura più sicura

**Stato: release beta, non la 1.0.0 definitiva.** Conserva backup e tieni una copia separata del libro. La versione precedente resta disponibile come ripiego: [beta 4](https://github.com/massigent/PubCraft/releases/tag/v1.0.0-beta.4).

## Novità dalla beta 4

### Refactoring interno

- Il `main.go` della GUI Go, l'`app.js` condiviso dell'editor e il `pubcraft.c` della CLI C sono stati suddivisi in file più mirati. È una riorganizzazione interna senza cambiamenti di comportamento intenzionali.

### Finestra nativa Linux

- I link di anteprima con `target="_blank"` ora si aprono dalla finestra nativa Linux mantenendo confinato l'iframe di anteprima.
- Se il processo web si arresta mentre un'altra scheda segnala bozze non salvate, la finestra nativa non si chiude più senza conferma. L'altra scheda può così salvare oppure l'utente può confermare esplicitamente la chiusura.

Windows continua a usare il browser. L'app macOS ha una firma ad-hoc e non è notarizzata da Apple; la checklist manuale della GUI macOS non è stata completata per la beta 5. La validazione è documentata separatamente e i controlli non ancora eseguiti sono indicati come **PENDING**.

## Download

| Sistema | Download |
| --- | --- |
| **macOS Universal (Intel + Apple Silicon)** | [ZIP di PubCraft.app](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.5/PubCraft-1.0.0-beta.5-macos-universal.app.zip) · [App DMG](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.5/PubCraft-1.0.0-beta.5.dmg) · [Installer PKG](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.5/PubCraft-1.0.0-beta.5.pkg) · [Strumenti portatili](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.5/PubCraft-1.0.0-beta.5-macos.tar.gz) |
| Windows x64 | [Installer](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.5/PubCraft-Setup-1.0.0-beta.5.exe) · [ZIP portatile](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.5/PubCraft-1.0.0-beta.5-windows-x64.zip) |
| Linux x64 | [AppImage](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.5/PubCraft-1.0.0-beta.5-x86_64.AppImage) · [Debian/Ubuntu](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.5/PubCraft-1.0.0-beta.5-linux-amd64.deb) · [Fedora (.rpm)](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.5/PubCraft-1.0.0-beta.5-fedora-x86_64.rpm) · [Archivio portatile](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.5/PubCraft-1.0.0-beta.5-linux-x64.tar.gz) |

[Checksum SHA-256](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.5/checksums-sha256.txt).

## Limiti noti

- Il test automatico della finestra nativa Linux è andato in crash una volta (runtime Go, `unknown caller pc`) in un run CI della beta 5 e non si è riprodotto in 125 esecuzioni locali; la causa non è accertata. Il codice della finestra nativa è invariato dalla beta 4. Se l'app si chiude all'improvviso, segnalalo.
- Windows usa il browser; non dispone della finestra nativa Linux.
- La checklist manuale della GUI macOS non è stata completata per la beta 5.
- Le build macOS hanno firma ad-hoc, non Developer ID e non notarizzazione Apple. PKG e installer Windows sono non firmati se non firmati separatamente.
- Restano valide le altre limitazioni di prodotto delle release precedenti; vedi le [note beta 4](RELEASE_NOTES_1.0.0-beta.4.md) e il [changelog](CHANGELOG.md).
