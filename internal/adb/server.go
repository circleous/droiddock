package adb

import (
	"context"
	"fmt"
	"io"
	"io/fs"
	"net"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// In the adb server protocol, a client sends a service request as four hex
// digits of length followed by the service name. The server answers OKAY, or
// FAIL followed by a length-prefixed message. Device lists then arrive as
// length-prefixed frames.

const (
	dialTimeout        = 2 * time.Second
	startServerTimeout = 10 * time.Second
)

// openService connects to the adb server at addr and requests service. The
// connection closes when ctx ends or when the caller calls release.
func openService(ctx context.Context, addr, service string) (conn net.Conn, release func(), err error) {
	dialer := net.Dialer{Timeout: dialTimeout}
	conn, err = dialer.DialContext(ctx, "tcp", addr)
	if err != nil {
		return nil, nil, err
	}
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	release = func() {
		stop()
		_ = conn.Close()
	}

	if _, err := fmt.Fprintf(conn, "%04x%s", len(service), service); err != nil {
		release()
		return nil, nil, ctxErr(ctx, err)
	}
	var status [4]byte
	if _, err := io.ReadFull(conn, status[:]); err != nil {
		release()
		return nil, nil, ctxErr(ctx, err)
	}
	if string(status[:]) != "OKAY" {
		message := "unknown error"
		if text, err := readFrame(conn); err == nil {
			message = strings.TrimSpace(text)
		}
		release()
		return nil, nil, fmt.Errorf("adb server rejected %s: %s", service, message)
	}
	return conn, release, nil
}

// readFrame reads one payload that starts with its length in four hex digits.
func readFrame(r io.Reader) (string, error) {
	var lengthBuf [4]byte
	if _, err := io.ReadFull(r, lengthBuf[:]); err != nil {
		return "", err
	}
	length, err := strconv.ParseUint(string(lengthBuf[:]), 16, 32)
	if err != nil {
		return "", fmt.Errorf("invalid adb frame length %q: %w", lengthBuf[:], err)
	}
	payload := make([]byte, length)
	if _, err := io.ReadFull(r, payload); err != nil {
		return "", err
	}
	return string(payload), nil
}

// listDevices returns the device list that the adb server at addr reports for
// one host:devices request.
func listDevices(ctx context.Context, addr string) ([]Device, error) {
	conn, release, err := openService(ctx, addr, "host:devices")
	if err != nil {
		return nil, err
	}
	defer release()
	payload, err := readFrame(conn)
	if err != nil {
		return nil, ctxErr(ctx, err)
	}
	return ParseDevices(payload), nil
}

// startServer starts the adb server with the adb program at adbPath. This is
// the only thing DroidDock runs the adb program for.
func startServer(ctx context.Context, adbPath string) error {
	if !isRegularFile(adbPath) {
		return &missingError{path: adbPath}
	}
	ctx, cancel := context.WithTimeout(ctx, startServerTimeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, adbPath, "start-server").CombinedOutput()
	if text := strings.TrimSpace(string(out)); err != nil && text != "" {
		return fmt.Errorf("%s: %w", text, err)
	}
	return err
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

func isRegularFile(path string) bool {
	if path == "" {
		return false
	}
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}
