package adb

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"os"
	"strconv"
	"strings"
	"time"
)

// The emulator console is a line-based text protocol. Every emulator serves it
// on its console port, on loopback only. The console starts with a greeting.
// Every reply, the greeting included, ends with a line that is exactly "OK" or
// a line that starts with "KO". `adb emu` is a client of this console and not
// an adb server service, so DroidDock speaks the console protocol itself.

const consoleTimeout = 3 * time.Second

var errNotEmulator = errors.New("not an emulator serial")

// consoleError is a reply that ended with KO, which means that the console
// refused the command.
type consoleError struct {
	message string
}

func (e *consoleError) Error() string {
	return "emulator console: " + e.message
}

// consoleAddr returns the console address of the emulator with serial. An
// emulator's adb serial names its console port. For example, emulator-5554
// serves its console on 127.0.0.1:5554.
func consoleAddr(serial string) (string, error) {
	port, ok := strings.CutPrefix(serial, "emulator-")
	n, err := strconv.ParseUint(port, 10, 16)
	if !ok || err != nil || n == 0 {
		return "", fmt.Errorf("%s: %w", serial, errNotEmulator)
	}
	return net.JoinHostPort("127.0.0.1", port), nil
}

// readToken reads the console auth token at path. A missing or empty file
// gives "", and console then sends no auth command. A user turns console
// authentication off by emptying the file.
func readToken(path string) (string, error) {
	if path == "" {
		return "", nil
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(data)), nil
}

// console runs one command on the emulator console at addr and returns the
// lines of its reply. It authenticates first when token is not empty. The
// console answers some commands, such as avd name, without authentication,
// but it refuses kill. So DroidDock always sends the token it has, as
// `adb emu` does.
func console(ctx context.Context, addr, token, command string) ([]string, error) {
	ctx, cancel := context.WithTimeout(ctx, consoleTimeout)
	defer cancel()

	var dialer net.Dialer
	conn, err := dialer.DialContext(ctx, "tcp", addr)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()

	reader := bufio.NewReader(conn)
	if _, err := readReply(reader); err != nil {
		return nil, ctxErr(ctx, err)
	}
	if token != "" {
		if _, err := io.WriteString(conn, "auth "+token+"\n"); err != nil {
			return nil, ctxErr(ctx, err)
		}
		if _, err := readReply(reader); err != nil {
			return nil, ctxErr(ctx, err)
		}
	}
	if _, err := io.WriteString(conn, command+"\n"); err != nil {
		return nil, ctxErr(ctx, err)
	}
	lines, err := readReply(reader)
	return lines, ctxErr(ctx, err)
}

// readReply reads one console reply and returns its lines before the line
// that ends it. A line that is exactly OK ends a success. A line that starts
// with KO ends a failure, which readReply returns as a *consoleError. Other
// lines that start with OK belong to the reply. For example, kill answers
// "OK: killing emulator, bye bye" and then OK. A connection that closes
// before the end of the reply gives io.ErrUnexpectedEOF.
func readReply(reader *bufio.Reader) ([]string, error) {
	var lines []string
	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			if errors.Is(err, io.EOF) {
				err = io.ErrUnexpectedEOF
			}
			return lines, err
		}
		line = strings.TrimRight(line, "\r\n")
		switch {
		case line == "OK":
			return lines, nil
		case strings.HasPrefix(line, "KO"):
			message := strings.TrimSpace(strings.TrimPrefix(line[len("KO"):], ":"))
			return lines, &consoleError{message: message}
		}
		lines = append(lines, line)
	}
}

// ctxErr reports ctx's error in place of err when ctx has ended, because a
// context that ends closes the connection and the read then fails with a
// less useful error.
func ctxErr(ctx context.Context, err error) error {
	if err != nil && ctx.Err() != nil {
		return ctx.Err()
	}
	return err
}
