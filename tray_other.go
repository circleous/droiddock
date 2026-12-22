//go:build !darwin

package main

// keepOutOfAppSwitcher has nothing to do outside macOS: GLFW changes the
// activation policy only there.
func keepOutOfAppSwitcher() {}
