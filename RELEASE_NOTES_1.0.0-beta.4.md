# PubCraft 1.0.0-beta.4 — native Linux app window

**Status: beta release candidate, not the final 1.0.0.** Keep backups and keep a separate copy of your book. The download links below point to tag `v1.0.0-beta.4` and will work once the release is published. The previous release remains available as a fallback: [beta.3](https://github.com/massigent/PubCraft/releases/tag/v1.0.0-beta.3).

## What's new since beta.3

### Linux app

- The Linux GUI now opens the editor in a native **GTK 3 + WebKitGTK 4.1/4.0** window instead of launching a browser window. The exact runtime libraries are `libgtk-3.so.0` with `libwebkit2gtk-4.1.so.0` or `libwebkit2gtk-4.0.so.37`. GTK 4 + WebKitGTK 6.0 (`libgtk-4.so.1` with `libwebkitgtk-6.0.so.4`) is used only when the GTK 3 stack is not installed and a close-confirmation helper (`zenity`, `kdialog` or `xmessage`) is available; otherwise the app falls back to the system browser. GTK3 is preferred even when both stacks are installed.
- The native window starts hidden and becomes interactive only after the editor reports ready; startup errors, an unresponsive renderer or a missing display/GTK/WebKit runtime fall back to the system browser on the same local server.
- Navigation is confined to the local editor origin. External links use the system browser, page-initiated WebKit downloads are cancelled, and the publication-preview download opens through the system browser.
- Closing with unsaved drafts asks for confirmation, defaulting to keeping the window open; a crashed renderer can still close. Live Watch (`--watch`) is read-only and closes without that confirmation when there are no drafts (dirty other clients are still considered).
- A second launch during startup waits for the native window to become ready or for browser fallback instead of showing a misleading "could not bring it to front" warning.
- Linux builds with the `webview` tag enable the window; the DEB/RPM packages declare GTK 3/WebKitGTK runtime dependencies, while the portable archive and AppImage use a compatible host runtime.

The Linux native window has been exercised with synthetic automated tests under **Xvfb only**, using GTK 3 + WebKitGTK 4.1. It has not been verified on a physical Linux desktop (X11 or Wayland), the GTK 4 + WebKitGTK 6.0 fallback was not run natively, and it has not been verified in the distributed DEB/RPM/AppImage packages. Treat it as beta software: save your work and keep a separate copy of the book.

### Shared editor changes on all platforms

- **Chapter deletion** clears pending autosave timers, dirty state and stale revisions, preserves a newly opened chapter when a delete response arrives late, and asks before removing a missing-chapter entry whose text is open in the editor.
- **Synopsis** edits keep the draft and modal open on save failure or conflict, compare normalized values, and clear the dirty state correctly after a successful save.
- **Preview links** are delegated from the sandboxed preview iframe for external and `target=_blank` links, and every `window.open` call uses `noopener`.

These changes are in the shared `app.js` and therefore apply on macOS and Windows browser builds too.

### Other platforms

- **Windows:** the native window remains disabled; Windows builds still open the editor in the browser. Cross-project protection (serialised project writes and rejection of requests from a stale or missing project) was ineffective on Windows through beta.3 because URL paths were cleaned with OS path rules; it is fixed in beta.4, and the Windows CI job runs the Go test suite again.
- **macOS:** the native AppKit/WKWebView app window, Universal 2 binaries, macOS 13 minimum and macOS package are unchanged from beta.3; the shared `app.js` changes for chapter deletion, synopsis and preview links apply on macOS as well.

Linux, Fedora, Windows and Universal macOS packages still require their normal CI build, package and test jobs for this release.

## Downloads

| Platform | Download |
| --- | --- |
| **macOS Universal (Intel + Apple Silicon)** | [PubCraft.app ZIP](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.4/PubCraft-1.0.0-beta.4-macos-universal.app.zip) · [DMG app](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.4/PubCraft-1.0.0-beta.4.dmg) · [PKG installer](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.4/PubCraft-1.0.0-beta.4.pkg) · [Portable tools](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.4/PubCraft-1.0.0-beta.4-macos.tar.gz) |
| Windows x64 | [Installer](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.4/PubCraft-Setup-1.0.0-beta.4.exe) · [Portable ZIP](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.4/PubCraft-1.0.0-beta.4-windows-x64.zip) |
| Linux x64 | [AppImage](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.4/PubCraft-1.0.0-beta.4-x86_64.AppImage) · [Debian/Ubuntu](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.4/PubCraft-1.0.0-beta.4-linux-amd64.deb) · [Fedora (.rpm)](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.4/PubCraft-1.0.0-beta.4-fedora-x86_64.rpm) · [Portable archive](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.4/PubCraft-1.0.0-beta.4-linux-x64.tar.gz) |

[SHA-256 checksums](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.4/checksums-sha256.txt).

## Known limitations

- The Linux native window is new beta code, tested under Xvfb only with GTK 3 + WebKitGTK 4.1/4.0 and not yet on a physical X11/Wayland desktop or in installed packages. It requires a compatible GTK/WebKit runtime; without one it falls back to the browser. The GTK 4 + WebKitGTK 6.0 fallback also requires `zenity`, `kdialog` or `xmessage` for close confirmation, otherwise it falls back to the browser.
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

- La GUI Linux apre ora l'editor in una finestra nativa **GTK 3 + WebKitGTK 4.1/4.0** invece di avviare una finestra del browser. Le librerie runtime esatte sono `libgtk-3.so.0` con `libwebkit2gtk-4.1.so.0` o `libwebkit2gtk-4.0.so.37`. GTK 4 + WebKitGTK 6.0 (`libgtk-4.so.1` con `libwebkitgtk-6.0.so.4`) viene usato solo quando lo stack GTK 3 non è installato ed è disponibile uno strumento di conferma chiusura (`zenity`, `kdialog` o `xmessage`); altrimenti l'app ricade sul browser di sistema. GTK 3 ha la precedenza anche quando entrambi gli stack sono installati.
- La finestra nativa parte nascosta e diventa interattiva solo dopo il segnale di editor pronto; errori di avvio, un renderer bloccato o l'assenza di display/GTK/WebKit fanno ricadere sul browser di sistema sullo stesso server locale.
- La navigazione è confinata all'origine locale dell'editor. I link esterni usano il browser di sistema, i download WebKit avviati dalla pagina vengono annullati e il download dell'anteprima di pubblicazione si apre tramite il browser di sistema.
- La chiusura con bozze non salvate chiede conferma, proponendo per impostazione predefinita di tenere aperta la finestra; un renderer terminato può comunque chiudere. Live Watch (`--watch`) è in sola lettura e si chiude senza quella conferma quando non ci sono bozze (gli altri client con bozze restano considerati).
- Un secondo avvio durante l'avvio attende che la finestra nativa sia pronta o ricada sul browser, invece di mostrare il falso avviso "non è stato possibile portarla in primo piano".
- Le build Linux con il tag `webview` abilitano la finestra; i pacchetti DEB/RPM dichiarano le dipendenze runtime GTK 3/WebKitGTK, mentre l'archivio portatile e l'AppImage usano il runtime compatibile dell'host.

La finestra nativa Linux è stata provata con test automatici sintetici **solo sotto Xvfb**, con GTK 3 + WebKitGTK 4.1. Non è ancora stata verificata su un desktop Linux reale (X11 o Wayland), il ripiego GTK 4 + WebKitGTK 6.0 non è stato eseguito nativamente e non è stata verificata nei pacchetti distribuiti DEB/RPM/AppImage. Trattala come software beta: salva il lavoro e tieni una copia separata del libro.

### Modifiche condivise dell'editor su tutti i sistemi

- **Eliminazione capitoli:** azzera timer di autosalvataggio, stato dirty e revisioni superate, conserva un capitolo aperto di recente se la risposta di eliminazione arriva in ritardo e chiede conferma prima di rimuovere una voce di capitolo mancante il cui testo è aperto nell'editor.
- **Sinossi:** le modifiche mantengono bozza e finestra aperte in caso di errore o conflitto di salvataggio, confrontano valori normalizzati e azzerano correttamente lo stato dirty dopo il salvataggio.
- **Link dell'anteprima:** i clic nell'iframe di anteprima confinato vengono delegati per link esterni e `target=_blank`, e ogni chiamata a `window.open` usa `noopener`.

Queste modifiche sono nel file condiviso `app.js` e valgono quindi anche su macOS e sulle build Windows nel browser.

### Altre piattaforme

- **Windows:** la finestra nativa resta disabilitata; le build Windows continuano ad aprire l'editor nel browser. La protezione tra progetti (scritture di progetto serializzate e rifiuto di richieste da un progetto obsoleto o mancante) è stata inefficace su Windows fino alla beta 3, perché i percorsi URL venivano normalizzati con le regole del filesystem; è corretta nella beta 4 e il job CI Windows esegue di nuovo la suite di test Go.
- **macOS:** la finestra nativa AppKit/WKWebView, i binari Universal 2, il minimo macOS 13 e il pacchetto macOS restano invariati rispetto alla beta 3; le modifiche condivise di `app.js` per eliminazione capitoli, sinossi e link dell'anteprima valgono anche su macOS.

Per questa release restano necessari i normali job CI di compilazione, pacchettizzazione e test per Linux, Fedora, Windows e macOS Universal.

## Download

| Sistema | Download |
| --- | --- |
| **macOS Universal (Intel + Apple Silicon)** | [ZIP di PubCraft.app](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.4/PubCraft-1.0.0-beta.4-macos-universal.app.zip) · [App DMG](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.4/PubCraft-1.0.0-beta.4.dmg) · [Installer PKG](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.4/PubCraft-1.0.0-beta.4.pkg) · [Strumenti portatili](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.4/PubCraft-1.0.0-beta.4-macos.tar.gz) |
| Windows x64 | [Installer](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.4/PubCraft-Setup-1.0.0-beta.4.exe) · [ZIP portatile](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.4/PubCraft-1.0.0-beta.4-windows-x64.zip) |
| Linux x64 | [AppImage](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.4/PubCraft-1.0.0-beta.4-x86_64.AppImage) · [Debian/Ubuntu](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.4/PubCraft-1.0.0-beta.4-linux-amd64.deb) · [Fedora (.rpm)](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.4/PubCraft-1.0.0-beta.4-fedora-x86_64.rpm) · [Archivio portatile](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.4/PubCraft-1.0.0-beta.4-linux-x64.tar.gz) |

[Checksum SHA-256](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.4/checksums-sha256.txt).

## Limiti noti

- La finestra nativa Linux è nuovo codice beta, provato solo sotto Xvfb con GTK 3 + WebKitGTK 4.1/4.0 e non ancora su un desktop fisico X11/Wayland o nei pacchetti installati. Richiede un runtime GTK/WebKit compatibile; senza di esso ricade sul browser. Il ripiego GTK 4 + WebKitGTK 6.0 richiede anche `zenity`, `kdialog` o `xmessage` per la conferma di chiusura, altrimenti ricade sul browser.
- Nella finestra nativa Linux i link dentro l'iframe di anteprima confinato non si aprono ancora: l'anteprima resta in sandbox senza esecuzione di script (solo `allow-same-origin`) e la sandbox non è stata allentata per questa beta.
- Le note a piè di pagina (`[^1]`) non sono ancora supportate e vengono stampate come sono scritte.
- Un'immagine dentro grassetto o corsivo resta testo.
- L'importazione di manoscritti non copia le immagini con parentesi nel percorso.
- Le build macOS hanno firma ad-hoc, non Developer ID e non notarizzazione Apple. PKG e installer Windows sono non firmati se non firmati separatamente.
- Non sono inclusi pacchetti Linux ARM.
