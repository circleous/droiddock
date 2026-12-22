package avd

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// Delete removes an AVD's .ini file and its .avd directory. It refuses an empty
// name, a name that contains a path separator, an empty directory, the
// filesystem root, the user home directory, and a directory named . or ..
func Delete(entry Entry) error {
	name := strings.TrimSpace(entry.Name)
	if name == "" {
		return errors.New("refusing to delete AVD with an empty name")
	}
	if name != filepath.Base(name) {
		return fmt.Errorf("refusing to delete AVD with an invalid name %q", name)
	}
	if strings.TrimSpace(entry.Dir) == "" {
		return errors.New("refusing to delete AVD with an empty directory")
	}

	dir := filepath.Clean(entry.Dir)
	if err := checkSafeDir(dir); err != nil {
		return err
	}

	if entry.INIPath != "" {
		if err := os.Remove(entry.INIPath); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	return os.RemoveAll(dir)
}

func checkSafeDir(dir string) error {
	root := filepath.VolumeName(dir) + string(filepath.Separator)
	if dir == root {
		return fmt.Errorf("refusing to delete filesystem root %q", dir)
	}

	switch filepath.Base(dir) {
	case ".", "..", string(filepath.Separator):
		return fmt.Errorf("refusing to delete unsafe directory %q", dir)
	}

	if home, err := os.UserHomeDir(); err == nil && home != "" {
		if filepath.Clean(home) == dir {
			return fmt.Errorf("refusing to delete user home directory %q", dir)
		}
	}
	return nil
}
