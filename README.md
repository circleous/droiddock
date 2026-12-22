# DroidDock

A tray-only Android emulator (AVD) manager for macOS, Windows and Linux, built
with Go and Fyne. It replaces the everyday Android half of
[MiniSim](https://github.com/okwasniewski/MiniSim) with a small utility that
never opens a window.

## Features

- Lists AVDs directly from the AVD home (`*.ini` files), no `emulator` spawn.
- Live running state from a single `host:track-devices` socket to the adb server.
- Name lookups and shutdown through the emulator console; the adb program is
  only run to start the adb server.
- Boot, cold boot (`-no-snapshot`) and run without audio (`-no-audio`).
- Shut down a running emulator.
- Copy an AVD name or adb serial.
- Delete an AVD with a two-click confirmation; the emulator is stopped first.
- Settings menu with SDK path, config file editing, refresh and start at login.
- Dismissible error row and an append-only log file.
- The macOS menu bar icon is a template image, so it matches light and dark mode.

There is no window, and nothing polls while the app is idle. Opening the menu
costs nothing: the menu is built ahead of time and rebuilt only when its
content changes.

## Requirements

- Go 1.27.5 or newer to build.
- Android SDK with `platform-tools/adb` and `emulator/emulator`.
- macOS: Fyne uses Cocoa/OpenGL; no extra packages.
- Windows: the emulator and adb from the Android SDK.
- Linux: a tray implementation (StatusNotifier/AppIndicator) plus GTK/OpenGL
  runtime packages. Package names vary by distribution; install your distro's
  Fyne runtime dependencies.

The SDK is discovered in this order:

1. `androidSDKPath` in the config file
2. `ANDROID_HOME`
3. `ANDROID_SDK_ROOT`
4. The platform default (`~/Library/Android/sdk`, `%LOCALAPPDATA%\Android\Sdk`
   or `~/Android/Sdk`)

AVDs are read from the same locations as the Android emulator:

1. `ANDROID_AVD_HOME`
2. `$ANDROID_PREFS_ROOT/avd`
3. `$ANDROID_SDK_HOME/avd` (deprecated)
4. `~/.android/avd`

## Run

```sh
go run .
```

Or build a binary:

```sh
go build -o droiddock .
./droiddock
```

Or install it into `$(go env GOPATH)/bin`:

```sh
go install github.com/circleous/droiddock@latest
```

Only one instance can run per user. Launching a second copy detects the
existing one through a lock file and exits immediately.

The app opens no windows and has no Dock icon; click its icon in the menu bar
or system tray.

## Menu

```text
⚠ <error>                 dismisses the error
────────────
○ Pixel_4              ▸  stopped AVD
● A16_Playstore        ▸  running AVD
────────────
Settings               ▸  SDK path, Edit config file…, Refresh now, Start at login
────────────
Quit
```

Stopped AVD submenu: Boot, Cold boot, Run without audio, Copy name, Delete…
Running AVD submenu: Shutdown, Copy name, Copy serial, Delete…

Delete requires two clicks. The first click changes the item to
`Confirm delete <name>` for eight seconds; the second click stops the emulator
(if needed) and removes the `.ini` file and `.avd` directory.

## Configuration

The config file is created on first run:

| OS      | Path                                                        |
| ------- | ----------------------------------------------------------- |
| macOS   | `~/Library/Application Support/droiddock/config.toml`        |
| Linux   | `$XDG_CONFIG_HOME/droiddock/config.toml` (or `~/.config/...`) |
| Windows | `%AppData%\droiddock\config.toml`                            |

```toml
androidSDKPath = ""
launchFlags = []
adbServerAddress = ""
adbServerPort = 0
```

| Key                | Meaning                                                              |
| ------------------ | -------------------------------------------------------------------- |
| `androidSDKPath`   | Overrides SDK discovery. Leave empty to use env/defaults.            |
| `launchFlags`      | Extra flags appended to every `emulator @name ...` launch.           |
| `adbServerAddress` | adb server host. Empty uses `ANDROID_ADB_SERVER_ADDRESS`/`127.0.0.1`. |
| `adbServerPort`    | adb server port. `0` uses `ANDROID_ADB_SERVER_PORT`/`5037`.          |

Config changes are applied when you choose **Settings → Refresh now** or
restart the app. **Edit config file…** opens the file in your default editor.

## Start at login

**Settings → Start at login** adds DroidDock to the programs your OS starts
when you log in. It registers the executable that is running now, so turn it
on from the copy you mean to keep: on macOS, a `DroidDock.app` built as in
[Packaging](#packaging) and moved to `/Applications`. A `go run` build lives
in a temporary folder that Go deletes. To change the path, turn the setting
off and on again from the new copy.

| OS      | Entry                                                                 |
| ------- | --------------------------------------------------------------------- |
| macOS   | `~/Library/LaunchAgents/io.github.circleous.droiddock.plist`          |
| Linux   | `$XDG_CONFIG_HOME/autostart/io.github.circleous.droiddock.desktop`    |
| Windows | `DroidDock` value under `HKCU\Software\Microsoft\Windows\CurrentVersion\Run` |

The checkmark shows whether the entry exists. It is read again on
**Refresh now**, so it follows an entry you remove yourself. On macOS 13 and
later, switching DroidDock off under **System Settings → General → Login
Items** leaves the file in place, so the checkmark stays on.

## Packaging

### macOS

```sh
fyne package -os darwin
```

DroidDock makes itself a menu bar app when it starts. Adding `LSUIElement` to
the generated `DroidDock.app` tells macOS so before launch. Sign the bundle
again after the change:

```sh
/usr/libexec/PlistBuddy -c "Add :LSUIElement bool true" DroidDock.app/Contents/Info.plist
codesign --force --deep -s - DroidDock.app
open DroidDock.app
```

### Windows

Build without a console window:

```sh
go build -ldflags -H=windowsgui -o droiddock.exe .
```

Fyne packaging also works: `fyne package -os windows`.

### Linux

```sh
go build -o droiddock .
# or
fyne package -os linux
```

Make sure a tray host is running (GNOME needs an AppIndicator extension).

## Development

```sh
gofmt -w .
go vet ./...
go test -race ./...
```

The non-GUI packages cross-compile for other operating systems:

```sh
GOOS=windows go build ./internal/...
GOOS=linux go build ./internal/...
```

The Fyne entry point itself needs cgo and must be built on each target OS.

The emulator console tests in `internal/adb` drive a real emulator and skip
without one. Start an emulator and name it:

```sh
emulator -avd Pixel_4 -no-window -no-audio -read-only -no-snapshot-save &
DROIDDOCK_TEST_EMULATOR=emulator-5554 DROIDDOCK_TEST_AVD=Pixel_4 \
  go test -run Emulator ./internal/adb/
```

Add `DROIDDOCK_TEST_STOP=1` to also test shutting it down; that stops the
emulator.

Runtime errors are appended to `droiddock.log` under the user cache directory
(`~/Library/Caches/droiddock/droiddock.log` on macOS).

## License

MIT. See [LICENSE](LICENSE).
