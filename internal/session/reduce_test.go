package session

import (
	"errors"
	"io/fs"
	"reflect"
	"testing"

	"github.com/circleous/droiddock/internal/adb"
	"github.com/circleous/droiddock/internal/avd"
	"github.com/circleous/droiddock/internal/environment"
	"github.com/circleous/droiddock/internal/menu"
)

type testNotFound string

func (e testNotFound) Error() string { return string(e) }
func (e testNotFound) Is(target error) bool {
	return target == fs.ErrNotExist
}

func baseEnv() environment.Env {
	return environment.Env{
		SDKRoot:       "/sdk",
		ADBPath:       "/sdk/platform-tools/adb",
		EmulatorPath:  "/sdk/emulator/emulator",
		AVDHome:       "/home/me/.android/avd",
		ADBServerAddr: "127.0.0.1:5037",
		LaunchFlags:   []string{"-no-boot-anim"},
		ConfigPath:    "/cfg/config.toml",
	}
}

func baseEntries() []avd.Entry {
	return []avd.Entry{
		{Name: "Pixel_4", INIPath: "/avd/Pixel_4.ini", Dir: "/avd/Pixel_4.avd"},
		{Name: "A16_Playstore", INIPath: "/avd/A16_Playstore.ini", Dir: "/avd/A16_Playstore.avd"},
	}
}

var pixel4 = avd.Entry{Name: "Pixel_4", INIPath: "/avd/Pixel_4.ini", Dir: "/avd/Pixel_4.avd"}

func baseState() State {
	return State{
		Epoch: 2,
		Env:   baseEnv(),
		Entries: []avd.Entry{
			{Name: "A16_Playstore", INIPath: "/avd/A16_Playstore.ini", Dir: "/avd/A16_Playstore.avd"},
			pixel4,
		},
	}
}

// pixel4Running is a state where Pixel_4 runs on emulator-5554 and its name
// has been resolved, reached through the tracker and lookup events.
func pixel4Running(t *testing.T) State {
	t.Helper()
	s := baseState()
	s, lookup := emit(t, s, Event{
		Kind:    EventDevicesChanged,
		Epoch:   s.Epoch,
		Devices: []adb.Device{{Serial: "emulator-5554", State: "device"}},
	})
	s, effects := Apply(s, Done(lookup, Outcome{Name: "Pixel_4"}))
	if len(effects) != 0 || s.Running.serialFor("Pixel_4") != "emulator-5554" {
		t.Fatalf("setup: Pixel_4 not running: %+v", s.Running)
	}
	return s
}

func command(cmd menu.Command, arg string) Event {
	return Event{Kind: EventCommand, Cmd: cmd, Arg: arg}
}

// emit applies ev and returns the single effect it must produce.
func emit(t *testing.T, s State, ev Event) (State, Effect) {
	t.Helper()
	next, effects := Apply(s, ev)
	if len(effects) != 1 {
		t.Fatalf("event %+v emitted %d effects, want 1: %#v", ev, len(effects), effects)
	}
	return next, effects[0]
}

// confirmDelete arms and confirms a delete of name, returning what the
// confirmation emitted.
func confirmDelete(t *testing.T, s State, name string) (State, Effect) {
	t.Helper()
	armed, _ := Apply(s, command(menu.CmdDelete, name))
	return emit(t, armed, command(menu.CmdDelete, name))
}

func TestApplyCommandDismissClearsBothNotices(t *testing.T) {
	s := baseState()
	s.ErrorText = "launch Pixel_4: boom"
	s.TrackerStatus = "adb server unreachable - Running state unavailable"

	next, effects := Apply(s, command(menu.CmdDismissError, ""))
	if next.ErrorText != "" || next.TrackerStatus != "" {
		t.Fatalf("dismiss left notices: %+v", next)
	}
	if len(effects) != 0 {
		t.Fatalf("dismiss effects = %+v, want none", effects)
	}
}

func TestApplyBootVariantsClearPendingAndEmitLaunch(t *testing.T) {
	cases := []struct {
		name    string
		cmd     menu.Command
		variant Variant
	}{
		{"boot", menu.CmdBoot, VariantBoot},
		{"cold boot", menu.CmdColdBoot, VariantColdBoot},
		{"no audio", menu.CmdNoAudio, VariantNoAudio},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := baseState()
			s.pendingDelete = pendingDelete{name: "Pixel_4", gen: 1}

			next, effects := Apply(s, command(tc.cmd, "Pixel_4"))
			if next.pendingDelete.name != "" {
				t.Fatalf("boot should clear pending delete: %+v", next.pendingDelete)
			}
			want := []Effect{{
				Kind:         EffectLaunchEmulator,
				Epoch:        s.Epoch,
				EmulatorPath: "/sdk/emulator/emulator",
				Name:         "Pixel_4",
				Variant:      tc.variant,
				ExtraFlags:   []string{"-no-boot-anim"},
			}}
			if !reflect.DeepEqual(effects, want) {
				t.Fatalf("effects = %#v, want %#v", effects, want)
			}
			effects[0].ExtraFlags[0] = "mutated"
			if !reflect.DeepEqual(next.Env.LaunchFlags, []string{"-no-boot-anim"}) {
				t.Fatalf("launch flags shared with the effect: %v", next.Env.LaunchFlags)
			}
		})
	}
}

