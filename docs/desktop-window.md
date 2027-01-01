# Linux and Windows desktop windows

The **1.0.0-beta.5 release** continues to enable the **Linux** native window for GUI
builds that use the `webview` tag (`make all` on Linux does). Beta.5 also fixes
`target="_blank"` preview links and requires confirmation before a dead web
process can close the window while other tabs have unsaved drafts. Windows opens the
editor in the browser: the native **Windows** window remains disabled and uses
the browser with a warning. The macOS native window, launcher, package and
CLI/MCP paths are unchanged from beta.3, but the shared web editor
(`src/pubcraftgui/web/static/app/*.js`, served as `/static/app.js`) changes apply on every platform:
chapter deletion clears stale drafts and confirms removing a missing chapter
with open text, synopsis drafts survive failures/conflicts, and preview links
use delegated clicks with `noopener`. Explicit server mode
(`PUBCRAFTGUI_LISTEN`) and `PUBCRAFTGUI_NO_BROWSER=1` keep the
browser/headless flow. The earlier 1.0.0-beta.3 was browser-only on Linux and Windows.

## Linux backend

The Linux window uses glaze's pure-Go/purego backend; it needs no GTK/WebKit
development headers or `pkg-config`. At runtime purego prefers GTK 3
(`libgtk-3.so.0`) with WebKitGTK 4.1 (`libwebkit2gtk-4.1.so.0`) or 4.0
(`libwebkit2gtk-4.0.so.37`). Only when that WebKitGTK library is absent does
it load GTK 4 (`libgtk-4.so.1`) with WebKitGTK 6.0 (`libwebkitgtk-6.0.so.4`);
GTK4 is never loaded alongside GTK3 in the same process. On the GTK4 fallback
the unsaved-changes dialog uses `zenity`, `kdialog` or `xmessage`; when none is
available the native window is not created and the app falls back to the
browser. The DEB/RPM metadata keeps its provisional GTK/WebKit runtime
dependencies; portable tar and AppImage do not bundle WebKitGTK and need a
compatible host runtime. Linux builds target glibc 2.35 or newer. A missing
display or GTK/WebKit library produces a warning and falls back to the system
browser before the editor becomes writable.

## Confinement

Navigation is confined by WebKitGTK's `decide-policy` in the local glaze fork:
only the exact loopback origin is allowed, the editor root (or `/watch` when
started with `--watch`) may commit once as the first main document, preview
subframes may load only their explicit path
prefixes (plus `about:srcdoc`), main responses are rechecked before commit, and
popups are always cancelled. The Linux JS-to-Go bridge is removed
(`NoBridge`); a small document-start script only sets the native-window marker
needed by the UI. External links handed to the browser are limited to user
gestures on http(s), mailto and the explicit local browser routes. Vault
`/images/` and print-view responses keep their CSP sandbox and `nosniff`.

Links in the sandboxed `srcdoc` preview iframe keep
`sandbox="allow-same-origin"` (no script execution, no popups). Plain
same-origin links stay inside the preview and `http(s)`/`mailto` links are
handed to the system browser; when the frame loads in the native window the
parent strips the `target` attribute from `a[target]` and `area[target]`
elements, because a `target="_blank"` link would otherwise be blocked by the
sandbox before the external-link policy sees it. The sandbox is unchanged.

## Startup and failure policy

The native window starts hidden and the editor is **not** unlocked at WebKit's
load commit. The editor source (`src/pubcraftgui/web/static/app/*.js`, served as
`/static/app.js`) sends an explicit ready signal (POST
`/api/desktop-ready`) after initial state and chapter loading; `watch.js` sends
the same signal after its initial book data load for `--watch`; only then does
the window show and become interactive. The descriptor mode is updated to
`native` at that point and to `browser` on startup fallback.

