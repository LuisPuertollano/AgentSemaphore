//go:build windows

package desktop

import (
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/LuisPuertollano/AgentSemaphore/internal/proc"
)

func canFocus() bool { return true }

var (
	kernel32            = windows.NewLazySystemDLL("kernel32.dll")
	procAttachConsole   = kernel32.NewProc("AttachConsole")
	procFreeConsole     = kernel32.NewProc("FreeConsole")
	procGetConsoleWnd   = kernel32.NewProc("GetConsoleWindow")
	procIsIconic        = user32.NewProc("IsIconic")
	procShowWindow      = user32.NewProc("ShowWindow")
	procSetForeground   = user32.NewProc("SetForegroundWindow")
	procGetProcessTimes = kernel32.NewProc("GetProcessTimes")
	procGetWindowText   = user32.NewProc("GetWindowTextW")
)

const swRestore = 9

func focusSession(pid int, hints []string) (bool, string) {
	h, how, ok := findWindow(pid, hints, procTree{parent: olderParent, name: proc.Name, windows: topWindowsOf, console: consoleOf})
	if !ok || h == 0 {
		return false, how
	}
	if r, _, _ := procIsIconic.Call(h); r != 0 {
		procShowWindow.Call(h, swRestore)
	}
	if r, _, _ := procSetForeground.Call(h); r == 0 {
		return false, how + "; Windows refused to bring it to the front"
	}
	return true, how
}

// olderParent is the parent only if it started before the child: Windows
// keeps the parent id after the parent exits, and the id can be reused.
func olderParent(pid int) (int, bool) {
	pp, ok := proc.Parent(pid)
	if !ok || pp <= 4 {
		return 0, false
	}
	c, ok1 := created(pid)
	p, ok2 := created(pp)
	if !ok1 || !ok2 || p > c {
		return 0, false
	}
	return pp, true
}

func created(pid int) (uint64, bool) {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return 0, false
	}
	defer windows.CloseHandle(h)
	var c, e, k, u windows.Filetime
	r, _, _ := procGetProcessTimes.Call(uintptr(h), uintptr(unsafe.Pointer(&c)), uintptr(unsafe.Pointer(&e)), uintptr(unsafe.Pointer(&k)), uintptr(unsafe.Pointer(&u)))
	if r == 0 {
		return 0, false
	}
	return uint64(c.HighDateTime)<<32 | uint64(c.LowDateTime), true
}

// topWindowsOf: the visible, unowned top-level windows owned by pid, in
// z-order (front first), with their titles.
func topWindowsOf(pid int) []window {
	var found []window
	cb := syscall.NewCallback(func(h windows.HWND, _ uintptr) uintptr {
		if !windows.IsWindowVisible(h) {
			return 1
		}
		if owner, _, _ := procGetWindow.Call(uintptr(h), gwOwner); owner != 0 {
			return 1
		}
		var p uint32
		if _, err := windows.GetWindowThreadProcessId(h, &p); err == nil && int(p) == pid {
			found = append(found, window{h: uintptr(h), title: windowTitle(h)})
		}
		return 1
	})
	_ = windows.EnumWindows(cb, nil)
	return found
}

func windowTitle(h windows.HWND) string {
	buf := make([]uint16, 512)
	n, _, _ := procGetWindowText.Call(uintptr(h), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	return windows.UTF16ToString(buf[:n])
}

// consoleOf: the window pid's console is shown in. The tray app has no
// console of its own, so it can attach to pid's for a moment.
//   - Classic console host: the console window itself (visible).
//   - Pseudo console (Windows Terminal): GetConsoleWindow gives a hidden
//     0×0 popup that Windows Terminal makes owned by the terminal window
//     holding that tab, and re-owns when the tab moves to another window
//     (microsoft/terminal #12899 and discussion #17147). Its owner is the
//     exact window, even when one WindowsTerminal.exe has several.
//   - A pseudo console whose window has no visible owner (VS Code, …):
//     nothing here; the parent walk with title hints takes over.
func consoleOf(pid int) (window, bool) {
	if r, _, _ := procAttachConsole.Call(uintptr(uint32(pid))); r == 0 {
		return window{}, false
	}
	defer procFreeConsole.Call()
	h, _, _ := procGetConsoleWnd.Call()
	if h == 0 {
		return window{}, false
	}
	if windows.IsWindowVisible(windows.HWND(h)) {
		return window{h: h, title: windowTitle(windows.HWND(h))}, true
	}
	owner, _, _ := procGetWindow.Call(h, gwOwner)
	if owner == 0 || !windows.IsWindowVisible(windows.HWND(owner)) {
		return window{}, false
	}
	return window{h: owner, title: windowTitle(windows.HWND(owner))}, true
}
