package main

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework AppKit
#import <AppKit/AppKit.h>

static void makeAccessoryApp(void) {
	[[NSApplication sharedApplication] setActivationPolicy:NSApplicationActivationPolicyAccessory];
}
*/
import "C"

import "github.com/go-gl/glfw/v3.4/glfw"

// keepOutOfAppSwitcher makes DroidDock an accessory app: a menu bar item with
// no Dock icon and no place in Cmd-Tab, whether it runs from its bundle or as
// a plain binary.
//
// Once the app has launched, GLFW makes it a regular app, which overrides
// LSUIElement in the bundle's Info.plist, unless GLFW's COCOA_MENUBAR init
// hint is off. With the hint off, a plain binary keeps the prohibited policy
// it starts with, under which macOS does not let an app create windows or
// become active, and Fyne creates a hidden window for the tray. So the
// accessory policy, which LSUIElement gives the bundle, is set here as well.
// The hint only counts before GLFW starts, so call this on the main thread
// before Fyne creates the app.
func keepOutOfAppSwitcher() {
	glfw.InitHint(glfw.CocoaMenubar, glfw.False)
	C.makeAccessoryApp()
}
