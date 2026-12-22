# Keep the hand-rolled adb module

DroidDock talks to adb and to emulators through its own `internal/adb` module. It speaks two protocols itself: the adb server protocol, for `host:track-devices` and `host:devices`, and the emulator console, for an AVD's name and for shutting an emulator down. It runs the adb program only to start the adb server. We considered replacing the module with a Go adb library and kept it, because none covers what DroidDock needs.

`adb emu avd name` and `adb emu kill` are not adb server services. The adb program connects to the emulator's console port itself and authenticates with `~/.emulator_console_auth_token`. So a library that speaks the server protocol would still need the adb program for both commands. DroidDock speaks the console protocol itself instead. The console tests run against a real emulator, because a fake console would only repeat what the code already assumes. The tests for the reply parser use sessions recorded from a real emulator.

## Considered options

- **github.com/kotaira/goadb/v2** v2.0.2, a fork of zach-klippenstein/goadb, was rejected:
  - Its device watcher cannot be stopped, because `Shutdown` is not implemented. So every Refresh now would leak a goroutine and a socket.
  - It reports state changes instead of full device lists.
  - It gives up on any error other than a connection reset.
  - It refuses to start without an executable adb, even when only the socket is used.
  - It takes no `context` and logs to the global logger.
- **github.com/electricbubble/gadb** v0.1.0 was rejected:
  - It has no device tracking, so Running would need polling.
  - It has no `start-server` and takes no `context`.
- **github.com/codeskyblue/go-adbkit**, at an untagged commit from December 2026, was rejected for the emulator console:
  - Its console client is a handler inside the library's own adb bridge. The reply goes into an unexported buffer, so nothing outside the package can read it.
  - It exists only in an untagged commit. Using it would add the whole module as a dependency to replace about 150 lines.
- **The emulator's gRPC interface** on port 8554 was rejected, because it needs gRPC, protobuf and the emulator's `.proto` files for two commands.
