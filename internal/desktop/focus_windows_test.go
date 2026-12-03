//go:build windows

package desktop

import (
	"os"
	"testing"

	"github.com/LuisPuertollano/AgentSemaphore/internal/proc"
)

// Runs the real system calls: the walk from this test process ends (at a
// window, the shell, or the top of the tree) and never panics.
func TestRealTreeWalkEnds(t *testing.T) {
	h, ok := findWindow(os.Getpid(), procTree{parent: olderParent, name: proc.Name, window: topWindowOf, console: consoleOf})
	t.Logf("window %#x found %v", h, ok)
	if _, ok := topWindowOf(-1); ok {
		t.Error("no process, no window")
	}
	if p, ok := olderParent(os.Getpid()); ok && p <= 4 {
		t.Errorf("parent %d", p)
	}
	if FocusSession(0) {
		t.Error("pid 0 focuses nothing")
	}
}
