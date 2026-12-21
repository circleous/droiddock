package avd

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDeleteRemovesIniAndDir(t *testing.T) {
	home := t.TempDir()
	dir := filepath.Join(home, "Test.avd")
	if err := os.MkdirAll(filepath.Join(dir, "snapshots"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(dir, "config.ini"), "AvdId=Test\n")
	ini := filepath.Join(home, "Test.ini")
	writeFile(t, ini, "path="+dir+"\n")

	if err := Delete(Entry{Name: "Test", INIPath: ini, Dir: dir}); err != nil {
		t.Fatalf("Delete() error = %v", err)
	}
	for _, path := range []string{ini, dir} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Errorf("%s still exists (err = %v)", path, err)
		}
	}
}

func TestDeleteToleratesMissingIni(t *testing.T) {
	home := t.TempDir()
	dir := filepath.Join(home, "Test.avd")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}

	err := Delete(Entry{Name: "Test", INIPath: filepath.Join(home, "missing.ini"), Dir: dir})
	if err != nil {
		t.Fatalf("Delete() error = %v", err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Errorf("dir still exists (err = %v)", err)
	}
}

func TestDeleteGuards(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil {
		t.Skip("no home directory")
	}
	root := filepath.VolumeName(home) + string(filepath.Separator)

	tests := []Entry{
		{Name: "", Dir: filepath.Join(home, "Some.avd")},
		{Name: "Some", Dir: ""},
		{Name: "Some", Dir: root},
		{Name: "Some", Dir: home},
		{Name: filepath.Join("..", "evil"), Dir: filepath.Join(home, "evil.avd")},
	}

	for _, entry := range tests {
		if err := Delete(entry); err == nil {
			t.Errorf("Delete(%+v) = nil, want error", entry)
		}
	}
}
