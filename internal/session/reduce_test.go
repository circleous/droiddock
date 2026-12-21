package session

import (
	"errors"
	"io/fs"
	"reflect"
	"testing"

	"github.com/circleous/droiddock/internal/adb"
	"github.com/circleous/droiddock/internal/avd"
	"github.com/circleous/droiddock/internal/config"
	"github.com/circleous/droiddock/internal/menu"
	"github.com/circleous/droiddock/internal/sdk"
)

type testNotFound string

func (e testNotFound) Error() string { return string(e) }
func (e testNotFound) Is(target error) bool {
	return target == fs.ErrNotExist
}

func baseEnv() Env {
	return Env{
		Config: config.Config{
			AndroidSDKPath: "/sdk",
			LaunchFlags:    []string{"-no-boot-anim"},
		},
		SDK:         sdk.SDK{Root: "/sdk", ADBPath: "/sdk/platform-tools/adb", EmulatorPath: "/sdk/emulator/emulator"},
		AVDHome:     "/home/me/.android/avd",
		TrackerAddr: "127.0.0.1:5037",
	}
}

func baseEntries() []avd.Entry {
	return []avd.Entry{
		{Name: "Pixel_4", INIPath: "/avd/Pixel_4.ini", Dir: "/avd/Pixel_4.avd"},
		{Name: "A16_Playstore", INIPath: "/avd/A16_Playstore.ini", Dir: "/avd/A16_Playstore.avd"},
	}
}

func baseState() State {
	return State{
		Epoch: 2,
		Env:   baseEnv(),
		Entries: []avd.Entry{
			{Name: "A16_Playstore", INIPath: "/avd/A16_Playstore.ini", Dir: "/avd/A16_Playstore.avd"},
			{Name: "Pixel_4", INIPath: "/avd/Pixel_4.ini", Dir: "/avd/Pixel_4.avd"},
		},
	}
}

func TestApplyCommandDismissClearsBothNotices(t *testing.T) {
	s := baseState()
	s.ErrorText = "launch Pixel_4: boom"
	s.TrackerStatus = "adb server unreachable - booted state unavailable"

	next, effects := Apply(s, Event{Kind: EventCommand, Cmd: menu.CmdDismissError})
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

			next, effects := Apply(s, Event{Kind: EventCommand, Cmd: tc.cmd, Arg: "Pixel_4"})
			if next.pendingDelete.name != "" {
				t.Fatalf("boot should clear pending delete: %+v", next.pendingDelete)
			}
			want := []Effect{{
				Kind:       EffectLaunchEmulator,
				Epoch:      s.Epoch,
				Name:       "Pixel_4",
				Variant:    tc.variant,
				ExtraFlags: []string{"-no-boot-anim"},
			}}
			if !reflect.DeepEqual(effects, want) {
				t.Fatalf("effects = %#v, want %#v", effects, want)
			}
			if !reflect.DeepEqual(next.Env.Config.LaunchFlags, []string{"-no-boot-anim"}) {
				t.Fatalf("launch flags mutated: %v", next.Env.Config.LaunchFlags)
			}
		})
	}
}

