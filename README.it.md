# PubCraft

**Scrivi il tuo libro in Markdown. Conserva i file sul tuo computer. Esporta EPUB e impaginati di stampa dallo stesso progetto.**

PubCraft è gratuito e open source: editor locale nel browser, compilatore CLI in C, importazione di manoscritti, esportazione EPUB e anteprime di stampa. Il progetto rimane composto da normali file Markdown e `book.yaml`.

> **Software beta:** conserva backup e lavora su copie. Controlla ogni importazione/esportazione. Un file generato non è automaticamente certificato per Amazon KDP, IngramSpark o altri distributori.

[![CI](https://github.com/massigent/PubCraft/actions/workflows/ci.yml/badge.svg)](https://github.com/massigent/PubCraft/actions/workflows/ci.yml)
[![Licenza MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)
[![Latest release](https://img.shields.io/github/v/release/massigent/PubCraft)](https://github.com/massigent/PubCraft/releases/latest)
[![Last commit](https://img.shields.io/github/last-commit/massigent/PubCraft)](https://github.com/massigent/PubCraft/commits/main)

**Progetto in sviluppo attivo:** guarda [le novità](#novità) e [cosa viene dopo](#cosa-viene-dopo).

**Ultima release pubblicata: 1.0.0-beta.5 — correzioni anteprima e chiusura Linux. Software beta, non una release definitiva.** [Note di rilascio](RELEASE_NOTES_1.0.0-beta.5.md).

### Download (1.0.0-beta.5)

| Sistema | Download |
| --- | --- |
| **macOS Universal (Intel + Apple Silicon)** | **[ZIP di PubCraft.app](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.5/PubCraft-1.0.0-beta.5-macos-universal.app.zip)** · [App DMG](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.5/PubCraft-1.0.0-beta.5.dmg) · [Installer PKG](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.5/PubCraft-1.0.0-beta.5.pkg) · [Strumenti portatili](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.5/PubCraft-1.0.0-beta.5-macos.tar.gz) |
| Windows x64 | [Installer](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.5/PubCraft-Setup-1.0.0-beta.5.exe) · [ZIP portatile](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.5/PubCraft-1.0.0-beta.5-windows-x64.zip) |
| Linux x64 | [AppImage](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.5/PubCraft-1.0.0-beta.5-x86_64.AppImage) · [Debian/Ubuntu](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.5/PubCraft-1.0.0-beta.5-linux-amd64.deb) · [Fedora (.rpm)](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.5/PubCraft-1.0.0-beta.5-fedora-x86_64.rpm) · [Archivio portatile](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.5/PubCraft-1.0.0-beta.5-linux-x64.tar.gz) |

[Note e tutti i file](https://github.com/massigent/PubCraft/releases/tag/v1.0.0-beta.5) · [Checksum SHA-256](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.5/checksums-sha256.txt) · [English](README.md) · [Segnala un problema](https://github.com/massigent/PubCraft/issues/new?template=bug_report.md)

Release precedente (ripiego): [download e note beta 4](https://github.com/massigent/PubCraft/releases/tag/v1.0.0-beta.4).

**Installazione Linux:** usa l'AppImage, il pacchetto Debian/Ubuntu o l'archivio portatile. **Fedora (.rpm):** `sudo dnf install ./PubCraft-1.0.0-beta.5-fedora-x86_64.rpm`.

**Installazione Mac:** estrai il ZIP e trascina `PubCraft.app` in Applicazioni, oppure usa il DMG come prima. **Richiede macOS 13 Ventura o successivo; Rosetta non serve.** Launcher, compilatore, GUI e helper PDF contengono entrambi i tipi di processore. Chiudi la vecchia app prima di sostituirla.

La beta.5 corregge i link di anteprima con `target="_blank"` e la conferma delle bozze non salvate dopo un errore del processo web nella finestra nativa Linux. Inoltre divide `main.go`, `app.js` e `pubcraft.c` in file più mirati, senza modifiche intenzionali al comportamento. Windows continua a usare il browser. I controlli Linux su desktop fisico/pacchetti e la checklist manuale GUI macOS per beta.5 sono in attesa; consulta il [record di validazione](docs/RELEASE_VALIDATION_1.0.0-beta.5.md). Conserva backup e una copia separata del libro. La generazione PDF richiede ancora un renderer adatto configurato.

> **Avviso sicurezza macOS (Gatekeeper / "Sposta nel Cestino"):**  
> PubCraft è un progetto open source indipendente e gratuito con firma *ad-hoc*. Non disponendo di un certificato a pagamento Apple Developer ($99/anno) né di notarizzazione, al primo avvio macOS (in particolare su Sonoma e Sequoia) potrebbe bloccare l'applicazione mostrando l'avviso allarmante: *"PubCraft è danneggiato e non può essere aperto. Dovresti spostarlo nel Cestino."*  
> **L'applicazione è integra e non è danneggiata.** Per rimuovere il blocco di quarantena applicato da macOS al download e aprirla normalmente:
> 1. Trascina `PubCraft.app` nella cartella `/Applications` (Applicazioni).
> 2. Apri il **Terminale** ed esegui il comando:
>    ```sh
>    xattr -cr /Applications/PubCraft.app
>    ```
> 3. Avvia PubCraft con un normale doppio clic. *(In alternativa, se visualizzi l'avviso standard, puoi andare in Impostazioni di Sistema → Privacy e sicurezza e fare clic su "Apri comunque").*

L'app ha una firma ad-hoc, non una firma Developer ID/notarizzazione Apple; PKG e installer Windows non sono firmati da un editore verificato. Usa la Release ufficiale e verifica i checksum. Gli archivi “Source code” contengono sorgenti, non app pronte.

![Editor PubCraft e anteprima del libro](docs/media/pubcraft-editor.png)

## Novità

**Beta 5:** il refactoring interno divide `main.go`, `app.js` e `pubcraft.c` in file più mirati, senza modifiche intenzionali al comportamento. Su Linux ora si aprono nella finestra nativa i link di anteprima con `target="_blank"`; inoltre un processo web terminato non chiude la finestra senza conferma mentre altre schede hanno bozze non salvate. È corretto anche un possibile crash sui sistemi Linux con GLib meno recente (per esempio Ubuntu 22.04). I controlli su desktop fisico/pacchetti e la checklist manuale GUI macOS sono in attesa; Windows continua a usare il browser.

<details>
<summary>Release precedenti</summary>

**Beta 4:** la prima finestra nativa Linux (GTK 3 + WebKitGTK), con conferma prima di chiudere bozze non salvate.

**Beta 3:** `PubCraft.app` apre l'editor in una finestra nativa AppKit/WKWebView, con menu dell'app, apertura progetto nell'istanza già avviata, finestre secondarie, gestione nativa dei download e messaggi per errori di avvio o chiusura. Il processo GUI figlio termina con il launcher. Universal 2 e macOS 13+ restano obbligatori per ogni eseguibile e pacchetto.

**Beta 2:** protegge testo e file: un titolo non cambia più per sbaglio il tipo di capitolo, le immagini a metà riga vengono esportate, un EPUB fallito conserva il precedente, le chiavi personali in `book.yaml` restano, e i numeri di pagina con `frontmatternumbers: roman` + `chapterstart: right` sono corretti. **Prima di aggiornare un libro esistente leggi le [note beta 2](RELEASE_NOTES_1.0.0-beta.2.md).**

**Beta 1 (prima beta):** la prima beta verso la 1.0.0 — più stabile del prototipo alfa, non la versione definitiva. Corregge il selettore di file/cartelle interno (`~` e pulsante Home, cartelle localizzate XDG Scrivania/Documenti/Scaricati, filtro azzerato alla navigazione, pulsante Su verso il genitore reale, cartelle symlink navigabili, Invio nel filtro) e aggiunge un pacchetto ufficiale **Fedora x86_64 RPM** (`sudo dnf install ./PubCraft-1.0.0-beta.1-fedora-x86_64.rpm`).

**Alfa 8 (aggiornamento di impaginazione):** revisione completa di stampa, indice e numerazione delle pagine. La stampa da riga di comando non lascia più marcatori nascosti né numeri d'indice errati; i testi fissi del libro (titolo dell'indice, pagina dei diritti) seguono la lingua del libro. Nuove opzioni di stampa: testatine con il titolo del capitolo (`runningheads`), numeri romani nelle pagine iniziali (`frontmatternumbers`), capitoli sempre su pagina dispari (`chapterstart: right`), pagine iniziali prima dell'indice e corsivo/grassetto Markdown nei titoli dei capitoli. La GUI aggiunge un dialogo per i conflitti di versione dei capitoli, importazione più sicura di immagini Markdown e note, un avviso sul limite KDP di 828 pagine e una sincronizzazione in tempo reale molto più leggera (watcher SSE, cache delle statistiche, rendering PDF solo delle pagine visibili in Watch).

**Alfa 7 (aggiornamento di robustezza):** quattordici difetti reali corretti tra CLI e GUI, emersi da una revisione completa del codice — nessuna nuova funzione visibile all'utente. La CLI scrive ora il vero orario UTC in `dcterms:modified` dell'EPUB, limita il ricalcolo del gutter KDP (un libro al confine di banda non ricostruisce più all'infinito), mantiene fedele il round-trip di `export-md` (le righe di prosa che iniziano semplicemente con `>`, `-`, una voce numerata, `|`, un titolo, un blocco o un'immagine non vengono più re-interpretate come struttura), accetta chiusure di front matter più lunghe, accetta nomi di file legittimi come `Part..1.md`, elenca gli archivi su Windows, valida l'opzione `bleed:` come le opzioni `toc:` e irrobustisce il parser bplist. La GUI ripara il rilevamento dei processi su Windows (riuso dell'istanza singola e pulizia delle anteprime tornano a funzionare), allinea il riordino dei capitoli al progetto aperto, estende la copertura del middleware CSRF, ripulisce il filtro dei progetti recenti e dà alle build grandi un budget di 5 minuti. Nuove suite C e test Go bloccano tutto questo.

**Alfa 6 (aggiornamento di stabilità):** stabilità rafforzata. Politica coerente per i tipi di sezione nelle tre varianti di indice (stampa, nav.xhtml EPUB e toc.ncx: matrice di inclusione per formato, sottocapi opt-in, tipi sconosciuti segnalati con avviso e impaginati come capitoli normali), parità CLI/GUI/`book.yaml` nel caricamento e nella validazione dei booleani `toc:`, cache delle pagine dell'indice PDF legata all'ambiente di rendering (un ambiente cambiato non riutilizza numeri di pagina obsoleti) e una guardia di pubblicazione: un build PDF candidato fallito lascia intatto il PDF pubblicato precedente. L'anteprima di pubblicazione avvisa quando i file sorgente sono cambiati dall'ultimo render. La suite dei test del browser è stata consolidata in 19 runner con un passaggio di igiene dei test; il tool AppImage è fissato a appimagetool 1.9.1.

**Incluse dall'alfa 5:** trascinamento libero della Lavagna e sincronizzazione non distruttiva cartella ↔ `book.yaml`.

**Alfa 4:** ripristinato e potenziato il riordino dei capitoli su tutte le viste. Frecce su/giù immediate nell'elenco capitoli della barra laterale; frecce avanti/indietro e drag-and-drop fluido nella Lavagna a Schede (Corkboard), senza salti accidentali nell'editor e con sincronizzazione istantanea su `book.yaml`.

**Incluse dall'alfa 3:** `PubCraft.app` e strumenti Mac Universal 2 (Intel + Apple Silicon nativo, senza Rosetta, macOS 13+ minimo).

Consulta [note beta 5](RELEASE_NOTES_1.0.0-beta.5.md), [note beta 4](RELEASE_NOTES_1.0.0-beta.4.md), [note beta 3](RELEASE_NOTES_1.0.0-beta.3.md), [note beta 2](RELEASE_NOTES_1.0.0-beta.2.md), [note beta 1](RELEASE_NOTES_1.0.0-beta.1.md), [note alfa 8](RELEASE_NOTES_1.0.0-alpha.8.md), [note alfa 7](RELEASE_NOTES_1.0.0-alpha.7.md), [note alfa 6](RELEASE_NOTES_1.0.0-alpha.6.md), [note alfa 5](RELEASE_NOTES_1.0.0-alpha.5.md), [note alfa 4](RELEASE_NOTES_1.0.0-alpha.4.md), [note alfa 3](RELEASE_NOTES_1.0.0-alpha.3.md), [modifiche complete alfa 2](RELEASE_NOTES_1.0.0-alpha.2.md), [changelog](CHANGELOG.md), [validazione alfa 8](docs/RELEASE_VALIDATION_1.0.0-alpha.8.md), [validazione alfa 7](docs/RELEASE_VALIDATION_1.0.0-alpha.7.md), [validazione alfa 6](docs/RELEASE_VALIDATION_1.0.0-alpha.6.md) e [validazione alfa 5](docs/RELEASE_VALIDATION_1.0.0-alpha.5.md).

</details>

## Cosa viene dopo

PubCraft sta andando verso la 1.0.0. Punti aperti, senza date promesse:

- **Linux:** più prove a mano su desktop veri. L'RPM Fedora della beta 4 ha avuto una prima prova informale del maintainer, andata bene; la beta 5 non ancora.
- **macOS:** la checklist manuale della GUI su Mac Intel e Apple Silicon veri.
- **Windows:** una finestra nativa (oggi l'editor si apre nel browser).

L'hai provato sul tuo sistema? [Raccontaci com'è andata](https://github.com/massigent/PubCraft/issues): anche un «funziona» è utile.

## Perché PubCraft?

- **Progetti portabili:** capitoli Markdown, YAML e immagini locali, modificabili anche con altri editor.
- **Lavoro locale:** nessun account/backend cloud PubCraft. Eventuali client AI esterni collegati tramite MCP hanno le proprie politiche di riservatezza.
- **Importazioni:** Vellum, Scrivener, DOCX, ODT, Markdown e PDF. La conversione non riproduce perfettamente ogni caratteristica originale: verifica il risultato.
- **Scrittura e pubblicazione:** capitoli, note, anteprima del manoscritto, tipografia e anteprime reali EPUB/PDF generate su richiesta.
- **Stampa:** HTML/PDF con formato e abbondanza; serve un renderer supportato e la resa può variare. Il PDF prodotto viene controllato pagina per pagina rispetto al formato richiesto (trim più abbondanza, ±1 punto tipografico): un motore che ignora `@page size` (snapshot non impaginato a pagina unica) fa fallire la build con un messaggio esplicito invece di pubblicare il file, e la cache dei numeri di pagina resta invariata.
- **Indice automatico:** generato in EPUB (nav.xhtml gerarchico + toc.ncx), nell'export HTML e nell'indice della versione stampata con numeri di pagina calcolati sul PDF reale. Sottocapi e numeri si configurano in `book.yaml`:

  ```yaml
  toc:
    subheads: true       # sottocapi (h3) annidati nell'indice (default: false)
    pagenumbers: false   # numeri di pagina nell'indice di stampa (default: true)
  ```

  I booleani accettano `true/false`, `yes/no`, `on/off` e `1/0`; un valore vuoto, `~` o `null` lascia il default, un valore non valido è un errore esplicito sia in GUI sia in CLI.

  In stampa, `chapterstart: right` fa iniziare i capitoli principali su pagina dispari (recto), inserendo pagine bianche senza numero quando serve; il default è `any` (i capitoli iniziano su qualsiasi pagina, come prima). Un valore non valido è un errore esplicito sia in GUI sia in CLI:

  ```yaml
  chapterstart: right   # right = pagina dispari (recto); any = qualsiasi pagina (default)
  ```

  Altre due opzioni di stampa, entrambe disattivate di default (un libro esistente stampa esattamente come prima):

  ```yaml
  runningheads: true         # autore sulle pagine pari, titolo del capitolo sulle dispari (default: false)
  frontmatternumbers: roman  # frontmatter in numeri romani, corpo che riparte da 1 (default: none)
  ```

  Con `runningheads: true` le pagine pari (verso) portano il nome dell'autore (o il titolo del libro se l'autore è vuoto) e quelle dispari (recto) il titolo del capitolo corrente in testo puro; frontmatter e pagine bianche non hanno testatina. Con motori che ignorano `@page ...:first` (come Chrome) la testatina compare anche sulla pagina di apertura del capitolo. Con `frontmatternumbers: roman` le pagine iniziali sono numerate i, ii, iii… (la pagina del titolo e le bianche contano ma non mostrano il numero), il corpo riparte da 1 e l'indice stampato mostra i numeri del corpo (romani per le voci di frontmatter). Un valore non valido è un errore esplicito sia in GUI sia in CLI; `runningheads` accetta le stesse forme booleane di `toc:` (`true/false`, `yes/no`, `on/off`, `1/0`).

  Le voci dell'indice rendono corsivo e grassetto in HTML, stampa e navigazione EPUB (i link restano testo, senza link annidati) e testo puro in `toc.ncx`.

  I valori di `type:` sono stringhe di tipo di sezione: `chapter`, `dedication`, `epigraph`, `copyright`, `colophon` (alias di `copyright`), `about-author`, `acknowledgments`, `prologue`, `epilogue`, `preface`. La stessa tabella di politica governa tutti e tre gli indici: in stampa dedication, epigraph e copyright/colophon sono frontmatter e restano fuori dall'indice, mentre compaiono in nav.xhtml e toc.ncx dell'EPUB. I sottocapi sono opt-in (`toc.subheads`, default falso). Un tipo sconosciuto produce un avviso e viene impaginato come capitolo normale; il valore in `book.yaml` non viene mai riscritto.

  L'anteprima pubblicazione mostra i numeri solo quando una build di stampa ha già messo in cache la mappa delle pagine; finché non esiste, l'indice dell'anteprima resta senza numeri per non raddoppiare i tempi di render.

- **Gratuito e open source:** codice MIT; font/dipendenze conservano le rispettive licenze.

## Iniziare

Avvia l'app e scegli **Nuovo libro** o una cartella progetto. Il libro contiene `book.yaml`, capitoli `.md`/`.markdown` e facoltativamente `cover/` e `images/`. Conserva originale e backup separato.

```sh
# GUI e Watch
pubcraftgui ./mio-libro
pubcraftgui --watch ./mio-libro

# CLI
pubcraft init ./mio-libro "Il mio libro"
pubcraft build ./mio-libro ./mio-libro.epub --kindle
pubcraft build-print ./mio-libro ./out-stampa --trim 6x9 --pages 200 --pdf

# Conversione Vellum
pubcraft export-md "./Il mio libro.vellum" "./Il mio libro-markdown"
```

Il browser viene servito da un processo locale, non da un servizio ospitato. Gli altri formati sono importabili dalla GUI; il binario include MCP su stdio con `pubcraftgui --mcp`.

## Compilazione e test

Minimo sorgenti per questa release: `make`, compilatore C, Go 1.27.1+ e Python. Le release usano il Go fissato in `.go-version`; il backend desktop Windows resta disabilitato e la finestra nativa Linux è attiva nelle build Linux con tag, preferendo GTK 3 + WebKitGTK 4.1/4.0 (`libgtk-3.so.0` + `libwebkit2gtk-4.1.so.0`/`4.0`) e usando GTK 4 + WebKitGTK 6.0 solo se GTK 3 manca ed esiste uno strumento di conferma chiusura (vedi [stato](docs/desktop-window.md)). La GUI Linux non richiede header GTK né `pkg-config` per la compilazione; le build Linux richiedono glibc 2.35 o superiore. Il packaging Universal richiede SDK/strumenti di firma macOS e Python 3.12+; il pacchetto Fedora RPM richiede `rpm-build` (costruito nel container CI `fedora:44`).

```sh
make                       # sviluppo nativo, NON release Mac
make check                 # CLI, Go -race senza cache e test dei controlli release
go -C src/pubcraftgui vet ./...
make pkg-macos             # app Universal + ZIP/DMG/PKG/strumenti portatili
make pkg-fedora            # RPM Fedora x86_64 (rpm-build)
make verify-macos-release  # formati, architetture, firme e commit pulito
```

Prima di modificare/pubblicare release leggi [AGENTS.md](AGENTS.md) e [docs/RELEASING.md](docs/RELEASING.md). Non riusare vecchi binari e non sostituire l'app universale con gli output nativi di `make all`. Il workflow [Release builds](.github/workflows/release-build.yml) contiene i controlli nativi Intel/Apple Silicon, Linux e Windows. Per i test browser vedi [tests/README.md](tests/README.md). Una cross-compilazione non equivale a test di esecuzione/installazione.

## Limiti e collaborazione

Importazioni, tipografia e paginazione dipendono da contenuti, font, sistema e renderer; i lettori EPUB possono sostituire la tipografia. L'helper WebKit produce uno snapshot continuo, non un impaginato KDP multipagina certificato. Le forme YAML non aggiornabili vengono rifiutate senza alterare il progetto. Non sono inclusi pacchetti Linux ARM; l'RPM Fedora è per x86_64.

Sono benvenuti [segnalazioni](https://github.com/massigent/PubCraft/issues), documentazione, traduzioni e test: [CONTRIBUTING.md](CONTRIBUTING.md). Indica versione, sistema e passaggi. **Non allegare manoscritti privati o copertine protette. Leggi i rapporti diagnostici prima di pubblicarli: la redazione automatica non garantisce di rimuovere ogni dato sensibile.**

## Licenza

Codice [MIT](LICENSE). Vedi [font](fonts/README.md) e [licenze di terze parti](third-party-licenses/).