func TestApplyShutdownCopyRefreshEdit(t *testing.T) {
	t.Run("shutdown", func(t *testing.T) {
		s := baseState()
		s.pendingDelete = pendingDelete{name: "Pixel_4", gen: 1}
		next, effects := Apply(s, command(menu.CmdShutdown, "emulator-5554"))
		if next.pendingDelete.name != "" {
			t.Fatalf("shutdown should clear pending delete")
		}
		want := []Effect{{
			Kind:    EffectStopEmulator,
			Epoch:   s.Epoch,
			ADBPath: "/sdk/platform-tools/adb",
			Serial:  "emulator-5554",
			Purpose: StopShutdown,
		}}
		if !reflect.DeepEqual(effects, want) {
			t.Fatalf("effects = %#v, want %#v", effects, want)
		}
	})

	t.Run("copy", func(t *testing.T) {
		s := baseState()
		for _, cmd := range []menu.Command{menu.CmdCopyName, menu.CmdCopySerial} {
			_, effects := Apply(s, command(cmd, "emulator-5554"))
			want := []Effect{{Kind: EffectCopyText, Epoch: s.Epoch, Text: "emulator-5554"}}
			if !reflect.DeepEqual(effects, want) {
				t.Fatalf("%s effects = %#v, want %#v", cmd, effects, want)
			}
		}
	})

	t.Run("refresh", func(t *testing.T) {
		s := baseState()
		_, effects := Apply(s, command(menu.CmdRefresh, ""))
		want := []Effect{{Kind: EffectLoadEnv, Epoch: s.Epoch}}
		if !reflect.DeepEqual(effects, want) {
			t.Fatalf("effects = %#v, want %#v", effects, want)
		}
	})

	t.Run("edit config", func(t *testing.T) {
		s := baseState()
		_, effects := Apply(s, command(menu.CmdEditConfig, ""))
		want := []Effect{{Kind: EffectOpenEditor, Epoch: s.Epoch, ConfigPath: "/cfg/config.toml"}}
		if !reflect.DeepEqual(effects, want) {
			t.Fatalf("effects = %#v, want %#v", effects, want)
		}
	})

	t.Run("edit config without a config path", func(t *testing.T) {
		s := baseState()
		s.Env.ConfigPath = ""
		next, effects := Apply(s, command(menu.CmdEditConfig, ""))
		if next.ErrorText != "config path unavailable" {
			t.Fatalf("notice = %q", next.ErrorText)
		}
		want := []Effect{{Kind: EffectLog, Epoch: s.Epoch, Message: "config path unavailable"}}
		if !reflect.DeepEqual(effects, want) {
			t.Fatalf("effects = %#v, want %#v", effects, want)
		}
	})
}

func TestApplyRefreshAppliesLoadedEnvironment(t *testing.T) {
	s := baseState()
	s.ErrorText = "old action notice"
	s.TrackerStatus = "adb server unreachable - Running state unavailable"
	s.Running = running{
		states:    map[string]string{"emulator-5554": "device", "emulator-5556": "device"},
		names:     map[string]string{"emulator-5554": "Pixel_4"},
		resolving: map[string]bool{"emulator-5556": true},
	}
	s.pendingDelete = pendingDelete{name: "Pixel_4", gen: 4}

	newEnv := environment.Env{
		SDKRoot:       "/other/sdk",
		ADBPath:       "/other/sdk/adb",
		EmulatorPath:  "/other/sdk/emulator",
		AVDHome:       "/other/avd",
		ADBServerAddr: "10.0.0.2:5038",
		LaunchFlags:   []string{"-gpu", "swiftshader"},
		ConfigPath:    "/cfg/config.toml",
	}
	_, load := emit(t, s, command(menu.CmdRefresh, ""))
	next, effects := Apply(s, Done(load, Outcome{Env: newEnv}))

	if next.Epoch != 3 {
		t.Fatalf("epoch = %d, want 3", next.Epoch)
	}
	if !reflect.DeepEqual(next.Env, newEnv) {
		t.Fatalf("env = %+v, want %+v", next.Env, newEnv)
	}
	if next.ErrorText != "old action notice" {
		t.Fatalf("successful refresh should keep old action notice: %q", next.ErrorText)
	}
	if next.TrackerStatus != "" {
		t.Fatalf("tracker status should clear on tracker restart: %q", next.TrackerStatus)
	}
	if len(next.Running.resolving) != 0 {
		t.Fatalf("resolving should clear on tracker restart: %+v", next.Running.resolving)
	}
	if next.Running.serialFor("Pixel_4") != "emulator-5554" {
		t.Fatalf("existing mapping should survive tracker restart: %+v", next.Running.names)
	}

	if next.pendingDelete != s.pendingDelete {
		t.Fatalf("refresh changed the Delete confirmation: %+v", next.pendingDelete)
	}

	wantEffects := []Effect{
		{Kind: EffectScanAVDs, Epoch: 3, AVDHome: "/other/avd"},
		{Kind: EffectStartTracker, Epoch: 3, ADBPath: "/other/sdk/adb", Addr: "10.0.0.2:5038"},
		{Kind: EffectReadStartAtLogin, Epoch: 3},
	}
	if !reflect.DeepEqual(effects, wantEffects) {
		t.Fatalf("effects = %#v, want %#v", effects, wantEffects)
	}
	if s.Epoch != 2 || len(s.Running.resolving) != 1 {
		t.Fatalf("input state was mutated: %+v", s)
	}
}