func TestApplyShutdownCopyRefreshEdit(t *testing.T) {
	t.Run("shutdown", func(t *testing.T) {
		s := baseState()
		s.pendingDelete = pendingDelete{name: "Pixel_4", gen: 1}
		next, effects := Apply(s, Event{Kind: EventCommand, Cmd: menu.CmdShutdown, Arg: "emulator-5554"})
		if next.pendingDelete.name != "" {
			t.Fatalf("shutdown should clear pending delete")
		}
		want := []Effect{{
			Kind:   EffectStopEmulator,
			Epoch:  s.Epoch,
			Serial: "emulator-5554",
			Op:     OpShutdown,
			Arg:    "emulator-5554",
		}}
		if !reflect.DeepEqual(effects, want) {
			t.Fatalf("effects = %#v, want %#v", effects, want)
		}
	})

	t.Run("copy", func(t *testing.T) {
		s := baseState()
		for _, cmd := range []menu.Command{menu.CmdCopyName, menu.CmdCopySerial} {
			_, effects := Apply(s, Event{Kind: EventCommand, Cmd: cmd, Arg: "emulator-5554"})
			want := []Effect{{Kind: EffectCopyText, Epoch: s.Epoch, Text: "emulator-5554"}}
			if !reflect.DeepEqual(effects, want) {
				t.Fatalf("%s effects = %#v, want %#v", cmd, effects, want)
			}
		}
	})

	t.Run("refresh", func(t *testing.T) {
		s := baseState()
		_, effects := Apply(s, Event{Kind: EventCommand, Cmd: menu.CmdRefresh})
		want := []Effect{{Kind: EffectLoadEnv, Epoch: s.Epoch}}
		if !reflect.DeepEqual(effects, want) {
			t.Fatalf("effects = %#v, want %#v", effects, want)
		}
	})

	t.Run("edit config", func(t *testing.T) {
		s := baseState()
		_, effects := Apply(s, Event{Kind: EventCommand, Cmd: menu.CmdEditConfig})
		want := []Effect{{Kind: EffectOpenEditor, Epoch: s.Epoch}}
		if !reflect.DeepEqual(effects, want) {
			t.Fatalf("effects = %#v, want %#v", effects, want)
		}
	})
}

func TestApplyEnvLoadedSuccess(t *testing.T) {
	s := baseState()
	s.Epoch = 2
	s.ErrorText = "old action notice"
	s.TrackerStatus = "adb server unreachable - booted state unavailable"
	s.Running = running{
		states:    map[string]string{"emulator-5554": "device", "emulator-5556": "device"},
		names:     map[string]string{"emulator-5554": "Pixel_4"},
		resolving: map[string]bool{"emulator-5556": true},
	}
	s.pendingDelete = pendingDelete{name: "Pixel_4", gen: 4}

	newEnv := Env{
		Config:      config.Config{AndroidSDKPath: "/other/sdk", LaunchFlags: []string{"-gpu", "swiftshader"}},
		SDK:         sdk.SDK{Root: "/other/sdk", ADBPath: "/other/sdk/adb", EmulatorPath: "/other/sdk/emulator"},
		AVDHome:     "/other/avd",
		TrackerAddr: "10.0.0.2:5038",
	}
	next, effects := Apply(s, Event{Kind: EventEnvLoaded, Epoch: 2, Env: newEnv})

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

	wantEffects := []Effect{
		{Kind: EffectScanAVDs, Epoch: 3},
		{Kind: EffectStartTracker, Epoch: 3, Addr: "10.0.0.2:5038"},
		{Kind: EffectArmDeleteTimer, Epoch: 3, Name: "Pixel_4", Gen: 4},
	}
	if !reflect.DeepEqual(effects, wantEffects) {
		t.Fatalf("effects = %#v, want %#v", effects, wantEffects)
	}
	if s.Epoch != 2 || len(s.Running.resolving) != 1 {
		t.Fatalf("input state was mutated: %+v", s)
	}
}

