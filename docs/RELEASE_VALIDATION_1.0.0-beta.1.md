# Release validation — 1.0.0-beta.1 (official beta, not pre-release)

**Status: official beta release, not GA and not the final 1.0.0.** `1.0.0-beta.1` is the
first beta after `1.0.0-alpha.8` (`BUILD_NUMBER` 9). It was published with
`prerelease=false` as an **explicit maintainer decision by Massimo**. This is a
conscious deviation from `docs/RELEASING.md` §5.3, which prescribed publishing a
draft pre-release; the maintainer chose an official non-pre-release beta instead.
It is still beta software and does not claim to be the definitive 1.0.0 release.

## Source revision and provenance

- Validated source: commit `1fc7d7944ca8f8fa089a105f572c7bea2353b393` = tag
  `v1.0.0-beta.1` on `massigent/PubCraft`, with a clean working tree.
- This validation record is a **documentation-only follow-up commit** on `main`
  after the validated source and tag; it changes no source, version or assets.
- Downloadable release assets come from workflow run
  [49848193232](https://github.com/massigent/PubCraft/actions/runs/49848193232)
  (`Release builds`) with `head_sha` = `1fc7d79`. All 6 jobs completed with
  `conclusion=success`:
  - Linux x64 build, tests and packages (`ubuntu-22.04`);
  - Windows x64 build, smoke tests and packages (`windows-latest`);
  - Fedora x64 RPM (`fedora:41` container: build, real `dnf install`, `rpm -V`,
    and clean removal);
  - one Universal 2 macOS artifact set (`macos-15`);
  - native macOS tests of that same set on `macos-15-intel` (amd64);
  - native macOS tests of that same set on `macos-15` (arm64).
- The native proof files `macos-native-amd64.json` and `macos-native-arm64.json`
  report `version: "1.0.0-beta.1"`, `required_architectures: ["x86_64", "arm64"]`,
  `native_smoke: true`, `source_commit: 1fc7d79…`, and identical SHA-256 hashes
  for `pubcraft`, `pubcraftgui`, `pubcraft-html2pdf` and `pubcraft-launcher`
  across both jobs.

## CI history before the green run

- Run `49839785599` (`c73fe82`): Linux and Windows were green; the Fedora RPM
  job failed during the build with `error obtaining VCS status: exit status 128`
  (Go VCS stamping; git dubious-ownership/`safe.directory` issue in the
  container). Its macOS build job was cancelled and the native macOS jobs were
  skipped. Commit `136a676` fixed the Fedora job by configuring
  `safe.directory` for Go VCS stamping, without using `-buildvcs=false`.
- Run `49842254862` (`136a676`, with the `safe.directory` fix): Linux, Windows
  and Fedora were green; only the macOS build job was cancelled without an
  assigned runner (hosted macOS runner capacity), and both dependent native
  macOS jobs were skipped, not product code.
- Run `49843895182` (`bf10635`): Linux, Windows and Fedora were green; the macOS
  build job was likewise not acquired by a hosted runner and concluded without
  execution (cancelled) for hosted macOS runner capacity, with both native
  macOS jobs skipped; no product-code failure.
- Run `49848193232` (`1fc7d79`, empty retrigger) was green with all 6 jobs
  successful.
- Additional branch commits: `136a676` (Fedora git `safe.directory`), `bf10635`
  (declare `cpio` explicitly in Fedora job prerequisites), `1fc7d79` (empty
  retrigger).

## Local verification performed on the tree

- `make check` PASS: C core checks, CLI suite, uncached Go
  `test -race -count=1`, and 15 Python release guards.
- `go -C src/pubcraftgui vet ./...` PASS.
- `node --check` on `app.js` and `watch.js` PASS.
- Full browser suite (24 runners) against a dedicated headless Chromium 159:
  all passed. **Honest note:** in the full parallel run
  `test_watch_performance.cjs` hit the 90 s timeout under load and passed on
  isolated re-run; `test_chapter_conflict.cjs` also passed on isolated re-run.
- `python3 scripts/check_release_version.py` PASS.
- Local portable `tar.gz` and DEB preparation verified with
  `tests/check_packages.py`, `dpkg-deb`, archive extraction and
  `scripts/smoke_release.py`.
- Cross-builds `GOOS=darwin` and `GOOS=windows` PASS.
- Universal check of the 3 Mach-O binaries in the macOS portable archive with
  `scripts/macos_arch.py` PASS.
- Pre-publication and post-publication verification: all 11 remote asset
  SHA-256 digests matched the local reference files (including the checksums
  file); public unauthenticated download URLs returned HTTP 200 with matching
  `Content-Length`; the checksums file and RPM were re-downloaded without a
  token and matched local SHA-256.

## Not executed locally

- Native RPM, AppImage, Windows and macOS smoke tests: executed by the native CI
  jobs on the exact published artifacts.
- Opt-in tests `TestImportScrivenerRealTemplate` and `TestInspectTemplateClean`
  (external fixture absent) and PDF E2E tests (`PUBCRAFT_E2E_PDF=1`).
- `check_macos_universal.py` DMG/PKG verifier requires macOS; it was run by the
  native CI jobs on the same bytes.

## Signing and compatibility disclosures

- The macOS app is **ad-hoc signed only**: it is **not** Developer ID signed and
  **not** notarized by Apple.
- The PKG installer and Windows installer are unsigned by the publisher.
- The Fedora RPM is an unsigned community package.
- Never describe these build artifacts as Apple-approved or publisher-signed.
- The macOS artifacts target Universal 2 (Intel x86_64 + Apple Silicon arm64),
  minimum macOS 13.0; Universal 2 removes the Rosetta requirement but does not
  provide notarization.
