# Keep the hand-rolled adb module

DroidDock talks to adb through its own `internal/adb` module. It reads the device list from a `host:track-devices` socket it speaks itself, and runs the adb program for everything else. We considered replacing it with a Go adb library and kept it, because none covers what DroidDock needs.

`adb emu avd name` and `adb emu kill` are not adb server services. The adb program connects to the emulator's console port itself and authenticates with `~/.emulator_console_auth_token`. So a library that speaks the server protocol would still leave both behind the adb program. The only hand-rolled protocol code left is the track-devices framing, and it is tested against a fake server.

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
