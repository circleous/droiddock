//go:build !darwin && !windows

package autostart

import (
	"path/filepath"
	"testing"
)

func TestXDGPath(t *testing.T) {
	l := testLogin(t)
	if path, _ := l.path(); path != filepath.Join(l.Home, ".config", "autostart", "io.example.app.desktop") {
		t.Fatalf("path() = %q", path)
	}

	l.Lookup = func(string) string { return "/xdg" }
	if path, _ := l.path(); path != "/xdg/autostart/io.example.app.desktop" {
		t.Fatalf("path() with XDG_CONFIG_HOME = %q", path)
	}

	l.Lookup = func(string) string { return "relative/xdg" }
	if path, _ := l.path(); path != filepath.Join(l.Home, ".config", "autostart", "io.example.app.desktop") {
		t.Fatalf("path() with a relative XDG_CONFIG_HOME = %q", path)
	}
}

func TestXDGContents(t *testing.T) {
	l := testLogin(t)
	want := "[Desktop Entry]\nType=Application\nName=App\nExec=\"/opt/app/bin/app\"\nTerminal=false\nX-GNOME-Autostart-enabled=true\n"
	if got := l.contents(); got != want {
		t.Fatalf("contents() = %q, want %q", got, want)
	}
}

func TestXDGQuotesTheProgramPath(t *testing.T) {
	cases := map[string]string{
		"/opt/My App/app":    `"/opt/My App/app"`,
		`/opt/a"b/app`:       `"/opt/a\\"b/app"`,
		"/opt/$HOME/`x`/app": "\"/opt/\\\\$HOME/\\\\`x\\\\`/app\"",
		`/opt/back\slash`:    `"/opt/back\\\\slash"`,
		"/opt/100%/app":      `"/opt/100%%/app"`,
	}
	for exe, want := range cases {
		if got := desktopString(execQuote(exe)); got != want {
			t.Errorf("Exec for %q = %s, want %s", exe, got, want)
		}
	}
}
