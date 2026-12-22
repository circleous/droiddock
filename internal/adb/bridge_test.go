package adb

import (
	"context"
	"errors"
	"io"
	"io/fs"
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

// stopBridge returns a Bridge whose kill answers with killErr and whose
// device list comes from lists in turn, repeating the last one. It counts
// device-list polls.
func stopBridge(clock *fakeClock, killErr error, polls *int, lists ...func() ([]Device, error)) Bridge {
	return Bridge{
		kill: func(context.Context, string) error { return killErr },
		devices: func(context.Context) ([]Device, error) {
			i := min(*polls, len(lists)-1)
			*polls++
			return lists[i]()
		},
		now:   clock.Now,
		sleep: clock.Sleep,
	}
}

func devices(serials ...string) func() ([]Device, error) {
	return func() ([]Device, error) {
		var out []Device
		for _, serial := range serials {
			out = append(out, Device{Serial: serial, State: "device"})
		}
		return out, nil
	}
}

func TestStopPollsUntilTheSerialIsGone(t *testing.T) {
	clock := &fakeClock{}
	polls := 0
	b := stopBridge(clock, nil, &polls,
		devices("emulator-5554", "emulator-5556"),
		devices("emulator-5554"),
		devices("emulator-5556"),
	)

	if err := b.Stop(context.Background(), "emulator-5554"); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	if polls != 3 {
		t.Fatalf("device list polls = %d, want 3", polls)
	}
	if got := clock.now.Sub(time.Time{}); got != 2*stopPollInterval+stopGracePeriod {
		t.Fatalf("elapsed = %v, want two polls and the grace period", got)
	}
}

func TestStopGivesUpAfterTheDeadline(t *testing.T) {
	clock := &fakeClock{}
	polls := 0
	b := stopBridge(clock, nil, &polls, devices("emulator-5554"))

	err := b.Stop(context.Background(), "emulator-5554")
	if err == nil || err.Error() != "emulator did not shut down" {
		t.Fatalf("error = %v, want emulator did not shut down", err)
	}
	if clock.now.Sub(time.Time{}) < stopDeadline {
		t.Fatalf("stopped polling too early at %v", clock.now)
	}
}

func TestStopReportsAnUnreachableServer(t *testing.T) {
	clock := &fakeClock{}
	polls := 0
	b := stopBridge(clock, nil, &polls, func() ([]Device, error) {
		return nil, errors.New("connection refused")
	})

	err := b.Stop(context.Background(), "emulator-5554")
	if err == nil || !strings.HasPrefix(err.Error(), "adb server unreachable") {
		t.Fatalf("error = %v, want adb server unreachable", err)
	}
}

func TestStopFailsAtOnceWhenTheConsoleRefuses(t *testing.T) {
	clock := &fakeClock{}
	polls := 0
	refused := &consoleError{message: "authentication token does not match ~/.emulator_console_auth_token"}
	b := stopBridge(clock, refused, &polls, devices("emulator-5554"))

	err := b.Stop(context.Background(), "emulator-5554")
	if !errors.Is(err, refused) {
		t.Fatalf("error = %v, want the console's refusal", err)
	}
	if polls != 0 {
		t.Fatalf("polled the device list %d times after a refusal", polls)
	}
}

func TestStopRefusesSerialsThatAreNotEmulators(t *testing.T) {
	polls := 0
	b := stopBridge(&fakeClock{}, nil, &polls, devices("R58M12345"))
	b.kill = nil

	err := b.Stop(context.Background(), "R58M12345")
	if !errors.Is(err, errNotEmulator) || polls != 0 {
		t.Fatalf("error = %v after %d polls, want errNotEmulator without polling", err, polls)
	}
}

func TestStopLetsTheDeviceListDecideWhenTheConsoleDoesNotAnswer(t *testing.T) {
	for _, killErr := range []error{errors.New("connection refused"), io.ErrUnexpectedEOF} {
		t.Run("gone/"+killErr.Error(), func(t *testing.T) {
			clock := &fakeClock{}
			polls := 0
			b := stopBridge(clock, killErr, &polls, devices())
			if err := b.Stop(context.Background(), "emulator-5554"); err != nil {
				t.Fatalf("Stop: %v, want success once the serial is gone", err)
			}
		})
		t.Run("still listed/"+killErr.Error(), func(t *testing.T) {
			clock := &fakeClock{}
			polls := 0
			b := stopBridge(clock, killErr, &polls, devices("emulator-5554"))
			err := b.Stop(context.Background(), "emulator-5554")
			if err == nil || !errors.Is(err, killErr) || !strings.HasPrefix(err.Error(), "emulator did not shut down") {
				t.Fatalf("error = %v, want a shutdown timeout naming the console error", err)
			}
		})
	}
}

func TestStopStopsWhenTheContextEnds(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	polls := 0
	b := stopBridge(&fakeClock{}, nil, &polls, devices("emulator-5554"))
	b.kill = func(context.Context, string) error {
		cancel()
		return context.Canceled
	}
	if err := b.Stop(ctx, "emulator-5554"); !errors.Is(err, context.Canceled) || polls != 0 {
		t.Fatalf("error = %v after %d polls, want context.Canceled at once", err, polls)
	}
}

func TestStartServerWithoutTheADBProgram(t *testing.T) {
	err := startServer(context.Background(), "/definitely/not/adb")
	if err == nil || err.Error() != "adb not found at /definitely/not/adb" {
		t.Fatalf("error = %v", err)
	}
	if !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("missing adb should match fs.ErrNotExist: %v", err)
	}
}
