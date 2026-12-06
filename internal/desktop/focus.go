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

// procTree is what the search needs from the system; tests replace it.
type procTree struct {
	parent func(pid int) (int, bool) // only when the parent started before the child
	name   func(pid int) (string, bool)
	// windows lists the visible, unowned top-level windows of pid, front first.
	windows func(pid int) []window
	// console is the exact window pid's console is shown in, if the system can
	// tell (Windows: a classic console window, or the Windows Terminal window
	// that owns the pseudo console of pid's tab).
	console func(pid int) (window, bool)
}

type window struct {
	h     uintptr
	title string
}

// findWindow returns the window the agent process pid runs in, and how it
// was found (for the log):
//  1. the window of its own console, which names the exact terminal window,
//     even when one terminal process has several windows;
//  2. else the first parent with windows (VS Code, Cursor, a terminal without
//     consoles), taking among them one whose title names the session (hints:
//     its name, its folder), else the front one.
func findWindow(pid int, hints []string, t procTree) (uintptr, string, bool) {
	if t.console != nil {
		if w, ok := t.console(pid); ok {
			return w.h, "console", true
		}
	}
	for p, i := pid, 0; p > 4 && i < maxAncestors; i++ {
		if n, ok := t.name(p); ok && stopAt[strings.ToLower(n)] {
			break
		}
		if ws := t.windows(p); len(ws) > 0 {
			for _, w := range ws {
				if titleNames(w.title, hints) {
					return w.h, "parent window with the session in its title", true
				}
			}
			how := "parent window (front one)"
			if len(ws) > 1 {
				how = "parent window (front one of several; none named the session)"
			}
			return ws[0].h, how, true
		}
		next, ok := t.parent(p)
		if !ok || next == p {
			break
		}
		p = next
	}
	return 0, "no window found", false
}

// titleNames: the window title contains one of the hints (case-insensitive).
func titleNames(title string, hints []string) bool {
	t := strings.ToLower(title)
	for _, h := range hints {
		if h = strings.ToLower(strings.TrimSpace(h)); len(h) >= 3 && strings.Contains(t, h) {
			return true
		}
	}
	return false
}

// CanFocus reports whether FocusSession can work on this system now.
func CanFocus() bool { return canFocus() }

// FocusSession brings the window an agent process runs in to the front: its
// terminal or editor. hints (the session's name, its folder) pick the right
// window when a program has several. false when none was found (the caller
// falls back); how says what was done, for the log.
func FocusSession(pid int, hints ...string) (ok bool, how string) {
	if pid <= 0 || !canFocus() {
		return false, "not supported here"
	}
	return focusSession(pid, hints)
}
