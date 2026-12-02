package desktop

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
)

// Editors tried, in order, when no editor is set: VS Code, Cursor, Windsurf.
var Editors = []string{"code", "cursor", "windsurf"}

// OpenFolder opens dir in an editor: the command editor if given (a program
// name or path, run without a shell), else the first of Editors found on the
// PATH, else the system file manager. dir must be an existing absolute folder.
func OpenFolder(dir, editor string) error {
	if !filepath.IsAbs(dir) {
		return errors.New("not an absolute folder: " + dir)
	}
	if fi, err := os.Stat(dir); err != nil || !fi.IsDir() {
		return errors.New("folder not found: " + dir)
	}
	candidates := Editors
	if editor != "" {
		candidates = []string{editor}
	}
	for _, e := range candidates {
		if p, err := exec.LookPath(e); err == nil {
			cmd := exec.Command(p, dir)
			noConsole(cmd)
			return cmd.Start()
		}
	}
	switch runtime.GOOS {
	case "windows":
		return exec.Command("explorer.exe", dir).Start()
	case "darwin":
		return exec.Command("open", dir).Start()
	}
	return exec.Command("xdg-open", dir).Start()
}
