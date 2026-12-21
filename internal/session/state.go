package session

import (
	"sort"

	"github.com/circleous/droiddock/internal/avd"
	"github.com/circleous/droiddock/internal/config"
	"github.com/circleous/droiddock/internal/sdk"
)

// Env is the resolved environment for one configuration load.
type Env struct {
	Config      config.Config
	SDK         sdk.SDK
	AVDHome     string
	TrackerAddr string
	ConfigPath  string
}

type pendingDelete struct {
	name string
	gen  uint64
}

// State is the complete session state. It is a value: Apply returns a new one
// and never mutates its input.
type State struct {
	Epoch         uint64
	Env           Env
	Entries       []avd.Entry
	Running       running
	ErrorText     string
	TrackerStatus string

	pendingDelete pendingDelete
	nextDeleteGen uint64
}

// Initial builds the state for a fresh controller from the startup environment
// load and AVD scan. Errors become the session notice and are logged.
func Initial(env Env, envErr error, entries []avd.Entry, scanErr error) (State, []Effect) {
	s := State{Env: env}
	var effects []Effect

	if envErr != nil {
		msg := normalizeNotice(envErr.Error())
		s.ErrorText = msg
		if msg != "" {
			effects = append(effects, Effect{Kind: EffectLog, Epoch: s.Epoch, Message: msg})
		}
	}
	if scanErr != nil {
		var logEffects []Effect
		s, logEffects = setNotice(s, "scan AVDs: "+scanErr.Error())
		effects = append(effects, logEffects...)
	} else {
		s.Entries = sortedEntries(entries)
	}
	return s, effects
}

func sortedEntries(entries []avd.Entry) []avd.Entry {
	out := append([]avd.Entry(nil), entries...)
	sort.SliceStable(out, func(i, j int) bool {
		return out[i].Name < out[j].Name
	})
	return out
}

func entryByName(entries []avd.Entry, name string) (avd.Entry, bool) {
	for _, entry := range entries {
		if entry.Name == name {
			return entry, true
		}
	}
	return avd.Entry{}, false
}
