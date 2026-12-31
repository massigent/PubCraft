//go:build webview && linux

package main

import (
	"errors"
	"testing"
)

// Cancelling a native close confirmation after the renderer died must destroy
// the GTK dialog widget, not the numeric request id stored in the callback data.
func TestCancelLinuxClosePromptDestroysDialogPointer(t *testing.T) {
	const (
		token     = int64(4242)
		dialogPtr = uintptr(0xfeedcafe)
	)
	var destroyed []uintptr
	old := linuxDialogFuncsForTest
	linuxDialogFuncsForTest = func() *linuxDialogFuncSet {
		return &linuxDialogFuncSet{
			err:     nil,
			destroy: func(widget uintptr) { destroyed = append(destroyed, widget) },
		}
	}
	t.Cleanup(func() { linuxDialogFuncsForTest = old })

	linuxCloseDialogMu.Lock()
	oldReqs := linuxCloseDialogReqs
	oldByTok := linuxCloseDialogByTok
	linuxCloseDialogReqs = map[uintptr]*linuxCloseDialogRequest{}
	linuxCloseDialogByTok = map[int64]uintptr{}
	data := linuxCloseDialogSeq.Add(1)
	if data == uintptr(dialogPtr) {
		t.Fatal("synthetic request id must differ from the dialog pointer")
	}
	doneCalled := false
	linuxCloseDialogReqs[data] = &linuxCloseDialogRequest{
		token:  token,
		dialog: dialogPtr,
		done:   func(bool) { doneCalled = true },
	}
	linuxCloseDialogByTok[token] = data
	linuxCloseDialogMu.Unlock()
	t.Cleanup(func() {
		linuxCloseDialogMu.Lock()
		linuxCloseDialogReqs = oldReqs
		linuxCloseDialogByTok = oldByTok
		linuxCloseDialogMu.Unlock()
	})

	cancelLinuxClosePrompt(token)

	if len(destroyed) != 1 || destroyed[0] != dialogPtr {
		t.Fatalf("destroyed widgets = %#v, want the dialog pointer %#x (not request id %d)", destroyed, dialogPtr, data)
	}
	if doneCalled {
		t.Fatal("cancelling the prompt must not report a user decision")
	}
	linuxCloseDialogMu.Lock()
	defer linuxCloseDialogMu.Unlock()
	if len(linuxCloseDialogReqs) != 0 || len(linuxCloseDialogByTok) != 0 {
		t.Fatalf("dialog request maps not cleared: reqs=%d byTok=%d", len(linuxCloseDialogReqs), len(linuxCloseDialogByTok))
	}
}

func TestLinuxCloseConfirmationAvailabilityRequiresToolOnGTK4(t *testing.T) {
	oldGtk4 := linuxGTK4RuntimeForClose
	oldLookPath := linuxCloseDialogLookPath
	t.Cleanup(func() {
		linuxGTK4RuntimeForClose = oldGtk4
		linuxCloseDialogLookPath = oldLookPath
	})
	linuxGTK4RuntimeForClose = func() bool { return true }
	linuxCloseDialogLookPath = func(string) (string, error) { return "", errors.New("not installed") }
	if linuxCloseConfirmationAvailable() {
		t.Fatal("GTK4 without zenity/kdialog/xmessage must not claim a reliable close confirmation")
	}
	linuxCloseDialogLookPath = func(name string) (string, error) {
		if name == "kdialog" {
			return "/usr/bin/kdialog", nil
		}
		return "", errors.New("not installed")
	}
	if !linuxCloseConfirmationAvailable() {
		t.Fatal("GTK4 with kdialog should allow the native window close confirmation")
	}
}

func TestLinuxCloseConfirmationAvailabilityKeepsGTK3NativeDialog(t *testing.T) {
	oldGtk4 := linuxGTK4RuntimeForClose
	oldLookPath := linuxCloseDialogLookPath
	oldFns := linuxDialogFuncsForTest
	t.Cleanup(func() {
		linuxGTK4RuntimeForClose = oldGtk4
		linuxCloseDialogLookPath = oldLookPath
		linuxDialogFuncsForTest = oldFns
	})
	linuxGTK4RuntimeForClose = func() bool { return false }
	linuxCloseDialogLookPath = func(string) (string, error) { return "", errors.New("not installed") }
	linuxDialogFuncsForTest = func() *linuxDialogFuncSet {
		return &linuxDialogFuncSet{newDialog: func() uintptr { return 1 }}
	}
	if !linuxCloseConfirmationAvailable() {
		t.Fatal("GTK3 native dialog does not require an external helper")
	}
}
