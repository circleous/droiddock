package session

import (
	"github.com/circleous/droiddock/internal/avd"
	"github.com/circleous/droiddock/internal/environment"
)

// Variant is how an AVD is launched.
type Variant string

const (
	VariantBoot     Variant = ""
	VariantColdBoot Variant = "cold-boot"
	VariantNoAudio  Variant = "no-audio"
)

// StopPurpose says why an emulator is being stopped, which decides what its
// completion leads to.
type StopPurpose int

const (
	StopShutdown StopPurpose = iota
	// StopForDelete is the first half of a confirmed delete. Once the emulator
	// has stopped, Apply emits DeleteFiles for the AVD in Effect.Entry.
	StopForDelete
)

// EffectKind identifies work the controller adapter must perform.
type EffectKind int

const (
	EffectLoadEnv EffectKind = iota
	EffectStartTracker
	EffectLookupAvdName
	EffectLaunchEmulator
	EffectStopEmulator
	EffectDeleteFiles
	EffectScanAVDs
	EffectOpenEditor
	EffectCopyText
	EffectArmDeleteTimer
	EffectLog
	EffectReadStartAtLogin
	EffectSetStartAtLogin
)

// Effect is one tagged side effect emitted by Apply. It carries every input its
// I/O needs, copied from the Session when it was emitted, so running it never
// reads State. Run-once effects are reported back with Done.
type Effect struct {
	Kind  EffectKind
	Epoch uint64

	ADBPath      string      // StartTracker
	EmulatorPath string      // LaunchEmulator
	AVDHome      string      // ScanAVDs
	ConfigPath   string      // OpenEditor
	Addr         string      // StartTracker, StopEmulator
	TokenPath    string      // LookupAvdName, StopEmulator
	Serial       string      // LookupAvdName, StopEmulator
	Name         string      // LaunchEmulator, ArmDeleteTimer
	Variant      Variant     // LaunchEmulator
	ExtraFlags   []string    // LaunchEmulator
	Purpose      StopPurpose // StopEmulator
	Entry        avd.Entry   // DeleteFiles, StopEmulator for a delete
	Text         string      // CopyText
	Gen          uint64      // ArmDeleteTimer
	Message      string      // Log
	StartAtLogin bool        // SetStartAtLogin, the setting to write
}

// Outcome is the raw result of running one Effect.
type Outcome struct {
	Err     error
	Name    string          // LookupAvdName
	Entries []avd.Entry     // ScanAVDs
	Env     environment.Env // LoadEnv
	On      bool            // ReadStartAtLogin
}
