//go:build webview && linux

package main

import (
	"fmt"
	"os"
	"os/exec"
	"sync"
	"sync/atomic"

	"github.com/ebitengine/purego"
)

// The close confirmation is a native dialog with a non-destructive default:
// "Resta aperta" is focused/selected by default and only an explicit
// "Chiudi comunque" allows discarding unsaved text. GTK3 is used directly
// through purego and is the preferred stack; GTK4 is loaded only when the GTK3
// stack is absent. On GTK4 (or if a GTK3 dialog symbol is missing) the
// confirmation falls back to common desktop dialog tools. If GTK4 has no such
// tool the confirmation cannot be shown reliably, so the native window falls
// back to the browser instead.

type linuxCloseDialogRequest struct {
	token  int64
	dialog uintptr
	done   func(bool)
}

var (
	linuxCloseDialogMu    sync.Mutex
	linuxCloseDialogReqs  = map[uintptr]*linuxCloseDialogRequest{}
	linuxCloseDialogByTok = map[int64]uintptr{}
	linuxCloseDialogSeq   atomic.Uintptr

	linuxCloseDialogResponseFn = purego.NewCallback(func(dialog uintptr, response int32, data uintptr) uintptr {
		linuxCloseDialogMu.Lock()
		req := linuxCloseDialogReqs[data]
		delete(linuxCloseDialogReqs, data)
		if req != nil && linuxCloseDialogByTok[req.token] == data {
			delete(linuxCloseDialogByTok, req.token)
		}
		linuxCloseDialogMu.Unlock()
		fo := linuxDialogFuncs()
		if fo.destroy != nil {
			fo.destroy(dialog)
		}
		if req != nil && req.done != nil {
			req.done(response == 102)
		}
		return 0
	})
	linuxCloseDialogDestroyedFn = purego.NewCallback(func(dialog, data uintptr) uintptr {
		linuxCloseDialogMu.Lock()
		req := linuxCloseDialogReqs[data]
		delete(linuxCloseDialogReqs, data)
		if req != nil && linuxCloseDialogByTok[req.token] == data {
			delete(linuxCloseDialogByTok, req.token)
		}
		linuxCloseDialogMu.Unlock()
		if req != nil && req.done != nil {
			req.done(false)
		}
		return 0
	})
)

type linuxDialogFuncSet struct {
	newDialog               func() uintptr
	addButton               func(uintptr, string, int32) uintptr
	contentArea             func(uintptr) uintptr
	containerAdd            func(uintptr, uintptr)
	labelNew                func(string) uintptr
	labelWrap               func(uintptr, bool)
	labelMaxWidth           func(uintptr, int32)
	windowSetTitle          func(uintptr, string)
	windowSetModal          func(uintptr, bool)
	windowTransient         func(uintptr, uintptr)
	windowDestroyWithParent func(uintptr, bool)
	dialogDefault           func(uintptr, int32)
	widgetShowAll           func(uintptr)
	widgetGrabFocus         func(uintptr)
	widgetDestroy           func(uintptr)
	destroy                 func(uintptr)
	getForResponse          func(uintptr, int32) uintptr
	windowPresent           func(uintptr)
	signalConnect           func(uintptr, string, uintptr, uintptr, uintptr, int) uint64
	err                     error
}

var (
	linuxDialogOnce         sync.Once
	linuxDialogFns          linuxDialogFuncSet
	linuxDialogFuncsForTest func() *linuxDialogFuncSet
)

func linuxDialogFuncs() *linuxDialogFuncSet {
	if linuxDialogFuncsForTest != nil {
		return linuxDialogFuncsForTest()
	}
	linuxDialogOnce.Do(func() {
		f := &linuxDialogFuncSet{}
		for _, item := range []struct {
			name string
			fn   any
		}{
			{"gtk_dialog_new", &f.newDialog},
			{"gtk_dialog_add_button", &f.addButton},
			{"gtk_dialog_get_content_area", &f.contentArea},
			{"gtk_container_add", &f.containerAdd},
			{"gtk_label_new", &f.labelNew},
			{"gtk_label_set_line_wrap", &f.labelWrap},
			{"gtk_label_set_max_width_chars", &f.labelMaxWidth},
			{"gtk_window_set_title", &f.windowSetTitle},
			{"gtk_window_set_modal", &f.windowSetModal},
			{"gtk_window_set_transient_for", &f.windowTransient},
			{"gtk_window_set_destroy_with_parent", &f.windowDestroyWithParent},
			{"gtk_dialog_set_default_response", &f.dialogDefault},
			{"gtk_widget_show_all", &f.widgetShowAll},
			{"gtk_widget_grab_focus", &f.widgetGrabFocus},
			{"gtk_widget_destroy", &f.widgetDestroy},
			{"gtk_dialog_get_widget_for_response", &f.getForResponse},
			{"gtk_window_present", &f.windowPresent},
			{"g_signal_connect_data", &f.signalConnect},
		} {
			if err := linuxResolveFunc(item.name, item.fn); err != nil {
				f.err = err
				break
			}
		}
		f.destroy = f.widgetDestroy
		linuxDialogFns = *f
	})
	return &linuxDialogFns
}

// linuxShowCloseConfirmation displays the native confirmation dialog. It is a
// package variable so isolated tests can replace it without driving a real X
// dialog.
var linuxShowCloseConfirmation = defaultLinuxShowCloseConfirmation

func linuxPrompt(token int64, parent uintptr, message string, done func(bool)) {
	show := linuxShowCloseConfirmation
	if show == nil {
		done(false)
		return
	}
	show(token, parent, message, done)
}

