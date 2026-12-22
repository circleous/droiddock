package session

import (
	"errors"
	"io/fs"
	"strings"

	"github.com/circleous/droiddock/internal/adb"
	"github.com/circleous/droiddock/internal/environment"
	"github.com/circleous/droiddock/internal/menu"
)

// Apply is the only place session state changes. It takes the current state
// and one event and returns the next state plus effects for the adapter.
func Apply(s State, ev Event) (State, []Effect) {
	if stale(s, ev) {
		return s, nil
	}

	switch ev.Kind {
	case EventCommand:
		return applyCommand(s, ev)
	case EventDone:
		return applyDone(s, ev.Effect, ev.Outcome)
	case EventDevicesChanged:
		return applyDevicesChanged(s, ev)
	case EventConnection:
		s.TrackerStatus = trackerNotice(ev.Connection)
		return s, nil
	case EventDeleteTimerFired:
		if s.pendingDelete.name == ev.Name && s.pendingDelete.gen == ev.Gen {
			s.pendingDelete = pendingDelete{}
		}
		return s, nil
	case EventRescanTick:
		return s, []Effect{scanEffect(s)}
	default:
		return s, nil
	}
}

// stale reports whether ev arrived too late to apply.
//
// Results that depend on the Environment belong to the epoch they were issued
// in, and a Refresh now ends that epoch. These are scans, name lookups,
// refresh results and Tracker reports. A scan of the previous AVD home would
// otherwise replace the AVD list, and a name lookup belongs to the previous
// Tracker connection.
//
// Operation results report something that already happened, and each Effect
// carries everything its next step needs, so they always apply. stale matches
// a Delete confirmation timer by its generation, which never repeats within a
// Session. Commands and rescans are never stale.
func stale(s State, ev Event) bool {
	switch ev.Kind {
	case EventDone:
		switch ev.Effect.Kind {
		case EffectLoadEnv, EffectScanAVDs, EffectLookupAvdName:
			return ev.Effect.Epoch != s.Epoch
		default:
			return false
		}
	case EventDevicesChanged, EventConnection:
		return ev.Epoch != s.Epoch
	default:
		return false
	}
}

func applyCommand(s State, ev Event) (State, []Effect) {
	switch ev.Cmd {
	case menu.CmdDismissError:
		s.ErrorText = ""
		s.TrackerStatus = ""
		return s, nil
	case menu.CmdBoot, menu.CmdColdBoot, menu.CmdNoAudio:
		s.pendingDelete = pendingDelete{}
		variant := VariantBoot
		switch ev.Cmd {
		case menu.CmdColdBoot:
			variant = VariantColdBoot
		case menu.CmdNoAudio:
			variant = VariantNoAudio
		}
		flags := append([]string(nil), s.Env.LaunchFlags...)
		return s, []Effect{{
			Kind:         EffectLaunchEmulator,
			Epoch:        s.Epoch,
			EmulatorPath: s.Env.EmulatorPath,
			Name:         ev.Arg,
			Variant:      variant,
			ExtraFlags:   flags,
		}}
	case menu.CmdShutdown:
		s.pendingDelete = pendingDelete{}
		return s, []Effect{{
			Kind:      EffectStopEmulator,
			Epoch:     s.Epoch,
			Addr:      s.Env.ADBServerAddr,
			TokenPath: s.Env.ConsoleTokenPath,
			Serial:    ev.Arg,
			Purpose:   StopShutdown,
		}}
	case menu.CmdCopyName, menu.CmdCopySerial:
		return s, []Effect{{Kind: EffectCopyText, Epoch: s.Epoch, Text: ev.Arg}}
	case menu.CmdDelete:
		return applyDelete(s, ev.Arg)
	case menu.CmdRefresh:
		return s, []Effect{{Kind: EffectLoadEnv, Epoch: s.Epoch}}
	case menu.CmdStartAtLogin:
		return s, []Effect{{Kind: EffectSetStartAtLogin, Epoch: s.Epoch, StartAtLogin: !s.StartAtLogin}}
	case menu.CmdEditConfig:
		if s.Env.ConfigPath == "" {
			return setNotice(s, "config path unavailable")
		}
		return s, []Effect{{Kind: EffectOpenEditor, Epoch: s.Epoch, ConfigPath: s.Env.ConfigPath}}
	default:
		return s, nil
	}
}

func applyDelete(s State, name string) (State, []Effect) {
	if s.pendingDelete.name != name {
		s.nextDeleteGen++
		s.pendingDelete = pendingDelete{name: name, gen: s.nextDeleteGen}
		return s, []Effect{{
			Kind:  EffectArmDeleteTimer,
			Epoch: s.Epoch,
			Name:  name,
			Gen:   s.nextDeleteGen,
		}}
	}

	s.pendingDelete = pendingDelete{}
	entry, ok := entryByName(s.Entries, name)
	if !ok {
		return setNotice(s, "AVD not found: "+name)
	}
	if s.Running.hasUnmappedEmulator() {
		return setNotice(s, "delete "+name+": cannot confirm while a running emulator's AVD is unknown")
	}
	if serial := s.Running.serialFor(name); serial != "" {
		return s, []Effect{{
			Kind:      EffectStopEmulator,
			Epoch:     s.Epoch,
			Addr:      s.Env.ADBServerAddr,
			TokenPath: s.Env.ConsoleTokenPath,
			Serial:    serial,
			Purpose:   StopForDelete,
			Entry:     entry,
		}}
	}
	return s, []Effect{{Kind: EffectDeleteFiles, Epoch: s.Epoch, Entry: entry}}
}