func TestApplyRefreshConfigErrorKeepsEnvAndRestartsTracker(t *testing.T) {
	s := baseState()
	s.ErrorText = "old action notice"
	s.TrackerStatus = "adb server unreachable - Running state unavailable"
	s.Running = running{
		states:    map[string]string{"emulator-5554": "device"},
		resolving: map[string]bool{"emulator-5554": true},
	}

	_, load := emit(t, s, command(menu.CmdRefresh, ""))
	next, effects := Apply(s, Done(load, Outcome{
		Env: environment.Env{ADBServerAddr: "ignored:1234"},
		Err: errors.New("parse config /x:   bad toml"),
	}))

	if !reflect.DeepEqual(next.Env, s.Env) {
		t.Fatalf("config error must keep current env: %+v", next.Env)
	}
	if next.Epoch != s.Epoch+1 {
		t.Fatalf("epoch = %d, want %d", next.Epoch, s.Epoch+1)
	}
	if next.ErrorText != "parse config /x: bad toml" {
		t.Fatalf("error notice = %q", next.ErrorText)
	}
	if next.TrackerStatus != "" {
		t.Fatalf("tracker status should clear: %q", next.TrackerStatus)
	}
	if len(next.Running.resolving) != 0 {
		t.Fatalf("resolving should clear: %+v", next.Running.resolving)
	}

	wantEffects := []Effect{
		{Kind: EffectLog, Epoch: next.Epoch, Message: "parse config /x: bad toml"},
		{Kind: EffectScanAVDs, Epoch: next.Epoch, AVDHome: s.Env.AVDHome},
		{Kind: EffectStartTracker, Epoch: next.Epoch, ADBPath: s.Env.ADBPath, Addr: s.Env.ADBServerAddr},
		{Kind: EffectReadStartAtLogin, Epoch: next.Epoch},
	}
	if !reflect.DeepEqual(effects, wantEffects) {
		t.Fatalf("effects = %#v, want %#v", effects, wantEffects)
	}
}

func TestApplyDevicesChangedAndLookupLifecycle(t *testing.T) {
	s := baseState()
	s.TrackerStatus = "adb server unreachable - Running state unavailable"

	next, lookups := Apply(s, Event{
		Kind:  EventDevicesChanged,
		Epoch: s.Epoch,
		Devices: []adb.Device{
			{Serial: "emulator-5556", State: "device"},
			{Serial: "emulator-5554", State: "device"},
			{Serial: "emulator-5558", State: "offline"},
			{Serial: "R5CT123", State: "device"},
		},
	})
	if next.TrackerStatus != s.TrackerStatus {
		t.Fatalf("a device frame changed the tracker notice: %q", next.TrackerStatus)
	}
	wantLookups := []Effect{
		{Kind: EffectLookupAvdName, Epoch: s.Epoch, ADBPath: "/sdk/platform-tools/adb", Serial: "emulator-5554"},
		{Kind: EffectLookupAvdName, Epoch: s.Epoch, ADBPath: "/sdk/platform-tools/adb", Serial: "emulator-5556"},
	}
	if !reflect.DeepEqual(lookups, wantLookups) {
		t.Fatalf("effects = %#v, want %#v", lookups, wantLookups)
	}

	resolved, effects := Apply(next, Done(lookups[0], Outcome{Name: "Pixel_4"}))
	if len(effects) != 0 {
		t.Fatalf("lookup completion effects = %+v", effects)
	}
	if resolved.Running.serialFor("Pixel_4") != "emulator-5554" {
		t.Fatalf("lookup not applied: %+v", resolved.Running.names)
	}

	failed, _ := Apply(next, Done(lookups[1], Outcome{Err: errors.New("lookup failed")}))
	if failed.Running.serialFor("Pixel_4") != "" {
		t.Fatalf("failed lookup must leave serial unmapped: %+v", failed.Running.names)
	}
	if failed.Running.resolving["emulator-5556"] {
		t.Fatalf("failed lookup must clear in-flight state: %+v", failed.Running.resolving)
	}
	if failed.ErrorText != "" {
		t.Fatalf("failed lookup must not set notice: %q", failed.ErrorText)
	}

	retried, effects := Apply(failed, Event{
		Kind:    EventDevicesChanged,
		Epoch:   s.Epoch,
		Devices: []adb.Device{{Serial: "emulator-5556", State: "device"}},
	})
	if retried.Running.serialFor("Pixel_4") != "" {
		t.Fatalf("absent serial mapping should drop: %+v", retried.Running.names)
	}
	if !reflect.DeepEqual(effects, wantLookups[1:]) {
		t.Fatalf("retry effects = %#v, want %#v", effects, wantLookups[1:])
	}
}

