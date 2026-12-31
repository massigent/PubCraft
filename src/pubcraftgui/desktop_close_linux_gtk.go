//go:build webview && linux

package main

import (
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"unsafe"

	"github.com/crgimenes/glaze"
	"github.com/ebitengine/purego"
)

// linuxGTKCloseHandler connects a delete-event (GTK3) or close-request (GTK4)
// handler to the window glaze owns. Every close request is vetoed first. The
// page is then asked, through evaluate_javascript (never the JS-to-Go bridge),
// to freeze input and actions before returning its unified draft snapshot.
// Only a clean, current answer terminates; dirty, failed, stale or timed-out
// checks unfreeze the page and keep the window open. No discard path exists.
//
// No GTK/WebKit headers or pkg-config metadata are needed: the symbols are
// already loaded globally by glaze and resolved with purego.

type linuxGTKCloseHandler struct {
	id          uintptr
	window      uintptr
	gtk4        bool
	webview     atomic.Uintptr
	closeWindow func(uintptr)
	flow        *desktopCloseFlow
	allowed     atomic.Bool
}

type linuxCloseSnapshot struct {
	Token    int64    `json:"token"`
	Clean    bool     `json:"clean"`
	Reasons  []string `json:"reasons"`
	ClientID string   `json:"clientId"`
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
	if handler.flow != nil {
		handler.flow.Requested()
	}
	return 1 // always veto first; the asynchronous clean snapshot decides
}

func (h *linuxGTKCloseHandler) markAllowed() {
	h.allowed.Store(true)
	linuxGTKCloseHandlers.Delete(h.id)
}

