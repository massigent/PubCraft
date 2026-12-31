//go:build windows

package main

import (
	"runtime"
	"syscall"
	"unicode/utf16"
	"unsafe"
)

var user32 = syscall.NewLazyDLL("user32.dll")
var messageBoxW = user32.NewProc("MessageBoxW")

// showDesktopNotice is best effort like the Unix helper: it never waits for
// the dialog to be dismissed. A second launch (or an automated session with no
// one to click OK) must not block startup or exit on the message box.
func showDesktopNotice(message string) {
	text := append(utf16.Encode([]rune(message)), 0)
	title := append(utf16.Encode([]rune("PubCraft")), 0)
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		_, _, _ = messageBoxW.Call(0, uintptr(unsafe.Pointer(&text[0])), uintptr(unsafe.Pointer(&title[0])), 0x00000030)
	}()
}

func showDesktopCloseConfirmation(owner uintptr) bool {
	message := append(utf16.Encode([]rune("Chiudere PubCraft? Eventuali modifiche non salvate andranno perse.")), 0)
	title := append(utf16.Encode([]rune("PubCraft — conferma chiusura")), 0)
	// MB_YESNO | MB_ICONWARNING | MB_DEFBUTTON2 | MB_SETFOREGROUND. The
	// destructive action is never selected by default, and only IDYES permits
	// the window to close.
	result, _, _ := messageBoxW.Call(owner, uintptr(unsafe.Pointer(&message[0])), uintptr(unsafe.Pointer(&title[0])), 0x00010104)
	return result == 6 // IDYES
}
