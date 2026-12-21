package session

import (
	"github.com/circleous/droiddock/internal/adb"
	"github.com/circleous/droiddock/internal/avd"
	"github.com/circleous/droiddock/internal/menu"
)

// EventKind identifies an input to Apply.
type EventKind int

const (
	EventCommand EventKind = iota
	EventEnvLoaded
	EventDevicesChanged
	EventTrackerStatus
	EventAvdNameResolved
	EventOpDone
	EventScanned
	EventEmulatorExited
	EventDeleteTimerFired
	EventRescanTick
)

// Op identifies the operation an OpDone completion belongs to.
type Op string

const (
	OpStart      Op = "start"
	OpShutdown   Op = "shutdown"
	OpDeleteStop Op = "delete-stop"
	OpDelete     Op = "delete"
	OpEdit       Op = "edit-config"
	OpCopy       Op = "copy"
)

// Event is one tagged input to Apply. Command and RescanTick are the only
// kinds that do not have to match State.Epoch.
type Event struct {
	Kind  EventKind
	Epoch uint64

	Cmd     menu.Command
	Arg     string
	Env     Env
	Err     error
	Op      Op
	Devices []adb.Device
	Message string
	Serial  string
	Name    string
	Entries []avd.Entry
	Gen     uint64
}
