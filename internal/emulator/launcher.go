package emulator

import (
	"io/fs"
	"os"

	"github.com/circleous/droiddock/internal/platform"
)

// Variant is how an AVD is launched.
type Variant string

const (
	VariantBoot     Variant = ""
	VariantColdBoot Variant = "cold-boot"
	VariantNoAudio  Variant = "no-audio"
)

type notFoundError struct {
	path string
}

func (e *notFoundError) Error() string {
	return "emulator binary not found at " + e.path
}

func (e *notFoundError) Is(target error) bool {
	return target == fs.ErrNotExist
}

// LaunchArgs builds the emulator argv: @name, then the variant flag, then the
// configured extra flags.
func LaunchArgs(avdName string, variant Variant, extraFlags []string) []string {
	args := make([]string, 0, len(extraFlags)+2)
	args = append(args, "@"+avdName)
	switch variant {
	case VariantColdBoot:
		args = append(args, "-no-snapshot")
	case VariantNoAudio:
		args = append(args, "-no-audio")
	}
	return append(args, extraFlags...)
}

// Launch starts an emulator for avdName without blocking the caller. A
// non-zero exit is reported to onExit; a missing binary is an operation error.
func Launch(emulatorPath, avdName string, variant Variant, extraFlags []string, onExit func(error)) error {
	if !isRegularFile(emulatorPath) {
		return &notFoundError{path: emulatorPath}
	}
	args := LaunchArgs(avdName, variant, extraFlags)
	return platform.StartDetached(emulatorPath, args, onExit)
}

func isRegularFile(path string) bool {
	if path == "" {
		return false
	}
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}