func TestApplyConnectionSetsTrackerNotice(t *testing.T) {
	cases := []struct {
		connection adb.Connection
		want       string
	}{
		{adb.Unreachable, "adb server unreachable - Running state unavailable"},
		{adb.ADBMissing, "adb not found - Running state unavailable"},
		{adb.Connected, ""},
	}
	for _, tc := range cases {
		s := baseState()
		s.TrackerStatus = "previous"
		next, effects := Apply(s, Event{Kind: EventConnection, Epoch: s.Epoch, Connection: tc.connection})
		if next.TrackerStatus != tc.want || len(effects) != 0 {
			t.Fatalf("connection %d: notice %q, effects %#v; want %q", tc.connection, next.TrackerStatus, effects, tc.want)
		}
	}
}

func TestApplyDismissedTrackerNoticeStaysDismissed(t *testing.T) {
	s := baseState()
	s, _ = Apply(s, Event{Kind: EventConnection, Epoch: s.Epoch, Connection: adb.Unreachable})
	s, _ = Apply(s, command(menu.CmdDismissError, ""))
	s, _ = Apply(s, Event{Kind: EventDevicesChanged, Epoch: s.Epoch})
	if s.TrackerStatus != "" {
		t.Fatalf("notice came back without a connection change: %q", s.TrackerStatus)
	}

	s, _ = Apply(s, Event{Kind: EventConnection, Epoch: s.Epoch, Connection: adb.Connected})
	s, _ = Apply(s, Event{Kind: EventConnection, Epoch: s.Epoch, Connection: adb.Unreachable})
	if s.TrackerStatus == "" {
		t.Fatal("a new connection failure must show the notice again")
	}
}

func TestApplyLookupWithoutADBSetsNotice(t *testing.T) {
	s := baseState()
	s, lookup := emit(t, s, Event{
		Kind:    EventDevicesChanged,
		Epoch:   s.Epoch,
		Devices: []adb.Device{{Serial: "emulator-5554", State: "device"}},
	})

	next, effects := Apply(s, Done(lookup, Outcome{Err: testNotFound("adb not found at /sdk/adb")}))
	want := "adb not found at /sdk/adb - Running state unavailable"
	if next.ErrorText != want {
		t.Fatalf("notice = %q, want %q", next.ErrorText, want)
	}
	if wantLog := []Effect{{Kind: EffectLog, Epoch: s.Epoch, Message: want}}; !reflect.DeepEqual(effects, wantLog) {
		t.Fatalf("effects = %#v, want %#v", effects, wantLog)
	}
	if next.Running.resolving["emulator-5554"] {
		t.Fatal("failed lookup must clear in-flight state")
	}
}

func TestApplyFailedOperationsSetNotice(t *testing.T) {
	boot := func(t *testing.T) (State, Effect) {
		return emit(t, baseState(), command(menu.CmdBoot, "Pixel_4"))
	}
	shutdown := func(t *testing.T) (State, Effect) {
		return emit(t, baseState(), command(menu.CmdShutdown, "emulator-5554"))
	}
	deleteRunning := func(t *testing.T) (State, Effect) {
		return confirmDelete(t, pixel4Running(t), "Pixel_4")
	}
	deleteStopped := func(t *testing.T) (State, Effect) {
		return confirmDelete(t, baseState(), "Pixel_4")
	}
	editConfig := func(t *testing.T) (State, Effect) {
		return emit(t, baseState(), command(menu.CmdEditConfig, ""))
	}
	rescan := func(t *testing.T) (State, Effect) {
		s := baseState()
		return emit(t, s, Event{Kind: EventRescanTick, Epoch: s.Epoch})
	}

	cases := []struct {
		name  string
		start func(*testing.T) (State, Effect)
		err   error
		want  string
	}{
		{"launch", boot, errors.New("exec failed"), "launch Pixel_4: exec failed"},
		{"launch missing binary", boot, testNotFound("emulator binary not found at /sdk/emulator"), "emulator binary not found at /sdk/emulator"},
		{"emulator exits non-zero", boot, errors.New("exit status 1"), "launch Pixel_4: exit status 1"},
		{"shutdown", shutdown, errors.New("protocol fault"), "shutdown emulator-5554: protocol fault"},
		{"shutdown missing adb", shutdown, testNotFound("adb not found at /sdk/adb"), "adb not found at /sdk/adb"},
		{"stop before delete", deleteRunning, errors.New("emulator did not shut down"), "delete Pixel_4: emulator did not shut down"},
		{"stop before delete missing adb", deleteRunning, testNotFound("adb not found at /sdk/adb"), "adb not found at /sdk/adb"},
		{"delete files", deleteStopped, errors.New("permission   denied"), "delete Pixel_4: permission denied"},
		{"open config", editConfig, errors.New("xdg-open failed"), "open config: xdg-open failed"},
		{"scan", rescan, errors.New("permission denied"), "scan AVDs: permission denied"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s, effect := tc.start(t)
			next, effects := Apply(s, Done(effect, Outcome{Err: tc.err}))
			if next.ErrorText != tc.want {
				t.Fatalf("notice = %q, want %q", next.ErrorText, tc.want)
			}
			if !reflect.DeepEqual(next.Entries, s.Entries) {
				t.Fatalf("failure changed entries: %+v", next.Entries)
			}
			wantEffects := []Effect{{Kind: EffectLog, Epoch: s.Epoch, Message: tc.want}}
			if !reflect.DeepEqual(effects, wantEffects) {
				t.Fatalf("effects = %#v, want %#v", effects, wantEffects)
			}
		})
	}
}

