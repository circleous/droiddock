# DroidDock

DroidDock is a tray-only manager for Android emulators (AVDs) on macOS,
Windows and Linux, built with Go and Fyne. Its menu is modelled on the Android
menu of [MiniSim](https://github.com/okwasniewski/MiniSim), a native macOS menu
bar app by Oskar Kwaśniewski for iOS simulators and Android emulators.
DroidDock brings that menu to Windows and Linux.

## Features

- Lists AVDs by reading the `*.ini` files in the AVD home, without running the
  emulator.
- Shows which AVDs are running from one `host:track-devices` connection to the
  adb server.
- Gets each running emulator's AVD name and shuts emulators down through the
  emulator console. DroidDock runs the adb program only to start the adb
  server.
- Starts an AVD with a normal boot, a cold boot that uses `-no-snapshot`, or a
  run without audio that uses `-no-audio`.
- Shuts down a running emulator.
- Copies an AVD name or an emulator's adb serial.
- Deletes an AVD after a two-click confirmation, and stops its emulator first.
- Has a Settings menu with the SDK root, the config file, Refresh now and
  Start at login.
- Shows a dismissible Notice at the top of the menu when something fails, and
  appends each Notice to a log file.
- Uses a template image for the macOS menu bar icon, so the icon matches light
  and dark mode.

The adb server tells DroidDock when an emulator starts or stops, so DroidDock
does not poll for running emulators. It reads the AVD home again once a
minute. Opening the menu does no work, because DroidDock builds the menu in
advance and rebuilds it only when its content changes.

## Requirements

- Go 1.27.5 or newer and a C compiler to build, because Fyne uses cgo.
- The Android SDK, with `platform-tools/adb` and `emulator/emulator`.
- On Linux, a tray host that supports StatusNotifierItem or AppIndicator, and
  the packages that [Fyne lists](https://docs.fyne.io/started/) for your
  distribution.

DroidDock looks for the SDK root in this order:

1. `androidSDKPath` in the config file
2. `ANDROID_HOME`
3. `ANDROID_SDK_ROOT`
4. The platform default, which is `~/Library/Android/sdk` on macOS,
   `%LOCALAPPDATA%\Android\Sdk` on Windows and `~/Android/Sdk` on Linux

DroidDock reads AVDs from the same AVD home as the Android emulator, which is
the first of these that is set:

1. `ANDROID_AVD_HOME`
2. `$ANDROID_PREFS_ROOT/avd`
3. `$ANDROID_SDK_HOME/avd`, which the emulator deprecates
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

Only one DroidDock runs per user. A second copy finds the lock file of the
first one and exits.

DroidDock opens no windows and has no Dock icon. Click its icon in the menu bar
or the system tray.

## Menu

```text
⚠ <notice>                dismisses the Notice
────────────
○ Pixel_4              ▸  stopped AVD
● A16_Playstore        ▸  running AVD
────────────
Settings               ▸  Android SDK, Edit config file…, Refresh now, Start at login
────────────
Quit
```

A stopped AVD's submenu has **Boot**, **Cold boot**, **Run without audio**,
**Copy name** and **Delete…**. A running AVD's submenu has **Shutdown**,
**Copy name**, **Copy serial** and **Delete…**.

Delete needs two clicks. The first click changes the item to
`Confirm delete <name>` for eight seconds. The second click stops the emulator
if it is running, then removes the `.ini` file and the `.avd` directory.

## Configuration

DroidDock creates the config file on first run, at this path:

| OS      | Path                                                                                   |
| ------- | -------------------------------------------------------------------------------------- |
| macOS   | `~/Library/Application Support/droiddock/config.toml`                                  |
| Linux   | `$XDG_CONFIG_HOME/droiddock/config.toml`, or `~/.config/droiddock/config.toml` without it |
| Windows | `%AppData%\droiddock\config.toml`                                                      |

```toml
androidSDKPath = ""
launchFlags = []
adbServerAddress = ""
adbServerPort = 0
```

| Key                | Meaning                                                                                       |
| ------------------ | --------------------------------------------------------------------------------------------- |
| `androidSDKPath`   | The SDK root. When it is empty, DroidDock uses the environment variables and the platform default. |
| `launchFlags`      | Extra flags that DroidDock adds to every `emulator @name ...` launch.                         |
| `adbServerAddress` | The adb server host. When it is empty, DroidDock uses `ANDROID_ADB_SERVER_ADDRESS`, then `127.0.0.1`. |
| `adbServerPort`    | The adb server port. When it is `0`, DroidDock uses `ANDROID_ADB_SERVER_PORT`, then `5037`.   |

DroidDock applies config changes when you choose **Refresh now** in the
**Settings** menu, and when it starts. **Edit config file…** opens the file in
your default text editor.

## Start at login

**Start at login** in the **Settings** menu adds DroidDock to the programs
that your OS starts when you log in. It registers the executable that is
running now, so turn it on from the copy that you mean to keep. On macOS, that
copy is a `DroidDock.app` that you built as described in
[Packaging](#packaging) and moved to `/Applications`. `go run` builds into a
temporary folder that Go deletes. To change the path, turn the setting off and
on again from the new copy.

| OS      | Entry                                                                        |
| ------- | ---------------------------------------------------------------------------- |
| macOS   | `~/Library/LaunchAgents/io.github.circleous.droiddock.plist`                 |
| Linux   | `$XDG_CONFIG_HOME/autostart/io.github.circleous.droiddock.desktop`           |
| Windows | `DroidDock` value under `HKCU\Software\Microsoft\Windows\CurrentVersion\Run` |

The checkmark shows whether the entry exists. DroidDock checks again on
**Refresh now**, so the checkmark goes off when you remove the entry yourself.
On macOS 13 and later, switching DroidDock off in **System Settings**, under
**General** and then **Login Items**, leaves the file in place. The checkmark
then stays on.

## Packaging

### macOS

```sh
fyne package -os darwin
```

DroidDock makes itself a menu bar app when it starts. Add `LSUIElement` to the
generated `DroidDock.app` so that macOS also knows this before launch, and then
sign the bundle again:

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

You can also package it with `fyne package -os windows`.

### Linux

```sh
go build -o droiddock .
# or
fyne package -os linux
```

A tray host must be running. GNOME needs an AppIndicator extension for this.

### Releases

The Release workflow in `.github/workflows/release.yml` builds every package
and attaches them to a draft GitHub release. To make a release, set `Version`
in `FyneApp.toml`, commit it, and push a tag with the same version:

```sh
git tag v0.1.0
git push origin v0.1.0
```

The workflow stops if the tag and `Version` differ. It builds these files:

- `DroidDock-macos-universal.zip`, an ad-hoc signed app for Apple silicon and
  Intel Macs
- `DroidDock-windows-amd64.exe` and `DroidDock-windows-arm64.exe`
- `DroidDock-linux-amd64.tar.xz` and `DroidDock-linux-arm64.tar.xz`
- `SHA256SUMS.txt`, with the checksum of each file

Check the draft on the Releases page, then publish it. A manual run of the
workflow from the Actions tab builds the same files without a release.

## Development

```sh
gofmt -w .
go vet ./...
go test -race ./...
```

The packages under `internal` cross-compile for other operating systems:

```sh
GOOS=windows go build ./internal/...
GOOS=linux go build ./internal/...
```

The Fyne entry point needs cgo, so build it on each target OS.

The emulator console tests in `internal/adb` use a real emulator, and they
skip unless `DROIDDOCK_TEST_EMULATOR` and `DROIDDOCK_TEST_AVD` are set. Start an
emulator, then pass its serial and AVD name:

```sh
emulator -avd Pixel_4 -no-window -no-audio -read-only -no-snapshot-save &
DROIDDOCK_TEST_EMULATOR=emulator-5554 DROIDDOCK_TEST_AVD=Pixel_4 \
  go test -run Emulator ./internal/adb/
```

Add `DROIDDOCK_TEST_STOP=1` to also test Stop. That test shuts the emulator
down.

DroidDock appends each Notice to `droiddock.log` in the user cache directory.
On macOS, that file is `~/Library/Caches/droiddock/droiddock.log`.

## License

DroidDock is released under the MIT License. See [LICENSE](LICENSE).
