# DroidDock

A tray-only Android emulator (AVD) manager for macOS, Windows and Linux, built
with Go and Fyne. It replaces the everyday Android half of
[MiniSim](https://github.com/okwasniewski/MiniSim) with a small utility that
never opens a window.

## Features

- Lists AVDs directly from the AVD home (`*.ini` files), no `emulator` spawn.
- Live running state from a single `host:track-devices` socket to the adb server.
- Boot, cold boot (`-no-snapshot`) and run without audio (`-no-audio`).
- Shut down a running emulator.
- Copy an AVD name or adb serial.
- Delete an AVD with a two-click confirmation; the emulator is stopped first.
- Settings menu with SDK path, config file editing and refresh.
- Dismissible error row and an append-only log file.
- The macOS menu bar icon is a template image, so it matches light and dark mode.

There is no window, no polling loop and no shell invocation. Menu opens cost
nothing: the menu is built ahead of time and rebuilt only when its content
changes.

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

Only one instance can run per user. Launching a second copy detects the
existing one through a lock file and exits immediately.

The app opens no windows; click the tray icon. When running the raw binary on
macOS, the OS may still show a Dock icon. The packaged app sets `LSUIElement`
to hide it (see Packaging below).

## Menu

```text
⚠ <error>                 dismisses the error
────────────
○ Pixel_4              ▸  stopped AVD
● A16_Playstore        ▸  running AVD
────────────
Settings               ▸  SDK path, Edit config file…, Refresh now
────────────
Quit
```

Stopped AVD submenu: Boot, Cold boot, Run without audio, Copy name, Delete…
Running AVD submenu: Shutdown, Copy name, Copy serial,
Delete…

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

## Packaging

### macOS

```sh
fyne package -os darwin
```

The generated `DroidDock.app` is a normal windowed bundle by default. To keep it
tray-only, add `LSUIElement` and re-sign ad-hoc:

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

Runtime errors are appended to `droiddock.log` under the user cache directory
(`~/Library/Caches/droiddock/droiddock.log` on macOS).
