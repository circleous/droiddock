package autostart

import (
	"testing"

	"golang.org/x/sys/windows/registry"
)

func TestWindowsRunValue(t *testing.T) {
	runKey = `Software\DroidDockTest\Run`
	t.Cleanup(func() {
		_ = registry.DeleteKey(registry.CURRENT_USER, runKey)
		_ = registry.DeleteKey(registry.CURRENT_USER, `Software\DroidDockTest`)
	})
	l := Login{ID: "io.example.app", Name: "App Test", Exe: `C:\Program Files\App\app.exe`}

	if on, err := l.Enabled(); on || err != nil {
		t.Fatalf("Enabled() before Set = %v, %v", on, err)
	}
	if err := l.Set(true); err != nil {
		t.Fatalf("Set(true) error = %v", err)
	}
	key, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.QUERY_VALUE)
	if err != nil {
		t.Fatal(err)
	}
	value, _, err := key.GetStringValue("App Test")
	key.Close()
	if err != nil || value != `"C:\Program Files\App\app.exe"` {
		t.Fatalf("Run value = %q, %v", value, err)
	}
	if on, err := l.Enabled(); !on || err != nil {
		t.Fatalf("Enabled() after Set(true) = %v, %v", on, err)
	}
	for range 2 {
		if err := l.Set(false); err != nil {
			t.Fatalf("Set(false) error = %v", err)
		}
	}
	if on, _ := l.Enabled(); on {
		t.Fatal("Enabled() after Set(false) = true")
	}
}
