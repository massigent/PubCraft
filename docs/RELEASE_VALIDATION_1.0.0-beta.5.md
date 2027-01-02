# Release validation — 1.0.0-beta.5

Prepared for source version `1.0.0-beta.5`, installer build number `13`. This is a preparation record, not evidence of publication. Release assets, tag, CI results and artifact digests have not been established here.

## Source and version

- Version: `1.0.0-beta.5`; installer build number: `13`.
- Release commit and tag: **PENDING** (not created; no commit or tag was made for this preparation).
- `python3 scripts/check_release_version.py` — **PASSED**: release version markers match `VERSION` and `BUILD_NUMBER`.
- `git diff --check` — **PASSED**.

## Local checks

- `python3 -m unittest discover -s tests -p test_release_guards.py` — **PASSED**: 32 tests.
- `make check` — **PASSED** (Linux x86_64, Go 1.27.3).
- `go -C src/pubcraftgui vet ./...` and `go -C src/pubcraftgui vet -tags webview ./...` — **PASSED**.
- JavaScript syntax checks — **PASSED**.
- Browser/CDP suite (`npm test`, headless Chromium 156) — **PASSED**.
- Linux native-window tests, including preview-link and dead-web-process/other-tab draft scenarios — **PENDING**.
- Native Linux, Windows and macOS build/package checks — **PENDING**.

## First release CI run (`8ab92b0`, run 53118785981)

- macOS build and both native macOS jobs, Windows and Fedora jobs: passed.
- Linux job: **FAILED** in `TestNativeDesktopAllowedLinksOpenBrowser` with a Go runtime crash (`unknown caller pc`). No artifacts from this run are published.
- Local reproduction of that test (Xvfb + openbox, same Go 1.27.3): 0 failures in 125 runs. The later finding below identifies the cause.

## Second failed release CI run (`fbf34a7`, run 53120816060)

- The Linux native-window test failed again. On GLib older than 2.74, GLib replaces Go's SIGCHLD handler with one lacking `SA_ONSTACK`; a child exit can then corrupt a small goroutine stack and crash the process.
- A first proposed fix was rejected in review (GLib `ECHILD` warnings, build failure on other architectures, no real-child test) and replaced.
- Final fix: stress test with Ubuntu's GLib 2.72.4 and fatal warnings crashed 5/30 times without it and 0/30 with it (a stress test without WebKit, not the full CI scenario). Regression test passed on GLib 2.72.4, 2.74.6 and 2.84.
- Local `make check` and `go vet` passed with the fix. Ubuntu 22.04 CI verification: **PENDING**.
- Accepted residual risk (second review): on GLib 2.74–2.80, if `pidfd_open` fails transiently after startup, an unsafe handler can stay until the next page load event.

## Artifact and platform validation

- Release CI and native Linux/Windows/macOS test jobs against the candidate artifacts — **PENDING**.
- macOS Universal 2 architecture, macOS 13 minimum, executable hashes, package contents and signatures — **PENDING**. macOS builds are expected to be ad-hoc signed, not Developer ID signed or notarized; this is not a claim that beta.5 artifacts have been built or inspected.
- Manual macOS GUI checklist — **PENDING / NOT DONE**.
- Windows uses the browser; no native Windows window is claimed.
- Downloaded assets, SHA-256 checksums and remote digest comparison — **PENDING**.
- Publication/tag status — **PENDING**; no release has been published as part of this task.

## Changes prepared

- Internal refactoring split the Go GUI `main.go`, shared editor `app.js` and C CLI `pubcraft.c` into focused files, with no intended behaviour change.
- In the Linux native window, `target="_blank"` preview links now open, and a dead web process no longer closes the window without confirmation when other tabs have unsaved drafts.
- Fix for the older-GLib SIGCHLD crash in the native Linux window, and a ten-process CI check of the native link test.
