//go:build darwin

package desktop

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework AppKit
#import <AppKit/AppKit.h>

// isApp: pid is a regular app (one with a Dock icon and windows: Terminal,
// iTerm2, VS Code…), not a helper or a command-line process.
static int isApp(int pid) {
	NSRunningApplication *a = [NSRunningApplication runningApplicationWithProcessIdentifier:(pid_t)pid];
	return a != nil && a.activationPolicy == NSApplicationActivationPolicyRegular;
}

// activateApp brings that app to the front with all its windows.
static int activateApp(int pid) {
	NSRunningApplication *a = [NSRunningApplication runningApplicationWithProcessIdentifier:(pid_t)pid];
	if (a == nil) return 0;
	if (a.hidden) [a unhide];
	return [a activateWithOptions:NSApplicationActivateAllWindows] ? 1 : 0;
}
*/
import "C"

import "github.com/LuisPuertollano/AgentSemaphore/internal/proc"

func canFocus() bool { return true }

// focusSession: on macOS the unit is the app, not the window. The walk finds
// the first parent that is a regular app (the terminal or editor) and
// activates it; that needs no Accessibility permission.
func focusSession(pid int, hints []string) (bool, string) {
	app, how, ok := findWindow(pid, hints, procTree{
		parent: proc.Parent,
		name:   proc.Name,
		windows: func(p int) []window {
			if C.isApp(C.int(p)) == 0 {
				return nil
			}
			return []window{{h: uintptr(p)}}
		},
	})
	if !ok {
		return false, how
	}
	if C.activateApp(C.int(app)) == 0 {
		return false, "app found; macOS did not activate it"
	}
	return true, "app activated (its windows, not one tab)"
}
