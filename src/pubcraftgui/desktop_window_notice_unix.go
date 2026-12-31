//go:build !windows

package main

import (
	"os"
	"os/exec"
)

// showDesktopNotice is best effort: a GUI launched from a desktop menu has no
// terminal for the stderr warning, so use a common desktop dialog when present.
// The process never waits for the dialog to be dismissed.
func showDesktopNoticeSystem(message string) {
	if os.Getenv("DISPLAY") == "" && os.Getenv("WAYLAND_DISPLAY") == "" {
		return
	}
	candidates := [][]string{
		{"zenity", "--warning", "--no-markup", "--title", "PubCraft", "--text", message},
		{"kdialog", "--title", "PubCraft", "--error", message},
		{"xmessage", "-center", message},
		{"notify-send", "-u", "critical", "PubCraft", message},
	}
	for _, argv := range candidates {
		path, err := exec.LookPath(argv[0])
		if err != nil {
			continue
		}
		cmd := exec.Command(path, argv[1:]...)
		if err := cmd.Start(); err != nil {
			continue
		}
		go func() { _ = cmd.Wait() }()
		return
	}
}
