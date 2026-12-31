# PubCraft fork of glaze

This directory is a minimal local fork of `github.com/crgimenes/glaze`
v0.0.88 (MIT License; see `LICENSE`, also copied to
`third-party-licenses/glaze-MIT.txt`), wired with a `replace` directive in
`src/pubcraftgui/go.mod`.

Reason: PubCraft's experimental Linux native window must enforce a strict
navigation policy in the WebKitGTK engine (not in page JavaScript), including
separate rules for main-document and preview-frame navigations, response
rechecks before commit, and user-gesture-only external link handling. Upstream
v0.0.88 does not connect WebKitGTK's `decide-policy` signal.

The fork is kept to the files needed to build the Go packages used by
PubCraft; upstream tests, demos and assets are omitted. Changes from v0.0.88:

- `Options.NavigationPolicy` (with `NavigationPolicy` type) confines Linux
  WebKitGTK via `decide-policy`: exact `http://127.0.0.1:<port>` origin, the
  editor `/` allowed only once as the first main document, a separate path
  allowlist for preview subframes (`about:srcdoc` included, `about:blank`
  denied), main-response recheck before commit (2xx exact editor URL only),
  and popup cancellation.
- Popup requests (`target=_blank` via `decide-policy` and JS `window.open`
  via WebKitGTK's `create` signal) are always cancelled in the engine; only a
  user gesture reaches `OnExternalRequest`, which the host app allowlists to
  http(s), mailto and its explicit local browser routes.
- Non-policy callers keep the upstream behaviour (including `OnNewWindow`).
- With `NoBridge`, `Init` user scripts no longer receive the bridge bind script
  that references the absent `window.__webview__`.
- `Options.OnWebProcessTerminated` connects WebKitGTK's
  `web-process-terminated` signal, so a host with a close veto can stop
  waiting for JavaScript after the renderer dies and allow the window to
  close.