func TestApplyEnvLoadedErrorKeepsEnvAndRestartsTracker(t *testing.T) {
	s := baseState()
	s.ErrorText = "old action notice"
	s.TrackerStatus = "adb server unreachable - booted state unavailable"
	s.Running = running{
		states:    map[string]string{"emulator-5554": "device"},
		resolving: map[string]bool{"emulator-5554": true},
	}

	next, effects := Apply(s, Event{
		Kind:  EventEnvLoaded,
		Epoch: s.Epoch,
		Env:   Env{TrackerAddr: "ignored:1234"},
		Err:   errors.New("parse config /x:   bad toml"),
	})

	if !reflect.DeepEqual(next.Env, s.Env) {
		t.Fatalf("config error must keep current env: %+v", next.Env)
	}
	if next.Epoch != s.Epoch+1 {
		t.Fatalf("epoch = %d, want %d", next.Epoch, s.Epoch+1)
	}
	if next.ErrorText != "config: parse config /x: bad toml" {
		t.Fatalf("error notice = %q", next.ErrorText)
	}
	if next.TrackerStatus != "" {
		t.Fatalf("tracker status should clear: %q", next.TrackerStatus)
	}
	if len(next.Running.resolving) != 0 {
		t.Fatalf("resolving should clear: %+v", next.Running.resolving)
	}

	wantEffects := []Effect{
		{Kind: EffectLog, Epoch: next.Epoch, Message: "config: parse config /x: bad toml"},
		{Kind: EffectScanAVDs, Epoch: next.Epoch},
		{Kind: EffectStartTracker, Epoch: next.Epoch, Addr: s.Env.TrackerAddr},
	}
	if !reflect.DeepEqual(effects, wantEffects) {
		t.Fatalf("effects = %#v, want %#v", effects, wantEffects)
	}
}

func TestApplyDevicesChangedAndLookupLifecycle(t *testing.T) {
	s := baseState()
	s.TrackerStatus = "adb server unreachable - booted state unavailable"

	next, effects := Apply(s, Event{
		Kind:  EventDevicesChanged,
		Epoch: s.Epoch,
		Devices: []adb.Device{
			{Serial: "emulator-5556", State: "device"},
			{Serial: "emulator-5554", State: "device"},
			{Serial: "emulator-5558", State: "offline"},
			{Serial: "R5CT123", State: "device"},
		},
	})
	if next.TrackerStatus != "" {
		t.Fatalf("device frame should clear tracker status: %q", next.TrackerStatus)
	}
	wantLookups := []Effect{
		{Kind: EffectLookupAvdName, Epoch: s.Epoch, Serial: "emulator-5554"},
		{Kind: EffectLookupAvdName, Epoch: s.Epoch, Serial: "emulator-5556"},
	}
	if !reflect.DeepEqual(effects, wantLookups) {
		t.Fatalf("effects = %#v, want %#v", effects, wantLookups)
	}

	resolved, effects := Apply(next, Event{
		Kind:   EventAvdNameResolved,
		Epoch:  s.Epoch,
		Serial: "emulator-5554",
		Name:   "Pixel_4",
	})
	if len(effects) != 0 {
		t.Fatalf("lookup completion effects = %+v", effects)
	}
	if resolved.Running.serialFor("Pixel_4") != "emulator-5554" {
		t.Fatalf("lookup not applied: %+v", resolved.Running.names)
	}

	failed, _ := Apply(next, Event{
		Kind:   EventAvdNameResolved,
		Epoch:  s.Epoch,
		Serial: "emulator-5556",
		Err:    errors.New("lookup failed"),
	})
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
	wantRetry := []Effect{{Kind: EffectLookupAvdName, Epoch: s.Epoch, Serial: "emulator-5556"}}
	if !reflect.DeepEqual(effects, wantRetry) {
		t.Fatalf("retry effects = %#v, want %#v", effects, wantRetry)
	}
}

func TestApplyTrackerStatus(t *testing.T) {
	s := baseState()
	next, effects := Apply(s, Event{
		Kind:    EventTrackerStatus,
		Epoch:   s.Epoch,
		Message: "adb not found - booted state unavailable",
	})
	if next.TrackerStatus != "adb not found - booted state unavailable" || len(effects) != 0 {
		t.Fatalf("tracker status update = %+v, effects %+v", next, effects)
	}
	cleared, _ := Apply(next, Event{Kind: EventTrackerStatus, Epoch: s.Epoch, Message: ""})
	if cleared.TrackerStatus != "" {
		t.Fatalf("tracker status not cleared: %q", cleared.TrackerStatus)
	}
}

