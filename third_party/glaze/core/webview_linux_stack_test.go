//go:build linux

package core

import (
	"errors"
	"testing"
)

type fakeStackOpen struct {
	handles map[string]uintptr
	calls   []string
}

func (f *fakeStackOpen) open(names ...string) (uintptr, error) {
	for _, name := range names {
		f.calls = append(f.calls, name)
		if h, ok := f.handles[name]; ok {
			return h, nil
		}
	}
	return 0, errors.New("library not installed")
}

func TestChooseLinuxStackPrefersGTK3WhenBothStacksAreInstalled(t *testing.T) {
	f := &fakeStackOpen{
		handles: map[string]uintptr{
			"libwebkit2gtk-4.1.so.0":        11,
			"libgtk-3.so.0":                 12,
			"libjavascriptcoregtk-4.1.so.0": 13,
			"libwebkitgtk-6.0.so.4":         21,
			"libgtk-4.so.1":                 22,
			"libjavascriptcoregtk-6.0.so.1": 23,
		},
	}
	choice, err := chooseLinuxStack(f.open)
	if err != nil {
		t.Fatalf("chooseLinuxStack: %v", err)
	}
	if choice.gtk4 {
		t.Fatal("chose GTK4 even though the GTK3 + WebKitGTK 4.1 stack is installed")
	}
	if choice.gtk != 12 || choice.webkit != 11 || choice.jsc != 13 {
		t.Fatalf("choice = %+v, want GTK3 stack handles", choice)
	}
	for _, call := range f.calls {
		if call == "libwebkitgtk-6.0.so.4" || call == "libgtk-4.so.1" || call == "libjavascriptcoregtk-6.0.so.1" {
			t.Fatalf("GTK4 library %q was probed although GTK3 succeeded; calls=%v", call, f.calls)
		}
	}
	if len(f.calls) == 0 || f.calls[0] != "libwebkit2gtk-4.1.so.0" {
		t.Fatalf("first probe = %v, want libwebkit2gtk-4.1.so.0", f.calls)
	}
}

func TestChooseLinuxStackFallsBackToGTK4OnlyWhenGTK3WebKitIsAbsent(t *testing.T) {
	f := &fakeStackOpen{
		handles: map[string]uintptr{
			"libgtk-3.so.0":                 12,
			"libwebkitgtk-6.0.so.4":         21,
			"libgtk-4.so.1":                 22,
			"libjavascriptcoregtk-6.0.so.1": 23,
		},
	}
	choice, err := chooseLinuxStack(f.open)
	if err != nil {
		t.Fatalf("chooseLinuxStack: %v", err)
	}
	if !choice.gtk4 {
		t.Fatal("did not fall back to GTK4 when WebKitGTK 4.x is absent")
	}
	if choice.gtk != 22 || choice.webkit != 21 || choice.jsc != 23 {
		t.Fatalf("choice = %+v, want GTK4 stack handles", choice)
	}
	if len(f.calls) == 0 || f.calls[0] != "libwebkit2gtk-4.1.so.0" {
		t.Fatalf("first probe = %v, want GTK3 webkit probe first", f.calls)
	}
}

func TestChooseLinuxStackDoesNotMixGTK3AndGTK4OnPartialGTK3Failure(t *testing.T) {
	f := &fakeStackOpen{
		handles: map[string]uintptr{
			"libwebkit2gtk-4.1.so.0":        11,
			"libwebkitgtk-6.0.so.4":         21,
			"libgtk-4.so.1":                 22,
			"libjavascriptcoregtk-6.0.so.1": 23,
		},
	}
	if _, err := chooseLinuxStack(f.open); err == nil {
		t.Fatal("expected an error when libgtk-3 is missing after the GTK3 webkit probe")
	}
	for _, call := range f.calls {
		if call == "libwebkitgtk-6.0.so.4" || call == "libgtk-4.so.1" {
			t.Fatalf("GTK4 library %q was probed after GTK3 webkit loaded; calls=%v", call, f.calls)
		}
	}
}
