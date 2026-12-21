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

func TestStreamTrackDevices(t *testing.T) {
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
		streamErr <- StreamTrackDevices(ctx, listener.Addr().String(), func(d []Device) {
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
			t.Fatalf("StreamTrackDevices() error = %v, want context.Canceled", err)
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
