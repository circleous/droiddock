// Package autostart adds a program to, or removes it from, the list of
// programs the OS starts when the user logs in. No OS starts a tray program
// at boot, before a user logs in, so login is the earliest start there is.
package autostart

import "errors"

var errNoExe = errors.New("executable path unknown")

// Login is one program's entry in the OS list of programs started at login.
type Login struct {
	ID     string              // reverse-DNS app ID, which names the entry file on macOS and Linux
	Name   string              // shown by the OS on Linux, and the entry's name on Windows
	Exe    string              // absolute path of the program to start, "" when unknown
	Home   string              // user home directory, "" when unknown; not used on Windows
	Lookup func(string) string // environment variables
}
