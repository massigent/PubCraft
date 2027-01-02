# PubCraft

**Write your book in Markdown. Keep your files local. Export EPUB and print interiors from one project.**

PubCraft is a free, open-source writing and publishing tool with a local browser-based editor, a C command-line compiler, manuscript import, EPUB export and print previews. Your work remains ordinary Markdown and `book.yaml`.

> **Beta software:** keep backups and use copies of your manuscripts. Review every import/export. A successful build does not certify Amazon KDP, IngramSpark or other distributor compliance.

[![CI](https://github.com/massigent/PubCraft/actions/workflows/ci.yml/badge.svg)](https://github.com/massigent/PubCraft/actions/workflows/ci.yml)
[![MIT License](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)
[![Latest release](https://img.shields.io/github/v/release/massigent/PubCraft)](https://github.com/massigent/PubCraft/releases/latest)
[![Last commit](https://img.shields.io/github/last-commit/massigent/PubCraft)](https://github.com/massigent/PubCraft/commits/main)

**Actively developed:** see [what's new](#whats-new) and [what's next](#whats-next).

**Latest published release: 1.0.0-beta.5 — Linux preview and close fixes. Beta software, not a final release.** [Release notes](RELEASE_NOTES_1.0.0-beta.5.md).

### Downloads (1.0.0-beta.5)

| Platform | Downloads |
| --- | --- |
| **macOS Universal (Intel + Apple Silicon)** | **[PubCraft.app ZIP](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.5/PubCraft-1.0.0-beta.5-macos-universal.app.zip)** · [DMG app](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.5/PubCraft-1.0.0-beta.5.dmg) · [PKG installer](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.5/PubCraft-1.0.0-beta.5.pkg) · [Portable tools](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.5/PubCraft-1.0.0-beta.5-macos.tar.gz) |
| Windows x64 | [Installer](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.5/PubCraft-Setup-1.0.0-beta.5.exe) · [Portable ZIP](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.5/PubCraft-1.0.0-beta.5-windows-x64.zip) |
| Linux x64 | [AppImage](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.5/PubCraft-1.0.0-beta.5-x86_64.AppImage) · [Debian/Ubuntu](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.5/PubCraft-1.0.0-beta.5-linux-amd64.deb) · [Fedora (.rpm)](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.5/PubCraft-1.0.0-beta.5-fedora-x86_64.rpm) · [Portable archive](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.5/PubCraft-1.0.0-beta.5-linux-x64.tar.gz) |

[Release notes and all files](https://github.com/massigent/PubCraft/releases/tag/v1.0.0-beta.5) · [SHA-256 checksums](https://github.com/massigent/PubCraft/releases/download/v1.0.0-beta.5/checksums-sha256.txt) · [Italiano](README.it.md) · [Report a problem](https://github.com/massigent/PubCraft/issues/new?template=bug_report.md)

Previous release (fallback): [beta.4 downloads and notes](https://github.com/massigent/PubCraft/releases/tag/v1.0.0-beta.4).

**Linux installation:** use the AppImage, the Debian/Ubuntu package or the portable archive. **Fedora (.rpm):** `sudo dnf install ./PubCraft-1.0.0-beta.5-fedora-x86_64.rpm`.

**Mac installation:** extract the app ZIP and drag `PubCraft.app` into Applications, or use the DMG as usual. **macOS 13 Ventura or newer; no Rosetta required.** The launcher, CLI, GUI and PDF helper all include both CPU architectures. Quit the old app before replacing it.

Beta.5 fixes preview links with `target="_blank"` and unsaved-draft confirmation after a web-process failure in the native Linux window. It also splits `main.go`, `app.js` and `pubcraft.c` into focused files with no intended behaviour change. Windows still uses the browser. Beta.5 Linux physical-desktop/package checks and the macOS manual GUI checklist are pending; see the [validation record](docs/RELEASE_VALIDATION_1.0.0-beta.5.md). Keep backups and a separate copy of the book. PDF generation still requires a suitable configured renderer.

> **macOS Security Notice (Gatekeeper / "Move to Trash"):**  
> PubCraft is a free open-source project with an ad-hoc code signature and is not enrolled in the paid Apple Developer Program ($99/year) or notarized by Apple. On first launch, macOS (especially Sonoma and Sequoia) may block the application with a false-alarm dialog: *"PubCraft is damaged and cannot be opened. You should move it to the Trash."*  
> **The application is intact and not damaged.** To clear the quarantine flag set by macOS on downloaded files and open it normally:
> 1. Drag `PubCraft.app` to your `/Applications` folder.
> 2. Open **Terminal** and run:
>    ```sh
>    xattr -cr /Applications/PubCraft.app
>    ```
> 3. Launch PubCraft normally with a double-click. *(Alternatively, if shown the standard Gatekeeper prompt, you can open System Settings → Privacy & Security and click "Open Anyway").*

The app is ad-hoc signed, not Developer ID signed/notarized; PKG and Windows installer are not publisher-signed. Use the official release and verify its checksums. GitHub's “Source code” downloads are not ready-to-run apps.

![PubCraft editor and styled book preview](docs/media/pubcraft-editor.png)

## What's new?

**Beta.5:** internal refactoring split `main.go`, `app.js` and `pubcraft.c` into focused source files, with no intended behaviour change. On Linux, preview links with `target="_blank"` now open in the native window, and a dead web process no longer closes the window without confirmation while other tabs have unsaved drafts. A possible crash on Linux systems with older GLib (such as Ubuntu 22.04) is also fixed. Physical-desktop/package validation and the macOS manual GUI checklist are pending; Windows still uses the browser.

<details>
<summary>Earlier releases</summary>

**Beta.4:** the first native Linux app window (GTK 3 + WebKitGTK), with confirmation before closing unsaved drafts.

**Beta.3:** `PubCraft.app` opens the editor in a native AppKit/WKWebView window, with app menus, project opens routed to the resident editor, secondary windows, native download handling, and startup/close error messages. The GUI child process stops with the launcher. Universal 2 and macOS 13+ remain mandatory for every executable and package.

**Beta.2:** protects your text and files: a title no longer changes the chapter type by accident, mid-line images are exported, a failed EPUB export keeps the previous file, your own `book.yaml` chapter keys survive, and page numbers with `frontmatternumbers: roman` + `chapterstart: right` are correct. **Before updating an existing book, read the [beta.2 notes](RELEASE_NOTES_1.0.0-beta.2.md).**

**Beta.1 (first beta):** the first beta on the way to 1.0.0 — more stable than the alpha prototype, not the final release. It fixes the built-in file/folder picker (`~` and Home button, localized XDG Desktop/Documents/Downloads folders, filter reset on navigation, the Up button goes to the real parent, navigable symlink directories, Enter in the filter) and adds an official **Fedora x86_64 RPM** package (`sudo dnf install ./PubCraft-1.0.0-beta.1-fedora-x86_64.rpm`).

**Alpha.8 (print layout update):** a full review of printing, table of contents and page numbering. The CLI print path no longer leaves hidden page-map markers or wrong TOC numbers; fixed book strings (TOC title, rights page) follow the book language. New print options: running heads with the chapter title (`runningheads`), roman front-matter folios (`frontmatternumbers`), chapters always starting on a right-hand page (`chapterstart: right`), front matter printed before the TOC, and italic/bold Markdown in chapter titles. The GUI gains a chapter version-conflict dialog, safer Markdown image import and notes, a KDP 828-page warning, and much lighter live synchronization (SSE watcher, statistics cache, viewport-only PDF rendering in Watch).

**Alpha.7 (robustness update):** fourteen real defects fixed across the CLI and the GUI, found in a full code-review pass — no new user-facing features. The CLI now writes a real `dcterms:modified` EPUB timestamp, bounds the KDP gutter recalculation (a book on a band boundary can no longer rebuild forever), keeps the `export-md` round-trip faithful (prose lines that merely start with `>`, `-`, a numbered item, `|`, a heading, a fence or an image are no longer re-interpreted as structure), accepts longer front-matter closing lines, accepts legitimate file names like `Part..1.md`, lists archives on Windows, validates the `bleed:` option like the `toc:` ones and hardens the binary-plist parser. The GUI fixes Windows process detection (single-instance reuse and preview cleanup work again), aligns chapter reordering to the open project, extends the CSRF middleware coverage, cleans up the recents filter and gives large builds a 5-minute budget. New C test suites and Go tests lock all of this in.

**Alpha.6 (stability update):** reinforced stability. A consistent section-type policy across the printed TOC, EPUB nav.xhtml and toc.ncx (per-format inclusion matrix, opt-in subheads, unknown types reported as warnings and paginated as normal chapters), CLI/GUI/`book.yaml` loading and validation parity for the `toc:` boolean options, PDF index-page cache keyed on the rendering environment so a changed setup cannot reuse stale page numbers, and a publication guard: a failed candidate PDF build keeps the previously published PDF untouched. The publication preview now warns when source files changed since the last render. The test hygiene pass consolidates 19 browser runners, and the AppImage tooling is pinned to appimagetool 1.9.1.

**Included from alpha.5:** corkboard drag-anywhere and non-destructive folder ↔ `book.yaml` synchronization.

**Alpha.4:** restored and expanded chapter reordering across views. Seamless up/down move arrows in the chapter list sidebar; previous/next move arrows and smooth drag-and-drop on the Corkboard (Lavagna) with zero accidental edit navigation and immediate persistence to `book.yaml`.

**Included from alpha.3:** Universal 2 Mac app and portable tools (Intel + Apple Silicon native, no Rosetta required, macOS 13+ minimum).

See the [beta.5 notes](RELEASE_NOTES_1.0.0-beta.5.md), the [beta.4 notes](RELEASE_NOTES_1.0.0-beta.4.md), the [beta.3 notes](RELEASE_NOTES_1.0.0-beta.3.md), the [beta.2 notes](RELEASE_NOTES_1.0.0-beta.2.md), [beta.1 notes](RELEASE_NOTES_1.0.0-beta.1.md), [alpha.8 notes](RELEASE_NOTES_1.0.0-alpha.8.md), [alpha.7 notes](RELEASE_NOTES_1.0.0-alpha.7.md), [alpha.6 notes](RELEASE_NOTES_1.0.0-alpha.6.md), [alpha.5 notes](RELEASE_NOTES_1.0.0-alpha.5.md), [alpha.4 notes](RELEASE_NOTES_1.0.0-alpha.4.md), [alpha.3 notes](RELEASE_NOTES_1.0.0-alpha.3.md), [full alpha.2 changes](RELEASE_NOTES_1.0.0-alpha.2.md), [changelog](CHANGELOG.md), [alpha.8 validation record](docs/RELEASE_VALIDATION_1.0.0-alpha.8.md), the [alpha.7 validation record](docs/RELEASE_VALIDATION_1.0.0-alpha.7.md), the [alpha.6 validation record](docs/RELEASE_VALIDATION_1.0.0-alpha.6.md) and the [alpha.5 validation record](docs/RELEASE_VALIDATION_1.0.0-alpha.5.md).

</details>

## What's next

PubCraft is moving toward 1.0.0. Open items, without promised dates:

- **Linux:** broader hands-on testing on real desktops. The beta.4 Fedora RPM had a first informal run by the maintainer that went well; beta.5 has not had one yet.
- **macOS:** the manual GUI checklist on real Intel and Apple Silicon Macs.
- **Windows:** a native app window (today the editor opens in the browser).

Tried it on your system? [Tell us how it went](https://github.com/massigent/PubCraft/issues): successes are as useful as bug reports.

## Why PubCraft?

- **Portable projects:** Markdown chapters, YAML metadata and local images, editable in PubCraft or another editor.
- **Local-first:** no PubCraft account or cloud backend. External AI clients connected through MCP have their own privacy practices.
- **Supported imports:** Vellum, Scrivener, DOCX, ODT, Markdown and PDF. Conversion is not an exact reproduction of every source feature; inspect the result.
- **Writing and publishing:** chapter organization, notes, manuscript preview, typography controls and explicitly generated EPUB/PDF publication previews.
- **Print:** HTML/PDF with trim and bleed controls. PDF generation requires an available supported renderer; pagination and appearance can vary. The produced PDF is checked page by page against the requested format (trim plus bleed, ±1 point): a renderer that ignores the page size (an unpaginated single-page snapshot) makes the build fail with an explicit message instead of publishing the file, and the page-number cache is left untouched.
- **Automatic table of contents:** generated in EPUB (hierarchical nav.xhtml + toc.ncx), in the HTML export, and in the printed index with page numbers measured on the real PDF. Configure subheadings and page numbers in `book.yaml`:

  ```yaml
  toc:
    subheads: true       # nested h3 subheadings in the TOC (default: false)
    pagenumbers: false   # page numbers in the printed TOC (default: true)
  ```

  Boolean options accept `true/false`, `yes/no`, `on/off` and `1/0`; an empty value, `~` or `null` keeps the default, and an invalid value is an explicit error in both the GUI and the CLI.

  In print, `chapterstart: right` starts main chapters on odd (recto) pages, inserting unnumbered blank pages when needed; the default is `any` (chapters start on any page, as before). An invalid value is an explicit error in both the GUI and the CLI:

  ```yaml
  chapterstart: right   # right = odd page (recto); any = any page (default)
  ```

  Two further print options, both off by default so existing books print exactly as before:

  ```yaml
  runningheads: true         # author on even pages, chapter title on odd pages (default: false)
  frontmatternumbers: roman  # roman front matter, body restarts at 1 (default: none)
  ```

  With `runningheads: true`, even (verso) pages carry the author name (or the book title when the author is empty) and odd (recto) pages carry the current chapter title in plain text; front matter and blank pages have no running head. On engines that ignore `@page ...:first` (such as Chrome) the running head also appears on a chapter's opening page. With `frontmatternumbers: roman`, the opening pages are numbered i, ii, iii… (the title page and blank pages count but show no number), the body restarts at 1, and the printed TOC shows the body numbers (roman for front-matter entries). Invalid values are explicit errors in both the GUI and the CLI; `runningheads` accepts the same boolean spellings as `toc:` (`true/false`, `yes/no`, `on/off`, `1/0`).

  TOC entries render inline emphasis in HTML, print and EPUB navigation (links stay plain text, so no nested links) and plain text in `toc.ncx`.

  Chapter `type:` values are section-type strings: `chapter`, `dedication`, `epigraph`, `copyright`, `colophon` (alias of `copyright`), `about-author`, `acknowledgments`, `prologue`, `epilogue`, `preface`. The same policy table drives all three TOCs: in print, dedication, epigraph and copyright/colophon are front matter and stay out of the index, while in the EPUB nav.xhtml and toc.ncx they appear. Subheadings are opt-in (`toc.subheads`, default false). An unknown type is reported as a warning and paginated as a normal chapter; the value in `book.yaml` is never rewritten.

  The publication preview shows page numbers only after a print build has cached the page map; until then its TOC stays without numbers so the render is not paid twice.

- **Free/open source:** MIT code; fonts/dependencies retain separate licenses.

## Getting started

Launch the app and choose **New Book** or open a project folder. A book contains `book.yaml`, `.md`/`.markdown` chapters and optional `cover/` and `images/` folders. Keep the original and a separate backup.

```sh
# GUI and live Watch
pubcraftgui ./my-book
pubcraftgui --watch ./my-book

# CLI
pubcraft init ./my-book "My Book"
pubcraft build ./my-book ./my-book.epub --kindle
pubcraft build-print ./my-book ./print-output --trim 6x9 --pages 200 --pdf

# Vellum conversion
pubcraft export-md "./My Book.vellum" "./My Book-markdown"
```

The browser UI is served by a local process, not a hosted service. Other manuscript formats can be imported through the GUI. The GUI binary also exposes stdio MCP through `pubcraftgui --mcp`.

## Build and test

Source minimum for this release: `make`, a C compiler, Go 1.27.1+ and Python. Release builds use the pinned `.go-version`; the Windows desktop backend remains disabled and the Linux native window is enabled in tagged Linux builds, preferring GTK 3 + WebKitGTK 4.1/4.0 (`libgtk-3.so.0` + `libwebkit2gtk-4.1.so.0`/`4.0`) with GTK 4 + WebKitGTK 6.0 only when GTK 3 is absent and a close-confirmation helper exists (see [status](docs/desktop-window.md)). The Linux GUI does not need GTK headers or `pkg-config` to compile; Linux builds target glibc 2.35 or newer. Universal Mac packaging needs macOS SDK/signing tools and Python 3.12+; Fedora RPM packaging requires `rpm-build` (built in the `fedora:44` CI container).

```sh
make                       # native development tools, NOT a Mac release
make check                 # CLI, uncached Go race tests and release-guard tests
go -C src/pubcraftgui vet ./...
make pkg-macos             # Universal app + ZIP/DMG/PKG/portable tools
make pkg-fedora            # Fedora x86_64 RPM (rpm-build)
make verify-macos-release  # all formats, both slices, signatures and clean source
```

Read [AGENTS.md](AGENTS.md) and [docs/RELEASING.md](docs/RELEASING.md) before changing or publishing releases. Never reuse old executables or substitute native `make all` outputs for the Universal app. Native Intel/Apple Silicon, Linux and Windows checks live in [Release builds](.github/workflows/release-build.yml). See [tests/README.md](tests/README.md) for browser tests. Cross-compilation alone is not native execution or installation testing.

## Limits and feedback

Import conversion, typography and pagination depend on input, fonts, OS and renderer; EPUB readers may override typography. The WebKit helper produces a continuous snapshot, not certified multi-page KDP layout. Unsupported YAML update forms fail without changing the project. Linux ARM packages are not included; the Fedora RPM targets x86_64.

[Issues](https://github.com/massigent/PubCraft/issues), documentation, translations and testing contributions are welcome; see [CONTRIBUTING.md](CONTRIBUTING.md). Include version, OS and reproduction steps. **Never attach private manuscripts or copyrighted covers. Review diagnostic reports before sharing: automatic redaction is not a guarantee.**

## License

Code: [MIT](LICENSE). See [font notices](fonts/README.md) and [third-party licenses](third-party-licenses/) for resources with separate licenses.
