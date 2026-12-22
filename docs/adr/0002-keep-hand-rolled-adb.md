# Keep the hand-rolled adb module

DroidDock talks to adb and to emulators through its own `internal/adb` module. It speaks two protocols itself: the adb server protocol, for `host:track-devices` and `host:devices`, and the emulator console, for an AVD's name and for shutting an emulator down. It runs the adb program only to start the adb server. We considered replacing the module with a Go adb library and kept it, because none covers what DroidDock needs.

`adb emu avd name` and `adb emu kill` are not adb server services. The adb program connects to the emulator's console port itself and authenticates with `~/.emulator_console_auth_token`. So a library that speaks the server protocol would still leave both behind the adb program. DroidDock speaks the console directly instead. Its tests run against a real emulator, because a fake console would only repeat what the code already assumes; the reply parser is tested on sessions recorded from one.

## Considered Options

- **github.com/kotaira/goadb/v2** (v2.0.2, a fork of zach-klippenstein/goadb). Rejected:
  - Its device watcher cannot be stopped: `Shutdown` is unimplemented. Every Refresh now would leak a goroutine and a socket.
  - It reports state changes instead of full device lists.
  - It gives up on any error other than a connection reset.
  - It refuses to start without an executable adb, even when only the socket is used.
  - It takes no `context` and logs to the global logger.
- **github.com/electricbubble/gadb** (v0.1.0). Rejected:
  - It has no device tracking, so Running would need polling.
  - It has no `start-server` and takes no `context`.
- **github.com/codeskyblue/go-adbkit** for the emulator console (an untagged commit from December 2026). Rejected:
  - Its console client is a handler inside the library's own adb bridge. The reply goes into an unexported buffer, so nothing outside the package can read it.
  - It exists only in an untagged commit, and using it would pull in the whole module for about 150 lines.
- **The emulator's gRPC interface** (port 8554). Rejected: it needs gRPC, protobuf and the emulator's `.proto` files for two commands.
