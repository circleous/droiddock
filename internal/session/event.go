package session

import (
	"github.com/circleous/droiddock/internal/adb"
	"github.com/circleous/droiddock/internal/menu"
)

// EventKind identifies an input to Apply.
type EventKind int

const (
	EventCommand EventKind = iota
	EventDone
	EventDevicesChanged
	EventTrackerStatus
	EventDeleteTimerFired
	EventRescanTick
)

// Event is one tagged input to Apply. Every kind except Command carries the
// epoch it belongs to. Done takes the epoch from its Effect.
type Event struct {
	Kind  EventKind
	Epoch uint64

	Cmd     menu.Command // Command
	Arg     string       // Command
	Effect  Effect       // Done
	Outcome Outcome      // Done
	Devices []adb.Device // DevicesChanged
	Message string       // TrackerStatus
	Name    string       // DeleteTimerFired
	Gen     uint64       // DeleteTimerFired
}

// Done reports that effect has run, with its outcome. The adapter attaches
// only the outcome; Apply decides what it means from the effect itself.
func Done(effect Effect, outcome Outcome) Event {
	return Event{Kind: EventDone, Epoch: effect.Epoch, Effect: effect, Outcome: outcome}
}
