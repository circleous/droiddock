package main

import (
	"strings"
	"testing"

	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/theme"
)

func TestTrayIcon(t *testing.T) {
	test.NewApp()

	mac := trayIcon("darwin")
	if _, ok := mac.(*theme.ThemedResource); !ok {
		t.Fatalf("macOS tray icon type = %T, want *theme.ThemedResource", mac)
	}
	content := string(mac.Content())
	for _, want := range []string{"<svg", "<path", "<circle", "stroke"} {
		if !strings.Contains(content, want) {
			t.Fatalf("macOS tray icon content missing %q: %q", want, content)
		}
	}

	other := trayIcon("linux")
	if _, ok := other.(*theme.ThemedResource); ok {
		t.Fatalf("non-macOS tray icon should use the color icon")
	}
	if other.Name() != "Icon.png" {
		t.Fatalf("non-macOS tray icon name = %q, want Icon.png", other.Name())
	}
}
