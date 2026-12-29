# Release validation — 1.0.0-beta.3 (candidate; incomplete)

**Status: NOT validated and NOT published.** This is a progress record for the candidate branch, not a release approval. Keep beta.2 as the latest public release until every required gate succeeds.

## Source and version

- Candidate version: `1.0.0-beta.3`; installer build number: `11`.
- Candidate branch: `release/1.0.0-beta.3`.
- Final commit, tag, build provenance, packages, and checksums: pending.

## Local checks run on Debian x86_64

- `make check` — passed on rerun with the cached pinned Go toolchain added to `PATH`. The first attempt stopped because Go was not on the default `PATH`; no Mac SDK or signing tools are present on this host.
- `go -C src/pubcraftgui vet ./...` — passed.
- `go -C src/pubcraftgui test -race -count=1 ./...` — passed. Optional private Scrivener template tests and opt-in PDF-renderer E2E tests were skipped because their fixtures/renderer are not configured.
- `bash tests/test_cli.sh build/pubcraft` — passed.
- `python3 -m unittest discover -s tests -p test_release_guards.py` — 18 tests passed.
- `node --check src/pubcraftgui/web/static/app.js` and `node --check src/pubcraftgui/web/static/watch.js` — passed.

## Required checks not run / pending

- `python3 scripts/check_release_version.py` for beta.3 markers — pending.
- Browser suite (`make check-browser`) — not run in this pass.
- Linux, Fedora, and Windows release workflow/package jobs — pending on GitHub Actions.
- Universal macOS build and `make verify-macos-release` — not run; this Linux host has no macOS SDK or Apple signing tools.
- Native macOS package jobs on Intel and Apple Silicon — pending; no artifacts were built or tested here.
- Manual macOS GUI checklist on actual Intel and Apple Silicon Macs — pending. It must use the same candidate app artifacts and synthetic projects.
- Download/package contents, signatures, hashes, and release asset checks — pending because no beta.3 packages exist.

Do not create/publish the beta.3 release or update public download links until the CI and manual native gates above are complete. macOS ad-hoc signing is not Developer ID signing or notarization.
