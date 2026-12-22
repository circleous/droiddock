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

// LaunchArgs builds the emulator's argument list: @name, then the variant
// flag, then the configured extra flags.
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

// Launch starts an emulator for avdName and waits for it to exit. The
// emulator runs in its own session, so it outlives DroidDock. A missing binary
// or failed start returns at once; a non-zero exit returns when the emulator
// exits.
func Launch(emulatorPath, avdName string, variant Variant, extraFlags []string) error {
	if !isRegularFile(emulatorPath) {
		return &notFoundError{path: emulatorPath}
	}
	return platform.RunDetached(emulatorPath, LaunchArgs(avdName, variant, extraFlags))
}

func isRegularFile(path string) bool {
	if path == "" {
		return false
	}
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}
