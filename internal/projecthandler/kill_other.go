//go:build !windows

package projecthandler

import (
	"os/exec"
	"syscall"
)

// stopWithChildren makes cancellation end the whole build, not only its shell.
func stopWithChildren(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
}
