package avd

import (
	"path/filepath"
)

// ResolveHome returns the AVD home directory using the same precedence as the
// Android emulator. Relative and empty environment values are ignored. It
// returns "" when no variable applies and userHome is unknown.
func ResolveHome(lookup func(string) string, userHome string) string {
	if v := lookup("ANDROID_AVD_HOME"); v != "" && filepath.IsAbs(v) {
		return filepath.Clean(v)
	}
	if v := lookup("ANDROID_PREFS_ROOT"); v != "" && filepath.IsAbs(v) {
		return filepath.Join(v, "avd")
	}
	if v := lookup("ANDROID_SDK_HOME"); v != "" && filepath.IsAbs(v) {
		return filepath.Join(v, "avd")
	}
	if userHome == "" {
		return ""
	}
	return filepath.Join(userHome, ".android", "avd")
}
