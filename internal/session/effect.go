package session

import (
	"errors"

	"github.com/circleous/droiddock/internal/avd"
)

// ErrConfigPathUnavailable is returned by the adapter when no config path
// could be resolved.
var ErrConfigPathUnavailable = errors.New("config path unavailable")

// Variant is how an AVD is launched.
type Variant string

const (
	VariantBoot     Variant = ""
	VariantColdBoot Variant = "cold-boot"
	VariantNoAudio  Variant = "no-audio"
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
)

// Effect is one tagged side effect emitted by Apply. The adapter executes it
// off the event loop and reports asynchronous results back as Events.
type Effect struct {
	Kind  EffectKind
	Epoch uint64

	Addr       string
	Serial     string
	Name       string
	Variant    Variant
	ExtraFlags []string
	Entry      avd.Entry
	Path       string
	Text       string
	Gen        uint64
	Message    string
	Op         Op
	Arg        string
}
