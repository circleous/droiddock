//go:build !windows

package autostart

import (
	"os"
	"strings"
	"testing"
)

func noVars(string) string { return "" }

func testLogin(t *testing.T) Login {
	t.Helper()
	return Login{ID: "io.example.app", Name: "App", Exe: "/opt/app/bin/app", Home: t.TempDir(), Lookup: noVars}
}

func TestSetOnAndOff(t *testing.T) {
	l := testLogin(t)
	if on, err := l.Enabled(); on || err != nil {
		t.Fatalf("Enabled() before Set = %v, %v", on, err)
	}

	if err := l.Set(true); err != nil {
		t.Fatalf("Set(true) error = %v", err)
	}
	path, _ := l.path()
	data, err := os.ReadFile(path)
	if err != nil || string(data) != l.contents() {
		t.Fatalf("entry %s = %q, %v", path, data, err)
	}
	if !strings.HasPrefix(path, l.Home) {
		t.Fatalf("entry %s is outside the user home %s", path, l.Home)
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

func TestSetReplacesAnEarlierEntry(t *testing.T) {
	l := testLogin(t)
	if err := l.Set(true); err != nil {
		t.Fatal(err)
	}
	l.Exe = "/moved/app"
	if err := l.Set(true); err != nil {
		t.Fatal(err)
	}
	path, _ := l.path()
	data, _ := os.ReadFile(path)
	if !strings.Contains(string(data), "/moved/app") || strings.Contains(string(data), "/opt/app/bin/app") {
		t.Fatalf("entry still names the old program: %s", data)
	}
}

func TestSetNeedsTheProgramAndHome(t *testing.T) {
	l := testLogin(t)
	l.Exe = ""
	if err := l.Set(true); err == nil || err.Error() != "executable path unknown" {
		t.Fatalf("Set(true) without a program: %v", err)
	}

	l = testLogin(t)
	l.Home = ""
	if err := l.Set(true); err == nil || err.Error() != "user home directory unavailable" {
		t.Fatalf("Set(true) without a home: %v", err)
	}
	if on, err := l.Enabled(); on || err != nil {
		t.Fatalf("Enabled() without a home = %v, %v; want false without an error", on, err)
	}
}