func TestApplyOutcomesThatChangeNothing(t *testing.T) {
	s := baseState()
	s.ErrorText = "old"
	s.TrackerStatus = "tracker"

	cases := []struct {
		name    string
		effect  Effect
		outcome Outcome
	}{
		{"clean emulator exit", Effect{Kind: EffectLaunchEmulator, Epoch: s.Epoch, Name: "Pixel_4"}, Outcome{}},
		{"shutdown", Effect{Kind: EffectStopEmulator, Epoch: s.Epoch, Serial: "emulator-5554"}, Outcome{}},
		{"editor opened", Effect{Kind: EffectOpenEditor, Epoch: s.Epoch, ConfigPath: "/cfg/config.toml"}, Outcome{}},
		{"copied", Effect{Kind: EffectCopyText, Epoch: s.Epoch, Text: "Pixel_4"}, Outcome{}},
		{"log write failed", Effect{Kind: EffectLog, Epoch: s.Epoch, Message: "old"}, Outcome{Err: errors.New("disk full")}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			next, effects := Apply(s, Done(tc.effect, tc.outcome))
			if !reflect.DeepEqual(next, s) || len(effects) != 0 {
				t.Fatalf("got %+v, effects %#v; want no change", next, effects)
			}
		})
	}
}

func TestApplyConfirmedDeleteOfRunningAVD(t *testing.T) {
	s := pixel4Running(t)
	s.ErrorText = "old"

	confirmed, stop := confirmDelete(t, s, "Pixel_4")
	wantStop := Effect{
		Kind:    EffectStopEmulator,
		Epoch:   s.Epoch,
		ADBPath: "/sdk/platform-tools/adb",
		Serial:  "emulator-5554",
		Purpose: StopForDelete,
		Entry:   pixel4,
	}
	if !reflect.DeepEqual(stop, wantStop) {
		t.Fatalf("confirm effect = %#v, want %#v", stop, wantStop)
	}
	if confirmed.pendingDelete.name != "" {
		t.Fatalf("pending not cleared: %+v", confirmed.pendingDelete)
	}

	stopped, deleteFiles := emit(t, confirmed, Done(stop, Outcome{}))
	if want := (Effect{Kind: EffectDeleteFiles, Epoch: s.Epoch, Entry: pixel4}); !reflect.DeepEqual(deleteFiles, want) {
		t.Fatalf("after stop = %#v, want %#v", deleteFiles, want)
	}

	deleted, scan := emit(t, stopped, Done(deleteFiles, Outcome{}))
	if want := (Effect{Kind: EffectScanAVDs, Epoch: s.Epoch, AVDHome: "/home/me/.android/avd"}); !reflect.DeepEqual(scan, want) {
		t.Fatalf("after delete = %#v, want %#v", scan, want)
	}

	remaining := []avd.Entry{{Name: "A16_Playstore", INIPath: "/avd/A16_Playstore.ini", Dir: "/avd/A16_Playstore.avd"}}
	rescanned, effects := Apply(deleted, Done(scan, Outcome{Entries: remaining}))
	if len(effects) != 0 || !reflect.DeepEqual(rescanned.Entries, remaining) {
		t.Fatalf("after rescan entries = %+v, effects %#v", rescanned.Entries, effects)
	}
	if rescanned.ErrorText != "old" {
		t.Fatalf("successful delete changed the notice: %q", rescanned.ErrorText)
	}
}

