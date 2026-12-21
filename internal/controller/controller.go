package controller

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/driver/desktop"

	"github.com/circleous/droiddock/internal/adb"
	"github.com/circleous/droiddock/internal/avd"
	"github.com/circleous/droiddock/internal/config"
	"github.com/circleous/droiddock/internal/emulator"
	"github.com/circleous/droiddock/internal/menu"
	"github.com/circleous/droiddock/internal/platform"
	"github.com/circleous/droiddock/internal/sdk"
	"github.com/circleous/droiddock/internal/session"
)

const deleteConfirmTimeout = 8 * time.Second

// Controller is the Fyne adapter around the pure session reducer. It owns the
// event loop, goroutines, timers, tracker loop, effect execution and rendering.
type Controller struct {
	app        fyne.App
	desktopApp desktop.App
	clipboard  fyne.Clipboard
	events     chan session.Event

	state    session.State
	lastHash string

	cfgPath       string
	logPath       string
	trackerCancel context.CancelFunc
	deleteTimer   *time.Timer
}

// New builds a controller, synchronously loads the environment and scans AVDs
// through the same paths used by effects, and seeds the session state.
func New(a fyne.App) *Controller {
	c := &Controller{
		app:    a,
		events: make(chan session.Event, 64),
	}
	if desktopApp, ok := a.(desktop.App); ok {
		c.desktopApp = desktopApp
	}
	if a != nil {
		c.clipboard = a.Clipboard()
	}
	c.cfgPath, _ = config.Path()
	c.initLogPath()

	env, envErr := loadEnv()
	entries, scanErr := avd.List(env.AVDHome)
	state, effects := session.Initial(env, envErr, entries, scanErr)
	c.state = state
	c.execute(state, effects)
	return c
}

// Menu builds the initial tray menu before the Fyne run loop starts.
func (c *Controller) Menu() *fyne.Menu {
	_, hash, built := c.project()
	c.lastHash = hash
	return built
}

// Run starts the tracker and processes events until the app quits.
func (c *Controller) Run() {
	c.startTracker(c.state.Env.SDK.ADBPath, c.state.Env.TrackerAddr, c.state.Epoch)

	ticker := time.NewTicker(60 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case ev := <-c.events:
			c.handle(ev)
			c.refreshMenu()
		case <-ticker.C:
			c.handle(session.Event{Kind: session.EventRescanTick, Epoch: c.state.Epoch})
			c.refreshMenu()
		}
	}
}

func (c *Controller) dispatch(cmd menu.Command, arg string) {
	if cmd == menu.CmdQuit {
		if c.app != nil {
			c.app.Quit()
		}
		return
	}
	c.post(session.Event{Kind: session.EventCommand, Cmd: cmd, Arg: arg})
}

func (c *Controller) post(ev session.Event) {
	select {
	case c.events <- ev:
	default:
		go func() {
			c.events <- ev
		}()
	}
}

func (c *Controller) handle(ev session.Event) {
	next, effects := session.Apply(c.state, ev)
	c.state = next
	c.execute(next, effects)
}

func (c *Controller) project() ([]menu.Node, string, *fyne.Menu) {
	view := session.View(c.state)
	hash := menu.Hash(view)
	return view, hash, render(view, c.dispatch)
}

func (c *Controller) refreshMenu() {
	if c.desktopApp == nil {
		return
	}
	_, hash, built := c.project()
	if hash == c.lastHash {
		return
	}
	c.lastHash = hash
	fyne.Do(func() {
		c.desktopApp.SetSystemTrayMenu(built)
	})
}

func loadEnv() (session.Env, error) {
	cfg, err := config.Load()
	if err != nil {
		cfg = config.Config{}
	}
	resolvedSDK := sdk.Discover(cfg.AndroidSDKPath, os.Getenv)
	home, _ := os.UserHomeDir()
	avdHome := avd.ResolveHome(os.Getenv, home)
	trackerAddr := adb.ResolveAddr(cfg.ADBServerAddress, cfg.ADBServerPort, os.Getenv)
	return session.Env{
		Config:      cfg,
		SDK:         resolvedSDK,
		AVDHome:     avdHome,
		TrackerAddr: trackerAddr,
	}, err
}

