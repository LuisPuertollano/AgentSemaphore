//go:build linux

package desktop

import (
	"bufio"
	"bytes"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"

	"github.com/LuisPuertollano/AgentSemaphore/internal/proc"
)

// canFocus: X11 only, with xdotool or wmctrl installed. On Wayland a program
// may not raise another program's window, so nothing is tried there.
// Checked once: the menu asks on every refresh.
var canFocus = sync.OnceValue(x11Tools)

func x11Tools() bool {
	if os.Getenv("DISPLAY") == "" || strings.EqualFold(os.Getenv("XDG_SESSION_TYPE"), "wayland") {
		return false
	}
	_, e1 := exec.LookPath("xdotool")
	_, e2 := exec.LookPath("wmctrl")
	return e1 == nil || e2 == nil
}

func focusSession(pid int, hints []string) (bool, string) {
	win, how, ok := findWindow(pid, hints, procTree{parent: proc.Parent, name: proc.Name, windows: x11WindowsOf})
	if !ok {
		return false, how
	}
	var err error
	if _, e := exec.LookPath("xdotool"); e == nil {
		err = exec.Command("xdotool", "windowactivate", strconv.FormatUint(uint64(win), 10)).Run()
	} else {
		err = exec.Command("wmctrl", "-i", "-a", "0x"+strconv.FormatUint(uint64(win), 16)).Run()
	}
	if err != nil {
		return false, how + "; the window manager refused: " + err.Error()
	}
	return true, how
}

// x11WindowsOf: the visible windows whose _NET_WM_PID is pid, with titles.
func x11WindowsOf(pid int) []window {
	if _, err := exec.LookPath("xdotool"); err == nil {
		out, err := exec.Command("xdotool", "search", "--onlyvisible", "--pid", strconv.Itoa(pid)).Output()
		if err != nil {
			return nil
		}
		ws := xdotoolWindows(out)
		for i := range ws {
			if t, err := exec.Command("xdotool", "getwindowname", strconv.FormatUint(uint64(ws[i].h), 10)).Output(); err == nil {
				ws[i].title = strings.TrimSpace(string(t))
			}
		}
		return ws
	}
	out, err := exec.Command("wmctrl", "-lp").Output()
	if err != nil {
		return nil
	}
	return wmctrlWindows(out, pid)
}

// xdotoolWindows reads xdotool's decimal window ids, one per line.
func xdotoolWindows(out []byte) []window {
	var ws []window
	for _, f := range strings.Fields(string(out)) {
		if n, err := strconv.ParseUint(f, 10, 64); err == nil && n != 0 {
			ws = append(ws, window{h: uintptr(n)})
		}
	}
	return ws
}

// wmctrlWindows reads "wmctrl -lp" lines: id, desktop, pid, host, title.
func wmctrlWindows(out []byte, pid int) []window {
	var ws []window
	s := bufio.NewScanner(bytes.NewReader(out))
	for s.Scan() {
		f := strings.Fields(s.Text())
		if len(f) < 3 || f[2] != strconv.Itoa(pid) {
			continue
		}
		if n, err := strconv.ParseUint(strings.TrimPrefix(f[0], "0x"), 16, 64); err == nil && n != 0 {
			title := ""
			if len(f) > 4 {
				title = strings.Join(f[4:], " ")
			}
			ws = append(ws, window{h: uintptr(n), title: title})
		}
	}
	return ws
}
