package singleinstance

import (
	"errors"
	"path/filepath"
	"testing"
)

func TestAcquireFileExclusive(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "droiddock.lock")

	first, err := acquireFile(path)
	if err != nil {
		t.Fatalf("first acquire failed: %v", err)
	}

	second, err := acquireFile(path)
	if !errors.Is(err, ErrAlreadyRunning) {
		t.Fatalf("second acquire error = %v, want ErrAlreadyRunning", err)
	}
	if second != nil {
		t.Fatalf("second acquire returned a lock alongside ErrAlreadyRunning")
	}

	first.Release()
	first.Release()

	third, err := acquireFile(path)
	if err != nil {
		t.Fatalf("acquire after release failed: %v", err)
	}
	third.Release()
}
