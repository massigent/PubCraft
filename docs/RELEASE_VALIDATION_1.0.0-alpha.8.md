# Release validation — 1.0.0-alpha.8 (validated pre-release)

**Status: validated alpha pre-release, not GA.** The alpha.8 sources (branch `release/1.0.0-alpha.8`) passed the full local cycle and all 5 native release-build/package jobs. Historical validation records (alpha.2–alpha.7) are unchanged.

## Source revision and provenance

- Validated source: commit `e121020cb8cb60733fbf7aa222355f93baa236ec`, with a clean tree at commit time.
- Native release builds and packages: workflow run [49022071100](https://github.com/massigent/PubCraft/actions/runs/49022071100), `head_sha` = `e121020…`. All 5 jobs succeeded:
  - Linux x64 build, test and packages (`ubuntu-22.04`);
  - Windows x64 build, smoke tests and packages (`windows-latest`);
  - one Universal 2 macOS artifact set (`macos-15`);
  - native tests of that same set on `macos-15-intel` (amd64);
  - native tests of that same set on `macos-15` (arm64).
- The previous run [49021582516](https://github.com/massigent/PubCraft/actions/runs/49021582516) on `cff9e3e` failed only in the two native macOS jobs, at CLI test 16. The cause was a GNU-only `sed -i` in the test script, not product code. Commit `e121020` made tests 16–17 portable (temp-file edit, `grep -e` alternatives) and changed nothing else.
- This record is added in a follow-up commit that changes documentation only. The release tag points at that commit. The downloadable assets come from the release-build run on the tagged commit, so binaries, tag and source revision coincide.

## Local cycle (development host, Linux x64, isolated HOME, synthetic books)

Run on the combined tree that became the alpha.8 sources:

- `make check` (C checks, CLI suite, Go tests) passed.
- `go vet ./...` was clean.
- Uncached `go test -race -count=1 ./...` passed.
- The PDF end-to-end Go tests with real headless Chromium 159 (`PUBCRAFT_E2E_PDF=1 -run E2E`) passed, with 8 passing and 1 skipped (the macOS-WebKit-only test). They include:
  - TOC numbers;
  - recto chapter starts across the 150-page KDP gutter band;
  - running heads;
  - roman front-matter folios.
- The full browser suite (`cd tests && npm test`, 23 runners) passed against a dedicated Chromium profile.
- Python release guards (`test_release_guards.py`) passed, and `scripts/check_release_version.py` reported PASS.
- `node --check` passed on `app.js` and `watch.js`.
- Manual PDF checks on synthetic books, using `pdftotext` folio extraction, all matched:
  - a 76-page book: 38/38 TOC entries correct;
  - a 163-page combined book (running heads, roman front matter, `chapterstart: right`, dedication, preface, emphasized title): 75/75 TOC entries correct, the body starting on an odd page, and no running-head errors.

## Skipped tests (environmental)

- Native Windows/macOS execution is performed by CI only.
- `TestImportScrivenerRealTemplate` and `TestInspectTemplateClean` need the external Scrivener fixture, which is not set.
- The macOS WebKit PDF test can only run on macOS.

## Honest limitations

- There is no claim of GA/stable status, distributor (KDP/IngramSpark) compliance, Developer ID signing or Apple notarization. macOS signing is ad-hoc and the Windows installer is unsigned.
- Chrome ignores `@page :first`, so the running head appears on chapter opening pages.
- Recto blank pages and TOC numbers require the GUI's measured print build or `--toc-pagemap`.
- `test_watch_performance.cjs` once timed out on a heavily loaded host. Its paged-mode wait now allows 90 s.
