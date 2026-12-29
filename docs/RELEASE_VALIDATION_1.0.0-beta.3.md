# Release validation — 1.0.0-beta.3

Published on 2026-12-29 with `prerelease=false` and marked latest, following the
maintainer's choice for beta.1 and beta.2 (a deviation from
`docs/RELEASING.md` §5.3). Beta software, not the final 1.0.0.

## Source and provenance

- Tag `v1.0.0-beta.3` = commit `f0f0154f44659ccd347378288a593e82ac5a944d` (build 11).
- Assets come from the `Release builds` run `52606529604` (run #36) on that exact
  commit. All six jobs succeeded from the same commit: Linux x64, Fedora 41 RPM,
  Windows x64, one Universal 2 macOS build, and the native macOS package tests on
  both Intel (`x86_64`) and Apple Silicon (`arm64`).
- The Universal build job was moved from `macos-15` to the documented
  `macos-15-intel` runner after repeated hosted macOS arm64 capacity queue
  timeouts (`52600484424`, `52603677769`); the native arm64 test job still ran on
  `macos-15`, and no architecture, signature or minimum-OS guard was changed.
- The Go binaries report `vcs.revision=f0f0154…` and `vcs.modified=false`. Both
  macOS proof files (`macos-native-amd64.json`, `macos-native-arm64.json`) report
  the same source commit and executable SHA-256 hashes for `pubcraft`,
  `pubcraftgui`, `pubcraft-launcher` and `pubcraft-html2pdf`.

## Earlier candidate runs

- `52541654319` and `52585494699`: Linux, Fedora and Windows jobs passed; the
  macOS build job was cancelled without a runner and both native Mac jobs were
  skipped.
- `52600484424` and `52603677769`: same runner-capacity failure on `macos-15`
  before the build runner was switched to `macos-15-intel`.

## What was verified

- Local Linux checks recorded for this source tree: `make check`,
  `go -C src/pubcraftgui vet ./...`, `go -C src/pubcraftgui test -race -count=1`
  and `bash tests/test_cli.sh build/pubcraft` passed; `node --check` for
  `app.js` and `watch.js` passed; 18 Python release-guard tests passed.
- `python3 scripts/check_release_version.py` passed for `1.0.0-beta.3` / build 11.
- Linux, Fedora and Windows CI jobs built native binaries, ran smoke checks, and
  validated the portable archives, DEB, AppImage, RPM and Windows installer
  (including a disposable silent install).
- The native macOS jobs verified all four package formats, both slices, code
  signatures, minimum macOS 13, package executable hashes, native launcher
  startup/lifecycle on Intel and Apple Silicon, and the CLI/GUI/PDF helper.
- Locally, downloaded CI artifacts were checked against the raw build binaries:
  `tests/check_packages.py` passed for the Linux portable archive, Windows
  portable ZIP and macOS portable archive against the downloaded raw binaries;
  the three macOS executables in the portable archive are Universal 2
  (`x86_64` + `arm64`). DEB and AppImage binaries matched the raw Linux binaries.
  The Fedora RPM contains its separately compiled Fedora C binary and was
  validated by the Fedora CI job.
- `gh release view` body matched `RELEASE_NOTES_1.0.0-beta.3.md`. All 11 remote
  assets matched local sizes and SHA-256 digests through the API and through
  downloads of their public release URLs.

## Not executed

- Full manual Mac GUI checklist on physical Intel and Apple Silicon machines with
  synthetic projects (startup/window, edit/save/conflict, secondary windows,
  downloads/dialogs) — not performed in this release pass. The automated native
  CI launcher smoke is not a substitute.
- EPUBCheck and manual installation on physical Windows or macOS machines.
- Browser suite (`make check-browser`) was not rerun in the final release pass.
- Optional private Scrivener template tests and opt-in PDF-renderer E2E tests
  were skipped because their fixtures/renderer are not configured.

## Signing

macOS builds are ad-hoc signed, not Developer ID signed or notarized. The PKG,
Windows installer and RPM are unsigned.

## SHA-256

```
3fd3a3ec8c5c66c91704c4406a0b61da500e8cb7e0d833b2f65218919bac97f1  PubCraft-1.0.0-beta.3.dmg
ae706c1831fb8c28e292e9828801fc33f19751bc54cb3dd872b6cde72e8f3814  PubCraft-1.0.0-beta.3-fedora-x86_64.rpm
9b5d6df048864ca8c3dd73bdf803f63082a1053b6e30948055c2baec025c114d  PubCraft-1.0.0-beta.3-linux-amd64.deb
8c490e29ea647eb8bcb4e5adbcdfc241c79c7f2eed6a64d2c24d32f1aa7a5261  PubCraft-1.0.0-beta.3-linux-x64.tar.gz
7eac0de7fcb909d89ca625205ef51f1aa1f2ca3a866050c2e14d4ce40789a4e2  PubCraft-1.0.0-beta.3-macos.tar.gz
64440dc2a0ff01a893b89adac3b231203126f051868400770d4215a64c6f8b3e  PubCraft-1.0.0-beta.3-macos-universal.app.zip
0fd2abee922615c2823c76be9a457de274778b67166a8ce9653d1575e779b5c0  PubCraft-1.0.0-beta.3.pkg
a2d16f64cfcfda30771ac6a016e2e32697d3b3ba62eb2dc6cf26526f416bb73f  PubCraft-1.0.0-beta.3-windows-x64.zip
2981985f2a48020f65e2aede47badbf80ef9f7f0f8302e5ac22acd766777ceaa  PubCraft-1.0.0-beta.3-x86_64.AppImage
72934aa575b2d8d54e13a1847d9b13706974cb9d51faeb65b40fa5b37bc18098  PubCraft-Setup-1.0.0-beta.3.exe
```
