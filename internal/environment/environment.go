// Package environment resolves the Environment a Session runs with: the SDK
// root, AVD home, adb server address, launch flags, config file and emulator
// console token file. It reads the config file but nothing else about the
// process. The caller passes in everything else.
package environment

import (
	"errors"
	"path/filepath"
	"strings"

	"github.com/circleous/droiddock/internal/adb"
	"github.com/circleous/droiddock/internal/avd"
	"github.com/circleous/droiddock/internal/config"
	"github.com/circleous/droiddock/internal/platform"
)

var (
	errNoConfigPath = errors.New("config path unavailable")
	errNoAVDHome    = errors.New("AVD home unknown: user home directory unavailable")
)

// Inputs are the facts about the process that resolution depends on.
type Inputs struct {
	ConfigPath string              // "" when the user config directory is unknown
	Lookup     func(string) string // environment variables
	Home       string              // user home directory, "" when unknown
}

// Env is a resolved Environment.
type Env struct {
	SDKRoot       string
	ADBPath       string
	EmulatorPath  string
	AVDHome       string
	ADBServerAddr string
	LaunchFlags   []string
	ConfigPath    string
	// ConsoleTokenPath is the emulator console auth token file. The emulator
	// writes it in the user home directory, where `adb emu` also reads it.
	ConsoleTokenPath string
}

// Load resolves the Environment. It creates the default config file on first
// run. When the config file cannot be read, Load still returns the
// Environment resolved as though the file were empty, together with the error.
func Load(in Inputs) (Env, error) {
	var errs []error

	cfg := config.Config{}
	if in.ConfigPath == "" {
		errs = append(errs, errNoConfigPath)
	} else if loaded, err := config.Load(in.ConfigPath); err != nil {
		errs = append(errs, err)
	} else {
		cfg = loaded
	}

	root := sdkRoot(cfg.AndroidSDKPath, in)
	env := Env{
		SDKRoot:       root,
		AVDHome:       avd.ResolveHome(in.Lookup, in.Home),
		ADBServerAddr: adb.ResolveAddr(cfg.ADBServerAddress, cfg.ADBServerPort, in.Lookup),
		LaunchFlags:   cfg.LaunchFlags,
		ConfigPath:    in.ConfigPath,
	}
	if root != "" {
		env.ADBPath = filepath.Join(root, "platform-tools", platform.Exe("adb"))
		env.EmulatorPath = filepath.Join(root, "emulator", platform.Exe("emulator"))
	}
	if in.Home != "" {
		env.ConsoleTokenPath = filepath.Join(in.Home, ".emulator_console_auth_token")
	}
	if env.AVDHome == "" {
		errs = append(errs, errNoAVDHome)
	}
	return env, errors.Join(errs...)
}

// sdkRoot applies the SDK root precedence: the config file, ANDROID_HOME,
// ANDROID_SDK_ROOT, then the platform default.
func sdkRoot(configured string, in Inputs) string {
	for _, root := range []string{configured, in.Lookup("ANDROID_HOME"), in.Lookup("ANDROID_SDK_ROOT")} {
		if root = strings.TrimSpace(root); root != "" {
			return root
		}
	}
	return platform.DefaultSDKRoot(in.Home, in.Lookup)
}