func TestApplyRescanSortsEntries(t *testing.T) {
	s := baseState()
	_, scan := emit(t, s, Event{Kind: EventRescanTick, Epoch: s.Epoch})
	if want := (Effect{Kind: EffectScanAVDs, Epoch: s.Epoch, AVDHome: "/home/me/.android/avd"}); !reflect.DeepEqual(scan, want) {
		t.Fatalf("rescan effect = %#v, want %#v", scan, want)
	}

	unsorted := []avd.Entry{
		{Name: "Zeta", INIPath: "/avd/Zeta.ini", Dir: "/avd/Zeta.avd"},
		{Name: "Alpha", INIPath: "/avd/Alpha.ini", Dir: "/avd/Alpha.avd"},
	}
	next, effects := Apply(s, Done(scan, Outcome{Entries: unsorted}))
	if len(effects) != 0 {
		t.Fatalf("scan success effects = %+v", effects)
	}
	gotNames := []string{next.Entries[0].Name, next.Entries[1].Name}
	if !reflect.DeepEqual(gotNames, []string{"Alpha", "Zeta"}) {
		t.Fatalf("entries = %v, want sorted", gotNames)
	}
	if unsorted[0].Name != "Zeta" {
		t.Fatalf("input entries mutated: %+v", unsorted)
	}
}

func TestApplyDeleteArmConfirmAndTimerGeneration(t *testing.T) {
	s := baseState()

	armed, effects := Apply(s, command(menu.CmdDelete, "Pixel_4"))
	wantArm := []Effect{{Kind: EffectArmDeleteTimer, Epoch: s.Epoch, Name: "Pixel_4", Gen: 1}}
	if !reflect.DeepEqual(effects, wantArm) {
		t.Fatalf("arm effects = %#v, want %#v", effects, wantArm)
	}
	if armed.pendingDelete.name != "Pixel_4" || armed.pendingDelete.gen != 1 {
		t.Fatalf("pending = %+v", armed.pendingDelete)
	}

	confirmed, effects := Apply(armed, command(menu.CmdDelete, "Pixel_4"))
	wantDelete := []Effect{{Kind: EffectDeleteFiles, Epoch: s.Epoch, Entry: pixel4}}
	if !reflect.DeepEqual(effects, wantDelete) {
		t.Fatalf("confirm effects = %#v, want %#v", effects, wantDelete)
	}
	if confirmed.pendingDelete.name != "" {
		t.Fatalf("confirm should clear pending: %+v", confirmed.pendingDelete)
	}

	wrongGen, effects := Apply(armed, Event{Kind: EventDeleteTimerFired, Epoch: s.Epoch, Name: "Pixel_4", Gen: 0})
	if wrongGen.pendingDelete.name != "Pixel_4" || len(effects) != 0 {
		t.Fatalf("stale generation cleared pending: %+v", wrongGen)
	}
	wrongName, _ := Apply(armed, Event{Kind: EventDeleteTimerFired, Epoch: s.Epoch, Name: "A16_Playstore", Gen: 1})
	if wrongName.pendingDelete.name != "Pixel_4" {
		t.Fatalf("wrong name cleared pending: %+v", wrongName)
	}
	expired, effects := Apply(armed, Event{Kind: EventDeleteTimerFired, Epoch: s.Epoch, Name: "Pixel_4", Gen: 1})
	if expired.pendingDelete.name != "" || len(effects) != 0 {
		t.Fatalf("matching timer should clear pending: %+v", expired)
	}

	launched, _ := Apply(armed, command(menu.CmdBoot, "Pixel_4"))
	rearmed, effects := Apply(launched, command(menu.CmdDelete, "Pixel_4"))
	if rearmed.pendingDelete.gen != 2 {
		t.Fatalf("re-arm generation = %d, want 2", rearmed.pendingDelete.gen)
	}
	wantRearm := []Effect{{Kind: EffectArmDeleteTimer, Epoch: s.Epoch, Name: "Pixel_4", Gen: 2}}
	if !reflect.DeepEqual(effects, wantRearm) {
		t.Fatalf("rearm effects = %#v, want %#v", effects, wantRearm)
	}
	stale, _ := Apply(rearmed, Event{Kind: EventDeleteTimerFired, Epoch: s.Epoch, Name: "Pixel_4", Gen: 1})
	if stale.pendingDelete.name != "Pixel_4" {
		t.Fatalf("older generation timer cleared newer pending delete")
	}
}

func TestApplyDeleteGuardRefusesUnknownRunningEmulator(t *testing.T) {
	cases := []struct {
		name    string
		running running
	}{
		{
			name: "lookup in flight",
			running: running{
				states:    map[string]string{"emulator-5554": "device"},
				resolving: map[string]bool{"emulator-5554": true},
			},
		},
		{
			name:    "lookup failed",
			running: running{states: map[string]string{"emulator-5554": "device"}},
		},
		{
			name:    "emulator offline",
			running: running{states: map[string]string{"emulator-5554": "offline"}},
		},
		{
			name: "another emulator unmapped",
			running: running{
				states: map[string]string{"emulator-5554": "device", "emulator-5556": "device"},
				names:  map[string]string{"emulator-5554": "Pixel_4"},
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := baseState()
			s.Running = tc.running
			next, effect := confirmDelete(t, s, "Pixel_4")
			want := "delete Pixel_4: cannot confirm while a running emulator's AVD is unknown"
			if next.ErrorText != want {
				t.Fatalf("notice = %q, want %q", next.ErrorText, want)
			}
			if next.pendingDelete.name != "" {
				t.Fatalf("failed confirm should clear pending: %+v", next.pendingDelete)
			}
			if wantLog := (Effect{Kind: EffectLog, Epoch: s.Epoch, Message: want}); !reflect.DeepEqual(effect, wantLog) {
				t.Fatalf("effect = %#v, want %#v", effect, wantLog)
			}
		})
	}
}

