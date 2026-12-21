package adb

import (
	"context"
	"errors"
	"io/fs"
	"reflect"
	"strings"
	"testing"
	"time"
)

type fakeClock struct {
	now time.Time
}

func (c *fakeClock) Now() time.Time {
	return c.now
}

func (c *fakeClock) Sleep(ctx context.Context, d time.Duration) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	c.now = c.now.Add(d)
	return nil
}

type call struct {
	args []string
}

func recordingRunner(calls *[]call, respond func(args []string) (string, error)) commandRunner {
	return func(ctx context.Context, adbPath string, args ...string) (string, error) {
		*calls = append(*calls, call{args: append([]string(nil), args...)})
		return respond(args)
	}
}

func TestBridgeEnsureServer(t *testing.T) {
	var calls []call
	b := Bridge{
		ADBPath: "adb",
		run: recordingRunner(&calls, func(args []string) (string, error) {
			if deadline, ok := context.Background().Deadline(); ok && deadline.IsZero() {
				t.Fatal("unexpected deadline")
			}
			return "", nil
		}),
	}
	if err := b.EnsureServer(context.Background()); err != nil {
		t.Fatalf("EnsureServer: %v", err)
	}
	want := []call{{args: []string{"start-server"}}}
	if !reflect.DeepEqual(calls, want) {
		t.Fatalf("calls = %#v, want %#v", calls, want)
	}
}

func TestBridgeEnsureServerMissingBinary(t *testing.T) {
	b := Bridge{ADBPath: "/definitely/not/adb"}
	err := b.EnsureServer(context.Background())
	if err == nil {
		t.Fatal("expected missing adb error")
	}
	if err.Error() != "adb not found at /definitely/not/adb" {
		t.Fatalf("error = %q", err)
	}
	if !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("missing error should match fs.ErrNotExist: %v", err)
	}
}

func TestBridgeAvdNameNormalises(t *testing.T) {
	var calls []call
	b := Bridge{
		ADBPath: "adb",
		run: recordingRunner(&calls, func(args []string) (string, error) {
			return "\nOK\r\nPixel_4 \nOK\n", nil
		}),
	}
	name, err := b.AvdName(context.Background(), "emulator-5554")
	if err != nil {
		t.Fatalf("AvdName: %v", err)
	}
	if name != "Pixel_4" {
		t.Fatalf("name = %q, want Pixel_4", name)
	}
	want := []call{{args: []string{"-s", "emulator-5554", "emu", "avd", "name"}}}
	if !reflect.DeepEqual(calls, want) {
		t.Fatalf("calls = %#v, want %#v", calls, want)
	}
}

func TestBridgeAvdNameNoName(t *testing.T) {
	b := Bridge{
		ADBPath: "adb",
		run: func(context.Context, string, ...string) (string, error) {
			return "OK\n\n", nil
		},
	}
	_, err := b.AvdName(context.Background(), "emulator-5554")
	if err == nil || err.Error() != "no AVD name reported for emulator-5554" {
		t.Fatalf("error = %v", err)
	}
}

func TestBridgeStopPollsUntilSerialAbsent(t *testing.T) {
	clock := &fakeClock{now: time.Time{}}
	var calls []call
	statePolls := 0
	b := Bridge{
		ADBPath: "adb",
		now:     clock.Now,
		sleep:   clock.Sleep,
		run: recordingRunner(&calls, func(args []string) (string, error) {
			switch {
			case len(args) == 4 && args[2] == "emu" && args[3] == "kill":
				return "", nil
			case len(args) == 3 && args[2] == "get-state":
				statePolls++
				if statePolls == 1 {
					return "device", nil
				}
				return "", errors.New("error: device 'emulator-5554' not found")
			case len(args) == 1 && args[0] == "devices":
				return "List of devices attached\nemulator-5556\tdevice\n", nil
			default:
				t.Fatalf("unexpected command %v", args)
				return "", nil
			}
		}),
	}

	if err := b.Stop(context.Background(), "emulator-5554"); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	if statePolls != 2 {
		t.Fatalf("statePolls = %d, want 2", statePolls)
	}
	if got := clock.now.Sub(time.Time{}); got != 800*time.Millisecond {
		t.Fatalf("elapsed = %v, want 300ms poll + 300ms poll + 500ms grace", got)
	}
	wantCalls := []call{
		{args: []string{"-s", "emulator-5554", "emu", "kill"}},
		{args: []string{"-s", "emulator-5554", "get-state"}},
		{args: []string{"-s", "emulator-5554", "get-state"}},
		{args: []string{"devices"}},
	}
	if !reflect.DeepEqual(calls, wantCalls) {
		t.Fatalf("calls = %#v, want %#v", calls, wantCalls)
	}
}

func TestBridgeStopTimeout(t *testing.T) {
	clock := &fakeClock{now: time.Time{}}
	b := Bridge{
		ADBPath: "adb",
		now:     clock.Now,
		sleep:   clock.Sleep,
		run: func(_ context.Context, _ string, args ...string) (string, error) {
			if len(args) == 3 && args[2] == "get-state" {
				return "device", nil
			}
			return "", nil
		},
	}
	err := b.Stop(context.Background(), "emulator-5554")
	if err == nil || err.Error() != "emulator did not shut down" {
		t.Fatalf("error = %v, want emulator did not shut down", err)
	}
	if clock.now.Before(time.Time{}.Add(stopDeadline)) {
		t.Fatalf("stopped polling too early at %v", clock.now)
	}
}