func TestApplyOpDoneMessages(t *testing.T) {
	cases := []struct {
		name string
		op   Op
		arg  string
		err  error
		want string
	}{
		{"launch", OpStart, "Pixel_4", errors.New("exec failed"), "launch Pixel_4: exec failed"},
		{"launch missing", OpStart, "Pixel_4", testNotFound("emulator binary not found at /sdk/emulator"), "emulator binary not found at /sdk/emulator"},
		{"shutdown", OpShutdown, "emulator-5554", errors.New("protocol fault"), "shutdown emulator-5554: protocol fault"},
		{"shutdown missing", OpShutdown, "emulator-5554", testNotFound("adb not found at /sdk/adb"), "adb not found at /sdk/adb"},
		{"delete stop", OpDeleteStop, "Pixel_4", errors.New("emulator did not shut down"), "delete Pixel_4: emulator did not shut down"},
		{"delete stop missing", OpDeleteStop, "Pixel_4", testNotFound("adb not found at /sdk/adb"), "adb not found at /sdk/adb"},
		{"delete files", OpDelete, "Pixel_4", errors.New("permission   denied"), "delete Pixel_4: permission denied"},
		{"open config", OpEdit, "", errors.New("xdg-open failed"), "open config: xdg-open failed"},
		{"config path", OpEdit, "", ErrConfigPathUnavailable, "config path unavailable"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := baseState()
			next, effects := Apply(s, Event{
				Kind:  EventOpDone,
				Epoch: s.Epoch,
				Op:    tc.op,
				Arg:   tc.arg,
				Err:   tc.err,
			})
			if next.ErrorText != tc.want {
				t.Fatalf("notice = %q, want %q", next.ErrorText, tc.want)
			}
			wantEffects := []Effect{{Kind: EffectLog, Epoch: s.Epoch, Message: tc.want}}
			if !reflect.DeepEqual(effects, wantEffects) {
				t.Fatalf("effects = %#v, want %#v", effects, wantEffects)
			}
		})
	}
}

func TestApplyOpDoneSuccessSequencing(t *testing.T) {
	s := baseState()
	s.ErrorText = "old"
	s.TrackerStatus = "tracker"

	stopDone, effects := Apply(s, Event{
		Kind:  EventOpDone,
		Epoch: s.Epoch,
		Op:    OpDeleteStop,
		Arg:   "Pixel_4",
	})
	wantEntry := avd.Entry{Name: "Pixel_4", INIPath: "/avd/Pixel_4.ini", Dir: "/avd/Pixel_4.avd"}
	wantDelete := []Effect{{Kind: EffectDeleteFiles, Epoch: s.Epoch, Entry: wantEntry}}
	if !reflect.DeepEqual(effects, wantDelete) {
		t.Fatalf("stop success effects = %#v, want %#v", effects, wantDelete)
	}
	if stopDone.ErrorText != "old" || stopDone.TrackerStatus != "tracker" {
		t.Fatalf("successful stop should not change notices: %+v", stopDone)
	}

	_, effects = Apply(s, Event{Kind: EventOpDone, Epoch: s.Epoch, Op: OpDelete, Arg: "Pixel_4"})
	wantScan := []Effect{{Kind: EffectScanAVDs, Epoch: s.Epoch}}
	if !reflect.DeepEqual(effects, wantScan) {
		t.Fatalf("delete success effects = %#v, want %#v", effects, wantScan)
	}

	start, effects := Apply(s, Event{Kind: EventOpDone, Epoch: s.Epoch, Op: OpStart, Arg: "Pixel_4"})
	if len(effects) != 0 || start.ErrorText != "old" {
		t.Fatalf("launch success should do nothing: %+v, %+v", start, effects)
	}

	edit, effects := Apply(s, Event{Kind: EventOpDone, Epoch: s.Epoch, Op: OpEdit, Arg: "/cfg"})
	if len(effects) != 0 || edit.ErrorText != "old" {
		t.Fatalf("edit success should do nothing: %+v, %+v", edit, effects)
	}
}

