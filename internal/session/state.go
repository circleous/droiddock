package session

import (
	"sort"

	"github.com/circleous/droiddock/internal/avd"
	"github.com/circleous/droiddock/internal/environment"
)

type pendingDelete struct {
	name string
	gen  uint64
}

// State is the complete session state. It is a value type. Apply returns a
// new State and never changes its input. The zero State is a Session before
// its first Environment load.
type State struct {
	Epoch         uint64
	Env           environment.Env
	Entries       []avd.Entry
	Running       running
	ErrorText     string
	TrackerStatus string
	StartAtLogin  bool

	pendingDelete pendingDelete
	nextDeleteGen uint64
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