func TestBridgeStopServerUnreachable(t *testing.T) {
	clock := &fakeClock{now: time.Time{}}
	b := Bridge{
		ADBPath: "adb",
		now:     clock.Now,
		sleep:   clock.Sleep,
		run: func(_ context.Context, _ string, args ...string) (string, error) {
			switch {
			case len(args) == 4 && args[2] == "emu":
				return "", nil
			case len(args) == 3 && args[2] == "get-state":
				return "", errors.New("error: device 'emulator-5554' not found")
			case len(args) == 1 && args[0] == "devices":
				return "", errors.New("cannot connect to daemon at tcp:5037")
			default:
				return "", nil
			}
		},
	}
	err := b.Stop(context.Background(), "emulator-5554")
	if err == nil {
		t.Fatal("expected server unreachable error")
	}
	if !strings.Contains(err.Error(), "adb server unreachable") {
		t.Fatalf("error = %q, want server unreachable", err)
	}
	if strings.Contains(err.Error(), "emulator did not shut down") {
		t.Fatalf("server unreachable must be distinct from shutdown timeout: %q", err)
	}
}

func TestBridgeStopSerialStillListedKeepsPolling(t *testing.T) {
	clock := &fakeClock{now: time.Time{}}
	b := Bridge{
		ADBPath: "adb",
		now:     clock.Now,
		sleep:   clock.Sleep,
		run: func(_ context.Context, _ string, args ...string) (string, error) {
			switch {
			case len(args) == 4 && args[2] == "emu":
				return "", nil
			case len(args) == 3 && args[2] == "get-state":
				return "", errors.New("error: device offline")
			case len(args) == 1 && args[0] == "devices":
				return "List of devices attached\nemulator-5554\toffline\n", nil
			default:
				return "", nil
			}
		},
	}
	err := b.Stop(context.Background(), "emulator-5554")
	if err == nil || err.Error() != "emulator did not shut down" {
		t.Fatalf("error = %v, want emulator did not shut down", err)
	}
}

func TestBridgeStopKillDeviceMissing(t *testing.T) {
	clock := &fakeClock{now: time.Time{}}
	var calls []call
	b := Bridge{
		ADBPath: "adb",
		now:     clock.Now,
		sleep:   clock.Sleep,
		run: recordingRunner(&calls, func(args []string) (string, error) {
			switch {
			case len(args) == 4 && args[2] == "emu":
				return "", errors.New("error: device 'emulator-5554' not found")
			case len(args) == 1 && args[0] == "devices":
				return "List of devices attached\n", nil
			default:
				t.Fatalf("unexpected command %v", args)
				return "", nil
			}
		}),
	}
	if err := b.Stop(context.Background(), "emulator-5554"); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	if len(calls) != 2 || calls[1].args[0] != "devices" {
		t.Fatalf("calls = %#v, want kill then devices probe", calls)
	}
	if got := clock.now.Sub(time.Time{}); got != stopGracePeriod {
		t.Fatalf("elapsed = %v, want %v grace", got, stopGracePeriod)
	}
}

func TestBridgeStopKillDeviceMissingServerDown(t *testing.T) {
	clock := &fakeClock{now: time.Time{}}
	b := Bridge{
		ADBPath: "adb",
		now:     clock.Now,
		sleep:   clock.Sleep,
		run: func(_ context.Context, _ string, args ...string) (string, error) {
			if len(args) == 4 && args[2] == "emu" {
				return "", errors.New("error: device 'emulator-5554' not found")
			}
			return "", errors.New("cannot connect to daemon")
		},
	}
	err := b.Stop(context.Background(), "emulator-5554")
	if err == nil || !strings.Contains(err.Error(), "adb server unreachable") {
		t.Fatalf("error = %v, want server unreachable", err)
	}
}

func TestBridgeStopKillOtherErrorReturnsImmediately(t *testing.T) {
	var calls []call
	b := Bridge{
		ADBPath: "adb",
		run: recordingRunner(&calls, func(args []string) (string, error) {
			return "", errors.New("protocol fault")
		}),
	}
	err := b.Stop(context.Background(), "emulator-5554")
	if err == nil || err.Error() != "protocol fault" {
		t.Fatalf("error = %v, want protocol fault", err)
	}
	if len(calls) != 1 {
		t.Fatalf("calls = %#v, want only emu kill", calls)
	}
}

func TestBridgeMethodsOwnTimeouts(t *testing.T) {
	checkDeadline := func(want time.Duration) commandRunner {
		return func(ctx context.Context, _ string, _ ...string) (string, error) {
			deadline, ok := ctx.Deadline()
			if !ok {
				t.Fatal("command context has no deadline")
			}
			if remaining := time.Until(deadline); remaining > want || remaining < want-500*time.Millisecond {
				t.Fatalf("deadline remaining = %v, want about %v", remaining, want)
			}
			return "", nil
		}
	}
	Bridge{ADBPath: "adb", run: checkDeadline(ensureServerTimeout)}.EnsureServer(context.Background())
	Bridge{ADBPath: "adb", run: checkDeadline(avdNameTimeout)}.AvdName(context.Background(), "emulator-5554")
}

func TestSerialListed(t *testing.T) {
	out := "List of devices attached\n* daemon not running; starting now at tcp:5037\nemulator-5554\tdevice\n"
	if !serialListed(out, "emulator-5554") {
		t.Fatal("expected emulator-5554 listed")
	}
	if serialListed(out, "emulator-5556") {
		t.Fatal("unexpected emulator-5556 listed")
	}
}
