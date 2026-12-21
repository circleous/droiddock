package session

import (
	"errors"
	"reflect"
	"testing"

	"github.com/circleous/droiddock/internal/adb"
)

func TestRunningApplyDevicesEligibility(t *testing.T) {
	var r running
	next, lookups := r.applyDevices([]adb.Device{
		{Serial: "emulator-5556", State: "offline"},
		{Serial: "emulator-5554", State: "device"},
		{Serial: "R5CT123", State: "device"},
		{Serial: "emulator-5558", State: "device"},
	})

	want := []string{"emulator-5554", "emulator-5558"}
	if !reflect.DeepEqual(lookups, want) {
		t.Fatalf("lookups = %v, want %v", lookups, want)
	}
	if !next.resolving["emulator-5554"] || !next.resolving["emulator-5558"] {
		t.Fatalf("eligible serials should be in flight: %+v", next.resolving)
	}
	if next.resolving["emulator-5556"] {
		t.Fatalf("offline serial must not be eligible: %+v", next.resolving)
	}

	_, again := next.applyDevices([]adb.Device{
		{Serial: "emulator-5554", State: "device"},
		{Serial: "emulator-5558", State: "device"},
	})
	if len(again) != 0 {
		t.Fatalf("in-flight lookups must not be re-emitted, got %v", again)
	}
}

func TestRunningApplyDevicesDropsAbsentAndResetsRetry(t *testing.T) {
	r := running{}
	r, _ = r.applyDevices([]adb.Device{
		{Serial: "emulator-5554", State: "device"},
		{Serial: "emulator-5556", State: "device"},
	})
	r = r.applyLookup("emulator-5554", "Pixel", nil)
	r = r.applyLookup("emulator-5556", "", errors.New("lookup failed"))

	next, lookups := r.applyDevices([]adb.Device{
		{Serial: "emulator-5554", State: "device"},
		{Serial: "emulator-5556", State: "device"},
	})
	if !reflect.DeepEqual(lookups, []string{"emulator-5556"}) {
		t.Fatalf("failed lookup should be retried, got %v", lookups)
	}
	if next.serialFor("Pixel") != "emulator-5554" {
		t.Fatalf("mapped serial lost on reconcile: %+v", next.names)
	}

	gone, _ := next.applyDevices([]adb.Device{{Serial: "emulator-5556", State: "device"}})
	if gone.serialFor("Pixel") != "" {
		t.Fatalf("absent serial should be dropped: %+v", gone.names)
	}
	if _, ok := gone.states["emulator-5554"]; ok {
		t.Fatalf("absent serial state should be dropped: %+v", gone.states)
	}
	if _, ok := gone.resolving["emulator-5554"]; ok {
		t.Fatalf("absent serial lookup should be dropped: %+v", gone.resolving)
	}
}

func TestRunningApplyLookupGuards(t *testing.T) {
	base := running{}
	base, _ = base.applyDevices([]adb.Device{
		{Serial: "emulator-5554", State: "device"},
		{Serial: "emulator-5556", State: "offline"},
	})

	failed := base.applyLookup("emulator-5554", "Pixel", errors.New("no name"))
	if failed.serialFor("Pixel") != "" {
		t.Fatalf("failed lookup must not map: %+v", failed.names)
	}
	if failed.resolving["emulator-5554"] {
		t.Fatalf("failed lookup must clear in-flight state: %+v", failed.resolving)
	}
	if !failed.hasUnmappedEmulator() {
		t.Fatalf("failed lookup must leave serial live and unmapped")
	}

	offline := base.applyLookup("emulator-5556", "Pixel", nil)
	if offline.serialFor("Pixel") != "" {
		t.Fatalf("non-device serial must not be mapped: %+v", offline.names)
	}

	absent := base.applyLookup("emulator-9999", "Pixel", nil)
	if absent.serialFor("Pixel") != "" {
		t.Fatalf("absent serial must not be mapped: %+v", absent.names)
	}

	mapped := base.applyLookup("emulator-5554", "Pixel", nil)
	if mapped.serialFor("Pixel") != "emulator-5554" {
		t.Fatalf("lookup should map serial: %+v", mapped.names)
	}
	overwrite := mapped.applyLookup("emulator-5554", "Other", nil)
	if overwrite.serialFor("Pixel") != "emulator-5554" || overwrite.serialFor("Other") != "" {
		t.Fatalf("existing mapping must not be overwritten: %+v", overwrite.names)
	}
	if !base.hasUnmappedEmulator() {
		t.Fatalf("input running must not be mutated: %+v", base.names)
	}
	if !mapped.hasUnmappedEmulator() {
		t.Fatalf("offline emulator serial is still unmapped and must block delete")
	}
}

func TestRunningSerialForChoosesLowestSerial(t *testing.T) {
	r := running{
		states: map[string]string{"emulator-5556": "device", "emulator-5554": "device"},
		names:  map[string]string{"emulator-5556": "Pixel", "emulator-5554": "Pixel"},
	}
	if got := r.serialFor("Pixel"); got != "emulator-5554" {
		t.Fatalf("serialFor = %q, want emulator-5554", got)
	}
	if got := r.serialFor("Missing"); got != "" {
		t.Fatalf("serialFor missing = %q, want empty", got)
	}
}

func TestRunningHasUnmappedEmulator(t *testing.T) {
	var r running
	if r.hasUnmappedEmulator() {
		t.Fatalf("empty running has no unmapped emulator")
	}
	r.states = map[string]string{"R5CT123": "device"}
	if r.hasUnmappedEmulator() {
		t.Fatalf("physical device serial must not count")
	}
	r.states["emulator-5554"] = "offline"
	if !r.hasUnmappedEmulator() {
		t.Fatalf("unmapped emulator serial must count regardless of state")
	}
	r.names = map[string]string{"emulator-5554": "Pixel"}
	if r.hasUnmappedEmulator() {
		t.Fatalf("mapped emulator serial must not count")
	}
}

func TestRunningWithoutResolvingKeepsMappings(t *testing.T) {
	r := running{
		states:    map[string]string{"emulator-5554": "device", "emulator-5556": "device"},
		names:     map[string]string{"emulator-5554": "Pixel"},
		resolving: map[string]bool{"emulator-5556": true},
	}
	next := r.withoutResolving()
	if len(next.resolving) != 0 {
		t.Fatalf("resolving not cleared: %+v", next.resolving)
	}
	if next.serialFor("Pixel") != "emulator-5554" || next.states["emulator-5556"] != "device" {
		t.Fatalf("withoutResolving must keep live state and mappings: %+v", next)
	}
	if len(r.resolving) != 1 {
		t.Fatalf("input must not be mutated: %+v", r.resolving)
	}
}
