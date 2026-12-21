//go:build linux

package platform

import (
	"path/filepath"
)

// DefaultSDKRoot is the conventional Android SDK location on Linux, or ""
// when the user home directory is unknown.
func DefaultSDKRoot(home string, _ func(string) string) string {
	if home == "" {
		return ""
	}
	return filepath.Join(home, "Android", "Sdk")
}

func exeSuffix() string {
	return ""
}

// OpenInEditor opens p with the user's default text editor.
func OpenInEditor(p string) error {
	return StartDetached("xdg-open", []string{p})
}
