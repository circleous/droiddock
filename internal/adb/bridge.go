package adb

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"strings"
	"time"
)

const (
	ensureServerTimeout = 10 * time.Second
	avdNameTimeout      = 3 * time.Second

	stopKillTimeout  = 15 * time.Second
	stopProbeTimeout = 2 * time.Second
	stopDeadline     = 10 * time.Second
	stopPollInterval = 300 * time.Millisecond
	stopGracePeriod  = 500 * time.Millisecond
)

type commandRunner func(ctx context.Context, adbPath string, args ...string) (string, error)
type sleepFunc func(ctx context.Context, d time.Duration) error

// Bridge is the semantic adb interface: it owns command conventions,
// timeouts, and shutdown polling so callers deal in operations, not commands.
type Bridge struct {
	ADBPath string

	run   commandRunner
	now   func() time.Time
	sleep sleepFunc
}

type missingError struct {
	path string
}

func (e *missingError) Error() string {
	return "adb not found at " + e.path
}

func (e *missingError) Is(target error) bool {
	return target == fs.ErrNotExist
}

// ensureServer makes sure the adb server is running.
func (b Bridge) ensureServer(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, ensureServerTimeout)
	defer cancel()
	_, err := b.command(ctx, "start-server")
	return err
}

// AvdName asks the emulator behind serial for its AVD name and normalises the
// reply, ignoring the "OK" trailer line.
func (b Bridge) AvdName(ctx context.Context, serial string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, avdNameTimeout)
	defer cancel()
	out, err := b.command(ctx, "-s", serial, "emu", "avd", "name")
	if err != nil {
		return "", err
	}
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if line != "" && line != "OK" {
			return line, nil
		}
	}
	return "", fmt.Errorf("no AVD name reported for %s", serial)
}

// Stop asks the emulator behind serial to shut down and waits until adb no
// longer reports it. A get-state error means the emulator is gone only when
// the adb server still answers; an unreachable server is a distinct error.
func (b Bridge) Stop(ctx context.Context, serial string) error {
	killCtx, cancel := context.WithTimeout(ctx, stopKillTimeout)
	_, killErr := b.command(killCtx, "-s", serial, "emu", "kill")
	cancel()
	if killErr != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if !isDeviceMissing(killErr) {
			return killErr
		}
		if _, err := b.deviceList(ctx); err != nil {
			return err
		}
		return b.grace(ctx)
	}

	deadline := b.clock().Add(stopDeadline)
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		if b.clock().After(deadline) {
			return errors.New("emulator did not shut down")
		}

		_, stateErr := b.state(ctx, serial)
		if stateErr != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			out, err := b.deviceList(ctx)
			if err != nil {
				return err
			}
			if !serialListed(out, serial) {
				return b.grace(ctx)
			}
		}

		if err := b.nap(ctx, stopPollInterval); err != nil {
			return err
		}
	}
}

func (b Bridge) state(ctx context.Context, serial string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, stopProbeTimeout)
	defer cancel()
	return b.command(ctx, "-s", serial, "get-state")
}

func (b Bridge) deviceList(ctx context.Context) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, stopProbeTimeout)
	defer cancel()
	out, err := b.command(ctx, "devices")
	if err != nil {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		return "", fmt.Errorf("adb server unreachable: %w", err)
	}
	return out, nil
}

func (b Bridge) grace(ctx context.Context) error {
	return b.nap(ctx, stopGracePeriod)
}

func (b Bridge) command(ctx context.Context, args ...string) (string, error) {
	run := b.run
	if run == nil {
		run = runCommand
	}
	return run(ctx, b.ADBPath, args...)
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

func runCommand(ctx context.Context, adbPath string, args ...string) (string, error) {
	if !isRegularFile(adbPath) {
		return "", &missingError{path: adbPath}
	}
	cmd := exec.CommandContext(ctx, adbPath, args...)
	out, err := cmd.CombinedOutput()
	text := strings.TrimSpace(string(out))
	if err != nil {
		if text != "" {
			return text, fmt.Errorf("%s: %w", text, err)
		}
		return text, err
	}
	return text, nil
}

func isRegularFile(path string) bool {
	if path == "" {
		return false
	}
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

func isDeviceMissing(err error) bool {
	msg := strings.ToLower(err.Error())
	hasDevice := strings.Contains(msg, "device") || strings.Contains(msg, "emulator")
	if !hasDevice {
		return false
	}
	return strings.Contains(msg, "not found") ||
		strings.Contains(msg, "no devices") ||
		strings.Contains(msg, "no emulators")
}

func serialListed(devicesOutput, serial string) bool {
	for _, line := range strings.Split(devicesOutput, "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 2 && fields[0] == serial {
			return true
		}
	}
	return false
}
