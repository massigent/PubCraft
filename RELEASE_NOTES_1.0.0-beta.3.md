# PubCraft 1.0.0-beta.3 — native macOS app window

**Candidate release — validation is in progress.** This is beta software, not the final 1.0.0. Do not treat this candidate as a validated release until the required Linux, Windows, Universal macOS, native Intel/Apple Silicon CI jobs, and manual Mac checks are complete. The previous published release remains [beta.2](https://github.com/massigent/PubCraft/releases/tag/v1.0.0-beta.2).

## What's new since beta.2

### macOS app

- `PubCraft.app` now opens its editor in a native AppKit window containing the existing editor, rather than launching a browser window.
- The app provides normal Dock/menu-bar presence, app menus and standard keyboard commands, and routes project-open requests to the resident editor.
- Secondary editor views, downloads, external links, and startup or save/close failures are handled by the native app window.
- The GUI child is tied to the launcher lifetime and is expected to stop cleanly when the app exits.
- Universal 2 architecture and macOS 13 minimum-version checks remain mandatory for every shipped executable and package.

These behaviors still require verification on actual Intel and Apple Silicon Macs. This note does not claim the manual Mac checklist has passed.

### Other platforms

The Linux and Windows application workflows are unchanged by the native macOS window. They still require their normal CI build, package, and test jobs for this candidate.

## Downloads

No beta.3 release assets are published yet. Do not use beta.2 binaries to test beta.3 changes. Candidate CI artifacts, if produced, are distinct from a published release and are not covered by public release download links.

## Known limitations

- Footnotes (`[^1]`) are not supported yet and print as written.
- An image inside bold or italic text stays as text.
- Manuscript import does not copy images whose path contains parentheses.
- macOS builds are ad-hoc signed, not Developer ID signed or notarized by Apple. PKG and Windows installers are unsigned unless separately signed.
- Linux ARM packages are not included.

---

# PubCraft 1.0.0-beta.3 — finestra macOS nativa

**Release candidata — la validazione è in corso.** È software beta, non la 1.0.0 definitiva. Non considerare questa candidata una release validata finché non sono completati i test CI richiesti per Linux, Windows, macOS Universal e l'esecuzione nativa su Intel/Apple Silicon, oltre alle prove manuali su Mac. L'ultima release pubblicata resta la [beta 2](https://github.com/massigent/PubCraft/releases/tag/v1.0.0-beta.2).

## Novità dalla beta 2

### App macOS

- `PubCraft.app` apre ora l'editor in una finestra nativa AppKit che contiene l'editor esistente, invece di avviare una finestra del browser.
- L'app compare normalmente nel Dock e nella barra dei menu, offre i menu dell'app e le scorciatoie standard e invia le richieste di apertura progetto all'editor già avviato.
- Viste secondarie dell'editor, download, link esterni e problemi di avvio o salvataggio/chiusura sono gestiti dalla finestra nativa.
- Il processo GUI figlio è legato alla durata del launcher e dovrebbe terminare correttamente quando si chiude l'app.
- I controlli Universal 2 e il requisito minimo macOS 13 restano obbligatori per ogni eseguibile e pacchetto distribuito.

Questi comportamenti devono ancora essere verificati su Mac Intel e Apple Silicon reali. Queste note non dichiarano superata la checklist manuale Mac.

### Altre piattaforme

I flussi applicativi Linux e Windows non cambiano con la finestra macOS nativa. Per questa candidata restano necessari i normali job CI di compilazione, pacchettizzazione e test.

## Download

Non ci sono ancora asset beta 3 pubblicati. Non usare i binari beta 2 per provare le modifiche beta 3. Gli eventuali artefatti CI della candidata sono distinti da una release pubblicata e non hanno link pubblici di download release.

## Limiti noti

- Le note a piè di pagina (`[^1]`) non sono ancora supportate e vengono stampate come sono scritte.
- Un'immagine dentro grassetto o corsivo resta testo.
- L'importazione di manoscritti non copia le immagini con parentesi nel percorso.
- Le build macOS hanno firma ad-hoc, non Developer ID e non notarizzazione Apple. PKG e installer Windows sono non firmati se non firmati separatamente.
- Non sono inclusi pacchetti Linux ARM.
