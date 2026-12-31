# Release validation — 1.0.0-beta.4 (candidate; incomplete)

**Status: NOT validated and NOT published.** This is the preparation record for
the release branch. CI, tag, packages, checksums and publication are still
pending. Beta.3 remains the latest published release until all gates pass.

## Source and version

- Candidate version: `1.0.0-beta.4`; installer build number: `12`.
- Branch: `release/1.0.0-beta.4`, created from `finestra-nativa` commit
  `a7f6ba0` ("Allow native window to start at /watch instead of rejecting it"),
  plus the review fixes committed after `b72ec1d` on this branch.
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
- Targeted static Node VM tests — passed: `tests/test_desktop_drafts.cjs`,
  `tests/test_close_state.cjs`, `tests/test_preview_links.cjs`,
  `tests/test_sync_performance.cjs`.
- `go -C src/pubcraftgui vet ./...` (no webview tag) — passed.
- `go -C src/pubcraftgui vet -tags webview ./...` — passed.
- `make check` — passed with the local `zip` shim on `PATH`: C core checks,
  `tests/test_cli.sh build/pubcraft`, `go test -race -count=1 -v .`,
  `go test -tags webview -race -count=1 .`, `go vet -tags webview ./...` and
  the Python release-guard suite (23 tests). In the verbose run, optional
  private Scrivener template tests and the opt-in `PUBCRAFT_E2E_PDF=1`
  PDF-renderer tests were skipped because their fixtures and renderer are not
  configured.
- Linux native-window Xvfb suite — passed: all 22 `^TestNative` tests ran
  individually with `PUBCRAFT_NATIVE_SMOKE=1` under Xvfb plus Openbox
  (`NATIVE_SUMMARY ran=22 failed=0`), including the startup fallback/lock
  descriptor check and the native window close, renderer-death, timeout,
  export and watch-path tests.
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
- CI native-window job for the pushed branch — pending (the local Xvfb suite
  above is not a physical-desktop or package test).
- Real Linux desktop testing (physical X11 and Wayland/GTK 4), package install
  and AppImage entry-point checks — not performed.
- Native Windows smoke, portable/installer checks and disposable silent install
  — pending in CI; no runtime execution on Windows in this pass.
- Universal macOS build, `make verify-macos-release`, native Intel/Apple Silicon
  package tests and the manual Mac GUI checklist — pending; no macOS artifacts
  exist yet.
- Full browser/CDP suite (`make check-browser`), EPUBCheck and manual
  installation tests — not run in this pass; only the targeted static Node VM
  checks listed above were run.
- Release asset contents, signatures, sizes and SHA-256 digests — pending;
  record them and freeze the download links only after all CI and native gates
  succeed.

## Signing

macOS builds remain ad-hoc signed, not Developer ID signed or notarized. The
PKG, Windows installer and RPM remain unsigned unless separately signed.
