//go:build !darwin && !windows && !linux

package platform

import (
	"errors"
	"path/filepath"
)

// DefaultSDKRoot uses the Linux convention on unsupported platforms.
func DefaultSDKRoot(home string, _ func(string) string) string {
	if home == "" {
		return ""
	}
	return filepath.Join(home, "Android", "Sdk")
}

func exeSuffix() string {
	return ""
}

// OpenInEditor always returns an error on this platform.
func OpenInEditor(string) error {
	return errors.New("opening a file editor is not supported on this platform")
}
