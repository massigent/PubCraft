//go:build windows

package main

import (
	"syscall"
	"unicode/utf16"
	"unsafe"
)

var user32 = syscall.NewLazyDLL("user32.dll")
var messageBoxW = user32.NewProc("MessageBoxW")

// showDesktopNoticeSystem displays a modal notice. It intentionally blocks
// until the user dismisses the dialog so a second launch cannot exit and make
// the warning disappear before it is read.
func showDesktopNoticeSystem(message string) {
	text := append(utf16.Encode([]rune(message)), 0)
	title := append(utf16.Encode([]rune("PubCraft")), 0)
	_, _, _ = messageBoxW.Call(0, uintptr(unsafe.Pointer(&text[0])), uintptr(unsafe.Pointer(&title[0])), 0x00000030)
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
