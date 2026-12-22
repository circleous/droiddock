package session

import (
	"strings"

	"github.com/circleous/droiddock/internal/adb"
)

// running tracks which adb serials are live, which of them have been resolved
// to an AVD name, and which lookups are in flight.
type running struct {
	states    map[string]string // each live serial's last adb state
	names     map[string]string // each live serial's AVD name
	resolving map[string]bool   // live serials with a name lookup in flight
}

func (r running) applyDevices(devices []adb.Device) (running, []string) {
	next := running{
		states:    make(map[string]string, len(devices)),
		names:     make(map[string]string),
		resolving: make(map[string]bool),
	}
	for _, device := range devices {
		next.states[device.Serial] = device.State
	}

	for serial, name := range r.names {
		if _, ok := next.states[serial]; ok {
			next.names[serial] = name
		}
	}
	for serial := range r.resolving {
		if _, ok := next.states[serial]; ok {
			next.resolving[serial] = true
		}
	}

	lookups := make([]string, 0)
	for _, device := range devices {
		if !strings.HasPrefix(device.Serial, "emulator-") {
			continue
		}
		if device.State != "device" {
			continue
		}
		if _, ok := next.names[device.Serial]; ok {
			continue
		}
		if next.resolving[device.Serial] {
			continue
		}
		next.resolving[device.Serial] = true
		lookups = append(lookups, device.Serial)
	}
	sortStrings(lookups)
	return next, lookups
}

func (r running) applyLookup(serial, name string, err error) running {
	if _, live := r.states[serial]; !live {
		return r
	}

	next := r.clone()
	delete(next.resolving, serial)
	if err != nil || name == "" {
		return next
	}
	if next.states[serial] != "device" {
		return next
	}
	if _, mapped := next.names[serial]; mapped {
		return next
	}
	next.names[serial] = name
	return next
}

func (r running) serialFor(name string) string {
	serial := ""
	for candidate, mapped := range r.names {
		if mapped != name {
			continue
		}
		if serial == "" || candidate < serial {
			serial = candidate
		}
	}
	return serial
}

// hasUnmappedEmulator reports whether any live emulator-* serial has no AVD
// name yet. Apply refuses to confirm a delete while this is true, because that
// emulator could be running the AVD that is being deleted.
func (r running) hasUnmappedEmulator() bool {
	for serial := range r.states {
		if !strings.HasPrefix(serial, "emulator-") {
			continue
		}
		if _, mapped := r.names[serial]; !mapped {
			return true
		}
	}
	return false
}

func (r running) withoutResolving() running {
	if len(r.resolving) == 0 {
		return r
	}
	next := r.clone()
	next.resolving = map[string]bool{}
	return next
}

func (r running) clone() running {
	next := running{
		states:    make(map[string]string, len(r.states)),
		names:     make(map[string]string, len(r.names)),
		resolving: make(map[string]bool, len(r.resolving)),
	}
	for serial, state := range r.states {
		next.states[serial] = state
	}
	for serial, name := range r.names {
		next.names[serial] = name
	}
	for serial, active := range r.resolving {
		next.resolving[serial] = active
	}
	return next
}

func sortStrings(values []string) {
	for i := 1; i < len(values); i++ {
		for j := i; j > 0 && values[j] < values[j-1]; j-- {
			values[j], values[j-1] = values[j-1], values[j]
		}
	}
}
