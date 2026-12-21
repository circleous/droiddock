package main

import (
	_ "embed"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"

	"fyne.io/fyne/v2"
	fyneapp "fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/theme"

	"github.com/circleous/droiddock/internal/config"
	"github.com/circleous/droiddock/internal/controller"
	"github.com/circleous/droiddock/internal/environment"
	"github.com/circleous/droiddock/internal/singleinstance"
)

const appID = "io.github.circleous.droiddock"

//go:embed Icon.png
var iconPNG []byte

//go:embed IconTemplate.svg
var iconTemplateSVG []byte

func trayIcon(goos string) fyne.Resource {
	if goos == "darwin" {
		return theme.NewThemedResource(fyne.NewStaticResource("IconTemplate.svg", iconTemplateSVG))
	}
	return fyne.NewStaticResource("Icon.png", iconPNG)
}

// processInputs gathers the facts about this process that the Environment is
// resolved from. A directory the OS cannot name becomes "", which the
// Environment reports as a Notice.
func processInputs() environment.Inputs {
	in := environment.Inputs{Lookup: os.Getenv}
	if dir, err := os.UserConfigDir(); err == nil {
		in.ConfigPath = config.PathIn(dir)
	}
	if home, err := os.UserHomeDir(); err == nil {
		in.Home = home
	}
	return in
}

// logPath is where Notices are appended, or "" when the OS names no cache
// directory.
func logPath() string {
	dir, err := os.UserCacheDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "droiddock", "droiddock.log")
}

func main() {
	lock, err := singleinstance.Acquire()
	switch {
	case errors.Is(err, singleinstance.ErrAlreadyRunning):
		fmt.Fprintln(os.Stderr, "droiddock: already running")
		return
	case err != nil:
		fmt.Fprintln(os.Stderr, "droiddock: single-instance lock unavailable:", err)
	default:
		defer lock.Release()
	}

	a := fyneapp.NewWithID(appID)
	desktopApp, _ := a.(desktop.App)
	if desktopApp != nil {
		desktopApp.SetSystemTrayIcon(trayIcon(runtime.GOOS))
	}

	ctrl := controller.New(a, processInputs(), logPath())
	if desktopApp != nil {
		desktopApp.SetSystemTrayMenu(ctrl.Menu())
	}

	go ctrl.Run()
	a.Run()
}
