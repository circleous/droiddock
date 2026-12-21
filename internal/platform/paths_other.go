//go:build !darwin && !windows && !linux

package platform

import (
	"errors"
	"os"
	"path/filepath"
)

// DefaultSDKRoot uses the Linux convention on unsupported platforms.
func DefaultSDKRoot() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, "Android", "Sdk")
}

func exeSuffix() string {
	return ""
}

// OpenInEditor is unsupported on this platform.
func OpenInEditor(string) error {
	return errors.New("opening a file editor is not supported on this platform")
}
