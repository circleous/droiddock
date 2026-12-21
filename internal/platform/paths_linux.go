//go:build linux

package platform

import (
	"os"
	"path/filepath"
)

// DefaultSDKRoot is the conventional Android SDK location on Linux.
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

// OpenInEditor opens p with the user's default text editor.
func OpenInEditor(p string) error {
	return StartDetached("xdg-open", []string{p}, nil)
}