func defaultLinuxShowCloseConfirmation(token int64, parent uintptr, message string, done func(bool)) {
	if linuxGTK4Runtime() {
		linuxShowCloseConfirmationExternal(message, done)
		return
	}
	f := linuxDialogFuncs()
	if f.err != nil {
		fmt.Fprintf(os.Stderr, "Avviso: finestra di conferma chiusura non disponibile: %v\n", f.err)
		linuxShowCloseConfirmationExternal(message, done)
		return
	}
	dialog := f.newDialog()
	if dialog == 0 {
		done(false)
		return
	}
	f.windowSetTitle(dialog, "PubCraft — conferma chiusura")
	f.windowSetModal(dialog, true)
	if parent != 0 {
		f.windowTransient(dialog, parent)
		f.windowDestroyWithParent(dialog, true)
	}
	content := f.contentArea(dialog)
	if content != 0 {
		label := f.labelNew(message)
		if label != 0 {
			f.labelWrap(label, true)
			f.labelMaxWidth(label, 72)
			f.containerAdd(content, label)
		}
	}
	f.addButton(dialog, "Resta aperta", -6)
	f.addButton(dialog, "Chiudi comunque", 102)
	f.dialogDefault(dialog, -6)
	data := linuxCloseDialogSeq.Add(1)
	req := &linuxCloseDialogRequest{token: token, dialog: dialog, done: done}
	linuxCloseDialogMu.Lock()
	linuxCloseDialogReqs[data] = req
	linuxCloseDialogByTok[token] = data
	linuxCloseDialogMu.Unlock()
	if f.signalConnect(dialog, "response", linuxCloseDialogResponseFn, data, 0, 0) == 0 {
		linuxCloseDialogMu.Lock()
		delete(linuxCloseDialogReqs, data)
		delete(linuxCloseDialogByTok, token)
		linuxCloseDialogMu.Unlock()
		f.widgetDestroy(dialog)
		done(false)
		return
	}
	f.signalConnect(dialog, "destroy", linuxCloseDialogDestroyedFn, data, 0, 0)
	f.widgetShowAll(dialog)
	if stay := f.getForResponse(dialog, -6); stay != 0 {
		f.widgetGrabFocus(stay)
	}
	f.windowPresent(dialog)
}

var (
	linuxCloseDialogLookPath = exec.LookPath
	linuxGTK4RuntimeForClose = linuxGTK4Runtime
)

func linuxExternalCloseDialogAvailable() bool {
	for _, name := range []string{"zenity", "kdialog", "xmessage"} {
		if _, err := linuxCloseDialogLookPath(name); err == nil {
			return true
		}
	}
	return false
}

// linuxCloseConfirmationAvailable reports whether the dirty-close prompt can
// be shown reliably with the selected GTK stack. GTK3 uses the native dialog
// (or an external tool if a symbol is missing); GTK4 has no native dialog in
// this backend and needs zenity, kdialog or xmessage.
func linuxCloseConfirmationAvailable() bool {
	gtk4 := linuxGTK4RuntimeForClose()
	dialogAvailable := false
	if !gtk4 {
		if f := linuxDialogFuncs(); f.err == nil && f.newDialog != nil {
			dialogAvailable = true
		}
	}
	return linuxCloseConfirmationReliable(gtk4, dialogAvailable, linuxExternalCloseDialogAvailable())
}

func linuxCloseConfirmationReliable(gtk4, dialogAvailable, externalAvailable bool) bool {
	if gtk4 {
		return externalAvailable
	}
	return dialogAvailable || externalAvailable
}

func linuxShowCloseConfirmationExternal(message string, done func(bool)) {
	title := "PubCraft — conferma chiusura"
	if path, err := linuxCloseDialogLookPath("zenity"); err == nil {
		go func() {
			cmd := exec.Command(path, "--question", "--title", title, "--text", message,
				"--ok-label", "Chiudi comunque", "--cancel-label", "Resta aperta", "--default-cancel")
			done(cmd.Run() == nil)
		}()
		return
	}
	if path, err := linuxCloseDialogLookPath("kdialog"); err == nil {
		go func() {
			cmd := exec.Command(path, "--warningyesno", "--title", title,
				"--yes-label", "Chiudi comunque", "--no-label", "Resta aperta", "--default", "no", message)
			done(cmd.Run() == nil)
		}()
		return
	}
	if path, err := linuxCloseDialogLookPath("xmessage"); err == nil {
		go func() {
			cmd := exec.Command(path, "-center", "-title", title,
				"-buttons", "Resta aperta:101,Chiudi comunque:102", "-default", "Resta aperta", message)
			err := cmd.Run()
			confirmed := false
			if exitErr, ok := err.(*exec.ExitError); ok && exitErr.ExitCode() == 102 {
				confirmed = true
			}
			done(confirmed)
		}()
		return
	}
	fmt.Fprintf(os.Stderr, "Avviso: %s\n", message)
	done(false)
}

func cancelLinuxClosePrompt(token int64) {
	linuxCloseDialogMu.Lock()
	data := linuxCloseDialogByTok[token]
	req := linuxCloseDialogReqs[data]
	delete(linuxCloseDialogReqs, data)
	delete(linuxCloseDialogByTok, token)
	linuxCloseDialogMu.Unlock()
	if req != nil && req.dialog != 0 {
		if f := linuxDialogFuncs(); f.err == nil && f.destroy != nil {
			f.destroy(req.dialog)
		}
	}
}
