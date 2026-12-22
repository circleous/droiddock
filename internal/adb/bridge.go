package adb

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
)

const (
	stopProbeTimeout = 2 * time.Second
	stopDeadline     = 10 * time.Second
	stopPollInterval = 300 * time.Millisecond
	stopGracePeriod  = 500 * time.Millisecond
)

type sleepFunc func(ctx context.Context, d time.Duration) error

// Bridge asks running emulators for their AVD name and stops them. It talks
// to each emulator's console, and to the adb server to confirm that a stopped
// emulator has left the device list. It runs no program.
type Bridge struct {
	Addr      string // adb server address
	TokenPath string // emulator console auth token file, "" when unknown

	// Tests replace these. When one is nil, the Bridge uses the real console,
	// adb server, clock or sleep.
	kill    func(ctx context.Context, serial string) error
	devices func(ctx context.Context) ([]Device, error)
	now     func() time.Time
	sleep   sleepFunc
}

// AvdName asks the emulator behind serial for the name of its AVD.
func (b Bridge) AvdName(ctx context.Context, serial string) (string, error) {
	lines, err := b.console(ctx, serial, "avd name")
	if err != nil {
		return "", err
	}
	for _, line := range lines {
		if name := strings.TrimSpace(line); name != "" {
			return name, nil
		}
	}
	return "", fmt.Errorf("no AVD name reported for %s", serial)
}

// Stop asks the emulator behind serial to shut down and waits until the adb
// server no longer lists it. Stop fails at once when the console refuses
// kill. It does not fail when the console cannot be reached or closes before
// it answers, because the emulator may already be exiting. In that case the
// device list decides.
func (b Bridge) Stop(ctx context.Context, serial string) error {
	killErr := b.killEmulator(ctx, serial)
	if err := ctx.Err(); err != nil {
		return err
	}
	var refused *consoleError
	if errors.As(killErr, &refused) || errors.Is(killErr, errNotEmulator) {
		return killErr
	}

	deadline := b.clock().Add(stopDeadline)
	for {
		devices, err := b.deviceList(ctx)
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return fmt.Errorf("adb server unreachable: %w", err)
		}
		if !listed(devices, serial) {
			return b.nap(ctx, stopGracePeriod)
		}
		if b.clock().After(deadline) {
			if killErr != nil {
				return fmt.Errorf("emulator did not shut down: %w", killErr)
			}
			return errors.New("emulator did not shut down")
		}
		if err := b.nap(ctx, stopPollInterval); err != nil {
			return err
		}
	}
}

func (b Bridge) console(ctx context.Context, serial, command string) ([]string, error) {
	addr, err := consoleAddr(serial)
	if err != nil {
		return nil, err
	}
	token, err := readToken(b.TokenPath)
	if err != nil {
		return nil, fmt.Errorf("read emulator console token: %w", err)
	}
	return console(ctx, addr, token, command)
}

func (b Bridge) killEmulator(ctx context.Context, serial string) error {
	if b.kill != nil {
		return b.kill(ctx, serial)
	}
	_, err := b.console(ctx, serial, "kill")
	return err
}

func (b Bridge) deviceList(ctx context.Context) ([]Device, error) {
	if b.devices != nil {
		return b.devices(ctx)
	}
	ctx, cancel := context.WithTimeout(ctx, stopProbeTimeout)
	defer cancel()
	return listDevices(ctx, b.Addr)
}

func (b Bridge) clock() time.Time {
	if b.now != nil {
		return b.now()
	}
	return time.Now()
}

func (b Bridge) nap(ctx context.Context, d time.Duration) error {
	if b.sleep != nil {
		return b.sleep(ctx, d)
	}
	return sleepContext(ctx, d)
}

func sleepContext(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func listed(devices []Device, serial string) bool {
	for _, device := range devices {
		if device.Serial == serial {
			return true
		}
	}
	return false
}
