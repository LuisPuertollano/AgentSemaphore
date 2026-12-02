//go:build windows

package desktop

import (
	"os/exec"
	"syscall"
)

// noConsole keeps a console program (code.cmd is a batch file) from opening a
// console window when started by the tray app.
func noConsole(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000} // CREATE_NO_WINDOW
}