Before that ready signal, a window-creation error, initial navigation failure
or an unresponsive/mute renderer (10-second ready timeout) destroys the hidden
window and falls back to the system browser on the same HTTP server. The
per-user instance lock and `instance.json` descriptor stay held for as long as
the instance runs. A second launch sees the lock and reads the active descriptor:
when the native window is live it asks that instance to bring the existing window
to the foreground (`POST /api/desktop-present`) instead of opening another editor
in the browser. During startup the second launch waits for the window to become
ready (or for the descriptor to switch to browser fallback) and stays silent
instead of warning that the window could not be presented; if the native window
is still not presentable at the timeout it exits quietly without starting a
second server or opening a browser editor. Only when the first instance is in
browser fallback does the second launch reopen the existing URL in the browser.
If the second launch requested a different book than the one recorded in the
active descriptor, the warning/notice reports the mismatch and the existing
instance stays on its current book.

After the ready signal, failures do not trigger an automatic browser fallback,
window close or page reload. A native close request (title-bar button, Alt+F4,
catchable SIGINT/SIGTERM) is always vetoed first and asks the live page, through
`evaluate_javascript`, for a frozen snapshot of all drafts (chapter, notes,
synopsis, renames, IME, loading/building state, open new-chapter/report forms
and in-flight project mutations). Only a clean, current answer closes the
window. A dirty snapshot or an unresponsive renderer (query timeout) unfreezes
the page and shows a native confirmation with the reason, defaulting to
"Resta aperta"; only the explicit "Chiudi comunque" choice warns about losing
unsaved text and closes the window. Drafts reported by other clients through
`/api/client-dirty` are also considered, excluding the native page's own client
id; a dirty other client requires the same explicit confirmation. A web-process
crash/termination is reported by WebKitGTK's `web-process-terminated` signal.
When unsaved drafts are reported by any client, or a later close request finds
them, the window shows the same explicit confirmation flagged as a stopped page
(default "Resta aperta") instead of closing, because stopping the server would
prevent other tabs from saving; without drafts it closes without waiting for
the dead renderer. Live Watch
(`--watch`) is read-only and reports a clean snapshot, so its window closes
without a draft confirmation unless another client has unsaved drafts.

## Export

WebKit downloads are cancelled: Linux does not install `OnDownload`, so no
page-initiated download is saved by the engine. In the native window the
publication-preview download control drops its `download` attribute and its
click opens the system browser. The browser allowlist accepts only the exact
`/api/publication-preview/<id>/download` link of a preview artifact that exists
in the server registry and whose generated file still exists; arbitrary
same-origin paths are refused.

This first-round browser path means WebKit never writes to the user's Downloads
folder (the old `Lstat` target check remains unused on Linux and must not be
restored). If native downloads are added later, they must call
`webkit_download_set_allow_overwrite(FALSE)`, stage in a private file in the
destination directory and publish atomically without replacement using
`renameat2(RENAME_NOREPLACE)` — never check-then-write.

## Builds and checks

`make all` enables the Linux native backend on Linux. The Windows build keeps
the disabled experimental path and opens the browser.

Verified on this branch with `make check`, `go vet -tags webview`, the Windows
cross-vet, and synthetic Xvfb/WebKitGTK runs for: page load; origin/navigation
and popup confinement; external-link policy; download cancellation; close
protocol (clean snapshot, delayed save, failed save, X button, Alt+F4, SIGTERM);
real-editor delayed/failed save; startup failure fallback with lock/descriptor
held and second launch reopening the existing URL in the browser; mute-renderer
timeout fallback; dead-renderer close; timeout confirmation; ready-gated
reveal and no reload/fallback/close after a later failure; and browser export of
a known artifact with an existing same-name Downloads file left intact.

Not yet verified: the actual Linux desktop of a user (X11 and Wayland/GTK4
variants; the GTK4 + WebKitGTK 6.0 fallback path was only covered by selection
unit tests, not run natively), distributed Linux packages and AppImage entry point, real Windows
WebView2 behaviour (including shutdown/logoff), and native macOS changes. Xvfb
is not a desktop or package certification; the Windows installer still does not
bundle the WebView2 Runtime.
