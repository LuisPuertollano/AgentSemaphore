//go:build linux

package desktop

import "testing"

func TestX11WindowListsAreRead(t *testing.T) {
	if w, ok := firstWindow([]byte("\n77594629\n77594631\n")); !ok || w != 77594629 {
		t.Fatalf("xdotool: %d %v", w, ok)
	}
	if _, ok := firstWindow([]byte("")); ok {
		t.Fatal("no window")
	}
	list := []byte("0x03c00007  0 1234   host Terminal\n0x04a00003 -1 999 host panel\n0x04e0000a  0 4321   host Code - api\n")
	if w, ok := wmctrlWindow(list, 4321); !ok || w != 0x04e0000a {
		t.Fatalf("wmctrl: %x %v", w, ok)
	}
	if _, ok := wmctrlWindow(list, 5); ok {
		t.Fatal("no window of pid 5")
	}
}

func TestNoFocusOnWayland(t *testing.T) {
	t.Setenv("DISPLAY", ":0")
	t.Setenv("XDG_SESSION_TYPE", "wayland")
	if x11Tools() {
		t.Fatal("never on Wayland")
	}
	t.Setenv("DISPLAY", "")
	t.Setenv("XDG_SESSION_TYPE", "x11")
	if x11Tools() {
		t.Fatal("no X display")
	}
}
