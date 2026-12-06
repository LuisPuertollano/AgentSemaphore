//go:build windows

package desktop

import (
	"os"
	"testing"

	"github.com/LuisPuertollano/AgentSemaphore/internal/proc"
)

// Runs the real system calls: the search from this test process ends (at a
// window, the shell, or the top of the tree) and never panics.
func TestRealSearchEnds(t *testing.T) {
	h, how, ok := findWindow(os.Getpid(), []string{"go"}, procTree{parent: olderParent, name: proc.Name, windows: topWindowsOf, console: consoleOf})
	t.Logf("window %#x found %v (%s)", h, ok, how)
	if ws := topWindowsOf(-1); len(ws) != 0 {
		t.Error("no process, no window")
	}
	if p, ok := olderParent(os.Getpid()); ok && p <= 4 {
		t.Errorf("parent %d", p)
	}
	if ok, _ := FocusSession(0); ok {
		t.Error("pid 0 focuses nothing")
	}
}
