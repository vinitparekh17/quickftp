package source

import (
	"os/exec"
	"syscall"
)

// hideWindow stops Windows from opening a console for every git command.
func hideWindow(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000} // CREATE_NO_WINDOW
}
