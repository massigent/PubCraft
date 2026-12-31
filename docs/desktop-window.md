# Linux and Windows desktop windows

The Linux and Windows GUI builds launch the editor in a native window by default.
The macOS launcher, CLI, and stdio MCP paths are unchanged. Explicit server mode
(`PUBCRAFTGUI_LISTEN`) and `PUBCRAFTGUI_NO_BROWSER=1` retain the browser/headless
flow.

## Runtime backends

- **Linux:** the build uses Glaze's pure-Go/purego backend; it does not require
  GTK/WebKit development headers or `pkg-config`. The GUI uses the system dynamic
  loader and links only against libc-related system libraries; purego then loads
  GTK 3 with WebKitGTK 4.1 or 4.0, or GTK 4 with WebKitGTK 6.0. A missing display,
  GTK library, or WebKit library produces a warning and falls back to the system
  browser. The DEB declares GTK/WebKit runtime dependencies; RPM declares `gtk3`
  and `webkit2gtk4.1`. The portable tar and AppImage do not bundle WebKitGTK and
  therefore need a compatible host runtime; without it they use the same browser
  fallback. Official Linux artifacts target glibc 2.35 or newer. This is
  intentional, not a self-contained AppImage claim.
- **Windows:** the build uses Glaze's purego WebView2 backend and needs the
  Microsoft Edge WebView2 Runtime at runtime. It is not bundled by the installer.
  If it cannot create the native window, the app shows a warning and launches the
  default browser. A native Windows close (including Ctrl-C/SIGTERM) first asks
  the live page for its unsaved state; only a dirty editor asks for confirmation,
  and an unanswered check also asks rather than discarding data. Choosing No
  keeps both the window and its HTTP server alive.

## Window behavior

The native webview rejects popups and routes user-clicked external HTTP(S)/mailto
links to the system browser through the Go bridge on both platforms (not relying
on platform-specific popup callbacks). Local editor routes stay in the app window.
HTML file inputs use the WebView's native file chooser. Linux export/download
responses go into the user's XDG Downloads directory (or `~/Downloads`) using a
new numbered name rather than replacing an existing file. WebKitGTK is explicitly
told not to overwrite that destination; a filesystem race therefore fails the
export rather than replacing data, and another export attempt selects the next
available name. WebView2 keeps its platform download behavior on Windows. PDF
creation still requires a configured renderer.

A native close request always reports first to the shared Go flow (`desktop_close_flow.go`).
The page's live `dirty`/`noteDirty`/revision state is queried through the bridge: a
clean editor closes immediately; a dirty editor gets the native/in-page prompt.
If the page cannot answer within two seconds, the flow asks anyway instead of
assuming the editor is clean. The flow terminates the window only after a clean
answer or an explicit confirmation; cancel keeps the window and HTTP server alive
for a later retry. The Linux window hooks GTK's `delete-event`/`close-request`
through purego, and Windows subclasses the glaze HWND for `WM_CLOSE`; both keep
the pinned Glaze module unpatched.

A per-user OS file lock prevents a second native GUI process from opening another
window. The second launch receives an already-running warning and exits; it does
not launch a second browser or forward a new project to the existing window.
Catchable Ctrl-C/SIGTERM requests use the same native close path, so cancelling
keeps the server alive. Uncatchable termination (SIGKILL, power loss, OS crash)
cannot run close protection and is not covered by this guarantee.

## Builds and checks

`make all` enables the Linux native backend on Linux. `make pkg-windows` enables it
for Windows cross-builds; the macOS universal build remains without this tag.
The CI build checks the purego-tagged source and the Linux jobs exercise four
synthetic native-window scenarios in separate test processes under Xvfb: native
page load, clean close without a prompt, dirty close with cancel then confirm, and
external-link/open/download handling with non-overwriting destination names.
A cross-build does not establish native Windows WebView2 behavior; that still
needs the Windows CI runner or a manual Windows smoke. The app's unsaved-close
interaction, file chooser and downloads also need native desktop verification on
each platform before treating it as a release certification.
