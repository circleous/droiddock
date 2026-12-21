package adb

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"reflect"
	"testing"
	"time"
)

func TestParseDevices(t *testing.T) {
	payload := "emulator-5554\tdevice\nemulator-5556\toffline\r\n\nmalformed\nserial-only\n"
	got := ParseDevices(payload)
	want := []Device{
		{Serial: "emulator-5554", State: "device"},
		{Serial: "emulator-5556", State: "offline"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ParseDevices() = %+v, want %+v", got, want)
	}

	if got := ParseDevices(""); got != nil {
		t.Fatalf("ParseDevices(empty) = %+v, want nil", got)
	}
}

func TestResolveAddr(t *testing.T) {
	lookup := func(values map[string]string) func(string) string {
		return func(key string) string {
			return values[key]
		}
	}

	tests := []struct {
		name    string
		address string
		port    int
		env     map[string]string
		want    string
	}{
		{
			name:    "config wins",
			address: "192.168.1.2",
			port:    1234,
			env: map[string]string{
				"ANDROID_ADB_SERVER_ADDRESS": "10.0.0.1",
				"ANDROID_ADB_SERVER_PORT":    "9999",
			},
			want: net.JoinHostPort("192.168.1.2", "1234"),
		},
		{
			name: "env fallback",
			env: map[string]string{
				"ANDROID_ADB_SERVER_ADDRESS": "10.0.0.1",
				"ANDROID_ADB_SERVER_PORT":    "9999",
			},
			want: net.JoinHostPort("10.0.0.1", "9999"),
		},
		{
			name: "defaults",
			env:  map[string]string{},
			want: net.JoinHostPort("127.0.0.1", "5037"),
		},
		{
			name: "non-numeric port ignored",
			env: map[string]string{
				"ANDROID_ADB_SERVER_PORT": "abc",
			},
			want: net.JoinHostPort("127.0.0.1", "5037"),
		},
		{
			name: "out of range port falls back to env",
			port: 70000,
			env: map[string]string{
				"ANDROID_ADB_SERVER_PORT": "6100",
			},
			want: net.JoinHostPort("127.0.0.1", "6100"),
		},
		{
			name:    "ipv6",
			address: "::1",
			env:     map[string]string{},
			want:    net.JoinHostPort("::1", "5037"),
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := ResolveAddr(test.address, test.port, lookup(test.env))
			if got != test.want {
				t.Fatalf("ResolveAddr() = %q, want %q", got, test.want)
			}
		})
	}
}

func TestStreamTrackDevicesFrames(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()

	requestCh := make(chan string, 1)
	serverErr := make(chan error, 1)
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			serverErr <- err
			return
		}
		defer conn.Close()

		request := make([]byte, len("0012host:track-devices"))
		if _, err := io.ReadFull(conn, request); err != nil {
			serverErr <- err
			return
		}
		requestCh <- string(request)

		if _, err := io.WriteString(conn, "OKAY"); err != nil {
			serverErr <- err
			return
		}

		frames := []string{
			"emulator-5554\tdevice\n",
			"",
			"emulator-5554\tdevice\nemulator-5556\toffline\n",
		}
		for _, payload := range frames {
			if _, err := fmt.Fprintf(conn, "%04x%s", len(payload), payload); err != nil {
				serverErr <- err
				return
			}
		}

		_, _ = io.Copy(io.Discard, conn)
		serverErr <- nil
	}()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	devices := make(chan []Device, 8)
	streamErr := make(chan error, 1)
	go func() {
		streamErr <- streamTrackDevices(ctx, listener.Addr().String(), func(d []Device) {
			devices <- d
		})
	}()

	select {
	case got := <-requestCh:
		if got != "0012host:track-devices" {
			t.Fatalf("request = %q, want %q", got, "0012host:track-devices")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for request")
	}

	want := [][]Device{
		{{Serial: "emulator-5554", State: "device"}},
		nil,
		{
			{Serial: "emulator-5554", State: "device"},
			{Serial: "emulator-5556", State: "offline"},
		},
	}
	for i, expected := range want {
		select {
		case got := <-devices:
			if !reflect.DeepEqual(got, expected) {
				t.Fatalf("frame %d = %+v, want %+v", i, got, expected)
			}
		case <-time.After(2 * time.Second):
			t.Fatalf("timed out waiting for frame %d", i)
		}
	}

	cancel()
	select {
	case err := <-streamErr:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("streamTrackDevices() error = %v, want context.Canceled", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for stream to stop")
	}

	select {
	case err := <-serverErr:
		if err != nil {
			t.Fatalf("fake server error = %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for fake server to stop")
	}
}

// serveTrack answers every track-devices connection on listener with OKAY and
// frames. It then closes the connection if hangUp is set, or holds it open
// until the client leaves.
func serveTrack(listener net.Listener, frames []string, hangUp bool) {
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go func() {
				defer conn.Close()
				request := make([]byte, len("0012host:track-devices"))
				if _, err := io.ReadFull(conn, request); err != nil {
					return
				}
				_, _ = io.WriteString(conn, "OKAY")
				for _, payload := range frames {
					_, _ = fmt.Fprintf(conn, "%04x%s", len(payload), payload)
				}
				if !hangUp {
					_, _ = io.Copy(io.Discard, conn)
				}
			}()
		}
	}()
}

