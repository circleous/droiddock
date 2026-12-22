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
// gives no entries and no error. List still returns an entry whose .ini file
// points at a missing directory, as the emulator does.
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

// parseIniPath returns the value of the first path= line, or "" when there is
// none.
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
