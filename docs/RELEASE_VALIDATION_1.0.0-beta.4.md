# Release validation — 1.0.0-beta.4 (candidate; incomplete)

**Status: NOT validated and NOT published.** This is the preparation record for
the release branch. CI, tag, packages, checksums and publication are still
pending. Beta.3 remains the latest published release until all gates pass.

## Source and version

- Candidate version: `1.0.0-beta.4`; installer build number: `12`.
- Branch: `release/1.0.0-beta.4`, created from `finestra-nativa` commit
  `a7f6ba0` ("Allow native window to start at /watch instead of rejecting it").
- Final release commit, tag `v1.0.0-beta.4`, CI run IDs, package provenance and
  SHA-256 checksums: pending. Nothing was pushed or published in this pass.

## Local checks actually run

Run on the local Debian x86_64 host with the pinned Go 1.27.3 toolchain on
`PATH` and the local `zip` shim used by the existing test suite:

- `python3 scripts/check_release_version.py` — passed for `1.0.0-beta.4` /
  build `12`.
- `git diff --check` — passed.
- `node --check src/pubcraftgui/web/static/app.js` and
  `node --check src/pubcraftgui/web/static/watch.js` — passed.
- `go -C src/pubcraftgui vet ./...` — passed.
- `make check` — passed: C core checks, `tests/test_cli.sh build/pubcraft`,
  `go test -race -count=1 -v .`, `go test -tags webview -race -count=1 .`,
  `go vet -tags webview ./...` and the Python release-guard suite (22 tests).
  In the verbose run, optional private Scrivener template tests and the opt-in
  `PUBCRAFT_E2E_PDF=1` PDF-renderer tests were skipped because their fixtures
  and renderer are not configured.
- Windows cross-compilation checks (build/tests compile only, not executed on
  Windows): `GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go -C src/pubcraftgui
  build -tags webview ...`, `... test -tags webview -c ...` and
  `... vet -tags webview ./...` — passed.

## Windows workflow check

In `.github/workflows/release-build.yml`, the Windows job builds the GUI with
`-tags webview`, runs `go test -tags webview -count=1 ./...`, `go vet -tags
webview ./...`, and `scripts/smoke_release.py` with
`PUBCRAFTGUI_NO_BROWSER=1`. In this source tree
`windowsDesktopNativeSafetyBlocked` keeps `nativeDesktopEnabled()` false and
`serveApplication` delegates directly to `serveBrowser`; the smoke script does
not expect a window or an instance lock. POSIX-shell-only Go test fixtures were
marked to skip on Windows, and `TestServeApplicationWithoutWindow` exercises
both browser and "native requested" paths without requiring a window. The
actual Windows CI job has not run yet and remains to be verified after push.

## Not yet executed / to do

- Push of `release/1.0.0-beta.4` and the `Release builds` workflow (Linux x64,
  Fedora RPM, Windows x64, Universal 2 macOS build and native Intel/Apple
  Silicon tests) — pending.
- Linux native-window Xvfb suite (`PUBCRAFT_NATIVE_SMOKE=1`) — not rerun in
  this pass (no Xvfb/Openbox in this environment); CI job pending. The existing
  branch evidence is Xvfb-only.
- Real Linux desktop testing (physical X11 and Wayland/GTK 4), package install
  and AppImage entry-point checks — not performed.
- Native Windows smoke, portable/installer checks and disposable silent install
  — pending in CI; no runtime execution on Windows in this pass.
- Universal macOS build, `make verify-macos-release`, native Intel/Apple Silicon
  package tests and the manual Mac GUI checklist — pending; no macOS artifacts
  exist yet.
- Browser suite (`make check-browser`), EPUBCheck and manual installation tests
  — not rerun in this pass.
- Release asset contents, signatures, sizes and SHA-256 digests — pending;
  record them and freeze the download links only after all CI and native gates
  succeed.

## Signing

macOS builds remain ad-hoc signed, not Developer ID signed or notarized. The
PKG, Windows installer and RPM remain unsigned unless separately signed.
