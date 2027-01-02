# Release validation — 1.0.0-beta.5

Published 1.0.0-beta.5 (build 13). The copy of this record inside tag `v1.0.0-beta.5` was written before publication; this is the final version.

## Publication

- Tag `v1.0.0-beta.5` and all binaries: commit `7b794e1f693b8219d36f56376a0515348e3b99f1`; Go build info of the Linux, Windows and macOS GUIs reports it with `vcs.modified=false`.
- Release CI run 53297210573: all six jobs passed, including Linux on Ubuntu 22.04 (link test run 10 times) and native Intel and Apple Silicon Mac tests. `main` CI run 53299138118 passed.
- `tests/check_packages.py` passed for the three portable archives; DEB binaries match the CI binaries. The RPM was built and install-tested in CI, not unpacked locally.
- 11 assets uploaded; remote SHA-256 digests matched the local files before publication; public download links returned 200.
- **Not done:** manual macOS GUI checklist, hands-on test of beta.5 on a physical Linux desktop, Windows native window (not provided).

## Local checks before release

- `make check`, `go vet` (with and without `webview`), JavaScript syntax checks and the browser suite (headless Chromium 156, run before the crash fix) passed.

## First release CI run (`8ab92b0`, run 53118785981)

- macOS build and both native macOS jobs, Windows and Fedora jobs: passed.
- Linux job: **FAILED** in `TestNativeDesktopAllowedLinksOpenBrowser` with a Go runtime crash (`unknown caller pc`). No artifacts from this run are published.
- Local reproduction of that test (Xvfb + openbox, same Go 1.27.3): 0 failures in 125 runs. The later finding below identifies the cause.

## Second failed release CI run (`fbf34a7`, run 53120816060)

- The Linux native-window test failed again. On GLib older than 2.74, GLib replaces Go's SIGCHLD handler with one lacking `SA_ONSTACK`; a child exit can then corrupt a small goroutine stack and crash the process.
- A first proposed fix was rejected in review (GLib `ECHILD` warnings, build failure on other architectures, no real-child test) and replaced.
- Final fix: stress test with Ubuntu's GLib 2.72.4 and fatal warnings crashed 5/30 times without it and 0/30 with it (a stress test without WebKit, not the full CI scenario). Regression test passed on GLib 2.72.4, 2.74.6 and 2.84.
- Local `make check` and `go vet` passed with the fix. Ubuntu 22.04 CI verification: **PASSED** (run 53297210573).
- Accepted residual risk (second review): on GLib 2.74–2.80, if `pidfd_open` fails transiently after startup, an unsafe handler can stay until the next page load event.

## Changes in this release

- Internal refactoring split the Go GUI `main.go`, shared editor `app.js` and C CLI `pubcraft.c` into focused files, with no intended behaviour change.
- In the Linux native window, `target="_blank"` preview links now open, and a dead web process no longer closes the window without confirmation when other tabs have unsaved drafts.
- Fix for the older-GLib SIGCHLD crash in the native Linux window, and a ten-process CI check of the native link test.
