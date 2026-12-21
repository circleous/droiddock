package platform

import (
	"os/exec"
)

// Exe returns the platform-specific executable name for name.
func Exe(name string) string {
	return name + exeSuffix()
}

// StartDetached starts path with args in its own session and returns without
// waiting. The process is reaped in the background.
func StartDetached(path string, args []string) error {
	cmd := exec.Command(path, args...)
	Detach(cmd)
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}

// RunDetached starts path with args in its own session, so it outlives this
// process, and waits for it to exit. A failed start returns at once.
func RunDetached(path string, args []string) error {
	cmd := exec.Command(path, args...)
	Detach(cmd)
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Wait()
}
