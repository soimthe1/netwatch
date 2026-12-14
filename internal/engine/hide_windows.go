package engine

import (
	"os/exec"
	"syscall"
)

// hideWindow stops ping/arp flashing console windows when run as a service.
func hideWindow(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
}
