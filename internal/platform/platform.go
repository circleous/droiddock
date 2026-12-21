package platform

import (
	"os/exec"
)

// Exe returns the platform-specific executable name for name.
func Exe(name string) string {
	return name + exeSuffix()
}

// StartDetached starts path with args in its own session and returns without
// waiting. A non-zero exit is reported to onExit from a background goroutine.
func StartDetached(path string, args []string, onExit func(error)) error {
	cmd := exec.Command(path, args...)
	Detach(cmd)
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() {
		if err := cmd.Wait(); err != nil && onExit != nil {
			onExit(err)
		}
	}()
	return nil
}
