//go:build webview && linux

package main

import (
	"fmt"
	"sync"
	"sync/atomic"

	"github.com/crgimenes/glaze"
	"github.com/ebitengine/purego"
)

// linuxGTKCloseHandler connects a delete-event (GTK3) or close-request (GTK4)
// handler to the window glaze owns. Upstream glaze does not expose a close veto,
// so the small amount of GTK ABI glue lives here instead of in a patched module.
// No GTK/WebKit headers or pkg-config metadata are needed: the symbols are
// already loaded globally by glaze and resolved with purego.

type linuxGTKCloseHandler struct {
	id      uintptr
	flow    *desktopCloseFlow
	stop    func()
	allowed atomic.Bool
}

var (
	linuxGTKCloseHandlers sync.Map // uintptr -> *linuxGTKCloseHandler
	linuxGTKNextID        atomic.Uintptr

	linuxGTK3CloseCallback = purego.NewCallback(func(widget, event, data uintptr) uintptr {
		return linuxGTKCloseRequested(data)
	})
	linuxGTK4CloseCallback = purego.NewCallback(func(window, data uintptr) uintptr {
		return linuxGTKCloseRequested(data)
	})
)

func linuxGTKCloseRequested(data uintptr) uintptr {
	value, ok := linuxGTKCloseHandlers.Load(data)
	if !ok {
		return 0
	}
	handler := value.(*linuxGTKCloseHandler)
	if handler.allowed.Load() {
		return 0
	}
	handler.flow.Requested()
	return 1
}

func (h *linuxGTKCloseHandler) terminate() {
	h.allowed.Store(true)
	if h.stop != nil {
		h.stop()
	}
}

func (h *linuxGTKCloseHandler) markAllowed() {
	h.allowed.Store(true)
	linuxGTKCloseHandlers.Delete(h.id)
}

func linuxResolveSymbol(name string) (uintptr, error) {
	symbol, err := purego.Dlsym(purego.RTLD_DEFAULT, name)
	if err != nil || symbol == 0 {
		if err == nil {
			err = fmt.Errorf("symbol %s is null", name)
		}
		return 0, fmt.Errorf("GTK/GLib symbol %s unavailable: %w", name, err)
	}
	return symbol, nil
}

func attachLinuxGTKCloseHandler(w glaze.WebView, flow *desktopCloseFlow) (*linuxGTKCloseHandler, error) {
	window := uintptr(w.Window())
	if window == 0 {
		return nil, fmt.Errorf("finestra GTK non disponibile")
	}
	var connect func(instance uintptr, signal string, callback, data, destroy uintptr, flags int) uintptr
	symbol, err := linuxResolveSymbol("g_signal_connect_data")
	if err != nil {
		return nil, err
	}
	purego.RegisterFunc(&connect, symbol)

	gtk4 := false
	if symbol, err := purego.Dlsym(purego.RTLD_DEFAULT, "gtk_window_set_child"); err == nil && symbol != 0 {
		gtk4 = true
	}
	handler := &linuxGTKCloseHandler{
		id:   linuxGTKNextID.Add(1),
		flow: flow,
		stop: w.Terminate,
	}
	linuxGTKCloseHandlers.Store(handler.id, handler)
	var signal string
	callback := linuxGTK3CloseCallback
	if gtk4 {
		signal = "close-request"
		callback = linuxGTK4CloseCallback
	} else {
		signal = "delete-event"
	}
	if connect(window, signal, callback, handler.id, 0, 0) == 0 {
		linuxGTKCloseHandlers.Delete(handler.id)
		return nil, fmt.Errorf("impossibile collegare il gestore di chiusura GTK (%s)", signal)
	}
	return handler, nil
}
