# PubCraft 1.0.0-alpha.8 — print layout update: correct TOC numbers, running heads, recto chapters, roman front matter

**Status: pre-release (alpha).** This is the 1.0.0-alpha.8 source; it is alpha software, not a stable or GA release. Pre-release downloads for this version are published as release assets on the [alpha.8 release page](https://github.com/massigent/PubCraft/releases/tag/v1.0.0-alpha.8). The previous published version remains available as a fallback: [alpha.7](https://github.com/massigent/PubCraft/releases/tag/v1.0.0-alpha.7).

Alpha.8 comes from a full review of printing, table of contents and page numbering, followed by new print-layout options and a much lighter live synchronization between the editor and the Watch view. Every new print option is off by default: existing books print exactly as before.

## What's changed

### Print, table of contents and page numbers

- **CLI TOC numbers:** a CLI print build without a page map no longer prints the hidden page-map markers or placeholder numbers in the TOC. It now warns on stderr, and the TOC shows numbers only when a real map (`--toc-pagemap`, or the GUI's measured build) is available. The GUI probe pass uses the new internal `--toc-probe` option.
- **Book language for fixed strings:** the TOC title, rights page and copyright placeholder follow the book language (it, en, fr, de, es, ar, ja; Italian fallback). This also applies to EPUB landmarks and to the copyright template of a new chapter. A copyright section still containing the placeholder produces a warning.
- **Front matter before the TOC:** the leading run of copyright, dedication and epigraph sections is printed before the table of contents.
- **`chapterstart: right`:** main chapters start on odd (recto) pages, with unnumbered blank pages inserted from the measured page map. The default is `any`. The option is also available from the Typography menu.
- **`runningheads: true`:** the author (or the book title) appears on even pages and the chapter title on odd pages. Front matter and blank pages have no running head.
- **`frontmatternumbers: roman`:** front matter gets lower-roman folios and the body restarts at 1. TOC numbers follow the body numbering.
- **Markdown in chapter titles:** italic and bold in chapter titles are rendered in the chapter heading, the printed TOC and EPUB navigation. They are plain text in `<title>` and `toc.ncx`.
- **Stable KDP gutter:** the measuring pass uses the final gutter band, so TOC numbers and recto blank pages stay correct when a book crosses a page-count band such as 150 pages. Repeated identical warnings are shown once.
- **828-page warning:** a warning appears when a print book exceeds the KDP paperback page limit.

### GUI

- **Chapter version conflict:** when a chapter was changed elsewhere, a dialog offers to reload it, save your text as a copy, or cancel. Previously the error was generic.
- **Notes:** saving a note that was deleted in the meantime returns a clear "not found" error instead of recreating it. The notes folder must be inside the project.
- **Markdown image import:** images are copied only from inside the allowed folders. Their extension and file signature are checked, and they get unique names.
- **Project guard:** `/api/forget-chapter` is covered by the open-project check. `bleed` uses the shared boolean grammar.
- **Live synchronization and Watch performance:**
  - a portable vault watcher with backoff pushes changes over SSE;
  - a chapter-statistics cache stores derived data only;
  - editor polling backs off and pauses in hidden tabs;
  - CSS loading is parallel and cached;
  - Watch renders canvases only for the visible PDF pages, so large books stay smooth.

### Tests

- New Go tests:
  - page-map, round 2 and round 3 regressions;
  - YAML parity;
  - Markdown image import;
  - notes guard;
  - chapter statistics;
  - vault watcher.
- Four new real-Chromium PDF end-to-end tests that check TOC numbers, recto chapter starts, running heads and roman folios.
- New C checks in `tests/check_core.c` and CLI test 16.
- Five new browser runners, 23 in total.

## Validation performed

See [docs/RELEASE_VALIDATION_1.0.0-alpha.8.md](docs/RELEASE_VALIDATION_1.0.0-alpha.8.md). In short, on the Linux preparation host:

- `make check`, `go vet`, uncached `go test -race -count=1`, the PDF end-to-end tests with real Chromium, the whole browser suite and the Python release guards all passed.
- The native Linux, Windows and Universal macOS builds and tests ran in the release-build workflow.

## Honest status / limits

- Alpha software. No claim of GA/stable status, distributor (KDP/IngramSpark) compliance, Developer ID signing or Apple notarization. macOS builds are ad-hoc signed; Windows installers are unsigned.
- Chrome ignores `@page :first`, so the running head cannot be suppressed on a chapter's opening page.
- Recto blank pages and TOC page numbers need the GUI's measured print build or an explicit `--toc-pagemap` on the CLI.

---

## Italiano

# PubCraft 1.0.0-alpha.8 — aggiornamento di impaginazione: numeri d'indice corretti, testatine, capitoli su pagina dispari, pagine iniziali in numeri romani

**Stato: pre-release (alfa).** Questo è il sorgente 1.0.0-alpha.8; è software alfa, non una release stabile o GA. I download di questa versione sono gli asset della [pagina release alfa 8](https://github.com/massigent/PubCraft/releases/tag/v1.0.0-alpha.8). La versione precedente resta disponibile come ripiego: [alfa 7](https://github.com/massigent/PubCraft/releases/tag/v1.0.0-alpha.7).

L'alfa 8 nasce da una revisione completa di stampa, indice e numerazione delle pagine. Aggiunge nuove opzioni di impaginazione e rende molto più leggera la sincronizzazione in tempo reale tra editor e vista Watch. Tutte le nuove opzioni di stampa sono disattivate per impostazione predefinita: i libri esistenti si stampano esattamente come prima.

## Cosa cambia

### Stampa, indice e numeri di pagina

- **Numeri d'indice da CLI:** una stampa da riga di comando senza mappa delle pagine non lascia più marcatori nascosti né numeri segnaposto nell'indice. Ora mostra un avviso, e l'indice riporta i numeri solo se esiste una mappa reale (`--toc-pagemap`, oppure la stampa misurata della GUI).
- **Lingua del libro per i testi fissi:** titolo dell'indice, pagina dei diritti e segnaposto del copyright seguono la lingua del libro (it, en, fr, de, es, ar, ja; ripiego italiano). Vale anche per i landmark EPUB e per il modello copyright di un nuovo capitolo. Il segnaposto lasciato nel copyright genera un avviso.
- **Pagine iniziali prima dell'indice:** copyright, dedica ed epigrafe iniziali vengono stampati prima dell'indice.
- **`chapterstart: right`:** i capitoli principali iniziano su pagina dispari, con pagine bianche non numerate calcolate dalla mappa misurata. Il valore predefinito è `any`. L'opzione è anche nel menu Tipografia.
- **`runningheads: true`:** testatine con l'autore (o il titolo del libro) sulle pagine pari e il titolo del capitolo sulle dispari. Le pagine iniziali e quelle bianche non hanno testatina.
- **`frontmatternumbers: roman`:** numeri romani minuscoli nelle pagine iniziali; il corpo riparte da 1 e l'indice segue la numerazione del corpo.
- **Markdown nei titoli dei capitoli:** corsivo e grassetto compaiono nel titolo del capitolo, nell'indice stampato e nella navigazione EPUB. Restano testo semplice in `<title>` e in `toc.ncx`.
- **Margine interno KDP stabile:** la misurazione usa già la fascia di margine finale, quindi numeri d'indice e pagine bianche restano corretti anche quando il libro supera una soglia, per esempio 150 pagine. Gli avvisi ripetuti compaiono una sola volta.
- **Avviso 828 pagine:** compare un avviso oltre il limite di pagine KDP per il tascabile.

### GUI

- **Conflitto di versione del capitolo:** se un capitolo è stato modificato altrove, un dialogo propone di ricaricarlo, salvare il tuo testo come copia o annullare.
- **Note:** salvare una nota cancellata nel frattempo dà un errore chiaro invece di ricrearla. La cartella delle note deve trovarsi dentro il progetto.
- **Importazione di immagini Markdown:** le immagini vengono copiate solo dalle cartelle consentite, con controllo di estensione e firma del file e con nomi univoci.
- **Protezione del progetto:** `/api/forget-chapter` è coperto dal controllo sul progetto aperto. `bleed` usa la grammatica booleana condivisa.
- **Sincronizzazione in tempo reale e prestazioni di Watch:**
  - un watcher portabile con backoff invia le modifiche via SSE;
  - una cache delle statistiche dei capitoli conserva solo dati derivati;
  - il polling dell'editor rallenta e si sospende nelle schede nascoste;
  - i CSS si caricano in parallelo e restano in cache;
  - Watch disegna solo le pagine PDF visibili, così anche i libri grandi restano fluidi.

### Test

- Nuovi test Go:
  - regressioni della mappa delle pagine e delle tornate 2 e 3;
  - parità YAML;
  - importazione di immagini;
  - protezione delle note;
  - statistiche dei capitoli;
  - watcher.
- Quattro nuovi test end-to-end su PDF reali con Chromium, che controllano numeri d'indice, capitoli su pagina dispari, testatine e numeri romani.
- Nuovi controlli C in `tests/check_core.c` e test CLI 16.
- Cinque nuovi runner browser, 23 in tutto.

## Validazione eseguita

Vedi [docs/RELEASE_VALIDATION_1.0.0-alpha.8.md](docs/RELEASE_VALIDATION_1.0.0-alpha.8.md). In sintesi, sulla macchina Linux di preparazione:

- `make check`, `go vet`, `go test -race -count=1` senza cache, i test PDF end-to-end con Chromium reale, l'intera suite browser e le guardie di release Python sono passati.
- Le build e i test nativi Linux, Windows e macOS Universal sono stati eseguiti dal workflow di release.

## Stato onesto / limiti

- Software alfa. Nessuna pretesa di stabilità, conformità a distributori (KDP/IngramSpark), firma Developer ID o notarizzazione Apple. Le build macOS sono firmate ad-hoc; gli installer Windows non sono firmati.
- Chrome ignora `@page :first`, quindi la testatina non si può togliere dalla pagina d'apertura del capitolo.
- Le pagine bianche per i capitoli su pagina dispari e i numeri d'indice richiedono la stampa misurata della GUI o `--toc-pagemap` esplicito da CLI.