// request asks GTK to run its ordinary close path, so a test/signal exercises
// the same veto as the window close button or Alt+F4.
func (h *linuxGTKCloseHandler) request(w glaze.WebView) {
	w.Dispatch(func() {
		if h.window != 0 && h.closeWindow != nil {
			h.closeWindow(h.window)
		}
	})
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

func linuxResolveFunc(name string, fn any) error {
	symbol, err := linuxResolveSymbol(name)
	if err != nil {
		return err
	}
	purego.RegisterFunc(fn, symbol)
	return nil
}

func linuxGTK4Runtime() bool {
	symbol, err := purego.Dlsym(purego.RTLD_DEFAULT, "gtk_window_set_child")
	return err == nil && symbol != 0
}

func linuxSetWindowVisible(window uintptr, gtk4, visible bool) error {
	if window == 0 {
		return fmt.Errorf("finestra GTK non disponibile")
	}
	if gtk4 {
		var setVisible func(uintptr, bool)
		if err := linuxResolveFunc("gtk_widget_set_visible", &setVisible); err != nil {
			return err
		}
		setVisible(window, visible)
		return nil
	}
	if visible {
		var show func(uintptr)
		if err := linuxResolveFunc("gtk_widget_show", &show); err != nil {
			return err
		}
		show(window)
		return nil
	}
	var hide func(uintptr)
	if err := linuxResolveFunc("gtk_widget_hide", &hide); err != nil {
		return err
	}
	hide(window)
	return nil
}

func linuxCString(ptr uintptr) string {
	if ptr == 0 {
		return ""
	}
	p := *(*unsafe.Pointer)(unsafe.Pointer(&ptr)) // #nosec G103 -- convert native address
	var n int
	for *(*byte)(unsafe.Add(p, n)) != 0 {
		n++
	}
	return string(unsafe.Slice((*byte)(p), n))
}

// --- native JavaScript evaluation with result -------------------------------

var (
	linuxJSFuncsOnce sync.Once
	linuxJSFuncsErr  error

	linuxJSWebViewEvaluate       func(webview uintptr, script string, length int, world, source, cancellable, callback, userData uintptr)
	linuxJSWebViewEvaluateFinish func(webview, result, gerr uintptr) uintptr
	linuxJSValueToString         func(value uintptr) uintptr
	linuxJSGFree                 func(ptr uintptr)
	linuxJSGObjectUnref          func(obj uintptr)
)

func linuxInitJSFuncs() error {
	linuxJSFuncsOnce.Do(func() {
		checks := []struct {
			name string
			fn   any
		}{
			{"webkit_web_view_evaluate_javascript", &linuxJSWebViewEvaluate},
			{"webkit_web_view_evaluate_javascript_finish", &linuxJSWebViewEvaluateFinish},
			{"jsc_value_to_string", &linuxJSValueToString},
			{"g_free", &linuxJSGFree},
			{"g_object_unref", &linuxJSGObjectUnref},
		}
		for _, check := range checks {
			if err := linuxResolveFunc(check.name, check.fn); err != nil {
				linuxJSFuncsErr = err
				return
			}
		}
	})
	return linuxJSFuncsErr
}

type linuxJSEvalRequest struct {
	webview uintptr
	done    func(result string, err error)
}

var (
	linuxJSEvalRequests sync.Map // uintptr -> *linuxJSEvalRequest
	linuxJSEvalNextID   atomic.Uintptr

	linuxJSEvalCallback = purego.NewCallback(func(webview, result, data uintptr) uintptr {
		value, ok := linuxJSEvalRequests.LoadAndDelete(data)
		if !ok {
			return 0
		}
		req := value.(*linuxJSEvalRequest)
		if result == 0 || req.webview == 0 {
			if req.done != nil {
				req.done("", fmt.Errorf("evaluate_javascript senza risultato"))
			}
			return 0
		}
		jsValue := linuxJSWebViewEvaluateFinish(req.webview, result, 0)
		if jsValue == 0 {
			if req.done != nil {
				req.done("", fmt.Errorf("evaluate_javascript_finish fallita"))
			}
			return 0
		}
		cs := linuxJSValueToString(jsValue)
		text := ""
		if cs != 0 {
			text = linuxCString(cs)
			linuxJSGFree(cs)
		}
		linuxJSGObjectUnref(jsValue)
		if req.done != nil {
			req.done(text, nil)
		}
		return 0
	})
)

func linuxEvaluateJavascript(webview uintptr, script string, done func(string, error)) error {
	if err := linuxInitJSFuncs(); err != nil {
		return err
	}
	if webview == 0 {
		return fmt.Errorf("WebKitWebView non disponibile")
	}
	id := linuxJSEvalNextID.Add(1)
	linuxJSEvalRequests.Store(id, &linuxJSEvalRequest{webview: webview, done: done})
	linuxJSWebViewEvaluate(webview, script, len(script), 0, 0, 0, linuxJSEvalCallback, id)
	return nil
}

func (h *linuxGTKCloseHandler) evaluate(script string, done func(string, error)) error {
	webview := h.webview.Load()
	if webview == 0 {
		found, err := linuxFindWebView(h.window, h.gtk4)
		if err != nil {
			return err
		}
		h.webview.Store(found)
		webview = found
	}
	return linuxEvaluateJavascript(webview, script, done)
}

func linuxCloseSnapshotScript(token int64) string {
	return fmt.Sprintf(`(function () {
  try {
    if (typeof window.__pubcraftDesktopBeginClose === "function") {
      return window.__pubcraftDesktopBeginClose(%d);
    }
  } catch (_) {}
  return JSON.stringify({ token: %d, clean: false, reasons: ["unavailable"] });
})()`, token, token)
}

func linuxCloseCancelScript(token int64) string {
	return fmt.Sprintf(`(function () {
  try {
    if (typeof window.__pubcraftDesktopCancelClose === "function") {
      window.__pubcraftDesktopCancelClose(%d);
    }
  } catch (_) {}
})()`, token)
}

func (h *linuxGTKCloseHandler) beginClose(token int64, flow *desktopCloseFlow) {
	err := h.evaluate(linuxCloseSnapshotScript(token), func(result string, err error) {
		if err != nil {
			flow.ReportError(token)
			return
		}
		var snap linuxCloseSnapshot
		if json.Unmarshal([]byte(result), &snap) != nil || snap.Token != token {
			flow.ReportError(token)
			return
		}
		flow.ReportSnapshot(token, !snap.Clean, snap.Reasons, snap.ClientID)
	})
	if err != nil {
		flow.ReportError(token)
	}
}

func (h *linuxGTKCloseHandler) cancelClose(token int64) {
	_ = h.evaluate(linuxCloseCancelScript(token), nil)
}

// --- locate the WebKitWebView created by glaze ------------------------------

func linuxFindWebView(window uintptr, gtk4 bool) (uintptr, error) {
	var typeName func(uintptr) uintptr
	if err := linuxResolveFunc("g_type_name_from_instance", &typeName); err != nil {
		return 0, err
	}
	var children func(uintptr) []uintptr
	if gtk4 {
		var firstChild, nextSibling func(uintptr) uintptr
		if err := linuxResolveFunc("gtk_widget_get_first_child", &firstChild); err != nil {
			return 0, err
		}
		if err := linuxResolveFunc("gtk_widget_get_next_sibling", &nextSibling); err != nil {
			return 0, err
		}
		children = func(widget uintptr) []uintptr {
			var out []uintptr
			for child := firstChild(widget); child != 0; child = nextSibling(child) {
				out = append(out, child)
			}
			return out
		}
	} else {
		var getChildren func(uintptr) uintptr
		var listLength func(uintptr) uint32
		var listNthData func(uintptr, uint32) uintptr
		var listFree func(uintptr)
		if err := linuxResolveFunc("gtk_container_get_children", &getChildren); err != nil {
			return 0, err
		}
		if err := linuxResolveFunc("g_list_length", &listLength); err != nil {
			return 0, err
		}
		if err := linuxResolveFunc("g_list_nth_data", &listNthData); err != nil {
			return 0, err
		}
		if err := linuxResolveFunc("g_list_free", &listFree); err != nil {
			return 0, err
		}
		children = func(widget uintptr) []uintptr {
			list := getChildren(widget)
			if list == 0 {
				return nil
			}
			defer listFree(list)
			n := listLength(list)
			out := make([]uintptr, 0, n)
			for i := uint32(0); i < n; i++ {
				if child := listNthData(list, i); child != 0 {
					out = append(out, child)
				}
			}
			return out
		}
	}
	seen := map[uintptr]bool{}
	var walk func(uintptr) uintptr
	walk = func(widget uintptr) uintptr {
		if widget == 0 || seen[widget] {
			return 0
		}
		seen[widget] = true
		if strings.Contains(linuxCString(typeName(widget)), "WebKitWebView") {
			return widget
		}
		for _, child := range children(widget) {
			if found := walk(child); found != 0 {
				return found
			}
		}
		return 0
	}
	found := walk(window)
	if found == 0 {
		return 0, fmt.Errorf("WebKitWebView non trovata nella finestra GTK")
	}
	return found, nil
}

// --- attach -----------------------------------------------------------------

func attachLinuxGTKCloseHandler(w glaze.WebView, flow *desktopCloseFlow) (*linuxGTKCloseHandler, error) {
	window := uintptr(w.Window())
	if window == 0 {
		return nil, fmt.Errorf("finestra GTK non disponibile")
	}
	if err := linuxInitJSFuncs(); err != nil {
		return nil, err
	}
	var connect func(instance uintptr, signal string, callback, data, destroy uintptr, flags int) uintptr
	if err := linuxResolveFunc("g_signal_connect_data", &connect); err != nil {
		return nil, err
	}
	var closeWindow func(uintptr)
	if err := linuxResolveFunc("gtk_window_close", &closeWindow); err != nil {
		return nil, err
	}

	gtk4 := linuxGTK4Runtime()
	webview, err := linuxFindWebView(window, gtk4)
	if err != nil {
		return nil, err
	}
	handler := &linuxGTKCloseHandler{
		id:          linuxGTKNextID.Add(1),
		window:      window,
		gtk4:        gtk4,
		closeWindow: closeWindow,
		flow:        flow,
	}
	handler.webview.Store(webview)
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
