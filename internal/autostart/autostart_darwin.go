package autostart

import (
	"encoding/xml"
	"path/filepath"
	"strings"
)

// path returns the file of a per-user LaunchAgent. launchd loads the file at
// the next login, and RunAtLoad starts the program once.
func (l Login) path() (string, error) {
	if l.Home == "" {
		return "", errNoHome
	}
	return filepath.Join(l.Home, "Library", "LaunchAgents", l.ID+".plist"), nil
}

func (l Login) contents() string {
	return `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>Label</key>
	<string>` + xmlText(l.ID) + `</string>
	<key>ProgramArguments</key>
	<array>
		<string>` + xmlText(l.Exe) + `</string>
	</array>
	<key>RunAtLoad</key>
	<true/>
	<key>ProcessType</key>
	<string>Interactive</string>
</dict>
</plist>
`
}

func xmlText(s string) string {
	var b strings.Builder
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}
