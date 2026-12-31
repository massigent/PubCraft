//go:build webview && windows

package main

import (
	"fmt"
	"sync"
	"syscall"

	"github.com/crgimenes/glaze"
)

// The upstream glaze Windows window procedure does not expose a close veto.
// Subclass the HWND created by glaze and intercept WM_CLOSE; all other messages
// go straight to the original procedure. This keeps the dependency unpatched
// and needs no extra DLL or WebView2Loader.

const (
	windowsWMClose     = 0x0010
	windowsGWLPWndProc = ^uintptr(3) // GWLP_WNDPROC (-4)
)

var (
	windowsUser32           = syscall.NewLazyDLL("user32.dll")
	windowsSetWindowLongPtr = windowsUser32.NewProc("SetWindowLongPtrW")
	windowsCallWindowProc   = windowsUser32.NewProc("CallWindowProcW")
	windowsDefWindowProc    = windowsUser32.NewProc("DefWindowProcW")

	windowsCloseMu       sync.RWMutex
	windowsCloseHandlers = map[uintptr]*windowsCloseHandler{}
	windowsCloseCallback = syscall.NewCallback(desktopWindowProc)
)

type windowsCloseHandler struct {
	hwnd     uintptr
	origProc uintptr
	flow     *desktopCloseFlow
}

func desktopWindowProc(hwnd uintptr, msg uint32, wParam, lParam uintptr) uintptr {
	windowsCloseMu.RLock()
	handler := windowsCloseHandlers[hwnd]
	windowsCloseMu.RUnlock()
	if handler == nil {
		result, _, _ := windowsDefWindowProc.Call(hwnd, uintptr(msg), wParam, lParam)
		return result
	}
	if msg == windowsWMClose {
		handler.flow.Requested()
		return 0
	}
	result, _, _ := windowsCallWindowProc.Call(handler.origProc, hwnd, uintptr(msg), wParam, lParam)
	return result
}

func attachWindowsCloseHandler(w glaze.WebView, flow *desktopCloseFlow) (*windowsCloseHandler, error) {
	hwnd := uintptr(w.Window())
	if hwnd == 0 {
		return nil, fmt.Errorf("finestra Windows non disponibile")
	}
	previous, _, callErr := windowsSetWindowLongPtr.Call(hwnd, windowsGWLPWndProc, windowsCloseCallback)
	if previous == 0 {
		return nil, fmt.Errorf("SetWindowLongPtrW fallita: %v", callErr)
	}
	handler := &windowsCloseHandler{hwnd: hwnd, origProc: previous, flow: flow}
	windowsCloseMu.Lock()
	windowsCloseHandlers[hwnd] = handler
	windowsCloseMu.Unlock()
	return handler, nil
}

func (h *windowsCloseHandler) cleanup() {
	windowsCloseMu.Lock()
	if windowsCloseHandlers[h.hwnd] == h {
		delete(windowsCloseHandlers, h.hwnd)
	}
	windowsCloseMu.Unlock()
	if h.origProc != 0 {
		_, _, _ = windowsSetWindowLongPtr.Call(h.hwnd, windowsGWLPWndProc, h.origProc)
	}
}