// applyDone turns a finished effect and its raw outcome into the next state.
// Copy and log outcomes fall through to the default and change nothing. A
// failed log write must not set a Notice, because that Notice would be logged
// again.
func applyDone(s State, effect Effect, outcome Outcome) (State, []Effect) {
	err := outcome.Err
	switch effect.Kind {
	case EffectLoadEnv:
		return applyEnvLoaded(s, outcome.Env, err)
	case EffectScanAVDs:
		if err != nil {
			return setNotice(s, "scan AVDs: "+err.Error())
		}
		s.Entries = sortedEntries(outcome.Entries)
		return s, nil
	case EffectLookupAvdName:
		s.Running = s.Running.applyLookup(effect.Serial, outcome.Name, err)
		return s, nil
	case EffectLaunchEmulator:
		return noticeOnError(s, err, "launch "+effect.Name)
	case EffectStopEmulator:
		if effect.Purpose == StopForDelete {
			if err != nil {
				return noticeOnError(s, err, "delete "+effect.Entry.Name)
			}
			return s, []Effect{{Kind: EffectDeleteFiles, Epoch: s.Epoch, Entry: effect.Entry}}
		}
		return noticeOnError(s, err, "shutdown "+effect.Serial)
	case EffectDeleteFiles:
		if err != nil {
			return setNotice(s, "delete "+effect.Entry.Name+": "+err.Error())
		}
		return s, []Effect{scanEffect(s)}
	case EffectOpenEditor:
		if err != nil {
			return setNotice(s, "open config: "+err.Error())
		}
		return s, nil
	case EffectReadStartAtLogin:
		if err != nil {
			return setNotice(s, "start at login: "+err.Error())
		}
		s.StartAtLogin = outcome.On
		return s, nil
	case EffectSetStartAtLogin:
		if err != nil {
			return setNotice(s, "start at login: "+err.Error())
		}
		s.StartAtLogin = effect.StartAtLogin
		return s, nil
	default:
		return s, nil
	}
}

// noticeOnError reports err under prefix. The error for a missing binary
// already names the binary, as in "adb not found at …", so the Notice shows
// that error without the prefix.
func noticeOnError(s State, err error, prefix string) (State, []Effect) {
	if err == nil {
		return s, nil
	}
	if errors.Is(err, fs.ErrNotExist) {
		return setNotice(s, err.Error())
	}
	return setNotice(s, prefix+": "+err.Error())
}

// applyEnvLoaded starts a new epoch with the Environment from the load.
// It also reads the start-at-login setting again, because the user can change
// it in the OS settings outside DroidDock.
//
// A failed load still gives a fallback Environment. At startup the Session
// uses it, so DroidDock works without a readable config file. A refresh keeps
// the Environment the Session already has, so a broken edit to the config
// file does not change the SDK root while DroidDock runs.
func applyEnvLoaded(s State, env environment.Env, err error) (State, []Effect) {
	firstLoad := s.Epoch == 0
	s.Epoch++
	var effects []Effect
	if err != nil {
		s, effects = setNotice(s, err.Error())
	}
	if err == nil || firstLoad {
		s.Env = env
	}
	s.TrackerStatus = ""
	s.Running = s.Running.withoutResolving()

	return s, append(effects,
		scanEffect(s),
		Effect{Kind: EffectStartTracker, Epoch: s.Epoch, ADBPath: s.Env.ADBPath, Addr: s.Env.ADBServerAddr},
		Effect{Kind: EffectReadStartAtLogin, Epoch: s.Epoch},
	)
}

func applyDevicesChanged(s State, ev Event) (State, []Effect) {
	next, lookups := s.Running.applyDevices(ev.Devices)
	s.Running = next
	effects := make([]Effect, 0, len(lookups))
	for _, serial := range lookups {
		effects = append(effects, Effect{
			Kind:      EffectLookupAvdName,
			Epoch:     s.Epoch,
			TokenPath: s.Env.ConsoleTokenPath,
			Serial:    serial,
		})
	}
	return s, effects
}

// trackerNotice is the Notice for a Tracker connection state. The Tracker
// reports a state only when it changes, so a dismissed Notice stays dismissed
// until the connection changes again.
func trackerNotice(c adb.Connection) string {
	switch c {
	case adb.Unreachable:
		return "adb server unreachable - Running state unavailable"
	case adb.ADBMissing:
		return "adb not found - Running state unavailable"
	default:
		return ""
	}
}

func scanEffect(s State) Effect {
	return Effect{Kind: EffectScanAVDs, Epoch: s.Epoch, AVDHome: s.Env.AVDHome}
}

func setNotice(s State, message string) (State, []Effect) {
	message = normalizeNotice(message)
	if message == "" {
		return s, nil
	}
	s.ErrorText = message
	return s, []Effect{{Kind: EffectLog, Epoch: s.Epoch, Message: message}}
}

func normalizeNotice(message string) string {
	return strings.Join(strings.Fields(message), " ")
}