func TestApplyOpDeleteStopMissingEntry(t *testing.T) {
	s := baseState()
	next, effects := Apply(s, Event{Kind: EventOpDone, Epoch: s.Epoch, Op: OpDeleteStop, Arg: "Gone"})
	if next.ErrorText != "delete Gone: AVD not found" {
		t.Fatalf("notice = %q", next.ErrorText)
	}
	if len(effects) != 1 || effects[0].Kind != EffectLog {
		t.Fatalf("effects = %#v, want log", effects)
	}
}

func TestApplyScanned(t *testing.T) {
	s := baseState()
	unsorted := []avd.Entry{
		{Name: "Zeta", INIPath: "/avd/Zeta.ini", Dir: "/avd/Zeta.avd"},
		{Name: "Alpha", INIPath: "/avd/Alpha.ini", Dir: "/avd/Alpha.avd"},
	}
	next, effects := Apply(s, Event{Kind: EventScanned, Epoch: s.Epoch, Entries: unsorted})
	if len(effects) != 0 {
		t.Fatalf("scan success effects = %+v", effects)
	}
	wantNames := []string{"Alpha", "Zeta"}
	gotNames := []string{next.Entries[0].Name, next.Entries[1].Name}
	if !reflect.DeepEqual(gotNames, wantNames) {
		t.Fatalf("entries = %v, want %v", gotNames, wantNames)
	}
	if unsorted[0].Name != "Zeta" {
		t.Fatalf("input entries mutated: %+v", unsorted)
	}

	failed, effects := Apply(s, Event{Kind: EventScanned, Epoch: s.Epoch, Err: errors.New("permission denied")})
	if failed.ErrorText != "scan AVDs: permission denied" {
		t.Fatalf("notice = %q", failed.ErrorText)
	}
	if !reflect.DeepEqual(failed.Entries, s.Entries) {
		t.Fatalf("failed scan changed entries: %+v", failed.Entries)
	}
	wantLog := []Effect{{Kind: EffectLog, Epoch: s.Epoch, Message: "scan AVDs: permission denied"}}
	if !reflect.DeepEqual(effects, wantLog) {
		t.Fatalf("effects = %#v, want %#v", effects, wantLog)
	}
}

func TestApplyEmulatorExited(t *testing.T) {
	s := baseState()
	next, effects := Apply(s, Event{
		Kind:  EventEmulatorExited,
		Epoch: s.Epoch,
		Name:  "Pixel_4",
		Err:   errors.New("exit status 1"),
	})
	if next.ErrorText != "launch Pixel_4: exit status 1" {
		t.Fatalf("notice = %q", next.ErrorText)
	}
	if len(effects) != 1 || effects[0].Kind != EffectLog {
		t.Fatalf("effects = %#v", effects)
	}

	ignored, effects := Apply(s, Event{Kind: EventEmulatorExited, Epoch: s.Epoch, Name: "Pixel_4"})
	if ignored.ErrorText != "" || len(effects) != 0 {
		t.Fatalf("zero exit should be ignored: %+v, %+v", ignored, effects)
	}
}

