//go:build darwin

package platform

import (
	"os"
	"path/filepath"
)

// DefaultSDKRoot is the conventional Android SDK location on macOS.
func DefaultSDKRoot() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, "Library", "Android", "sdk")
}

func exeSuffix() string {
	return ""
}

// OpenInEditor opens p with the user's default text editor.
func OpenInEditor(p string) error {
	return StartDetached("open", []string{"-t", p}, nil)
}
