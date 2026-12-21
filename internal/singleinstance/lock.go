package singleinstance

import (
	"errors"
	"os"
	"path/filepath"

	"github.com/gofrs/flock"
)

// ErrAlreadyRunning is returned when another process holds the lock.
var ErrAlreadyRunning = errors.New("another DroidDock instance is already running")

// Lock is an exclusive file lock held until Release is called.
type Lock struct {
	file *flock.Flock
}

// Release frees the lock. It is safe to call more than once.
func (l *Lock) Release() {
	if l == nil || l.file == nil {
		return
	}
	_ = l.file.Close()
	l.file = nil
}

// Acquire takes the per-user DroidDock lock without blocking.
func Acquire() (*Lock, error) {
	dir, err := os.UserCacheDir()
	if err != nil {
		return nil, err
	}
	return acquireFile(filepath.Join(dir, "droiddock", "droiddock.lock"))
}

func acquireFile(path string) (*Lock, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	file := flock.New(path)
	locked, err := file.TryLock()
	if err != nil {
		_ = file.Close()
		return nil, err
	}
	if !locked {
		_ = file.Close()
		return nil, ErrAlreadyRunning
	}
	return &Lock{file: file}, nil
}