func TestApplyDeleteArmConfirmAndTimerGeneration(t *testing.T) {
	s := baseState()

	armed, effects := Apply(s, Event{Kind: EventCommand, Cmd: menu.CmdDelete, Arg: "Pixel_4"})
	wantArm := []Effect{{Kind: EffectArmDeleteTimer, Epoch: s.Epoch, Name: "Pixel_4", Gen: 1}}
	if !reflect.DeepEqual(effects, wantArm) {
		t.Fatalf("arm effects = %#v, want %#v", effects, wantArm)
	}
	if armed.pendingDelete.name != "Pixel_4" || armed.pendingDelete.gen != 1 {
		t.Fatalf("pending = %+v", armed.pendingDelete)
	}

	confirmed, effects := Apply(armed, Event{Kind: EventCommand, Cmd: menu.CmdDelete, Arg: "Pixel_4"})
	wantDelete := []Effect{{
		Kind:  EffectDeleteFiles,
		Epoch: s.Epoch,
		Entry: avd.Entry{Name: "Pixel_4", INIPath: "/avd/Pixel_4.ini", Dir: "/avd/Pixel_4.avd"},
	}}
	if !reflect.DeepEqual(effects, wantDelete) {
		t.Fatalf("confirm effects = %#v, want %#v", effects, wantDelete)
	}
	if confirmed.pendingDelete.name != "" {
		t.Fatalf("confirm should clear pending: %+v", confirmed.pendingDelete)
	}

	wrongGen, effects := Apply(armed, Event{
		Kind:  EventDeleteTimerFired,
		Epoch: s.Epoch,
		Name:  "Pixel_4",
		Gen:   0,
	})
	if wrongGen.pendingDelete.name != "Pixel_4" || len(effects) != 0 {
		t.Fatalf("stale generation cleared pending: %+v", wrongGen)
	}
	wrongName, _ := Apply(armed, Event{
		Kind:  EventDeleteTimerFired,
		Epoch: s.Epoch,
		Name:  "A16_Playstore",
		Gen:   1,
	})
	if wrongName.pendingDelete.name != "Pixel_4" {
		t.Fatalf("wrong name cleared pending: %+v", wrongName)
	}
	expired, effects := Apply(armed, Event{
		Kind:  EventDeleteTimerFired,
		Epoch: s.Epoch,
		Name:  "Pixel_4",
		Gen:   1,
	})
	if expired.pendingDelete.name != "" || len(effects) != 0 {
		t.Fatalf("matching timer should clear pending: %+v", expired)
	}

	booted, _ := Apply(armed, Event{Kind: EventCommand, Cmd: menu.CmdBoot, Arg: "Pixel_4"})
	rearmed, effects := Apply(booted, Event{Kind: EventCommand, Cmd: menu.CmdDelete, Arg: "Pixel_4"})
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
			armed, _ := Apply(s, Event{Kind: EventCommand, Cmd: menu.CmdDelete, Arg: "Pixel_4"})
			next, effects := Apply(armed, Event{Kind: EventCommand, Cmd: menu.CmdDelete, Arg: "Pixel_4"})
			want := "delete Pixel_4: cannot confirm while a running emulator's AVD is unknown"
			if next.ErrorText != want {
				t.Fatalf("notice = %q, want %q", next.ErrorText, want)
			}
			if next.pendingDelete.name != "" {
				t.Fatalf("failed confirm should clear pending: %+v", next.pendingDelete)
			}
			wantEffects := []Effect{{Kind: EffectLog, Epoch: s.Epoch, Message: want}}
			if !reflect.DeepEqual(effects, wantEffects) {
				t.Fatalf("effects = %#v, want %#v", effects, wantEffects)
			}
		})
	}
}

