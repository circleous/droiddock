//go:build darwin

package platform

import (
	"path/filepath"
)

// DefaultSDKRoot is the conventional Android SDK location on macOS, or ""
// when the user home directory is unknown.
func DefaultSDKRoot(home string, _ func(string) string) string {
	if home == "" {
		return ""
	}
	return filepath.Join(home, "Library", "Android", "sdk")
}

func exeSuffix() string {
	return ""
}

// OpenInEditor opens p with the user's default text editor.
func OpenInEditor(p string) error {
	return StartDetached("open", []string{"-t", p})
}