func TestApplyDeleteMissingEntry(t *testing.T) {
	s := baseState()
	next, effect := confirmDelete(t, s, "Gone")
	if next.ErrorText != "AVD not found: Gone" {
		t.Fatalf("notice = %q", next.ErrorText)
	}
	if want := (Effect{Kind: EffectLog, Epoch: s.Epoch, Message: "AVD not found: Gone"}); !reflect.DeepEqual(effect, want) {
		t.Fatalf("effect = %#v, want %#v", effect, want)
	}
}

func TestApplyDeleteTimerMatchesByGenerationAcrossRefresh(t *testing.T) {
	s := baseState()
	armed, _ := Apply(s, command(menu.CmdDelete, "Pixel_4"))

	_, load := emit(t, armed, command(menu.CmdRefresh, ""))
	reloaded, _ := Apply(armed, Done(load, Outcome{Env: baseEnv()}))
	if reloaded.Epoch == armed.Epoch || reloaded.pendingDelete.name != "Pixel_4" {
		t.Fatalf("setup: refresh = epoch %d, pending %+v", reloaded.Epoch, reloaded.pendingDelete)
	}

	expired, effects := Apply(reloaded, Event{Kind: EventDeleteTimerFired, Name: "Pixel_4", Gen: 1})
	if expired.pendingDelete.name != "" || len(effects) != 0 {
		t.Fatalf("timer armed before the refresh must still expire: %+v", expired.pendingDelete)
	}
}

func TestApplyRefreshDuringDeleteStillDeletes(t *testing.T) {
	s := pixel4Running(t)
	confirmed, stop := confirmDelete(t, s, "Pixel_4")

	_, load := emit(t, confirmed, command(menu.CmdRefresh, ""))
	moved := baseEnv()
	moved.AVDHome = "/moved/avd"
	refreshed, _ := Apply(confirmed, Done(load, Outcome{Env: moved}))

	stopped, deleteFiles := emit(t, refreshed, Done(stop, Outcome{}))
	if deleteFiles.Kind != EffectDeleteFiles || deleteFiles.Entry != pixel4 {
		t.Fatalf("stop result after a refresh = %#v, want the confirmed AVD deleted", deleteFiles)
	}
	_, scan := emit(t, stopped, Done(deleteFiles, Outcome{}))
	if want := (Effect{Kind: EffectScanAVDs, Epoch: refreshed.Epoch, AVDHome: "/moved/avd"}); !reflect.DeepEqual(scan, want) {
		t.Fatalf("after delete = %#v, want %#v", scan, want)
	}
}

func TestApplyDropsEnvironmentResultsFromAnEarlierEpoch(t *testing.T) {
	s := baseState()
	s.Epoch = 5
	s.TrackerStatus = "keep"
	s.ErrorText = "keep error"
	s.Running = running{states: map[string]string{"emulator-5554": "device"}}

	old := func(kind EffectKind) Effect {
		return Effect{Kind: kind, Epoch: 4, Serial: "emulator-5554"}
	}
	events := []Event{
		Done(old(EffectLoadEnv), Outcome{Env: environment.Env{AVDHome: "/stale"}}),
		Done(old(EffectScanAVDs), Outcome{}),
		Done(old(EffectLookupAvdName), Outcome{Name: "Pixel_4"}),
		{Kind: EventDevicesChanged, Epoch: 4, Devices: []adb.Device{{Serial: "emulator-5556", State: "device"}}},
		{Kind: EventConnection, Epoch: 4, Connection: adb.Unreachable},
	}
	for _, ev := range events {
		next, effects := Apply(s, ev)
		if !reflect.DeepEqual(next, s) || len(effects) != 0 {
			t.Fatalf("stale %+v applied: state %+v, effects %#v", ev, next, effects)
		}
	}
}

func TestApplyAcceptsOperationResultsFromAnEarlierEpoch(t *testing.T) {
	s := baseState()
	s.Epoch = 5
	failed := Outcome{Err: errors.New("boom")}

	cases := []struct {
		name   string
		effect Effect
		want   string
	}{
		{"launch", Effect{Kind: EffectLaunchEmulator, Epoch: 4, Name: "Pixel_4"}, "launch Pixel_4: boom"},
		{"shutdown", Effect{Kind: EffectStopEmulator, Epoch: 4, Serial: "emulator-5554"}, "shutdown emulator-5554: boom"},
		{"stop before delete", Effect{Kind: EffectStopEmulator, Epoch: 4, Purpose: StopForDelete, Entry: pixel4}, "delete Pixel_4: boom"},
		{"delete files", Effect{Kind: EffectDeleteFiles, Epoch: 4, Entry: pixel4}, "delete Pixel_4: boom"},
		{"open config", Effect{Kind: EffectOpenEditor, Epoch: 4}, "open config: boom"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			next, _ := Apply(s, Done(tc.effect, failed))
			if next.ErrorText != tc.want {
				t.Fatalf("notice = %q, want %q", next.ErrorText, tc.want)
			}
		})
	}
}