func TestApplyDeleteRunningSequencing(t *testing.T) {
	s := baseState()
	s.Running = running{
		states: map[string]string{"emulator-5556": "device", "emulator-5554": "device"},
		names:  map[string]string{"emulator-5556": "Pixel_4", "emulator-5554": "Pixel_4"},
	}
	armed, _ := Apply(s, Event{Kind: EventCommand, Cmd: menu.CmdDelete, Arg: "Pixel_4"})
	confirmed, effects := Apply(armed, Event{Kind: EventCommand, Cmd: menu.CmdDelete, Arg: "Pixel_4"})
	wantStop := []Effect{{
		Kind:   EffectStopEmulator,
		Epoch:  s.Epoch,
		Serial: "emulator-5554",
		Op:     OpDeleteStop,
		Arg:    "Pixel_4",
	}}
	if !reflect.DeepEqual(effects, wantStop) {
		t.Fatalf("confirm effects = %#v, want %#v", effects, wantStop)
	}
	if confirmed.pendingDelete.name != "" {
		t.Fatalf("pending not cleared: %+v", confirmed.pendingDelete)
	}

	failedStop, effects := Apply(confirmed, Event{
		Kind:  EventOpDone,
		Epoch: s.Epoch,
		Op:    OpDeleteStop,
		Arg:   "Pixel_4",
		Err:   errors.New("emulator did not shut down"),
	})
	if failedStop.ErrorText != "delete Pixel_4: emulator did not shut down" {
		t.Fatalf("notice = %q", failedStop.ErrorText)
	}
	if len(effects) != 1 || effects[0].Kind != EffectLog {
		t.Fatalf("failed stop must not delete files: %#v", effects)
	}
}

func TestApplyDeleteMissingEntry(t *testing.T) {
	s := baseState()
	armed, _ := Apply(s, Event{Kind: EventCommand, Cmd: menu.CmdDelete, Arg: "Gone"})
	next, effects := Apply(armed, Event{Kind: EventCommand, Cmd: menu.CmdDelete, Arg: "Gone"})
	if next.ErrorText != "AVD not found: Gone" {
		t.Fatalf("notice = %q", next.ErrorText)
	}
	want := []Effect{{Kind: EffectLog, Epoch: s.Epoch, Message: "AVD not found: Gone"}}
	if !reflect.DeepEqual(effects, want) {
		t.Fatalf("effects = %#v, want %#v", effects, want)
	}
}

func TestApplyRefreshRestartsDeleteTimerUnderNewEpoch(t *testing.T) {
	s := baseState()
	armed, _ := Apply(s, Event{Kind: EventCommand, Cmd: menu.CmdDelete, Arg: "Pixel_4"})

	reloaded, effects := Apply(armed, Event{
		Kind:  EventEnvLoaded,
		Epoch: s.Epoch,
		Env:   baseEnv(),
	})
	if reloaded.pendingDelete.name != "Pixel_4" || reloaded.pendingDelete.gen != 1 {
		t.Fatalf("pending delete should survive refresh: %+v", reloaded.pendingDelete)
	}
	want := []Effect{
		{Kind: EffectScanAVDs, Epoch: s.Epoch + 1},
		{Kind: EffectStartTracker, Epoch: s.Epoch + 1, Addr: baseEnv().TrackerAddr},
		{Kind: EffectArmDeleteTimer, Epoch: s.Epoch + 1, Name: "Pixel_4", Gen: 1},
	}
	if !reflect.DeepEqual(effects, want) {
		t.Fatalf("effects = %#v, want %#v", effects, want)
	}

	staleTimer, _ := Apply(reloaded, Event{
		Kind:  EventDeleteTimerFired,
		Epoch: s.Epoch,
		Name:  "Pixel_4",
		Gen:   1,
	})
	if staleTimer.pendingDelete.name != "Pixel_4" {
		t.Fatalf("old-epoch timer cleared pending delete")
	}
	freshTimer, _ := Apply(reloaded, Event{
		Kind:  EventDeleteTimerFired,
		Epoch: s.Epoch + 1,
		Name:  "Pixel_4",
		Gen:   1,
	})
	if freshTimer.pendingDelete.name != "" {
		t.Fatalf("new-epoch timer did not clear pending delete")
	}
}

func TestApplyRescanTick(t *testing.T) {
	s := baseState()
	_, effects := Apply(s, Event{Kind: EventRescanTick, Epoch: s.Epoch})
	want := []Effect{{Kind: EffectScanAVDs, Epoch: s.Epoch}}
	if !reflect.DeepEqual(effects, want) {
		t.Fatalf("effects = %#v, want %#v", effects, want)
	}
}

