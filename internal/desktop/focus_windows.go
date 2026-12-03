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
)

const swRestore = 9

func focusSession(pid int) bool {
	h, ok := findWindow(pid, procTree{parent: olderParent, name: proc.Name, window: topWindowOf, console: consoleOf})
	if !ok || h == 0 {
		return false
	}
	if r, _, _ := procIsIconic.Call(h); r != 0 {
		procShowWindow.Call(h, swRestore)
	}
	r, _, _ := procSetForeground.Call(h)
	return r != 0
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

// topWindowOf: the first visible, unowned top-level window owned by pid.
func topWindowOf(pid int) (uintptr, bool) {
	var found windows.HWND
	cb := syscall.NewCallback(func(h windows.HWND, _ uintptr) uintptr {
		if !windows.IsWindowVisible(h) {
			return 1
		}
		if owner, _, _ := procGetWindow.Call(uintptr(h), gwOwner); owner != 0 {
			return 1
		}
		var p uint32
		if _, err := windows.GetWindowThreadProcessId(h, &p); err == nil && int(p) == pid {
			found = h
			return 0
		}
		return 1
	})
	_ = windows.EnumWindows(cb, nil)
	return uintptr(found), found != 0
}

// consoleOf: the classic console window pid runs in. The tray app has no
// console of its own, so it can attach to pid's for a moment.
func consoleOf(pid int) (uintptr, bool) {
	if r, _, _ := procAttachConsole.Call(uintptr(uint32(pid))); r == 0 {
		return 0, false
	}
	defer procFreeConsole.Call()
	h, _, _ := procGetConsoleWnd.Call()
	if h == 0 || !windows.IsWindowVisible(windows.HWND(h)) {
		return 0, false // a pseudo console (Windows Terminal, VS Code) has a hidden one
	}
	return h, true
}
