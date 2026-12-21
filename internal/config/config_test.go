package config

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func isolate(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("USERPROFILE", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("AppData", dir)
}

func TestLoadCreatesDefaultFile(t *testing.T) {
	isolate(t)

	path, err := Path()
	if err != nil {
		t.Fatal(err)
	}
	_ = os.RemoveAll(filepath.Dir(path))

	cfg, err := Load()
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

func TestSaveLoadRoundtrip(t *testing.T) {
	isolate(t)

	want := Config{
		AndroidSDKPath:   "/custom/sdk",
		LaunchFlags:      []string{"-no-boot-anim", "-gpu", "swiftshader"},
		ADBServerAddress: "10.0.0.2",
		ADBServerPort:    5038,
	}
	if err := Save(want); err != nil {
		t.Fatalf("Save() error = %v", err)
	}

	got, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Load() = %+v, want %+v", got, want)
	}
}

func TestLoadMalformed(t *testing.T) {
	isolate(t)

	path, err := Path()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("{not toml"), 0o644); err != nil {
		t.Fatal(err)
	}

	_, err = Load()
	if err == nil {
		t.Fatal("Load() = nil error, want parse error")
	}
	if !strings.Contains(err.Error(), path) {
		t.Fatalf("error %q does not mention config path %q", err, path)
	}
	if !strings.HasSuffix(path, filepath.Join("droiddock", "config.toml")) {
		t.Fatalf("config path = %q, want config.toml", path)
	}
}
