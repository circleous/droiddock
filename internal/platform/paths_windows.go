//go:build windows

package platform

import (
	"os"
	"path/filepath"
)

// DefaultSDKRoot is the conventional Android SDK location on Windows.
func DefaultSDKRoot() string {
	base := os.Getenv("LOCALAPPDATA")
	if base == "" {
		if home, err := os.UserHomeDir(); err == nil {
			base = filepath.Join(home, "AppData", "Local")
		}
	}
	if base == "" {
		return ""
	}
	return filepath.Join(base, "Android", "Sdk")
}

func exeSuffix() string {
	return ".exe"
}

// OpenInEditor opens p with the user's default text editor.
func OpenInEditor(p string) error {
	return StartDetached("cmd", []string{"/c", "start", "", p}, nil)
}
