# PubCraft 1.0.0-beta.2 — protects your text: chapter types, images, EPUB and page numbers

**Status: beta release, not the final 1.0.0.** Keep backups and review every import/export. The previous version remains available as a fallback: [beta.1](https://github.com/massigent/PubCraft/releases/tag/v1.0.0-beta.1).

## Please check before updating an existing book

- **If you write `book.yaml` by hand without `type:`**, a long title such as “Dedica in memoria di…” or “Epigrafe di apertura” is now an ordinary chapter: add `type: dedication` or `type: epigraph`. Books saved by the app already record it.
- **Look at the `type:` lines in `book.yaml`.** Earlier versions may have saved a wrong type (for example `dedication` on an ordinary chapter). This update does not rewrite a type that is already there.
- **Page numbers change** for books that use both `frontmatternumbers: roman` and `chapterstart: right`. Check any index or cross-reference typed by hand.
- Asterisks and backslashes may render differently from beta.1: preview the book once.

## What's changed since 1.0.0-beta.1

### Your text and files

- **Chapter titles no longer change the chapter type by accident.** A title such as “Una vita dedicata al mare” was taken for a dedication and disappeared from the printed book. The type is now inferred only from the section name, as a whole title or file name or at its start, and `book.yaml` always records it.
- **Images in the middle of a line are exported**, and text on the same line as an image is no longer lost.
- **A failed EPUB export keeps the previous EPUB.** The new file replaces the old one only on success.
- **Your own chapter keys** in `book.yaml` (for example `pov:`) survive saving.
- Chapter titles and types read from a chapter's front matter are the same in the app and in the command line, and image captions containing brackets no longer drop the picture.
- Image files with `#` or spaces in their name display correctly.
- Fixed a crash when importing a Vellum book that contains images.
- Titles that begin with a section name (“Dedica a…”, “Prefazione…”) are recognised as that section.
- A damaged `.vellum` file no longer crashes PubCraft.

### Markdown

- **Bold and italic now follow the CommonMark standard**, including nested and adjacent cases such as `*a **b***`.
- Backslash escapes work (`\*` prints an asterisk); asterisks surrounded by spaces (`2 * 3 * 4`) stay literal instead of becoming italics.
- Image paths may contain parentheses or `..` inside a file name, and may be followed by a title.

### Print, EPUB and tools

- With `frontmatternumbers: roman` and `chapterstart: right`, blank pages inside the body now count (without printing a number), so right-hand pages keep odd numbers.
- `chapterstart: right` also works when page numbers are turned off in the table of contents.
- No empty author element in the EPUB when the author is blank.
- MCP: corrected the export tool schema; no more replies to notifications.

## Downloads

| Platform | Download |
| --- | --- |
| **macOS Universal (Intel + Apple Silicon)** | [PubCraft.app ZIP](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.2/PubCraft-1.0.0-beta.2-macos-universal.app.zip) · [DMG app](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.2/PubCraft-1.0.0-beta.2.dmg) · [PKG installer](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.2/PubCraft-1.0.0-beta.2.pkg) · [Portable tools](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.2/PubCraft-1.0.0-beta.2-macos.tar.gz) |
| Windows x64 | [Installer](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.2/PubCraft-Setup-1.0.0-beta.2.exe) · [Portable ZIP](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.2/PubCraft-1.0.0-beta.2-windows-x64.zip) |
| Linux x64 | [AppImage](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.2/PubCraft-1.0.0-beta.2-x86_64.AppImage) · [Debian/Ubuntu](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.2/PubCraft-1.0.0-beta.2-linux-amd64.deb) · [Fedora (.rpm)](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.2/PubCraft-1.0.0-beta.2-fedora-x86_64.rpm) · [Portable archive](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.2/PubCraft-1.0.0-beta.2-linux-x64.tar.gz) |

[SHA-256 checksums](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.2/checksums-sha256.txt).

## Known limits

- Footnotes (`[^1]`) are not supported yet and print as written.
- An image inside bold or italic text stays as text.
- Manuscript import does not copy images whose path contains parentheses.
- macOS builds are ad-hoc signed: **not** Developer ID signed or notarized by Apple. The PKG and Windows installers are unsigned. See the README for the first-launch warning.
- Linux ARM packages are not included.

---

## Italiano

# PubCraft 1.0.0-beta.2 — protegge il tuo testo: tipi di capitolo, immagini, EPUB e numeri di pagina

**Stato: release beta, non la 1.0.0 definitiva.** Conserva backup e controlla ogni importazione ed esportazione. La versione precedente resta disponibile come ripiego: [beta 1](https://github.com/massigent/PubCraft/releases/tag/v1.0.0-beta.1).

## Da controllare prima di aggiornare un libro esistente

- **Se scrivi `book.yaml` a mano senza `type:`**, un titolo lungo come «Dedica in memoria di…» o «Epigrafe di apertura» ora è un capitolo normale: aggiungi `type: dedication` o `type: epigraph`. I libri salvati dall'app lo registrano già.
- **Guarda le righe `type:` in `book.yaml`.** Le versioni precedenti possono aver salvato un tipo sbagliato (per esempio `dedication` su un capitolo normale). Questo aggiornamento non riscrive un tipo già presente.
- **I numeri di pagina cambiano** nei libri che usano insieme `frontmatternumbers: roman` e `chapterstart: right`. Ricontrolla indici analitici e rimandi scritti a mano.
- Asterischi e barre rovesciate possono apparire diversi rispetto alla beta 1: rivedi l'anteprima una volta.

## Cosa cambia dalla 1.0.0-beta.1

### Testo e file

- **Un titolo non cambia più per sbaglio il tipo di capitolo.** Un titolo come «Una vita dedicata al mare» veniva preso per una dedica e spariva dal libro stampato. Ora il tipo si deduce solo dal nome della sezione, come titolo o nome file intero o all'inizio, e `book.yaml` lo registra sempre.
- **Le immagini a metà riga vengono esportate**, e il testo sulla stessa riga di un'immagine non si perde più.
- **Un'esportazione EPUB fallita conserva l'EPUB precedente.** Il nuovo file sostituisce il vecchio solo se tutto va a buon fine.
- **Le chiavi personali dei capitoli** in `book.yaml` (per esempio `pov:`) restano dopo il salvataggio.
- Titoli e tipi letti dal frontmatter di un capitolo sono gli stessi nell'app e da riga di comando, e le didascalie con parentesi quadre non fanno più sparire l'immagine.
- Le immagini con `#` o spazi nel nome del file si vedono correttamente.
- Corretto un arresto improvviso nell'importazione di un libro Vellum con immagini.
- I titoli che iniziano con il nome di una sezione («Dedica a…», «Prefazione…») vengono riconosciuti come quella sezione.
- Un file `.vellum` danneggiato non fa più chiudere PubCraft.

### Markdown

- **Grassetto e corsivo ora seguono lo standard CommonMark**, anche nei casi annidati o adiacenti come `*a **b***`.
- L'escape con la barra rovesciata funziona (`\*` stampa un asterisco); gli asterischi tra spazi (`2 * 3 * 4`) restano tali invece di diventare corsivo.
- I percorsi delle immagini possono contenere parentesi o `..` nel nome del file, ed essere seguiti da un titolo.

### Stampa, EPUB e strumenti

- Con `frontmatternumbers: roman` e `chapterstart: right` le pagine bianche del corpo ora contano (senza stampare il numero), così le pagine destre restano dispari.
- `chapterstart: right` funziona anche con i numeri di pagina disattivati nell'indice.
- Nessun elemento autore vuoto nell'EPUB se l'autore è vuoto.
- MCP: corretto lo schema dello strumento di esportazione; niente più risposte alle notifiche.

## Download

| Sistema | Download |
| --- | --- |
| **macOS Universal (Intel + Apple Silicon)** | [ZIP di PubCraft.app](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.2/PubCraft-1.0.0-beta.2-macos-universal.app.zip) · [App DMG](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.2/PubCraft-1.0.0-beta.2.dmg) · [Installer PKG](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.2/PubCraft-1.0.0-beta.2.pkg) · [Strumenti portatili](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.2/PubCraft-1.0.0-beta.2-macos.tar.gz) |
| Windows x64 | [Installer](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.2/PubCraft-Setup-1.0.0-beta.2.exe) · [ZIP portatile](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.2/PubCraft-1.0.0-beta.2-windows-x64.zip) |
| Linux x64 | [AppImage](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.2/PubCraft-1.0.0-beta.2-x86_64.AppImage) · [Debian/Ubuntu](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.2/PubCraft-1.0.0-beta.2-linux-amd64.deb) · [Fedora (.rpm)](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.2/PubCraft-1.0.0-beta.2-fedora-x86_64.rpm) · [Archivio portatile](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.2/PubCraft-1.0.0-beta.2-linux-x64.tar.gz) |

[Checksum SHA-256](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.2/checksums-sha256.txt).

## Limiti noti

- Le note a piè di pagina (`[^1]`) non sono ancora supportate e vengono stampate come sono scritte.
- Un'immagine dentro grassetto o corsivo resta testo.
- L'importazione di manoscritti non copia le immagini con parentesi nel percorso.
- Le build macOS hanno firma ad-hoc: **non** sono firmate Developer ID né notarizzate da Apple. Gli installer PKG e Windows non sono firmati. Vedi il README per l'avviso al primo avvio.
- Non sono inclusi pacchetti Linux ARM.
