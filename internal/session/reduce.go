package session

import (
	"errors"
	"io/fs"
	"strings"

	"github.com/circleous/droiddock/internal/menu"
)

// Apply is the only place session state changes. It takes the current state
// and one event and returns the next state plus effects for the adapter.
func Apply(s State, ev Event) (State, []Effect) {
	if ev.Kind != EventCommand && ev.Epoch != s.Epoch {
		return s, nil
	}

	switch ev.Kind {
	case EventCommand:
		return applyCommand(s, ev)
	case EventEnvLoaded:
		return applyEnvLoaded(s, ev)
	case EventDevicesChanged:
		return applyDevicesChanged(s, ev)
	case EventTrackerStatus:
		s.TrackerStatus = ev.Message
		return s, nil
	case EventAvdNameResolved:
		s.Running = s.Running.applyLookup(ev.Serial, ev.Name, ev.Err)
		return s, nil
	case EventOpDone:
		return applyOpDone(s, ev)
	case EventScanned:
		return applyScanned(s, ev)
	case EventEmulatorExited:
		if ev.Err == nil {
			return s, nil
		}
		return setNotice(s, "launch "+ev.Name+": "+ev.Err.Error())
	case EventDeleteTimerFired:
		if s.pendingDelete.name == ev.Name && s.pendingDelete.gen == ev.Gen {
			s.pendingDelete = pendingDelete{}
		}
		return s, nil
	case EventRescanTick:
		return s, []Effect{{Kind: EffectScanAVDs, Epoch: s.Epoch}}
	default:
		return s, nil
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
		flags := append([]string(nil), s.Env.Config.LaunchFlags...)
		return s, []Effect{{
			Kind:       EffectLaunchEmulator,
			Epoch:      s.Epoch,
			Name:       ev.Arg,
			Variant:    variant,
			ExtraFlags: flags,
		}}
	case menu.CmdShutdown:
		s.pendingDelete = pendingDelete{}
		return s, []Effect{{
			Kind:   EffectStopEmulator,
			Epoch:  s.Epoch,
			Serial: ev.Arg,
			Op:     OpShutdown,
			Arg:    ev.Arg,
		}}
	case menu.CmdCopyName, menu.CmdCopySerial:
		return s, []Effect{{Kind: EffectCopyText, Epoch: s.Epoch, Text: ev.Arg}}
	case menu.CmdDelete:
		return applyDelete(s, ev.Arg)
	case menu.CmdRefresh:
		return s, []Effect{{Kind: EffectLoadEnv, Epoch: s.Epoch}}
	case menu.CmdEditConfig:
		return s, []Effect{{Kind: EffectOpenEditor, Epoch: s.Epoch}}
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
			Kind:   EffectStopEmulator,
			Epoch:  s.Epoch,
			Serial: serial,
			Op:     OpDeleteStop,
			Arg:    name,
		}}
	}
	return s, []Effect{{
		Kind:  EffectDeleteFiles,
		Epoch: s.Epoch,
		Entry: entry,
	}}
}

func applyEnvLoaded(s State, ev Event) (State, []Effect) {
	s.Epoch++
	var effects []Effect
	if ev.Err != nil {
		var logEffects []Effect
		s, logEffects = setNotice(s, "config: "+ev.Err.Error())
		effects = append(effects, logEffects...)
	} else {
		s.Env = ev.Env
	}
	s.TrackerStatus = ""
	s.Running = s.Running.withoutResolving()

	effects = append(effects,
		Effect{Kind: EffectScanAVDs, Epoch: s.Epoch},
		Effect{Kind: EffectStartTracker, Epoch: s.Epoch, Addr: s.Env.TrackerAddr},
	)
	if s.pendingDelete.name != "" {
		effects = append(effects, Effect{
			Kind:  EffectArmDeleteTimer,
			Epoch: s.Epoch,
			Name:  s.pendingDelete.name,
			Gen:   s.pendingDelete.gen,
		})
	}
	return s, effects
}

func applyDevicesChanged(s State, ev Event) (State, []Effect) {
	next, lookups := s.Running.applyDevices(ev.Devices)
	s.Running = next
	s.TrackerStatus = ""
	effects := make([]Effect, 0, len(lookups))
	for _, serial := range lookups {
		effects = append(effects, Effect{
			Kind:   EffectLookupAvdName,
			Epoch:  s.Epoch,
			Serial: serial,
		})
	}
	return s, effects
}

func applyOpDone(s State, ev Event) (State, []Effect) {
	switch ev.Op {
	case OpStart:
		if ev.Err == nil {
			return s, nil
		}
		if errors.Is(ev.Err, fs.ErrNotExist) {
			return setNotice(s, ev.Err.Error())
		}
		return setNotice(s, "launch "+ev.Arg+": "+ev.Err.Error())
	case OpShutdown:
		if ev.Err == nil {
			return s, nil
		}
		if errors.Is(ev.Err, fs.ErrNotExist) {
			return setNotice(s, ev.Err.Error())
		}
		return setNotice(s, "shutdown "+ev.Arg+": "+ev.Err.Error())
	case OpDeleteStop:
		if ev.Err != nil {
			if errors.Is(ev.Err, fs.ErrNotExist) {
				return setNotice(s, ev.Err.Error())
			}
			return setNotice(s, "delete "+ev.Arg+": "+ev.Err.Error())
		}
		entry, ok := entryByName(s.Entries, ev.Arg)
		if !ok {
			return setNotice(s, "delete "+ev.Arg+": AVD not found")
		}
		return s, []Effect{{Kind: EffectDeleteFiles, Epoch: s.Epoch, Entry: entry}}
	case OpDelete:
		if ev.Err != nil {
			return setNotice(s, "delete "+ev.Arg+": "+ev.Err.Error())
		}
		return s, []Effect{{Kind: EffectScanAVDs, Epoch: s.Epoch}}
	case OpEdit:
		if ev.Err == nil {
			return s, nil
		}
		if errors.Is(ev.Err, ErrConfigPathUnavailable) {
			return setNotice(s, ev.Err.Error())
		}
		return setNotice(s, "open config: "+ev.Err.Error())
	default:
		return s, nil
	}
}

func applyScanned(s State, ev Event) (State, []Effect) {
	if ev.Err != nil {
		return setNotice(s, "scan AVDs: "+ev.Err.Error())
	}
	s.Entries = sortedEntries(ev.Entries)
	return s, nil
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
