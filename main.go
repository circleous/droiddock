package main

import (
	_ "embed"
	"errors"
	"fmt"
	"os"
	"runtime"

	"fyne.io/fyne/v2"
	fyneapp "fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/theme"

	"github.com/circleous/droiddock/internal/controller"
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

	ctrl := controller.New(a)
	if desktopApp != nil {
		desktopApp.SetSystemTrayMenu(ctrl.Menu())
	}

	go ctrl.Run()
	a.Run()
}