func (c *Controller) execute(state session.State, effects []session.Effect) {
	adbPath := state.Env.SDK.ADBPath
	emulatorPath := state.Env.SDK.EmulatorPath
	avdHome := state.Env.AVDHome

	for _, effect := range effects {
		switch effect.Kind {
		case session.EffectLoadEnv:
			epoch := effect.Epoch
			go func() {
				env, err := loadEnv()
				c.post(session.Event{
					Kind:  session.EventEnvLoaded,
					Epoch: epoch,
					Env:   env,
					Err:   err,
				})
			}()
		case session.EffectStartTracker:
			c.startTracker(adbPath, effect.Addr, effect.Epoch)
		case session.EffectLookupAvdName:
			epoch, serial, path := effect.Epoch, effect.Serial, adbPath
			go func() {
				name, err := adb.Bridge{ADBPath: path}.AvdName(context.Background(), serial)
				c.post(session.Event{
					Kind:   session.EventAvdNameResolved,
					Epoch:  epoch,
					Serial: serial,
					Name:   name,
					Err:    err,
				})
			}()
		case session.EffectLaunchEmulator:
			epoch, name, path := effect.Epoch, effect.Name, emulatorPath
			variant := emulator.Variant(effect.Variant)
			flags := append([]string(nil), effect.ExtraFlags...)
			go func() {
				err := emulator.Launch(path, name, variant, flags, func(exitErr error) {
					c.post(session.Event{
						Kind:  session.EventEmulatorExited,
						Epoch: epoch,
						Name:  name,
						Err:   exitErr,
					})
				})
				if err != nil {
					c.post(session.Event{
						Kind:  session.EventOpDone,
						Epoch: epoch,
						Op:    session.OpStart,
						Arg:   name,
						Err:   err,
					})
				}
			}()
		case session.EffectStopEmulator:
			epoch, serial, op, arg, path := effect.Epoch, effect.Serial, effect.Op, effect.Arg, adbPath
			go func() {
				err := adb.Bridge{ADBPath: path}.Stop(context.Background(), serial)
				c.post(session.Event{
					Kind:  session.EventOpDone,
					Epoch: epoch,
					Op:    op,
					Arg:   arg,
					Err:   err,
				})
			}()
		case session.EffectDeleteFiles:
			epoch, entry := effect.Epoch, effect.Entry
			go func() {
				err := avd.Delete(entry)
				c.post(session.Event{
					Kind:  session.EventOpDone,
					Epoch: epoch,
					Op:    session.OpDelete,
					Arg:   entry.Name,
					Err:   err,
				})
			}()
		case session.EffectScanAVDs:
			epoch, home := effect.Epoch, avdHome
			go func() {
				entries, err := avd.List(home)
				c.post(session.Event{
					Kind:    session.EventScanned,
					Epoch:   epoch,
					Entries: entries,
					Err:     err,
				})
			}()
		case session.EffectOpenEditor:
			epoch, path := effect.Epoch, effect.Path
			if path == "" {
				path = c.cfgPath
			}
			go func() {
				var err error
				if path == "" {
					err = session.ErrConfigPathUnavailable
				} else {
					_, _ = config.Load()
					err = platform.OpenInEditor(path)
				}
				if err != nil {
					c.post(session.Event{
						Kind:  session.EventOpDone,
						Epoch: epoch,
						Op:    session.OpEdit,
						Arg:   path,
						Err:   err,
					})
				}
			}()
		case session.EffectCopyText:
			if c.clipboard == nil {
				continue
			}
			text := effect.Text
			go c.clipboard.SetContent(text)
		case session.EffectArmDeleteTimer:
			c.armDeleteTimer(effect)
		case session.EffectLog:
			message := effect.Message
			go c.appendLog(message)
		}
	}
}

func (c *Controller) armDeleteTimer(effect session.Effect) {
	if c.deleteTimer != nil {
		c.deleteTimer.Stop()
	}
	epoch, name, gen := effect.Epoch, effect.Name, effect.Gen
	c.deleteTimer = time.AfterFunc(deleteConfirmTimeout, func() {
		c.post(session.Event{
			Kind:  session.EventDeleteTimerFired,
			Epoch: epoch,
			Name:  name,
			Gen:   gen,
		})
	})
}

func (c *Controller) startTracker(adbPath, addr string, epoch uint64) {
	if c.trackerCancel != nil {
		c.trackerCancel()
	}
	ctx, cancel := context.WithCancel(context.Background())
	c.trackerCancel = cancel

	hasADB := regularFile(adbPath)
	if !hasADB {
		c.post(session.Event{
			Kind:    session.EventTrackerStatus,
			Epoch:   epoch,
			Message: "adb not found - booted state unavailable",
		})
	}

	go c.trackLoop(ctx, epoch, addr, adb.Bridge{ADBPath: adbPath}, hasADB)
}

func (c *Controller) trackLoop(ctx context.Context, epoch uint64, addr string, bridge adb.Bridge, hasADB bool) {
	backoff := 500 * time.Millisecond
	failures := 0

	for {
		if ctx.Err() != nil {
			return
		}

		_ = adb.StreamTrackDevices(ctx, addr, func(devices []adb.Device) {
			failures = 0
			backoff = 500 * time.Millisecond
			c.post(session.Event{
				Kind:    session.EventDevicesChanged,
				Epoch:   epoch,
				Devices: devices,
			})
		})
		if ctx.Err() != nil {
			return
		}
		failures++

		if hasADB {
			_ = bridge.EnsureServer(ctx)
		}

		if failures >= 2 {
			status := "adb server unreachable - booted state unavailable"
			if !hasADB {
				status = "adb not found - booted state unavailable"
			}
			c.post(session.Event{
				Kind:    session.EventTrackerStatus,
				Epoch:   epoch,
				Message: status,
			})
		}

		select {
		case <-ctx.Done():
			return
		case <-time.After(backoff):
		}
		backoff *= 2
		if backoff > 5*time.Second {
			backoff = 5 * time.Second
		}
	}
}

func regularFile(path string) bool {
	if path == "" {
		return false
	}
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

func (c *Controller) initLogPath() {
	dir, err := os.UserCacheDir()
	if err != nil {
		return
	}
	c.logPath = filepath.Join(dir, "droiddock", "droiddock.log")
}

func (c *Controller) appendLog(message string) {
	if c.logPath == "" {
		return
	}
	if err := os.MkdirAll(filepath.Dir(c.logPath), 0o755); err != nil {
		return
	}
	file, err := os.OpenFile(c.logPath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer file.Close()
	_, _ = fmt.Fprintf(file, "%s %s\n", time.Now().Format(time.RFC3339), message)
}
