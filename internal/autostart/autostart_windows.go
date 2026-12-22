package autostart

import (
	"errors"

	"golang.org/x/sys/windows/registry"
)

// runKey is the per-user registry key whose values Windows starts at login.
// Tests point it at a scratch key.
var runKey = `Software\Microsoft\Windows\CurrentVersion\Run`

// Enabled reports whether the Run key has a value named l.Name.
func (l Login) Enabled() (bool, error) {
	key, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.QUERY_VALUE)
	if errors.Is(err, registry.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	defer key.Close()
	_, _, err = key.GetStringValue(l.Name)
	if errors.Is(err, registry.ErrNotExist) {
		return false, nil
	}
	return err == nil, err
}

// Set writes the Run value for l.Exe when on is true, replacing any earlier
// one, and deletes it when on is false. It does not start or stop the
// program, so the change takes effect at the next login.
func (l Login) Set(on bool) error {
	if !on {
		key, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.SET_VALUE)
		if errors.Is(err, registry.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		defer key.Close()
		if err := key.DeleteValue(l.Name); err != nil && !errors.Is(err, registry.ErrNotExist) {
			return err
		}
		return nil
	}
	if l.Exe == "" {
		return errNoExe
	}
	key, _, err := registry.CreateKey(registry.CURRENT_USER, runKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer key.Close()
	// Windows splits an unquoted command line at the first space.
	return key.SetStringValue(l.Name, `"`+l.Exe+`"`)
}