func listenAt(t *testing.T, addr string) net.Listener {
	t.Helper()
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	return listener
}

// deadAddr returns a local address with nothing listening.
func deadAddr(t *testing.T) string {
	t.Helper()
	listener := listenAt(t, "127.0.0.1:0")
	addr := listener.Addr().String()
	_ = listener.Close()
	return addr
}

type trackRecord struct {
	devices     chan []Device
	connections chan Connection
}

func newTrackRecord() trackRecord {
	return trackRecord{devices: make(chan []Device, 16), connections: make(chan Connection, 16)}
}

func (r trackRecord) reports() Reports {
	return Reports{
		Devices:    func(d []Device) { r.devices <- d },
		Connection: func(c Connection) { r.connections <- c },
	}
}

func (r trackRecord) nextConnection(t *testing.T) Connection {
	t.Helper()
	select {
	case c := <-r.connections:
		return c
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for a connection report")
		return 0
	}
}

func (r trackRecord) drainConnections() []Connection {
	var out []Connection
	for {
		select {
		case c := <-r.connections:
			out = append(out, c)
		default:
			return out
		}
	}
}

func TestTrackReportsDevicesAndConnectedOnce(t *testing.T) {
	listener := listenAt(t, "127.0.0.1:0")
	serveTrack(listener, []string{"emulator-5554\tdevice\n", "emulator-5554\tdevice\nemulator-5556\tdevice\n"}, false)

	ctx, cancel := context.WithCancel(context.Background())
	record := newTrackRecord()
	done := make(chan struct{})
	go func() {
		defer close(done)
		tracker{addr: listener.Addr().String(), hasADB: true, ensureServer: func(context.Context) error { return nil }, sleep: sleepContext}.run(ctx, record.reports())
	}()

	for i, want := range []int{1, 2} {
		select {
		case got := <-record.devices:
			if len(got) != want {
				t.Fatalf("frame %d = %+v", i, got)
			}
		case <-time.After(2 * time.Second):
			t.Fatalf("timed out waiting for frame %d", i)
		}
	}
	cancel()
	<-done
	if got := record.drainConnections(); !reflect.DeepEqual(got, []Connection{Connected}) {
		t.Fatalf("connection reports = %v, want one Connected", got)
	}
}

// countedSleep records each retry delay and cancels the Tracker after limit
// retries.
func countedSleep(cancel context.CancelFunc, limit int, delays *[]time.Duration) sleepFunc {
	return func(ctx context.Context, d time.Duration) error {
		*delays = append(*delays, d)
		if len(*delays) >= limit {
			cancel()
			return ctx.Err()
		}
		return nil
	}
}

func TestTrackReportsUnreachableOnceAfterTwoFailures(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	record := newTrackRecord()
	var delays []time.Duration
	starts := 0

	tracker{
		addr:         deadAddr(t),
		hasADB:       true,
		ensureServer: func(context.Context) error { starts++; return nil },
		sleep:        countedSleep(cancel, 6, &delays),
	}.run(ctx, record.reports())

	if got := record.drainConnections(); !reflect.DeepEqual(got, []Connection{Unreachable}) {
		t.Fatalf("connection reports = %v, want Unreachable once", got)
	}
	if starts != 6 {
		t.Fatalf("server starts = %d, want one per failure (6)", starts)
	}
	want := []time.Duration{500 * time.Millisecond, time.Second, 2 * time.Second, 4 * time.Second, 5 * time.Second, 5 * time.Second}
	if !reflect.DeepEqual(delays, want) {
		t.Fatalf("retry delays = %v, want %v", delays, want)
	}
}

func TestTrackReportsADBMissingWithoutStartingServer(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	record := newTrackRecord()
	var delays []time.Duration

	tracker{
		addr:         deadAddr(t),
		hasADB:       false,
		ensureServer: func(context.Context) error { t.Fatal("started a server without adb"); return nil },
		sleep:        countedSleep(cancel, 3, &delays),
	}.run(ctx, record.reports())

	if got := record.drainConnections(); !reflect.DeepEqual(got, []Connection{ADBMissing}) {
		t.Fatalf("connection reports = %v, want ADBMissing once", got)
	}
}

func TestTrackRecoversWhenServerReturns(t *testing.T) {
	first := listenAt(t, "127.0.0.1:0")
	addr := first.Addr().String()
	serveTrack(first, []string{"emulator-5554\tdevice\n"}, true)

	ctx, cancel := context.WithCancel(context.Background())
	record := newTrackRecord()
	retries := 0
	sleep := func(ctx context.Context, d time.Duration) error {
		retries++
		switch retries {
		case 1:
			_ = first.Close()
		case 2:
			serveTrack(listenAt(t, addr), []string{"emulator-5554\tdevice\n"}, false)
		}
		return ctx.Err()
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		tracker{addr: addr, hasADB: true, ensureServer: func(context.Context) error { return nil }, sleep: sleep}.run(ctx, record.reports())
	}()

	var got []Connection
	for range 3 {
		got = append(got, record.nextConnection(t))
	}
	cancel()
	<-done
	want := []Connection{Connected, Unreachable, Connected}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("connection reports = %v, want %v", got, want)
	}
}
