package adb

import (
	"bufio"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// These sessions were recorded with nc from Android emulator 36.5.11.0, with
// the home directory replaced by /home/me. Each one holds only the console's
// side, because the console does not echo what the client sends.
const (
	recordedGreeting = "Android Console: Authentication required\r\n" +
		"Android Console: type 'auth <auth_token>' to authenticate\r\n" +
		"Android Console: you can find your <auth_token> in \r\n" +
		"'/home/me/.emulator_console_auth_token'\r\n" +
		"OK\r\n"

	// Sent: avd name, auth <token>, avd name, avd nme, quit.
	recordedNameSession = recordedGreeting +
		"Pixel_4\r\nOK\r\n" +
		"Android Console: type 'help' for a list of commands\r\nOK\r\n" +
		"Pixel_4\r\nOK\r\n" +
		"allows you to control (e.g. start/stop) the execution of the virtual device\r\n" +
		"\r\n" +
		"available sub-commands:\r\n" +
		"    stop             stop the virtual device\r\n" +
		"    name             query virtual device name\r\n" +
		"\r\n" +
		"KO:  bad sub-command\r\n"

	// Sent: auth not-the-token, kill.
	recordedRefusedSession = recordedGreeting +
		"KO: authentication token does not match /home/me/.emulator_console_auth_token\r\n" +
		"KO: unknown command, try 'help'\r\n"

	// Sent: auth <token>, kill. The emulator then exits.
	recordedKillSession = recordedGreeting +
		"Android Console: type 'help' for a list of commands\r\nOK\r\n" +
		"OK: killing emulator, bye bye\r\nOK\r\n"
)

type wantReply struct {
	lines []string
	ko    string // the KO message, "" for a reply that ended with OK
}

func readReplies(t *testing.T, session string, want ...wantReply) {
	t.Helper()
	reader := bufio.NewReader(strings.NewReader(session))
	for i, w := range want {
		lines, err := readReply(reader)
		var ko *consoleError
		switch {
		case w.ko == "" && err != nil:
			t.Fatalf("reply %d: error %v, want OK", i, err)
		case w.ko != "" && (!errors.As(err, &ko) || ko.message != w.ko):
			t.Fatalf("reply %d: error %v, want KO %q", i, err, w.ko)
		}
		if w.lines != nil && !reflect.DeepEqual(lines, w.lines) {
			t.Fatalf("reply %d: lines %q, want %q", i, lines, w.lines)
		}
	}
	if _, err := readReply(reader); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("after the session: %v, want io.ErrUnexpectedEOF", err)
	}
}

func TestReadReplyNameSession(t *testing.T) {
	readReplies(t, recordedNameSession,
		wantReply{},
		wantReply{lines: []string{"Pixel_4"}},
		wantReply{lines: []string{"Android Console: type 'help' for a list of commands"}},
		wantReply{lines: []string{"Pixel_4"}},
		wantReply{ko: "bad sub-command"},
	)
}

func TestReadReplyRefusedSession(t *testing.T) {
	readReplies(t, recordedRefusedSession,
		wantReply{},
		wantReply{ko: "authentication token does not match /home/me/.emulator_console_auth_token"},
		wantReply{ko: "unknown command, try 'help'"},
	)
}

func TestReadReplyKillSession(t *testing.T) {
	readReplies(t, recordedKillSession,
		wantReply{},
		wantReply{},
		wantReply{lines: []string{"OK: killing emulator, bye bye"}},
	)
}

func TestReadReplyConnectionClosedMidReply(t *testing.T) {
	reader := bufio.NewReader(strings.NewReader("Android Console: Authentication required\r\n"))
	if _, err := readReply(reader); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("error = %v, want io.ErrUnexpectedEOF", err)
	}
}

func TestConsoleAddr(t *testing.T) {
	if addr, err := consoleAddr("emulator-5554"); err != nil || addr != "127.0.0.1:5554" {
		t.Fatalf("consoleAddr(emulator-5554) = %q, %v", addr, err)
	}
	for _, serial := range []string{"R58M12345", "emulator-", "emulator-abc", "emulator-0", "emulator-70000", "192.168.1.2:5555"} {
		if _, err := consoleAddr(serial); !errors.Is(err, errNotEmulator) {
			t.Errorf("consoleAddr(%q) error = %v, want errNotEmulator", serial, err)
		}
	}
}

func TestReadToken(t *testing.T) {
	dir := t.TempDir()
	write := func(name, contents string) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}

	cases := map[string]string{
		"":                               "",
		filepath.Join(dir, "missing"):    "",
		write("empty", ""):               "",
		write("token", "abc123/XYZ\n"):   "abc123/XYZ",
		write("spaced", "  abc123 \r\n"): "abc123",
	}
	for path, want := range cases {
		if got, err := readToken(path); err != nil || got != want {
			t.Errorf("readToken(%q) = %q, %v; want %q", path, got, err, want)
		}
	}

	if _, err := readToken(dir); err == nil {
		t.Error("readToken on a directory must fail, not send no token")
	}
}
