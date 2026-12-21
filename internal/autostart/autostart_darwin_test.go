package autostart

import (
	"encoding/xml"
	"io"
	"path/filepath"
	"strings"
	"testing"
)

func TestDarwinWritesALaunchAgent(t *testing.T) {
	l := testLogin(t)
	path, err := l.path()
	if err != nil || path != filepath.Join(l.Home, "Library", "LaunchAgents", "io.example.app.plist") {
		t.Fatalf("path() = %q, %v", path, err)
	}
	for _, want := range []string{
		"<key>Label</key>\n\t<string>io.example.app</string>",
		"<string>/opt/app/bin/app</string>",
		"<key>RunAtLoad</key>\n\t<true/>",
	} {
		if !strings.Contains(l.contents(), want) {
			t.Fatalf("plist lacks %q:\n%s", want, l.contents())
		}
	}
}

func TestDarwinEscapesTheProgramPath(t *testing.T) {
	l := testLogin(t)
	l.Exe = `/Apps/R&D <test>/Droid "Dock".app/Contents/MacOS/droiddock`

	decoder := xml.NewDecoder(strings.NewReader(l.contents()))
	var strs []string
	for {
		tok, err := decoder.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatalf("plist is not well-formed XML: %v", err)
		}
		if start, ok := tok.(xml.StartElement); ok && start.Name.Local == "string" {
			var s string
			if err := decoder.DecodeElement(&s, &start); err != nil {
				t.Fatal(err)
			}
			strs = append(strs, s)
		}
	}
	if len(strs) < 2 || strs[1] != l.Exe {
		t.Fatalf("decoded strings = %q, want the program path %q", strs, l.Exe)
	}
}
