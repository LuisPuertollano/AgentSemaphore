//go:build linux

package desktop

import "testing"

func TestX11WindowListsAreRead(t *testing.T) {
	if ws := xdotoolWindows([]byte("\n77594629\n77594631\n")); len(ws) != 2 || ws[0].h != 77594629 {
		t.Fatalf("xdotool: %+v", ws)
	}
	if ws := xdotoolWindows([]byte("")); len(ws) != 0 {
		t.Fatal("no window")
	}
	list := []byte("0x03c00007  0 1234   host Terminal\n0x04a00003 -1 999 host panel\n0x04e0000a  0 4321   host Code - api\n")
	if ws := wmctrlWindows(list, 4321); len(ws) != 1 || ws[0].h != 0x04e0000a || ws[0].title != "Code - api" {
		t.Fatalf("wmctrl: %+v", ws)
	}
	if ws := wmctrlWindows(list, 5); len(ws) != 0 {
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
