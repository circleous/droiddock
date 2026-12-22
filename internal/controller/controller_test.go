package controller

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"fyne.io/fyne/v2"

	"github.com/circleous/droiddock/internal/adb"
	"github.com/circleous/droiddock/internal/avd"
	"github.com/circleous/droiddock/internal/environment"
	"github.com/circleous/droiddock/internal/session"
)

// fakeExecutor records every effect it is asked to run and answers from
// outcomes, keyed by effect kind; unknown kinds succeed with no data.
type fakeExecutor struct {
	ran      []session.Effect
	outcomes map[session.EffectKind]func(session.Effect) session.Outcome
}

func (f *fakeExecutor) Run(effect session.Effect) session.Outcome {
	f.ran = append(f.ran, effect)
	if answer, ok := f.outcomes[effect.Kind]; ok {
		return answer(effect)
	}
	return session.Outcome{}
}

// ranKinds lists the kinds run since the given index, skipping log writes.
func (f *fakeExecutor) ranKinds(since int) []session.EffectKind {
	var kinds []session.EffectKind
	for _, effect := range f.ran[since:] {
		if effect.Kind != session.EffectLog {
			kinds = append(kinds, effect.Kind)
		}
	}
	return kinds
}

type tracked struct {
	epoch         uint64
	adbPath, addr string
}

type harness struct {
	t       *testing.T
	c       *Controller
	exec    *fakeExecutor
	menu    *fyne.Menu
	first   *fyne.Menu // the menu Menu returned, as main gives it to the tray
	tracked []tracked
	quit    bool
}

var (
	pixel4 = avd.Entry{Name: "Pixel_4", INIPath: "/avd/Pixel_4.ini", Dir: "/avd/Pixel_4.avd"}
	a16    = avd.Entry{Name: "A16_Playstore", INIPath: "/avd/A16_Playstore.ini", Dir: "/avd/A16_Playstore.avd"}
)

func testEnv() environment.Env {
	return environment.Env{
		SDKRoot:       "/sdk",
		ADBPath:       "/sdk/adb",
		EmulatorPath:  "/sdk/emulator",
		AVDHome:       "/avd",
		ADBServerAddr: "127.0.0.1:5037",
		ConfigPath:    "/cfg/config.toml",

		ConsoleTokenPath: "/home/me/.emulator_console_auth_token",
	}
}

// newHarness starts a controller whose environment loads as env and whose AVD
// home holds entries. Effects run inline; the tracker only records its start.
func newHarness(t *testing.T, env environment.Env, entries ...avd.Entry) *harness {
	t.Helper()
	return startHarness(t, session.Outcome{Env: env}, entries...)
}

// startHarness is newHarness with the whole Environment load outcome, so a
// test can make the load fail.
func startHarness(t *testing.T, loaded session.Outcome, entries ...avd.Entry) *harness {
	t.Helper()
	h := &harness{t: t, exec: &fakeExecutor{outcomes: map[session.EffectKind]func(session.Effect) session.Outcome{
		session.EffectLoadEnv: func(session.Effect) session.Outcome { return loaded },
		session.EffectScanAVDs: func(session.Effect) session.Outcome {
			return session.Outcome{Entries: append([]avd.Entry(nil), entries...)}
		},
	}}}
	h.c = newController(func() { h.quit = true }, func(tray *fyne.Menu, items []*fyne.MenuItem) {
		tray.Items = items
		h.menu = tray
	}, h.exec)
	h.c.spawn = func(work func()) { work() }
	h.c.track = func(_ context.Context, epoch uint64, adbPath, addr string) {
		h.tracked = append(h.tracked, tracked{epoch, adbPath, addr})
	}
	h.menu = h.c.Menu()
	h.first = h.menu
	h.c.begin()
	h.settle()
	return h
}

// settle handles queued events until none are left. Effects run inline, so
// every outcome is queued before its effect's handler returns.
func (h *harness) settle() {
	for len(h.c.events) > 0 {
		h.c.handle(<-h.c.events)
	}
}

// click finds the item at path in the current tray menu, triggers it and
// settles. path is a top-level label followed by submenu labels.
func (h *harness) click(path ...string) {
	h.t.Helper()
	item := h.find(path...)
	if item == nil {
		h.t.Fatalf("no menu item %q in %v", path, labels(h.menu))
	}
	item.Action()
	h.settle()
}

func (h *harness) find(path ...string) *fyne.MenuItem {
	items := h.menu.Items
	var found *fyne.MenuItem
	for _, label := range path {
		found = nil
		for _, item := range items {
			if item.Label == label {
				found = item
				break
			}
		}
		if found == nil {
			return nil
		}
		if found.ChildMenu != nil {
			items = found.ChildMenu.Items
		}
	}
	return found
}