func TestApplyCommandsAndRescansAreNeverStale(t *testing.T) {
	s := baseState()
	s.Epoch = 5

	_, effects := Apply(s, Event{Kind: EventRescanTick, Epoch: 4})
	if want := []Effect{scanEffect(s)}; !reflect.DeepEqual(effects, want) {
		t.Fatalf("rescan effects = %#v, want %#v", effects, want)
	}
	_, effects = Apply(s, Event{Kind: EventCommand, Epoch: 4, Cmd: menu.CmdRefresh})
	if len(effects) != 1 || effects[0].Kind != EffectLoadEnv {
		t.Fatalf("command effects = %#v", effects)
	}
}

func TestApplyStartupAndRefreshShowTheSameConfigNotice(t *testing.T) {
	broken := errors.New("parse config /cfg/config.toml: bad toml")
	fallback := baseEnv()
	fallback.LaunchFlags = nil

	startup, load := emit(t, State{}, command(menu.CmdRefresh, ""))
	started, effects := Apply(startup, Done(load, Outcome{Env: fallback, Err: broken}))
	if !reflect.DeepEqual(started.Env, fallback) {
		t.Fatalf("startup must use the fallback Environment: %+v", started.Env)
	}
	if len(effects) != 4 || !reflect.DeepEqual(effects[1], scanEffect(started)) {
		t.Fatalf("startup effects = %#v, want a log, a scan, a tracker start and a start-at-login read", effects)
	}

	_, load = emit(t, baseState(), command(menu.CmdRefresh, ""))
	refreshed, _ := Apply(baseState(), Done(load, Outcome{Env: fallback, Err: broken}))
	if !reflect.DeepEqual(refreshed.Env, baseEnv()) {
		t.Fatalf("refresh must keep the previous Environment: %+v", refreshed.Env)
	}

	if started.ErrorText != "parse config /cfg/config.toml: bad toml" || refreshed.ErrorText != started.ErrorText {
		t.Fatalf("startup notice %q, refresh notice %q; want the same config error", started.ErrorText, refreshed.ErrorText)
	}
}

func TestApplyStartAtLoginToggle(t *testing.T) {
	s := baseState()
	s, set := emit(t, s, command(menu.CmdStartAtLogin, ""))
	if want := (Effect{Kind: EffectSetStartAtLogin, Epoch: s.Epoch, StartAtLogin: true}); !reflect.DeepEqual(set, want) {
		t.Fatalf("toggle while off = %#v, want %#v", set, want)
	}
	if s.StartAtLogin {
		t.Fatal("the setting changed before the OS entry was written")
	}

	s, effects := Apply(s, Done(set, Outcome{}))
	if !s.StartAtLogin || len(effects) != 0 {
		t.Fatalf("after a written entry: on = %v, effects %#v", s.StartAtLogin, effects)
	}

	_, unset := emit(t, s, command(menu.CmdStartAtLogin, ""))
	if unset.StartAtLogin {
		t.Fatalf("toggle while on = %#v, want to turn it off", unset)
	}
}

func TestApplyStartAtLoginFailureKeepsSettingAndShowsNotice(t *testing.T) {
	s := baseState()
	_, set := emit(t, s, command(menu.CmdStartAtLogin, ""))
	next, _ := Apply(s, Done(set, Outcome{Err: errors.New("executable path unknown")}))
	if next.StartAtLogin || next.ErrorText != "start at login: executable path unknown" {
		t.Fatalf("on = %v, notice %q", next.StartAtLogin, next.ErrorText)
	}
}

func TestApplyStartAtLoginReadFollowsTheOS(t *testing.T) {
	s := baseState()
	read := Effect{Kind: EffectReadStartAtLogin, Epoch: s.Epoch}

	on, _ := Apply(s, Done(read, Outcome{On: true}))
	if !on.StartAtLogin {
		t.Fatal("a read that finds the entry must turn the setting on")
	}
	off, _ := Apply(on, Done(read, Outcome{On: false}))
	if off.StartAtLogin {
		t.Fatal("a read that finds no entry must turn the setting off")
	}
	failed, _ := Apply(on, Done(read, Outcome{Err: errors.New("permission denied")}))
	if !failed.StartAtLogin || failed.ErrorText != "start at login: permission denied" {
		t.Fatalf("failed read: on = %v, notice %q", failed.StartAtLogin, failed.ErrorText)
	}
}
