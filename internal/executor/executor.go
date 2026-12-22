// Package executor runs session effects that do their work once and report an
// outcome. The controller runs the long-lived effects, which are the Tracker
// and the Delete confirmation timer.
package executor

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/circleous/droiddock/internal/adb"
	"github.com/circleous/droiddock/internal/autostart"
	"github.com/circleous/droiddock/internal/avd"
	"github.com/circleous/droiddock/internal/config"
	"github.com/circleous/droiddock/internal/emulator"
	"github.com/circleous/droiddock/internal/environment"
	"github.com/circleous/droiddock/internal/platform"
	"github.com/circleous/droiddock/internal/session"
)

// Ports are the dependencies that cannot run inside a test: emulator consoles
// and the adb server, the emulator program, the desktop editor and clipboard,
// and the OS list of programs started at login.
type Ports struct {
	AvdName    func(tokenPath, serial string) (string, error)
	Stop       func(addr, tokenPath, serial string) error
	Launch     func(emulatorPath, avdName string, variant emulator.Variant, extraFlags []string) error
	OpenEditor func(path string) error
	Copy       func(text string)

	StartAtLogin    func() (bool, error)
	SetStartAtLogin func(on bool) error
}

// Production returns the Ports that DroidDock runs with. The caller passes the
// clipboard writer, because the caller owns the GUI. login names this
// program's entry in the OS list of programs started at login.
func Production(copyText func(string), login autostart.Login) Ports {
	return Ports{
		AvdName: func(tokenPath, serial string) (string, error) {
			return adb.Bridge{TokenPath: tokenPath}.AvdName(context.Background(), serial)
		},
		Stop: func(addr, tokenPath, serial string) error {
			return adb.Bridge{Addr: addr, TokenPath: tokenPath}.Stop(context.Background(), serial)
		},
		Launch:     emulator.Launch,
		OpenEditor: platform.OpenInEditor,
		Copy:       copyText,

		StartAtLogin:    login.Enabled,
		SetStartAtLogin: login.Set,
	}
}

// Executor runs run-once effects. Run is safe to call concurrently. The
// Executor reads and writes the config file, AVD files and log file itself
// instead of through Ports, because tests can point them at a temporary
// directory.
type Executor struct {
	Ports   Ports
	Inputs  environment.Inputs
	LogPath string // empty disables logging
}

// Run performs effect and returns its raw outcome. It blocks until the work is
// done, which for LaunchEmulator is when the emulator exits. It does not run
// StartTracker or ArmDeleteTimer.
func (x Executor) Run(effect session.Effect) session.Outcome {
	switch effect.Kind {
	case session.EffectLoadEnv:
		env, err := environment.Load(x.Inputs)
		return session.Outcome{Env: env, Err: err}
	case session.EffectLookupAvdName:
		name, err := x.Ports.AvdName(effect.TokenPath, effect.Serial)
		return session.Outcome{Name: name, Err: err}
	case session.EffectLaunchEmulator:
		variant := emulator.Variant(effect.Variant)
		return session.Outcome{Err: x.Ports.Launch(effect.EmulatorPath, effect.Name, variant, effect.ExtraFlags)}
	case session.EffectStopEmulator:
		return session.Outcome{Err: x.Ports.Stop(effect.Addr, effect.TokenPath, effect.Serial)}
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
	case session.EffectReadStartAtLogin:
		on, err := x.Ports.StartAtLogin()
		return session.Outcome{On: on, Err: err}
	case session.EffectSetStartAtLogin:
		return session.Outcome{Err: x.Ports.SetStartAtLogin(effect.StartAtLogin)}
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
