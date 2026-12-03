package desktop

import "strings"

// maxAncestors bounds the walk up the process tree.
const maxAncestors = 12

// stopAt: processes whose windows are never the session's own (the Windows
// shell owns the taskbar and desktop; a session started from the Start menu
// or Explorer has it as an ancestor).
var stopAt = map[string]bool{
	"explorer.exe": true, "svchost.exe": true, "services.exe": true, "wininit.exe": true, // Windows
	"launchd": true, "loginwindow": true, // macOS
	"systemd": true, "init": true, "gnome-shell": true, "plasmashell": true, "kwin_x11": true, "kwin_wayland": true, // Linux
}

// procTree is what the walk needs from the system; tests replace it.
type procTree struct {
	parent  func(pid int) (int, bool) // only when the parent started before the child
	name    func(pid int) (string, bool)
	window  func(pid int) (uintptr, bool) // a visible, unowned top-level window of pid
	console func(pid int) (uintptr, bool) // the console window pid is attached to, if any
}

// findWindow walks from pid up its parents and returns the first window one
// of them owns: the terminal (Windows Terminal, VS Code, …) the agent runs
// in. Without one it tries the console window of pid (classic console host).
func findWindow(pid int, t procTree) (uintptr, bool) {
	for p, i := pid, 0; p > 4 && i < maxAncestors; i++ {
		if n, ok := t.name(p); ok && stopAt[strings.ToLower(n)] {
			break
		}
		if h, ok := t.window(p); ok {
			return h, true
		}
		next, ok := t.parent(p)
		if !ok || next == p {
			break
		}
		p = next
	}
	if t.console != nil {
		return t.console(pid)
	}
	return 0, false
}

// CanFocus reports whether FocusSession can work on this system now.
func CanFocus() bool { return canFocus() }

// FocusSession brings the window an agent process runs in to the front: its
// terminal or editor. false when none was found (the caller falls back).
func FocusSession(pid int) bool {
	if pid <= 0 || !canFocus() {
		return false
	}
	return focusSession(pid)
}
