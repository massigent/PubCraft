# Release validation — 1.0.0-beta.2

Published on 2026-12-27 with `prerelease=false`, following the maintainer's
choice for beta.1 (a deviation from `docs/RELEASING.md` §5.3). Beta software,
not the final 1.0.0.

## Source and provenance

- Tag `v1.0.0-beta.2` = commit `df7da72db82190930894a408a4f7346fceec919e` (build 10).
- Assets come from the `Release builds` run `52143959936` on that commit; all six
  jobs succeeded: Linux x64, Fedora 41 RPM, Windows x64, Universal macOS build,
  native macOS tests on Intel and on Apple Silicon.
- The Go binaries report `vcs.revision=df7da72…`, `vcs.modified=false`; both
  macOS proof files report the same source commit and executable hashes.
- That commit also carries a maintainer edit to `AGENTS.md` (model rules), which
  does not affect the binaries.

## Earlier runs

- macOS arm64 runner not acquired (capacity) on one run.
- MSYS2 removed `mingw-w64-x86_64-nsis`; NSIS now comes from UCRT64.
- The static Linux job caught a use-after-free in Vellum image lookup (present
  before this release), fixed in `4cee5ae`.
- `ci.yml` used Go 1.23; it now reads `.go-version`.

## Local checks

`make check`, `go vet`, print end-to-end tests with Chromium and the browser suite
passed on the source tree. Emphasis rendering matched commonmark.js on 200,000
random inline strings. An external model review ran several rounds; its last
round raised two points: a caption ending in a backslash (fixed afterwards and
covered by a test, not re-reviewed) and long untyped front-matter titles
(accepted, documented in the release notes).

`tests/check_packages.py` was run by the CI jobs; locally, executables inside the
downloaded packages were compared by SHA-256 with the raw CI binaries. Remote
asset digests matched the local files before publication; public URLs returned
HTTP 200.

## Not executed

EPUBCheck; manual installation on physical Windows or macOS machines.

## Signing

macOS builds are ad-hoc signed, not Developer ID signed or notarized. The PKG,
Windows installer and RPM are unsigned.

## SHA-256

```
d38bce1fd0849a9a53bf8501f1c6d76491044f6d0908283b4302d3860ac7d332  PubCraft-1.0.0-beta.2.dmg
ab6b69e301971f426a77ca6ca927ab0f538894325b98a1bbdeb7ac18a330d65b  PubCraft-1.0.0-beta.2-fedora-x86_64.rpm
f3c830b137d2ddf81ce59f1360d1bf12e6de2b1c6838148ca6d2ac218eda68c8  PubCraft-1.0.0-beta.2-linux-amd64.deb
8cd338ea089548010dfb990492de2f4eca5c341082541c6e7f83471e04a46b0e  PubCraft-1.0.0-beta.2-linux-x64.tar.gz
ef105169fa4d66a828373facfac054009719e8ba7fe90572826b71ea15cf42de  PubCraft-1.0.0-beta.2-macos.tar.gz
4bda4fdfa35a5d7f19c993b1cabfd38c94c171fff90b7b59b643b2b4579cebe6  PubCraft-1.0.0-beta.2-macos-universal.app.zip
3cb826780c21309ee8040ea7e3747e38dc99944a038572850ea007af4e9567a5  PubCraft-1.0.0-beta.2.pkg
9c8dcdb345cc514050a741cc9c028f1405563c83206323f6bb3d5c47c6128a7b  PubCraft-1.0.0-beta.2-windows-x64.zip
99af5c7112adf027e2fcdd91b9c23b49e1ef9d688140f7605a778410867f3273  PubCraft-1.0.0-beta.2-x86_64.AppImage
81b007cd782f5f574d2d045e67522c2fdd32a9a64e802bad84cc23fb45b42299  PubCraft-Setup-1.0.0-beta.2.exe
```