func labels(m *fyne.Menu) []string {
	var out []string
	for _, item := range m.Items {
		if !item.IsSeparator {
			out = append(out, item.Label)
		}
	}
	return out
}

func TestStartupMenuListsScannedAVDs(t *testing.T) {
	h := newHarness(t, testEnv(), pixel4, a16)

	if scan := h.exec.ran[1]; scan.Kind != session.EffectScanAVDs || scan.AVDHome != "/avd" {
		t.Fatalf("startup scan = %+v, want a scan of the loaded AVD home", scan)
	}
	want := []string{"○ A16_Playstore", "○ Pixel_4", "Settings", "Quit"}
	if got := labels(h.menu); !reflect.DeepEqual(got, want) {
		t.Fatalf("menu = %v, want %v", got, want)
	}
	if h.find("Settings", "Android SDK: /sdk") == nil {
		t.Fatalf("settings do not show the loaded SDK root")
	}
}

func TestStartupStartsTheTrackerForTheLoadedEnvironment(t *testing.T) {
	h := newHarness(t, testEnv())

	want := []tracked{{epoch: 1, adbPath: "/sdk/adb", addr: "127.0.0.1:5037"}}
	if !reflect.DeepEqual(h.tracked, want) {
		t.Fatalf("tracker starts = %+v, want %+v", h.tracked, want)
	}
}

func TestStartupWithBrokenConfigShowsNoticeAndUsesFallback(t *testing.T) {
	h := startHarness(t, session.Outcome{Env: testEnv(), Err: errors.New("parse config /cfg/config.toml: bad toml")})

	if h.find("⚠ parse config /cfg/config.toml: bad toml") == nil {
		t.Fatalf("menu %v lacks the config Notice", labels(h.menu))
	}
	if len(h.tracked) != 1 || h.tracked[0].adbPath != "/sdk/adb" {
		t.Fatalf("tracker starts = %+v, want one with the fallback Environment", h.tracked)
	}
}

func TestFailedLaunchShowsNotice(t *testing.T) {
	h := newHarness(t, testEnv(), pixel4)
	h.exec.outcomes[session.EffectLaunchEmulator] = func(session.Effect) session.Outcome {
		return session.Outcome{Err: errors.New("exit status 1")}
	}

	before := len(h.exec.ran)
	h.click("○ Pixel_4", "Cold boot")

	launch := h.exec.ran[before]
	if launch.Kind != session.EffectLaunchEmulator || launch.EmulatorPath != "/sdk/emulator" ||
		launch.Variant != session.VariantColdBoot || launch.Name != "Pixel_4" {
		t.Fatalf("launch effect = %+v", launch)
	}
	if got := h.menu.Items[0].Label; got != "⚠ launch Pixel_4: exit status 1" {
		t.Fatalf("notice = %q", got)
	}
	logged := h.exec.ran[len(h.exec.ran)-1]
	if logged.Kind != session.EffectLog || logged.Message != "launch Pixel_4: exit status 1" {
		t.Fatalf("notice not logged: %+v", logged)
	}

	h.click("⚠ launch Pixel_4: exit status 1")
	if strings.HasPrefix(h.menu.Items[0].Label, "⚠") {
		t.Fatalf("dismiss left the notice: %v", labels(h.menu))
	}
}

func TestConfirmedDeleteOfRunningAVDStopsDeletesAndRescans(t *testing.T) {
	h := newHarness(t, testEnv(), pixel4, a16)
	h.exec.outcomes[session.EffectLookupAvdName] = func(session.Effect) session.Outcome {
		return session.Outcome{Name: "Pixel_4"}
	}
	h.c.post(session.Event{
		Kind:    session.EventDevicesChanged,
		Epoch:   h.c.state.Epoch,
		Devices: []adb.Device{{Serial: "emulator-5554", State: "device"}},
	})
	h.settle()
	if h.find("● Pixel_4") == nil {
		t.Fatalf("Pixel_4 not shown as Running: %v", labels(h.menu))
	}

	h.exec.outcomes[session.EffectScanAVDs] = func(session.Effect) session.Outcome {
		return session.Outcome{Entries: []avd.Entry{a16}}
	}
	before := len(h.exec.ran)
	h.click("● Pixel_4", "Delete…")
	h.click("● Pixel_4", "Confirm delete Pixel_4")

	want := []session.EffectKind{session.EffectStopEmulator, session.EffectDeleteFiles, session.EffectScanAVDs}
	if got := h.exec.ranKinds(before); !reflect.DeepEqual(got, want) {
		t.Fatalf("ran %v, want %v", got, want)
	}
	if stop := h.exec.ran[before]; stop.Serial != "emulator-5554" || stop.Addr != "127.0.0.1:5037" ||
		stop.TokenPath != "/home/me/.emulator_console_auth_token" {
		t.Fatalf("stop effect = %+v", stop)
	}
	if got := labels(h.menu); !reflect.DeepEqual(got, []string{"○ A16_Playstore", "Settings", "Quit"}) {
		t.Fatalf("menu after delete = %v", got)
	}
}

