package run

import (
	"os/exec"
	"syscall"
)

// Hide stops a console window from flashing when the desktop app runs a tool.
func Hide(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
}
