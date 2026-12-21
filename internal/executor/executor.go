// Package executor runs session effects that do their work once and report an
// outcome. Long-lived effects (the tracker, the delete confirmation timer)
// belong to the controller.
package executor

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/circleous/droiddock/internal/adb"
	"github.com/circleous/droiddock/internal/avd"
	"github.com/circleous/droiddock/internal/config"
	"github.com/circleous/droiddock/internal/emulator"
	"github.com/circleous/droiddock/internal/platform"
	"github.com/circleous/droiddock/internal/session"
)

// Ports are the dependencies that cannot run inside a test: the adb and
// emulator programs, the desktop editor and clipboard, and the process
// environment.
type Ports struct {
	AvdName    func(adbPath, serial string) (string, error)
	Stop       func(adbPath, serial string) error
	Launch     func(emulatorPath, avdName string, variant emulator.Variant, extraFlags []string) error
	OpenEditor func(path string) error
	Copy       func(text string)
	LoadEnv    func() (session.Env, error)
}

// Production wires the real adb, emulator and editor. The clipboard and
// environment loading come from the caller, which owns the GUI and the
// process.
func Production(copyText func(string), loadEnv func() (session.Env, error)) Ports {
	return Ports{
		AvdName: func(adbPath, serial string) (string, error) {
			return adb.Bridge{ADBPath: adbPath}.AvdName(context.Background(), serial)
		},
		Stop: func(adbPath, serial string) error {
			return adb.Bridge{ADBPath: adbPath}.Stop(context.Background(), serial)
		},
		Launch:     emulator.Launch,
		OpenEditor: platform.OpenInEditor,
		Copy:       copyText,
		LoadEnv:    loadEnv,
	}
}

// Executor runs run-once effects. Run is safe to call concurrently. AVD files
// and the log file are used directly instead of through Ports, because tests
// can point them at a temp directory.
type Executor struct {
	Ports   Ports
	LogPath string // empty disables logging
}

// Run performs effect and returns its raw outcome, blocking until the work is
// done: for LaunchEmulator, until the emulator exits. It does not run
// StartTracker or ArmDeleteTimer.
func (x Executor) Run(effect session.Effect) session.Outcome {
	switch effect.Kind {
	case session.EffectLoadEnv:
		env, err := x.Ports.LoadEnv()
		return session.Outcome{Env: env, Err: err}
	case session.EffectLookupAvdName:
		name, err := x.Ports.AvdName(effect.ADBPath, effect.Serial)
		return session.Outcome{Name: name, Err: err}
	case session.EffectLaunchEmulator:
		variant := emulator.Variant(effect.Variant)
		return session.Outcome{Err: x.Ports.Launch(effect.EmulatorPath, effect.Name, variant, effect.ExtraFlags)}
	case session.EffectStopEmulator:
		return session.Outcome{Err: x.Ports.Stop(effect.ADBPath, effect.Serial)}
	case session.EffectDeleteFiles:
		return session.Outcome{Err: avd.Delete(effect.Entry)}
	case session.EffectScanAVDs:
		entries, err := avd.List(effect.AVDHome)
		return session.Outcome{Entries: entries, Err: err}
	case session.EffectOpenEditor:
		if err := config.EnsureFile(effect.ConfigPath); err != nil {
			return session.Outcome{Err: err}
		}
		return session.Outcome{Err: x.Ports.OpenEditor(effect.ConfigPath)}
	case session.EffectCopyText:
		x.Ports.Copy(effect.Text)
		return session.Outcome{}
	case session.EffectLog:
		return session.Outcome{Err: x.appendLog(effect.Message)}
	default:
		return session.Outcome{Err: fmt.Errorf("executor cannot run effect kind %d", effect.Kind)}
	}
}

func (x Executor) appendLog(message string) error {
	if x.LogPath == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(x.LogPath), 0o755); err != nil {
		return err
	}
	file, err := os.OpenFile(x.LogPath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(file, "%s %s\n", time.Now().Format(time.RFC3339), message)
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	return err
}