func TestRefreshUsesTheNewEnvironment(t *testing.T) {
	h := newHarness(t, testEnv(), pixel4)
	reloaded := testEnv()
	reloaded.SDKRoot = "/new/sdk"
	reloaded.ADBPath = "/new/sdk/adb"
	reloaded.EmulatorPath = "/new/sdk/emulator"
	reloaded.AVDHome = "/new/avd"
	reloaded.ADBServerAddr = "10.0.0.2:5038"
	h.exec.outcomes[session.EffectLoadEnv] = func(session.Effect) session.Outcome {
		return session.Outcome{Env: reloaded}
	}

	before := len(h.exec.ran)
	h.click("Settings", "Refresh now")

	scan := h.exec.ran[before+1]
	if scan.Kind != session.EffectScanAVDs || scan.AVDHome != "/new/avd" {
		t.Fatalf("after refresh ran %+v, want a scan of /new/avd", scan)
	}
	wantTracker := []tracked{
		{epoch: 1, adbPath: "/sdk/adb", addr: "127.0.0.1:5037"},
		{epoch: 2, adbPath: "/new/sdk/adb", addr: "10.0.0.2:5038"},
	}
	if !reflect.DeepEqual(h.tracked, wantTracker) {
		t.Fatalf("tracker starts = %+v, want %+v", h.tracked, wantTracker)
	}
	if h.find("Settings", "Android SDK: /new/sdk") == nil {
		t.Fatalf("settings still show the old SDK root")
	}
}

func TestCopyAndEditConfigRunThroughTheExecutor(t *testing.T) {
	h := newHarness(t, testEnv(), pixel4)

	before := len(h.exec.ran)
	h.click("○ Pixel_4", "Copy name")
	h.click("Settings", "Edit config file…")

	got := h.exec.ran[before:]
	if len(got) != 2 || got[0].Kind != session.EffectCopyText || got[0].Text != "Pixel_4" ||
		got[1].Kind != session.EffectOpenEditor || got[1].ConfigPath != "/cfg/config.toml" {
		t.Fatalf("ran %+v", got)
	}
}

func TestQuit(t *testing.T) {
	h := newHarness(t, testEnv())
	h.click("Quit")
	if !h.quit {
		t.Fatal("Quit did not quit the app")
	}
}

func TestStartAtLoginTogglesTheCheckmark(t *testing.T) {
	h := newHarness(t, testEnv())
	if item := h.find("Settings", "Start at login"); item == nil || item.Checked {
		t.Fatalf("start at login before a toggle = %+v, want unchecked", item)
	}

	before := len(h.exec.ran)
	h.click("Settings", "Start at login")
	if set := h.exec.ran[before]; set.Kind != session.EffectSetStartAtLogin || !set.StartAtLogin {
		t.Fatalf("ran %+v, want start at login turned on", set)
	}
	if !h.find("Settings", "Start at login").Checked {
		t.Fatal("start at login is not checked after it was turned on")
	}

	h.click("Settings", "Start at login")
	if h.find("Settings", "Start at login").Checked {
		t.Fatal("start at login is still checked after it was turned off")
	}
}

func TestRefreshReadsStartAtLoginFromTheOS(t *testing.T) {
	h := newHarness(t, testEnv())
	h.exec.outcomes[session.EffectReadStartAtLogin] = func(session.Effect) session.Outcome {
		return session.Outcome{On: true}
	}

	h.click("Settings", "Refresh now")
	if !h.find("Settings", "Start at login").Checked {
		t.Fatal("an entry added in the OS settings is not checked after Refresh now")
	}
}

// Fyne's tray redraws the first menu it was given once it is ready, so the
// controller must update that menu rather than hand over a new one.
func TestTrayKeepsTheFirstMenuAndShowsTheLatestItems(t *testing.T) {
	h := newHarness(t, testEnv(), pixel4)
	if h.menu != h.first {
		t.Fatal("the startup refresh gave the tray a different menu")
	}
	if got := labels(h.first); !reflect.DeepEqual(got, []string{"○ Pixel_4", "Settings", "Quit"}) {
		t.Fatalf("first menu after startup = %v", got)
	}

	h.click("○ Pixel_4", "Delete…")
	if h.menu != h.first || h.find("○ Pixel_4", "Confirm delete Pixel_4") == nil {
		t.Fatalf("after arming a delete the tray shows %v, not the first menu updated", labels(h.menu))
	}
}
