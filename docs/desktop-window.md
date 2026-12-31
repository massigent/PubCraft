# Linux and Windows desktop window: blocked

The experimental embedded window in this development branch is **disabled**.
The application opens the browser instead and shows a warning. The macOS
launcher, CLI and MCP paths are not changed. The published beta.3 does not
include the Linux or Windows native window.

Do not re-enable this backend for user manuscripts or release it until all of
these issues have been addressed and independently tested:

- Navigation must be confined by the engine before untrusted documents can use
  the native bridge. Filtering link clicks or checking JavaScript URLs is not
  an origin or navigation policy. Vault `/images/` responses now have a CSP
  sandbox and `nosniff`, but that is not a general bridge isolation solution.
- Close protection must cover every unsaved draft, including the synopsis modal,
  prevent edits racing a clean snapshot, and provide a safe default action.
  Windows shutdown/logoff and callback lifetime also require investigation.
- The Linux download target check is not atomic: upstream WebKit handling can
  overwrite a file created between the check and the write. WebView2 handles
  downloads differently. No non-overwrite guarantee is made.
- Local `window.open` paths, window readiness and unresponsive-renderer fallback,
  and single-instance lock lifetime on browser fallback need correction.
- Test the distributed Linux packages and AppImage entry point, the GTK close
  signal and GTK4; run the actual Windows WebView2 application, including dirty
  close, file selection, exports, navigation, startup failure and shutdown.
  A Windows cross-build, Xvfb test or dependency inspection is not that test.

The `webview` build tag still compiles the experimental implementation so that
its existing tests can exercise it. It does **not** enable it for application
startup. There is deliberately no runtime override. The Linux DEB/RPM metadata
and build retain their provisional GTK/WebKit dependencies; the Windows
installer does not bundle the WebView2 Runtime. The RPM CI container currently
uses unsupported Fedora 41 and needs updating and validation before release.
