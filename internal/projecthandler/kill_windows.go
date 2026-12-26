package projecthandler

import (
	"os/exec"
	"strconv"
	"syscall"
)

const createNoWindow = 0x08000000

// stopWithChildren makes cancellation end the whole build. Killing only cmd.exe
// would leave node, ng or dotnet running.
func stopWithChildren(cmd *exec.Cmd) {
	cmd.Cancel = func() error {
		kill := exec.Command("taskkill", "/T", "/F", "/PID", strconv.Itoa(cmd.Process.Pid))
		kill.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
		if err := kill.Run(); err != nil {
			return cmd.Process.Kill()
		}
		return nil
	}
}
