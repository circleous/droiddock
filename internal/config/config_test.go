package config

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestLoadCreatesDefaultFile(t *testing.T) {
	path := PathIn(t.TempDir())

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if !reflect.DeepEqual(cfg, Config{}) {
		t.Fatalf("Load() = %+v, want zero value", cfg)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("default config not created: %v", err)
	}
	for _, key := range []string{"androidSDKPath", "launchFlags", "adbServerAddress", "adbServerPort"} {
		if !strings.Contains(string(data), key) {
			t.Errorf("default config missing %q: %s", key, data)
		}
	}
}

func TestLoadReadsValues(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	contents := `androidSDKPath = "/custom/sdk"
launchFlags = ["-no-boot-anim", "-gpu", "swiftshader"]
adbServerAddress = "10.0.0.2"
adbServerPort = 5038
`
	if err := os.WriteFile(path, []byte(contents), 0o644); err != nil {
		t.Fatal(err)
	}

	got, err := Load(path)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	want := Config{
		AndroidSDKPath:   "/custom/sdk",
		LaunchFlags:      []string{"-no-boot-anim", "-gpu", "swiftshader"},
		ADBServerAddress: "10.0.0.2",
		ADBServerPort:    5038,
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Load() = %+v, want %+v", got, want)
	}
}

func TestLoadMalformed(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	if err := os.WriteFile(path, []byte("{not toml"), 0o644); err != nil {
		t.Fatal(err)
	}

	_, err := Load(path)
	if err == nil {
		t.Fatal("Load() = nil error, want parse error")
	}
	if !strings.HasPrefix(err.Error(), "parse config "+path+":") {
		t.Fatalf("error %q does not name config path %q", err, path)
	}
}

func TestPathIn(t *testing.T) {
	if got := PathIn("/home/me/.config"); got != filepath.Join("/home/me/.config", "droiddock", "config.toml") {
		t.Fatalf("PathIn() = %q", got)
	}
}

func TestEnsureFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "config.toml")
	if err := EnsureFile(path); err != nil {
		t.Fatalf("EnsureFile() error = %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil || string(data) != defaultContents {
		t.Fatalf("default file = %q, %v", data, err)
	}

	if err := os.WriteFile(path, []byte("androidSDKPath = \"/mine\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := EnsureFile(path); err != nil {
		t.Fatalf("EnsureFile() on existing file error = %v", err)
	}
	data, _ = os.ReadFile(path)
	if string(data) != "androidSDKPath = \"/mine\"\n" {
		t.Fatalf("EnsureFile overwrote an existing file: %q", data)
	}
}
