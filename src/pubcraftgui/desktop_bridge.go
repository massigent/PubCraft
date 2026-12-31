//go:build webview && (linux || windows)

package main

import (
	"fmt"
	"os"

	"github.com/crgimenes/glaze"
)

// bindDesktopBridge wires the page to the native window. External URLs go
// through Go instead of relying on a browser popup, and close requests ask the
// page for its live editor state before anything can be discarded.
func bindDesktopBridge(w glaze.WebView, appURL string, flow *desktopCloseFlow) error {
	if err := w.Bind("pubcraftDesktopOpenExternal", func(raw string) error {
		if !externalDesktopURL(raw, appURL) {
			return fmt.Errorf("collegamento esterno non consentito")
		}
		if err := openPath(raw); err != nil {
			fmt.Fprintf(os.Stderr, "Avviso: impossibile aprire il collegamento esterno: %v\n", err)
			return err
		}
		return nil
	}); err != nil {
		return err
	}
	if err := w.Bind("pubcraftDesktopCloseState", func(token int64, dirty bool) error {
		flow.Report(token, dirty)
		return nil
	}); err != nil {
		return err
	}
	if err := w.Bind("pubcraftDesktopCloseDecision", func(token int64, confirmed bool) error {
		flow.Decision(token, confirmed)
		return nil
	}); err != nil {
		return err
	}
	return nil
}
