//go:build !darwin && !windows

package autostart

import (
	"path/filepath"
	"strings"
)

// path follows the XDG Autostart specification, under which desktop sessions
// start every entry in $XDG_CONFIG_HOME/autostart at login. It ignores a
// relative XDG_CONFIG_HOME, as the XDG Base Directory specification requires.
func (l Login) path() (string, error) {
	dir := l.Lookup("XDG_CONFIG_HOME")
	if !filepath.IsAbs(dir) {
		if l.Home == "" {
			return "", errNoHome
		}
		dir = filepath.Join(l.Home, ".config")
	}
	return filepath.Join(dir, "autostart", l.ID+".desktop"), nil
}

func (l Login) contents() string {
	return "[Desktop Entry]\n" +
		"Type=Application\n" +
		"Name=" + desktopString(l.Name) + "\n" +
		"Exec=" + desktopString(execQuote(l.Exe)) + "\n" +
		"Terminal=false\n" +
		"X-GNOME-Autostart-enabled=true\n"
}

// execQuote quotes path as one Exec argument. Inside double quotes the
// Desktop Entry specification requires a backslash before ", `, $ and \, and
// a literal % is written %% so it is not read as a field code.
func execQuote(path string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range path {
		switch r {
		case '"', '`', '$', '\\':
			b.WriteByte('\\')
		case '%':
			b.WriteByte('%')
		}
		b.WriteRune(r)
	}
	b.WriteByte('"')
	return b.String()
}

// desktopString escapes a value of type string. Readers undo this before they
// unquote Exec, so a backslash from execQuote is written twice.
func desktopString(s string) string {
	return strings.NewReplacer(`\`, `\\`, "\n", `\n`, "\r", `\r`, "\t", `\t`).Replace(s)
}
