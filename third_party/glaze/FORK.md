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
PubCraft; upstream tests, demos and assets are omitted. Changes from v0.0.88
are limited to the Linux navigation policy support; see the commit history of
this directory.
