package desktop

import "testing"

// A tree: 50 explorer.exe → 40 WindowsTerminal.exe (window 0xA) → 30 pwsh.exe → 20 claude.exe;
// 60 explorer.exe → 61 claude.exe (classic console, window 0xC); 70 claude.exe, parent gone.
func fakeTree() procTree {
	parents := map[int]int{20: 30, 30: 40, 40: 50, 61: 60}
	names := map[int]string{20: "claude.exe", 30: "pwsh.exe", 40: "WindowsTerminal.exe", 50: "explorer.exe", 60: "Explorer.EXE", 61: "claude.exe", 70: "claude.exe"}
	wins := map[int]uintptr{40: 0xA, 50: 0xB, 60: 0xB}
	cons := map[int]uintptr{61: 0xC}
	return procTree{
		parent:  func(p int) (int, bool) { q, ok := parents[p]; return q, ok },
		name:    func(p int) (string, bool) { n, ok := names[p]; return n, ok },
		window:  func(p int) (uintptr, bool) { w, ok := wins[p]; return w, ok },
		console: func(p int) (uintptr, bool) { w, ok := cons[p]; return w, ok },
	}
}

func TestFindWindowWalksUpToTheTerminal(t *testing.T) {
	tr := fakeTree()
	if h, ok := findWindow(20, tr); !ok || h != 0xA {
		t.Fatalf("Windows Terminal: %x %v", h, ok)
	}
	if h, ok := findWindow(61, tr); !ok || h != 0xC {
		t.Fatalf("classic console, never the shell's windows: %x %v", h, ok)
	}
	if _, ok := findWindow(70, tr); ok {
		t.Fatal("no parent, no console: nothing")
	}
	// A loop or a very deep tree ends.
	tr.parent = func(p int) (int, bool) { return p + 1, true }
	tr.console = nil
	if _, ok := findWindow(100, tr); ok {
		t.Fatal("bounded walk finds nothing")
	}
}
