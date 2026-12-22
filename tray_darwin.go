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

// keepOutOfAppSwitcher makes DroidDock an accessory app, which has a menu bar
// item but no Dock icon and no place in Cmd-Tab. It does this for the bundle
// and for a plain binary.
//
// After launch, GLFW changes the app to a regular app unless its COCOA_MENUBAR
// init hint is off. That change overrides LSUIElement in the bundle's
// Info.plist. With the hint off, a plain binary keeps the prohibited policy
// that it starts with. Under that policy macOS does not let an app create
// windows or become active, and Fyne creates a hidden window for the tray. So
// this function also sets the accessory policy, which LSUIElement gives only
// to the bundle. GLFW reads the hint only when it starts, so call this on the
// main thread before Fyne creates the app.
func keepOutOfAppSwitcher() {
	glfw.InitHint(glfw.CocoaMenubar, glfw.False)
	C.makeAccessoryApp()
}
