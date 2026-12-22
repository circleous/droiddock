package adb

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The tests in this file drive a real emulator, because a fake console would
// only repeat what the code already assumes about the protocol. Start an
// emulator, for example
//
//	emulator -avd Pixel_4 -no-window -no-audio -read-only -no-snapshot-save
//
// and set DROIDDOCK_TEST_EMULATOR to its serial and DROIDDOCK_TEST_AVD to its
// AVD name. The adb server address defaults to 127.0.0.1:5037; set
// DROIDDOCK_TEST_ADB_ADDR to change it. TestEmulatorStop shuts the emulator
// down, so it also needs DROIDDOCK_TEST_STOP=1.

type liveEmulator struct {
	serial, avd, addr, tokenPath string
}

func requireEmulator(t *testing.T) liveEmulator {
	t.Helper()
	serial, avd := os.Getenv("DROIDDOCK_TEST_EMULATOR"), os.Getenv("DROIDDOCK_TEST_AVD")
	if serial == "" || avd == "" {
		t.Skip("set DROIDDOCK_TEST_EMULATOR and DROIDDOCK_TEST_AVD to test against a running emulator")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	addr := os.Getenv("DROIDDOCK_TEST_ADB_ADDR")
	if addr == "" {
		addr = "127.0.0.1:5037"
	}
	return liveEmulator{serial: serial, avd: avd, addr: addr, tokenPath: filepath.Join(home, ".emulator_console_auth_token")}
}

func TestEmulatorAvdName(t *testing.T) {
	e := requireEmulator(t)
	name, err := Bridge{TokenPath: e.tokenPath}.AvdName(context.Background(), e.serial)
	if err != nil || name != e.avd {
		t.Fatalf("AvdName = %q, %v; want %q", name, err, e.avd)
	}
}

func TestEmulatorAvdNameWithoutAToken(t *testing.T) {
	e := requireEmulator(t)
	name, err := Bridge{}.AvdName(context.Background(), e.serial)
	if err != nil || name != e.avd {
		t.Fatalf("AvdName without authenticating = %q, %v; want %q", name, err, e.avd)
	}
}

func TestEmulatorRejectsAWrongToken(t *testing.T) {
	e := requireEmulator(t)
	wrong := filepath.Join(t.TempDir(), "token")
	if err := os.WriteFile(wrong, []byte("not-the-token\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	_, err := Bridge{TokenPath: wrong}.AvdName(context.Background(), e.serial)
	var refused *consoleError
	if !errors.As(err, &refused) || !strings.Contains(refused.message, "authentication token does not match") {
		t.Fatalf("error = %v, want the console to refuse the token", err)
	}
}

func TestEmulatorListDevices(t *testing.T) {
	e := requireEmulator(t)
	devices, err := listDevices(context.Background(), e.addr)
	if err != nil || !listed(devices, e.serial) {
		t.Fatalf("listDevices = %+v, %v; want %s listed", devices, err, e.serial)
	}
}

func TestEmulatorStop(t *testing.T) {
	e := requireEmulator(t)
	if os.Getenv("DROIDDOCK_TEST_STOP") != "1" {
		t.Skip("set DROIDDOCK_TEST_STOP=1 to let this test shut the emulator down")
	}

	if err := (Bridge{Addr: e.addr, TokenPath: e.tokenPath}).Stop(context.Background(), e.serial); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	devices, err := listDevices(context.Background(), e.addr)
	if err != nil || listed(devices, e.serial) {
		t.Fatalf("after Stop the server lists %+v, %v", devices, err)
	}
}
