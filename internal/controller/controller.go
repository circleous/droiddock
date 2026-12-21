package controller

import (
	"context"
	"os"
	"path/filepath"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/driver/desktop"

	"github.com/circleous/droiddock/internal/adb"
	"github.com/circleous/droiddock/internal/avd"
	"github.com/circleous/droiddock/internal/config"
	"github.com/circleous/droiddock/internal/executor"
	"github.com/circleous/droiddock/internal/menu"
	"github.com/circleous/droiddock/internal/sdk"
	"github.com/circleous/droiddock/internal/session"
)

const (
	deleteConfirmTimeout = 8 * time.Second
	rescanInterval       = 60 * time.Second
)

// runner runs one run-once effect and returns its outcome.
type runner interface {
	Run(session.Effect) session.Outcome
}

// Controller is the Fyne adapter around the pure session reducer. It owns the
// event loop, goroutines, timers, the tracker and rendering; effects that run
// once go to its runner, and every outcome comes back through session.Done.
type Controller struct {
	quit     func()
	setMenu  func(*fyne.Menu) // nil when the platform has no tray
	executor runner
	events   chan session.Event

	state    session.State
	lastHash string

	// spawn runs an effect off the event loop. Tests run it inline.
	spawn func(func())
	// track starts following the adb device list until ctx ends, without
	// blocking. Tests replace it.
	track func(ctx context.Context, epoch uint64, adbPath, addr string)

	trackerCancel context.CancelFunc
	deleteTimer   *time.Timer
}

// New builds the controller for a, loads the environment and scans AVDs
// synchronously, so the first menu is complete before the run loop starts.
func New(a fyne.App) *Controller {
	cfgPath, _ := config.Path()
	ports := executor.Production(clipboardWriter(a), func() (session.Env, error) {
		return loadEnv(cfgPath)
	})
	c := newController(a.Quit, traySetter(a), executor.Executor{Ports: ports, LogPath: logPath()})
	c.start()
	return c
}

func newController(quit func(), setMenu func(*fyne.Menu), x runner) *Controller {
	c := &Controller{
		quit:     quit,
		setMenu:  setMenu,
		executor: x,
		events:   make(chan session.Event, 64),
		spawn:    func(work func()) { go work() },
	}
	c.track = func(ctx context.Context, epoch uint64, adbPath, addr string) {
		go c.trackLoop(ctx, epoch, adbPath, addr)
	}
	return c
}

func (c *Controller) start() {
	loaded := c.executor.Run(session.Effect{Kind: session.EffectLoadEnv})
	scanned := c.executor.Run(session.Effect{Kind: session.EffectScanAVDs, AVDHome: loaded.Env.AVDHome})
	state, effects := session.Initial(loaded.Env, loaded.Err, scanned.Entries, scanned.Err)
	c.state = state
	c.execute(effects)
}

// Menu builds the initial tray menu before the Fyne run loop starts.
func (c *Controller) Menu() *fyne.Menu {
	_, hash, built := c.project()
	c.lastHash = hash
	return built
}

// Run starts the tracker and processes events until the app quits.
func (c *Controller) Run() {
	c.startTracker(session.Effect{
		Kind:    session.EffectStartTracker,
		Epoch:   c.state.Epoch,
		ADBPath: c.state.Env.SDK.ADBPath,
		Addr:    c.state.Env.TrackerAddr,
	})

	ticker := time.NewTicker(rescanInterval)
	defer ticker.Stop()

	for {
		select {
		case ev := <-c.events:
			c.handle(ev)
		case <-ticker.C:
			c.handle(session.Event{Kind: session.EventRescanTick, Epoch: c.state.Epoch})
		}
	}
}

func (c *Controller) dispatch(cmd menu.Command, arg string) {
	if cmd == menu.CmdQuit {
		c.quit()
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
	c.execute(effects)
	c.refreshMenu()
}

func (c *Controller) execute(effects []session.Effect) {
	for _, effect := range effects {
		switch effect.Kind {
		case session.EffectStartTracker:
			c.startTracker(effect)
		case session.EffectArmDeleteTimer:
			c.armDeleteTimer(effect)
		default:
			c.spawn(func() {
				c.post(session.Done(effect, c.executor.Run(effect)))
			})
		}
	}
}

func (c *Controller) project() ([]menu.Node, string, *fyne.Menu) {
	view := session.View(c.state)
	hash := menu.Hash(view)
	return view, hash, render(view, c.dispatch)
}

func (c *Controller) refreshMenu() {
	if c.setMenu == nil {
		return
	}
	_, hash, built := c.project()
	if hash == c.lastHash {
		return
	}
	c.lastHash = hash
	c.setMenu(built)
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

func (c *Controller) startTracker(effect session.Effect) {
	if c.trackerCancel != nil {
		c.trackerCancel()
	}
	ctx, cancel := context.WithCancel(context.Background())
	c.trackerCancel = cancel
	c.track(ctx, effect.Epoch, effect.ADBPath, effect.Addr)
}

func (c *Controller) trackLoop(ctx context.Context, epoch uint64, adbPath, addr string) {
	hasADB := regularFile(adbPath)
	if !hasADB {
		c.post(session.Event{
			Kind:    session.EventTrackerStatus,
			Epoch:   epoch,
			Message: "adb not found - booted state unavailable",
		})
	}
	bridge := adb.Bridge{ADBPath: adbPath}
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

func loadEnv(cfgPath string) (session.Env, error) {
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
		ConfigPath:  cfgPath,
	}, err
}

func logPath() string {
	dir, err := os.UserCacheDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "droiddock", "droiddock.log")
}

// traySetter returns how to replace the tray menu, or nil without a tray. Fyne
// requires the tray to be changed on the main thread.
func traySetter(a fyne.App) func(*fyne.Menu) {
	desk, ok := a.(desktop.App)
	if !ok {
		return nil
	}
	return func(m *fyne.Menu) {
		fyne.Do(func() { desk.SetSystemTrayMenu(m) })
	}
}

// clipboardWriter copies text on the main thread, where Fyne's GLFW clipboard
// must be used, and waits so the executor reports a finished copy.
func clipboardWriter(a fyne.App) func(string) {
	clip := a.Clipboard()
	if clip == nil {
		return func(string) {}
	}
	return func(text string) {
		fyne.DoAndWait(func() { clip.SetContent(text) })
	}
}
