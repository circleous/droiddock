package adb

import (
	"context"
	"net"
	"strconv"
	"strings"
	"time"
)

const trackRequest = "host:track-devices"

const (
	trackRetryMin = 500 * time.Millisecond
	trackRetryMax = 5 * time.Second
	// trackFailuresBeforeUnreachable is how many connection failures in a row
	// pass before the server is reported unreachable. One dropped connection
	// that reconnects at once must not show a Notice.
	trackFailuresBeforeUnreachable = 2
)

// Connection is the state of the Tracker's link to the adb server.
type Connection int

const (
	// Connected means the server answers and device lists are live.
	Connected Connection = iota + 1
	// Unreachable means the server stopped answering and starting it did not
	// help.
	Unreachable
	// ADBMissing means the server does not answer and there is no adb program
	// to start it with.
	ADBMissing
)

// Reports receives what the Tracker observes. Both are called from the
// Tracker's goroutine.
type Reports struct {
	Devices    func([]Device)   // every device list the server sends
	Connection func(Connection) // only when the state changes
}

// Device is one entry from the adb device list.
type Device struct {
	Serial string
	State  string
}

// ResolveAddr builds the adb server address. The config values come first,
// then the adb environment variables, then 127.0.0.1:5037.
func ResolveAddr(address string, port int, lookup func(string) string) string {
	host := strings.TrimSpace(address)
	if host == "" {
		host = strings.TrimSpace(lookup("ANDROID_ADB_SERVER_ADDRESS"))
	}
	if host == "" {
		host = "127.0.0.1"
	}

	effectivePort := port
	if effectivePort <= 0 || effectivePort > 65535 {
		effectivePort = 5037
		if v := strings.TrimSpace(lookup("ANDROID_ADB_SERVER_PORT")); v != "" {
			if n, err := strconv.Atoi(v); err == nil && n > 0 && n <= 65535 {
				effectivePort = n
			}
		}
	}

	return net.JoinHostPort(host, strconv.Itoa(effectivePort))
}

// ParseDevices parses a device-list payload, which has one line of serial and
// state per device. It skips a line with fewer than two fields.
func ParseDevices(payload string) []Device {
	var devices []Device
	for _, line := range strings.Split(payload, "\n") {
		fields := strings.Fields(strings.TrimSpace(line))
		if len(fields) < 2 {
			continue
		}
		devices = append(devices, Device{Serial: fields[0], State: fields[1]})
	}
	return devices
}

// Track follows the adb device list at addr until ctx ends. After a failed
// connection it starts the server with the adb program at adbPath, if that
// exists, and reconnects after a delay that doubles up to trackRetryMax.
func Track(ctx context.Context, adbPath, addr string, reports Reports) {
	tracker{
		addr:         addr,
		hasADB:       isRegularFile(adbPath),
		ensureServer: func(ctx context.Context) error { return startServer(ctx, adbPath) },
		sleep:        sleepContext,
	}.run(ctx, reports)
}

type tracker struct {
	addr         string
	hasADB       bool
	ensureServer func(context.Context) error
	sleep        sleepFunc
}

func (t tracker) run(ctx context.Context, reports Reports) {
	var state Connection
	report := func(next Connection) {
		if next != state {
			state = next
			reports.Connection(next)
		}
	}
	delay := trackRetryMin
	failures := 0

	for {
		_ = streamTrackDevices(ctx, t.addr, func(devices []Device) {
			failures = 0
			delay = trackRetryMin
			report(Connected)
			reports.Devices(devices)
		})
		if ctx.Err() != nil {
			return
		}

		failures++
		if t.hasADB {
			_ = t.ensureServer(ctx)
		}
		if failures >= trackFailuresBeforeUnreachable {
			if t.hasADB {
				report(Unreachable)
			} else {
				report(ADBMissing)
			}
		}

		if err := t.sleep(ctx, delay); err != nil {
			return
		}
		delay = min(delay*2, trackRetryMax)
	}
}

// streamTrackDevices subscribes to the adb device list. It calls onDevices for
// every frame that the server sends, with nil for an empty frame. It returns
// when ctx is cancelled or the connection fails.
func streamTrackDevices(ctx context.Context, addr string, onDevices func([]Device)) error {
	conn, release, err := openService(ctx, addr, trackRequest)
	if err != nil {
		return err
	}
	defer release()
	for {
		payload, err := readFrame(conn)
		if err != nil {
			return ctxErr(ctx, err)
		}
		onDevices(ParseDevices(payload))
	}
}
