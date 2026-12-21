//go:build !windows

package platform

import (
	"os/exec"
	"syscall"
)

// Detach starts cmd in its own session so it survives this process exiting.
func Detach(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
}
