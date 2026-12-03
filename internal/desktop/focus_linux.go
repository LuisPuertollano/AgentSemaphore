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

func focusSession(pid int) bool {
	win, ok := findWindow(pid, procTree{parent: proc.Parent, name: proc.Name, window: x11WindowOf})
	if !ok {
		return false
	}
	id := "0x" + strconv.FormatUint(uint64(win), 16)
	if _, err := exec.LookPath("xdotool"); err == nil {
		return exec.Command("xdotool", "windowactivate", strconv.FormatUint(uint64(win), 10)).Run() == nil
	}
	return exec.Command("wmctrl", "-i", "-a", id).Run() == nil
}

// x11WindowOf: a visible window whose _NET_WM_PID is pid.
func x11WindowOf(pid int) (uintptr, bool) {
	if _, err := exec.LookPath("xdotool"); err == nil {
		out, err := exec.Command("xdotool", "search", "--onlyvisible", "--pid", strconv.Itoa(pid)).Output()
		if err != nil {
			return 0, false
		}
		return firstWindow(out)
	}
	out, err := exec.Command("wmctrl", "-lp").Output()
	if err != nil {
		return 0, false
	}
	return wmctrlWindow(out, pid)
}

// firstWindow reads xdotool's decimal window ids, one per line.
func firstWindow(out []byte) (uintptr, bool) {
	for _, f := range strings.Fields(string(out)) {
		if n, err := strconv.ParseUint(f, 10, 64); err == nil && n != 0 {
			return uintptr(n), true
		}
	}
	return 0, false
}

// wmctrlWindow reads "wmctrl -lp" lines: id, desktop, pid, host, title.
func wmctrlWindow(out []byte, pid int) (uintptr, bool) {
	s := bufio.NewScanner(bytes.NewReader(out))
	for s.Scan() {
		f := strings.Fields(s.Text())
		if len(f) < 3 || f[2] != strconv.Itoa(pid) {
			continue
		}
		if n, err := strconv.ParseUint(strings.TrimPrefix(f[0], "0x"), 16, 64); err == nil && n != 0 {
			return uintptr(n), true
		}
	}
	return 0, false
}
