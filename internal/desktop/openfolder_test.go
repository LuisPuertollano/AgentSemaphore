package desktop

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func TestOpenFolderRefusesWhatIsNotAFolder(t *testing.T) {
	if OpenFolder("relative/dir", "") == nil {
		t.Error("a relative path is refused")
	}
	if OpenFolder(filepath.Join(t.TempDir(), "missing"), "") == nil {
		t.Error("a missing folder is refused")
	}
}

func TestOpenFolderRunsTheChosenEditor(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses a shell script as the editor")
	}
	bin, dir := t.TempDir(), t.TempDir()
	out := filepath.Join(bin, "opened")
	script := "#!/bin/sh\nprintf '%s' \"$1\" > " + out + "\n"
	if err := os.WriteFile(filepath.Join(bin, "myeditor"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	if err := OpenFolder(dir, "myeditor"); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 50; i++ {
		if b, err := os.ReadFile(out); err == nil && string(b) == dir {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("the editor was not started with the folder")
}