func TestApplyIgnoresStaleEpoch(t *testing.T) {
	s := baseState()
	s.Epoch = 5
	s.TrackerStatus = "keep"
	s.ErrorText = "keep error"
	s.pendingDelete = pendingDelete{name: "Pixel_4", gen: 1}
	s.Running = running{states: map[string]string{"emulator-5554": "device"}}

	events := []Event{
		{Kind: EventEnvLoaded, Epoch: 4},
		{Kind: EventDevicesChanged, Epoch: 4, Devices: []adb.Device{{Serial: "emulator-5556", State: "device"}}},
		{Kind: EventTrackerStatus, Epoch: 4, Message: "stale"},
		{Kind: EventAvdNameResolved, Epoch: 4, Serial: "emulator-5554", Name: "Pixel_4"},
		{Kind: EventOpDone, Epoch: 4, Op: OpShutdown, Arg: "emulator-5554", Err: errors.New("stale")},
		{Kind: EventScanned, Epoch: 4, Entries: nil},
		{Kind: EventEmulatorExited, Epoch: 4, Name: "Pixel_4", Err: errors.New("stale")},
		{Kind: EventDeleteTimerFired, Epoch: 4, Name: "Pixel_4", Gen: 1},
		{Kind: EventRescanTick, Epoch: 4},
	}
	for _, ev := range events {
		next, effects := Apply(s, ev)
		if !reflect.DeepEqual(next, s) {
			t.Fatalf("stale event %+v changed state:\n got %+v\nwant %+v", ev, next, s)
		}
		if len(effects) != 0 {
			t.Fatalf("stale event %+v emitted effects %+v", ev, effects)
		}
	}
}

func TestInitial(t *testing.T) {
	env := baseEnv()
	entries := baseEntries()

	s, effects := Initial(env, nil, entries, nil)
	if s.Epoch != 0 || !reflect.DeepEqual(s.Env, env) {
		t.Fatalf("initial state = %+v", s)
	}
	if len(effects) != 0 {
		t.Fatalf("clean initial effects = %+v", effects)
	}
	if len(s.Entries) != 2 || s.Entries[0].Name != "A16_Playstore" {
		t.Fatalf("initial entries not sorted: %+v", s.Entries)
	}

	withEnvErr, effects := Initial(env, errors.New("parse config /x:  bad"), nil, nil)
	if withEnvErr.ErrorText != "parse config /x: bad" {
		t.Fatalf("env error notice = %q", withEnvErr.ErrorText)
	}
	wantEnvLog := []Effect{{Kind: EffectLog, Epoch: 0, Message: "parse config /x: bad"}}
	if !reflect.DeepEqual(effects, wantEnvLog) {
		t.Fatalf("env error effects = %#v, want %#v", effects, wantEnvLog)
	}

	withScanErr, effects := Initial(env, nil, nil, errors.New("permission denied"))
	if withScanErr.ErrorText != "scan AVDs: permission denied" {
		t.Fatalf("scan error notice = %q", withScanErr.ErrorText)
	}
	wantScanLog := []Effect{{Kind: EffectLog, Epoch: 0, Message: "scan AVDs: permission denied"}}
	if !reflect.DeepEqual(effects, wantScanLog) {
		t.Fatalf("scan error effects = %#v, want %#v", effects, wantScanLog)
	}

	withBoth, effects := Initial(env, errors.New("parse config /x: bad"), nil, errors.New("denied"))
	if withBoth.ErrorText != "scan AVDs: denied" {
		t.Fatalf("combined notice = %q", withBoth.ErrorText)
	}
	wantBoth := []Effect{
		{Kind: EffectLog, Epoch: 0, Message: "parse config /x: bad"},
		{Kind: EffectLog, Epoch: 0, Message: "scan AVDs: denied"},
	}
	if !reflect.DeepEqual(effects, wantBoth) {
		t.Fatalf("combined effects = %#v, want %#v", effects, wantBoth)
	}
}
