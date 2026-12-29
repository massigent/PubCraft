# Release validation — 1.0.0-beta.3 (candidate; incomplete)

**Status: NOT validated and NOT published.** This is a progress record for the candidate branch, not a release approval. Keep beta.2 as the latest public release until every required gate succeeds. Linux, Fedora, and Windows CI jobs passed, but the Universal macOS build job was cancelled and both native Mac jobs were skipped.

## Source and version

- Candidate version: `1.0.0-beta.3`; installer build number: `11`.
- Candidate branch: `release/1.0.0-beta.3`.
- Candidate source tested by GitHub Actions: commit `66cc0808e741d4f8b3e191934aee006952a65a60` (run `52541654319`, run #32).
- Final release tag, clean final release commit, package provenance, and checksums: pending.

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
- Linux x64, Fedora x64, and Windows x64 release workflow/package jobs — passed in GitHub Actions run `52541654319` on commit `66cc0808e741d4f8b3e191934aee006952a65a60`; artifacts were uploaded as `release-linux-x64`, `release-fedora-x64`, and `release-windows-x64`.
- Universal macOS build and `make verify-macos-release` — cancelled in GitHub Actions run `52541654319`; this Linux host has no macOS SDK or Apple signing tools.
- Native macOS package jobs on Intel and Apple Silicon — skipped because the dependent Universal build was cancelled; no macOS artifacts were produced or tested.
- Manual macOS GUI checklist on actual Intel and Apple Silicon Macs — pending. It must use the same candidate app artifacts and synthetic projects.
- Linux/Windows/Fedora candidate artifact contents can be tested from the Actions artifacts. macOS package contents/signatures/hashes and all public release asset checks remain pending; there are no beta.3 macOS packages or published release assets.

Do not create/publish the beta.3 release or update public download links until the CI and manual native gates above are complete. macOS ad-hoc signing is not Developer ID signing or notarization.
