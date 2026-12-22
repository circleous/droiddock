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
	EventConnection
	EventDeleteTimerFired
	EventRescanTick
)

// Event is one tagged input to Apply. Apply drops an event that arrives too
// late to apply. The function stale holds the rule for each kind.
type Event struct {
	Kind  EventKind
	Epoch uint64 // DevicesChanged, Connection

	Cmd        menu.Command   // Command
	Arg        string         // Command
	Effect     Effect         // Done
	Outcome    Outcome        // Done
	Devices    []adb.Device   // DevicesChanged
	Connection adb.Connection // Connection
	Name       string         // DeleteTimerFired
	Gen        uint64         // DeleteTimerFired
}

// Done reports that effect has run, with its outcome. The adapter attaches
// only the outcome; Apply decides what it means from the effect itself.
func Done(effect Effect, outcome Outcome) Event {
	return Event{Kind: EventDone, Effect: effect, Outcome: outcome}
}
