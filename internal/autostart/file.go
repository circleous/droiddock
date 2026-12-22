//go:build !windows

package autostart

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

var errNoHome = errors.New("user home directory unavailable")

// Enabled reports whether the entry exists. An unknown user home reports
// false without an error, because the Environment already reports it.
func (l Login) Enabled() (bool, error) {
	path, err := l.path()
	if err != nil {
		return false, nil
	}
	_, err = os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	return err == nil, err
}

// Set writes the entry for l.Exe when on is true, replacing any earlier one,
// and removes it when on is false. It does not start or stop the program, so
// the change takes effect at the next login.
func (l Login) Set(on bool) error {
	path, err := l.path()
	if err != nil {
		return err
	}
	if !on {
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return nil
	}
	if l.Exe == "" {
		return errNoExe
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(l.contents()), 0o644)
}
