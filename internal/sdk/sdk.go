package sdk

import (
	"path/filepath"
	"strings"

	"github.com/circleous/droiddock/internal/platform"
)

// SDK describes a resolved Android SDK installation.
type SDK struct {
	Root         string
	ADBPath      string
	EmulatorPath string
}

// Discover resolves the SDK root and the adb/emulator executable paths.
// Precedence: configured path, ANDROID_HOME, ANDROID_SDK_ROOT, platform default.
func Discover(configured string, lookup func(string) string) SDK {
	root := strings.TrimSpace(configured)
	if root == "" {
		root = strings.TrimSpace(lookup("ANDROID_HOME"))
	}
	if root == "" {
		root = strings.TrimSpace(lookup("ANDROID_SDK_ROOT"))
	}
	if root == "" {
		root = platform.DefaultSDKRoot()
	}

	return SDK{
		Root:         root,
		ADBPath:      filepath.Join(root, "platform-tools", platform.Exe("adb")),
		EmulatorPath: filepath.Join(root, "emulator", platform.Exe("emulator")),
	}
}
