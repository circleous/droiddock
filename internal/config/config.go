package config

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/BurntSushi/toml"
)

// Config is the on-disk user configuration.
type Config struct {
	AndroidSDKPath   string   `toml:"androidSDKPath,omitempty"`
	LaunchFlags      []string `toml:"launchFlags,omitempty"`
	ADBServerAddress string   `toml:"adbServerAddress,omitempty"`
	ADBServerPort    int      `toml:"adbServerPort,omitempty"`
}

const defaultContents = `androidSDKPath = ""
launchFlags = []
adbServerAddress = ""
adbServerPort = 0
`

// PathIn returns DroidDock's config file path inside the user config
// directory configDir.
func PathIn(configDir string) string {
	return filepath.Join(configDir, "droiddock", "config.toml")
}

// Load reads the config file at path, creating a default file when it is
// missing. A malformed file returns an error naming the path.
func Load(path string) (Config, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		if err := EnsureFile(path); err != nil {
			return Config{}, err
		}
		return Config{}, nil
	}
	if err != nil {
		return Config{}, err
	}

	var cfg Config
	if err := toml.Unmarshal(data, &cfg); err != nil {
		return Config{}, fmt.Errorf("parse config %s: %w", path, err)
	}
	return cfg, nil
}

// EnsureFile writes the default config to path unless a file is already there.
func EnsureFile(path string) error {
	_, err := os.Stat(path)
	if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(defaultContents), 0o644)
}
