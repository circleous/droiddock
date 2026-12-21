//go:build windows

package platform

import (
	"path/filepath"
)

// DefaultSDKRoot is the conventional Android SDK location on Windows, under
// LOCALAPPDATA or the user home's AppData\Local. It is "" when neither is
// known.
func DefaultSDKRoot(home string, lookup func(string) string) string {
	base := lookup("LOCALAPPDATA")
	if base == "" && home != "" {
		base = filepath.Join(home, "AppData", "Local")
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
	return StartDetached("cmd", []string{"/c", "start", "", p})
}
