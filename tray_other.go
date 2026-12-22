//go:build !darwin

package main

// keepOutOfAppSwitcher does nothing outside macOS, because GLFW changes the
// activation policy only on macOS.
func keepOutOfAppSwitcher() {}
