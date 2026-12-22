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

	"github.com/circleous/droiddock/internal/autostart"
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

// processInputs gathers the facts about this process that the environment
// module resolves the Environment from. A directory that the OS cannot name
// becomes "", which the Environment reports as a Notice.
func processInputs(home string) environment.Inputs {
	in := environment.Inputs{Lookup: os.Getenv, Home: home}
	if dir, err := os.UserConfigDir(); err == nil {
		in.ConfigPath = config.PathIn(dir)
	}
	return in
}

// loginItem is this program's entry in the OS list of programs started at
// login. It names the running executable with symlinks resolved, so the entry
// does not break when a link to it moves. When the executable is unknown, Exe
// is "", and turning the setting on reports an error.
func loginItem(home string) autostart.Login {
	login := autostart.Login{ID: appID, Name: "DroidDock", Home: home, Lookup: os.Getenv}
	if exe, err := os.Executable(); err == nil {
		if resolved, err := filepath.EvalSymlinks(exe); err == nil {
			login.Exe = resolved
		}
	}
	return login
}

// logPath returns the file that DroidDock appends Notices to, or "" when the
// OS names no cache directory.
func logPath() string {
	dir, err := os.UserCacheDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "droiddock", "droiddock.log")
}

func main() {
	keepOutOfAppSwitcher()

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

	home, _ := os.UserHomeDir()
	ctrl := controller.New(a, processInputs(home), logPath(), loginItem(home))
	if desktopApp != nil {
		desktopApp.SetSystemTrayMenu(ctrl.Menu())
	}

	go ctrl.Run()
	a.Run()
}
