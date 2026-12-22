package controller

import (
	"context"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/driver/desktop"

	"github.com/circleous/droiddock/internal/adb"
	"github.com/circleous/droiddock/internal/autostart"
	"github.com/circleous/droiddock/internal/environment"
	"github.com/circleous/droiddock/internal/executor"
	"github.com/circleous/droiddock/internal/menu"
	"github.com/circleous/droiddock/internal/session"
)

const (
	deleteConfirmTimeout = 8 * time.Second
	rescanInterval       = 60 * time.Second
)

// traySetterFunc shows items in the tray. It replaces the items of tray, which
// is the menu that the tray was first given, and then sets that menu again.
//
// The tray must never get a different menu. Fyne's tray redraws the first
// menu it was given once the tray is ready, which happens after the app starts
// running. If DroidDock set a different menu before then, Fyne would show the
// first menu instead until the next change.
type traySetterFunc func(tray *fyne.Menu, items []*fyne.MenuItem)

// runner runs one run-once effect and returns its outcome.
type runner interface {
	Run(session.Effect) session.Outcome
}

// Controller is the Fyne adapter around the pure session reducer. It owns the
// event loop, goroutines, timers, the Tracker and rendering. It sends effects
// that run once to its runner, and every outcome comes back through
// session.Done.
type Controller struct {
	quit     func()
	setMenu  traySetterFunc // nil when the platform has no tray
	executor runner
	events   chan session.Event

	state    session.State
	lastHash string
	// tray is the menu Menu returned, which main gave to the tray first.
	tray *fyne.Menu

	// spawn runs an effect off the event loop. Tests replace it to run effects
	// inline.
	spawn func(func())
	// track starts following the adb device list until ctx ends, without
	// blocking. Tests replace it.
	track func(ctx context.Context, epoch uint64, adbPath, addr string)

	trackerCancel context.CancelFunc
	deleteTimer   *time.Timer
}

// New builds the controller for a. inputs are the process facts that the
// environment module resolves the Environment from. logPath is the file that
// Notices are appended to, or "" for no log. login is this program's entry in
// the OS list of programs started at login.
func New(a fyne.App, inputs environment.Inputs, logPath string, login autostart.Login) *Controller {
	x := executor.Executor{
		Ports:   executor.Production(clipboardWriter(a), login),
		Inputs:  inputs,
		LogPath: logPath,
	}
	return newController(a.Quit, traySetter(a), x)
}

func newController(quit func(), setMenu traySetterFunc, x runner) *Controller {
	c := &Controller{
		quit:     quit,
		setMenu:  setMenu,
		executor: x,
		events:   make(chan session.Event, 64),
		spawn:    func(work func()) { go work() },
	}
	c.track = func(ctx context.Context, epoch uint64, adbPath, addr string) {
		go adb.Track(ctx, adbPath, addr, adb.Reports{
			Devices: func(devices []adb.Device) {
				c.post(session.Event{Kind: session.EventDevicesChanged, Epoch: epoch, Devices: devices})
			},
			Connection: func(conn adb.Connection) {
				c.post(session.Event{Kind: session.EventConnection, Epoch: epoch, Connection: conn})
			},
		})
	}
	return c
}

// Menu builds the menu to give the tray before the Fyne app runs. Every later
// change replaces the items of this same menu; see traySetterFunc.
func (c *Controller) Menu() *fyne.Menu {
	_, hash, built := c.project()
	c.lastHash = hash
	c.tray = built
	return built
}

// Run starts the Session and processes events until the app quits.
func (c *Controller) Run() {
	c.begin()

	ticker := time.NewTicker(rescanInterval)
	defer ticker.Stop()

	for {
		select {
		case ev := <-c.events:
			c.handle(ev)
		case <-ticker.C:
			c.handle(session.Event{Kind: session.EventRescanTick})
		}
	}
}

// begin starts the Session the same way Refresh now refreshes it, so startup
// and refresh share one path. That path loads the Environment, then scans
// AVDs and starts the Tracker.
func (c *Controller) begin() {
	c.handle(session.Event{Kind: session.EventCommand, Cmd: menu.CmdRefresh})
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
	if c.setMenu == nil || c.tray == nil {
		return
	}
	_, hash, built := c.project()
	if hash == c.lastHash {
		return
	}
	c.lastHash = hash
	c.setMenu(c.tray, built.Items)
}

func (c *Controller) armDeleteTimer(effect session.Effect) {
	if c.deleteTimer != nil {
		c.deleteTimer.Stop()
	}
	name, gen := effect.Name, effect.Gen
	c.deleteTimer = time.AfterFunc(deleteConfirmTimeout, func() {
		c.post(session.Event{Kind: session.EventDeleteTimerFired, Name: name, Gen: gen})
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

// traySetter returns how to update the tray, or nil without a tray. The
// items change on the main thread, where Fyne reads them when it draws the
// tray.
func traySetter(a fyne.App) traySetterFunc {
	desk, ok := a.(desktop.App)
	if !ok {
		return nil
	}
	return func(tray *fyne.Menu, items []*fyne.MenuItem) {
		fyne.Do(func() {
			tray.Items = items
			desk.SetSystemTrayMenu(tray)
		})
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
