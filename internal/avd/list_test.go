package avd

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestList(t *testing.T) {
	home := t.TempDir()
	realDir := filepath.Join(t.TempDir(), "Real.avd")
	if err := os.MkdirAll(filepath.Join(realDir, "snapshots"), 0o755); err != nil {
		t.Fatal(err)
	}

	writeFile(t, filepath.Join(home, "Good.ini"), "path="+realDir+"\npath.rel=Real.avd\ntarget=android-34\n")
	writeFile(t, filepath.Join(home, "BadPath.ini"), "path="+filepath.Join(t.TempDir(), "missing.avd")+"\n")
	writeFile(t, filepath.Join(home, "NoPath.ini"), "AvdId=NoPath\n")
	writeFile(t, filepath.Join(home, "Relative.ini"), "path=relative/avd\n")
	writeFile(t, filepath.Join(home, "notes.txt"), "not an AVD\n")
	if err := os.MkdirAll(filepath.Join(home, "foo.ini"), 0o755); err != nil {
		t.Fatal(err)
	}

	entries, err := List(home)
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}

	names := make([]string, 0, len(entries))
	byName := map[string]Entry{}
	for _, entry := range entries {
		names = append(names, entry.Name)
		byName[entry.Name] = entry
	}

	wantNames := []string{"BadPath", "Good", "NoPath", "Relative"}
	if !reflect.DeepEqual(names, wantNames) {
		t.Fatalf("names = %v, want %v", names, wantNames)
	}

	if got := byName["Good"].Dir; got != realDir {
		t.Errorf("Good.Dir = %q, want %q", got, realDir)
	}
	if got := byName["Good"].INIPath; got != filepath.Join(home, "Good.ini") {
		t.Errorf("Good.INIPath = %q", got)
	}
	if got := byName["NoPath"].Dir; got != filepath.Join(home, "NoPath.avd") {
		t.Errorf("NoPath.Dir = %q, want default", got)
	}
	if got := byName["Relative"].Dir; got != filepath.Join(home, "Relative.avd") {
		t.Errorf("Relative.Dir = %q, want default", got)
	}
}

func TestListMissingHome(t *testing.T) {
	entries, err := List(filepath.Join(t.TempDir(), "does-not-exist"))
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if entries != nil {
		t.Fatalf("List() = %v, want nil", entries)
	}
}

func writeFile(t *testing.T, path, contents string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(contents), 0o644); err != nil {
		t.Fatal(err)
	}
}
