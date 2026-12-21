package avd

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Entry describes one AVD discovered from an .ini file in the AVD home.
type Entry struct {
	Name    string
	INIPath string
	Dir     string
}

// List returns the AVDs found in avdHome, sorted by name. A missing AVD home
// yields no entries and no error. Entries whose .ini points at a missing
// directory are still listed, matching the emulator's own behaviour.
func List(avdHome string) ([]Entry, error) {
	dirEntries, err := os.ReadDir(avdHome)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}

	entries := make([]Entry, 0, len(dirEntries))
	for _, de := range dirEntries {
		if de.IsDir() {
			continue
		}
		fileName := de.Name()
		if !strings.HasSuffix(fileName, ".ini") {
			continue
		}
		name := strings.TrimSuffix(fileName, ".ini")
		if name == "" {
			continue
		}

		iniPath := filepath.Join(avdHome, fileName)
		dir := filepath.Join(avdHome, name+".avd")
		if data, err := os.ReadFile(iniPath); err == nil {
			if p := parseIniPath(data); p != "" && filepath.IsAbs(p) {
				dir = filepath.Clean(p)
			}
		}

		entries = append(entries, Entry{Name: name, INIPath: iniPath, Dir: dir})
	}

	sort.Slice(entries, func(i, j int) bool {
		return entries[i].Name < entries[j].Name
	})
	return entries, nil
}

// parseIniPath returns the first absolute-looking path= value, or "".
func parseIniPath(data []byte) string {
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "path=") {
			continue
		}
		return strings.TrimSpace(strings.TrimPrefix(line, "path="))
	}
	return ""
}
