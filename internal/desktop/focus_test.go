package desktop

import "testing"

// A tree: 50 explorer.exe → 40 WindowsTerminal.exe (two windows: 0xA front, 0xD) → 30 pwsh.exe → 20 claude.exe;
// 60 explorer.exe → 61 claude.exe (classic console, window 0xC); 70 claude.exe, parent gone;
// 80 Code.exe (windows "notes - Visual Studio Code" front, "api - Visual Studio Code") → 81 → 82 claude.exe.
func fakeTree() procTree {
	parents := map[int]int{20: 30, 30: 40, 40: 50, 61: 60, 82: 81, 81: 80}
	names := map[int]string{20: "claude.exe", 30: "pwsh.exe", 40: "WindowsTerminal.exe", 50: "explorer.exe", 60: "Explorer.EXE", 61: "claude.exe", 70: "claude.exe", 80: "Code.exe", 81: "Code.exe", 82: "claude.exe"}
	wins := map[int][]window{
		40: {{0xA, "other tab"}, {0xD, "✳ Tests del agent semaphore"}},
		50: {{0xB, "Program Manager"}},
		60: {{0xB, "Program Manager"}},
		80: {{0xE, "notes - Visual Studio Code"}, {0xF, "main.go - api - Visual Studio Code"}},
	}
	// 20's pseudo console is owned by the second Windows Terminal window; 61 has a classic console.
	cons := map[int]window{20: {0xD, ""}, 61: {0xC, ""}}
	return procTree{
		parent:  func(p int) (int, bool) { q, ok := parents[p]; return q, ok },
		name:    func(p int) (string, bool) { n, ok := names[p]; return n, ok },
		windows: func(p int) []window { return wins[p] },
		console: func(p int) (window, bool) { w, ok := cons[p]; return w, ok },
	}
}

func TestFindWindowPicksTheSessionsOwnWindow(t *testing.T) {
	tr := fakeTree()
	if h, how, ok := findWindow(20, nil, tr); !ok || h != 0xD || how != "console" {
		t.Fatalf("Windows Terminal: the window owning the session's console, not the front one: %x %q", h, how)
	}
	if h, _, ok := findWindow(61, nil, tr); !ok || h != 0xC {
		t.Fatalf("classic console, never the shell's windows: %x", h)
	}
	if _, _, ok := findWindow(70, nil, tr); ok {
		t.Fatal("no parent, no console: nothing")
	}
	if h, how, ok := findWindow(82, []string{"api-session", "api"}, tr); !ok || h != 0xF {
		t.Fatalf("VS Code: the window whose title names the folder: %x %q", h, how)
	}
	if h, how, _ := findWindow(82, []string{"zz"}, tr); h != 0xE || how != "parent window (front one of several; none named the session)" {
		t.Fatalf("no title match: the front one, and the log says so: %x %q", h, how)
	}
	// Without a console window, the walk with hints still finds the Terminal window by title.
	tr.console = nil
	if h, _, _ := findWindow(20, []string{"Tests del agent semaphore"}, tr); h != 0xD {
		t.Fatalf("title hint: %x", h)
	}
	// A loop or a very deep tree ends.
	tr.parent = func(p int) (int, bool) { return p + 1, true }
	tr.windows = func(int) []window { return nil }
	if _, _, ok := findWindow(100, nil, tr); ok {
		t.Fatal("bounded walk finds nothing")
	}
}

func TestTitleHints(t *testing.T) {
	if !titleNames("main.go - API - Visual Studio Code", []string{"api"}) {
		t.Error("case-insensitive")
	}
	if titleNames("a - Visual Studio Code", []string{"a", ""}) {
		t.Error("hints shorter than 3 characters match too much")
	}
}
