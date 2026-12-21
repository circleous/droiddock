# DroidDock — Design & Implementation Plan

Tray-only, cross-platform Go + Fyne utility that manages **Android emulators (AVDs)**.
Inspired by (and a lightweight replacement for the Android half of) MiniSim
(`github.com/okwasniewski/MiniSim`), which remains untouched as research reference.

- **Name:** DroidDock
- **Repo:** `~/Code/personal/droiddock`
- **Go module:** `github.com/circleous/droiddock`
- **Fyne app ID:** `io.github.circleous.droiddock`
- **Framework:** Fyne `v2.8.5` (installed in `go.mod`), Go 1.27.5
- **Build priority:** package and run on macOS first; all code designed cross-platform
  (macOS / Windows / Linux). No macOS-only APIs in the core.
- **No persistent window.** Tray menu only; settings live in the tray + a TOML config file.
- **No per-window focus.** (Explicitly out of scope.)
- **No paste-clipboard / upload / logcat / terminal / iOS / physical devices / custom commands.**

---

## 1. Scope

### In scope (v1)

| Feature | Notes |
|---|---|
| List Android AVDs | From AVD home `*.ini` files (no `emulator -list-avds` spawn) |
| Booted state | From a single push stream to the adb server (`host:track-devices`), no polling |
| Boot / Cold boot / Run without audio | Spawn `emulator @name [flags]` detached, never block UI |
| Shutdown | `adb -s <serial> emu kill` |
| Copy name / Copy serial | Fyne clipboard (`app.Clipboard().SetContent`) |
| Delete AVD | Two-click in-menu confirmation; kill via adb if running, then delete `.ini` + `.avd/` from disk (no `avdmanager`/Java dependency) |
| Settings in tray | SDK path info, Edit config file…, Refresh now, Quit |
| Error surfacing | Dismissible `⚠ <message>` top menu row + append to log file |
| Config file | TOML in `os.UserConfigDir()/droiddock/config.toml` (launch flags, SDK path override, adb server address/port) |

### Out of scope (explicitly dropped — do not build)

- Per-window focus / bring-emulator-window-to-front, Accessibility permissions, AX APIs, `osascript`.
- Paste clipboard to device, Upload files, Launch logcat, external terminal launcher.
- iOS simulators, physical devices (`adb devices -l` physical parsing, `devicectl`, `simctl`).
- Custom commands, custom per-command icons, onboarding flow, preferences window, launch-at-login.
- `avdmanager`-based delete (use direct filesystem removal instead).

---

## 2. Why this design (performance goals from MiniSim research)

MiniSim's battery/CPU cost is **per-menu-open work amplification**: every menu open runs
`Menu.swift:161 → refreshDevices()` → 4 heavyweight subprocesses via `/bin/bash -c`
(`xcrun simctl list devices`, `xcrun devicectl list devices`, `adb devices -l`,
`emulator -list-avds`), no cache/debounce/coalescing, then rebuilds all menu items with
symbol images on the main thread. Its `Shell.execute` also blocks on `waitUntilExit`, and
emulator launch actually blocks until the emulator exits.

DroidDock's acceptance criteria:

1. **Menu open = zero subprocess spawns.** Menu is pre-built; opening it does nothing.
2. **Idle = no polling loops.** No timers except one cheap AVD-directory rescan per 60 s
   (`os.ReadDir`, microseconds; catches externally created AVDs) and the blocking adb socket.
3. **No shell.** Never `/bin/bash -c`; always `exec.Command(binary, args...)` with arg arrays.
4. **Non-blocking actions.** Emulator `Start()` is detached; UI loop never waits on children.
5. **Coalesced menu rebuilds.** Rebuild `*fyne.Menu` only when a content hash changes.

### Verified research facts (from `local/avd-discovery.md` in the omp session, keep as rules)

`emulator -list-avds` behavior (emulator 36.5.11, macOS arm64; assumed same code all OSes):

- Prints basenames of every `*.ini` in the AVD home, sorted alphabetically.
- Includes entries that cannot load (dangling `path=`, missing `path=`).
- Ignores non-`.ini` files and subdirectories; missing AVD home prints nothing, exit 0.
- Costs ~0.37 s wall per spawn vs microseconds for a directory listing.

AVD home resolution, first **absolute, non-empty** value wins (relative values are ignored,
fall through to next):

1. `ANDROID_AVD_HOME` → value itself
2. `ANDROID_PREFS_ROOT` → `<value>/avd`
3. `ANDROID_SDK_HOME` (deprecated) → `<value>/avd`
4. default → `<user home>/.android/avd` (`os.UserHomeDir()`)

Traps: `ANDROID_EMULATOR_HOME` and `ANDROID_USER_HOME` do **not** affect AVD listing.

Files:

- `$AVD_HOME/<name>.ini`: `path=` absolute `.avd` dir, `path.rel=`, `target=android-XX`.
- `<name>.avd/config.ini`: `AvdId`, `avd.ini.displayname`, `hw.device.name` (label only),
  `image.sysdir.1` (relative to `$ANDROID_HOME/system-images`), `skin.path`, `tag.id`.
- Running state: **no reliable marker file** (`multiinstance.lock` exists while stopped).
  Must come from adb serials (`emulator-<port>`) mapped to AVD names via
  `adb -s <serial> emu avd name`.
- Android Studio has no separate registry; it reads the same `~/.android/avd` tree.
- `adb devices` costs ~0.06 s; adb daemon residency is cheap (measured 36 s CPU over 6.6 days, 5 MB).

---

## 3. Architecture

```
droiddock/
  go.mod / go.sum
  main.go                       # tray-only boot, embed tray icon, wire controller
  FyneApp.toml                  # Fyne packaging metadata
  Icon.png                      # 256x256 app icon (also embedded via go:embed)
  IconTemplate.svg              # monochrome macOS menu bar template icon
  PLAN.md                       # this document
  README.md                     # usage, config, build/package per OS
  GLOSSARY.md                   # domain vocabulary: Session, Running, Notice, ...
  docs/adr/0001-session-reducer.md
  internal/
    avd/
      home.go                   # ResolveHome
      list.go                   # List, Entry, parseIniPath
      delete.go                 # Delete with safety guards
      home_test.go
      list_test.go
    platform/
      platform.go               # Exe(name), StartDetached(path, args..., onExit)
      paths_darwin.go           # DefaultSDKRoot, exeSuffix, OpenInEditor
      paths_windows.go
      paths_linux.go
      paths_other.go            # !darwin && !windows && !linux
      detach_unix.go            # //go:build !windows
      detach_windows.go         # //go:build windows
    sdk/
      sdk.go                    # Discover, SDK{Root, ADBPath, EmulatorPath} (pure paths)
    config/
      config.go                 # Config struct, Path, Load (creates default), Save
      config_test.go
    adb/
      bridge.go                 # Bridge{ADBPath}: EnsureServer, AvdName, Stop; injectable runner/clock
      bridge_test.go
      tracker.go                # ResolveAddr, StreamTrackDevices, ParseDevices (pure-Go socket)
      tracker_test.go           # fake TCP server framing test + parser tests
    emulator/
      launcher.go               # LaunchArgs(avdName, variant, extraFlags) + Launch via platform
      launcher_test.go
    menu/
      model.go                  # Command constants, Node, State, view types
      build.go                  # Build(State) []Node, Hash([]Node)
      build_test.go             # visibility matrix, labels, hash stability
    session/
      state.go                  # State, Env
      event.go                  # tagged Event + kinds
      effect.go                 # tagged Effect + kinds
      reduce.go                 # Apply(State, Event) (State, []Effect)
      running.go                # serial<->AVD mapping and invariants
      view.go                   # View(State) []menu.Node
      running_test.go
      reduce_test.go
      view_test.go
    controller/
      controller.go             # event loop, adapter executes effects, tracker source, timers, projection
      render.go                 # []menu.Node -> *fyne.Menu wiring dispatch
```

### 3.1 Session reducer + controller adapter

Decision record: `docs/adr/0001-session-reducer.md`. State transitions are pure in
`internal/session`; the controller is the adapter that owns the event loop, goroutines,
timers, Fyne and effect execution.

```go
func session.Apply(State, Event) (State, []Effect)   // the only place state changes
func session.View(State) []menu.Node                 // the only state -> menu projection
```

`Event` and `Effect` are tagged structs (`Kind` + fields), matching `menu.Node`. `State` is
a value: `Env{Config, SDK, AVDHome, TrackerAddr}`, `Entries`, `Running`, the notice
(`errorText` over `trackerStatus`), `PendingDelete`, and `Epoch`. `session` imports `menu`,
`avd`, `adb`, `config`, `sdk` only as value types — no Fyne, filesystem or process calls.

**Epoch.** `State.Epoch` increments on every environment reload / tracker restart. Every
effect carries the epoch it was issued under; every async completion event (tracker, name
lookup, stop/delete, timer, scan, editor, launch exit) echoes it, and `Apply` ignores
mismatches.

**Events.** `Command{Cmd, Arg}` (menu commands except Quit), `EnvLoaded{Env, Err}`,
`DevicesChanged{Devices}`, `TrackerStatus{Message}`, `AvdNameResolved{Serial, Name, Err}`,
`OpDone{Op, Arg, Err}`, `Scanned{Entries, Err}`, `EmulatorExited{Name, Err}`,
`DeleteTimerFired{Name, Gen}`, `RescanTick`.

**Effects.** `LoadEnv`, `StartTracker{Addr}`, `LookupAvdName{Serial}`, `LaunchEmulator{Name,
Variant, ExtraFlags}`, `StopEmulator{Serial}`, `DeleteFiles{Entry}`, `ScanAVDs`,
`OpenEditor{Path}`, `CopyText{Text}`, `ArmDeleteTimer{Name, Gen}`, `Log{Message}`.

Controller adapter:

- `New(a)` synchronously runs the same `loadEnv` and initial scan the `LoadEnv` effect uses
  and seeds `session.State`, so `Menu()` is complete before `a.Run()`. `Run()` starts the
  tracker and the 60 s ticker (`RescanTick`).
- The loop receives `session.Event` on a channel that never drops; `Apply` returns the next
  state and effects; the adapter executes effects in goroutines with copied values and posts
  completions as events. `Log` writes off the loop. `dispatch` calls `app.Quit()` directly
  for Quit and posts `Command` for everything else.
- One `project()` path calls `session.View`, `menu.Hash` and `render`; `Menu()` and
  `refreshMenu()` share it. `render.go` maps nodes to `*fyne.MenuItem`.
- The tracker loop stays an adapter event source (see 3.2): `StartTracker{epoch, addr}`
  cancels the previous loop and starts one tagged with that epoch.

### 3.2 adb tracker (pure-Go socket, zero subprocess steady state)

Talk directly to the adb server (default `127.0.0.1:5037`) instead of spawning `adb`:

- Address resolution: config `adbServerAddress`/`adbServerPort` override →
  `ANDROID_ADB_SERVER_ADDRESS` → `127.0.0.1`; `ANDROID_ADB_SERVER_PORT` → `5037`.
  Signature: `ResolveAddr(address string, port int, lookup func(string) string) string`.
- Wire protocol (adb smart-socket):
  - Request: 4 lowercase hex digits of byte length + request string, e.g.
    `"0012host:track-devices"` (length 18 = 0x12).
  - Server replies `OKAY` (4 bytes); on error e.g. `FAIL` + length + message.
  - Then repeated frames: 4 hex ASCII length + payload bytes.
    Payload lines: `"<serial>\t<state>\n"` (e.g. `emulator-5554\tdevice\n`).
    Handle length 0 as keep-alive/empty list (`onDevices(nil)`), keep reading.
  - On connect the server sends the current device list immediately.
- `StreamTrackDevices(ctx, addr, onDevices func([]adb.Device)) error`:
  net.Dialer 2 s timeout; goroutine closes conn when ctx done; blocking read loop;
  read status, then frame loop. Returns on ctx cancel or I/O error.
- `ParseDevices(payload string) []adb.Device`: split lines, `strings.Fields`, need ≥2 fields;
  `Device{Serial: fields[0], State: fields[1]}`.
- Controller adapter `trackLoop(ctx, addr, bridge, epoch)` (tracker policy stays in the
  adapter for now; C4 deferred):
  - Call `StreamTrackDevices`; on each device list, post `DevicesChanged{epoch, devices}`.
  - On dial error / EOF: if the adb path exists, run `bridge.EnsureServer(ctx)`; post
    `TrackerStatus{epoch, msg}` after ≥2 consecutive failures (avoid transient banner
    flashes); reconnect with backoff 0.5 s → 1 s → 2 s → 4 s → 5 s max. On a successful
    device frame, reset backoff and post an empty tracker status.
  - If dial fails because nothing is listening, `adb start-server` starts the daemon.
  - If adb binary missing: status `"adb not found - booted state unavailable"` (exact
    user-facing strings are frozen; boot still works if the emulator binary exists).
- `Running` (in `internal/session`) owns the serial↔AVD mapping and its invariants. Tracker
  device lists are authoritative: keep only present serials; drop absent serials and their
  in-flight lookups. Only `emulator-<port>` serials in state `device`, unmapped and not
  in-flight are eligible; the reducer emits `LookupAvdName{epoch, serial}` and the adapter
  runs `bridge.AvdName` (3 s timeout). `AvdNameResolved` applies only while the serial is
  still live, `device`, and unmapped; a failed lookup leaves the serial live and unmapped so
  the delete guard sees it. `Running.SerialFor(name)` returns the lexicographically lowest
  mapped serial.
- Running state in view: an AVD is running iff some serial maps to its name.
- Refresh now: `LoadEnv` reloads config, rediscovers SDK, resolves AVD home and tracker
  address; the reducer increments the epoch, rescans (`ScanAVDs`) and emits
  `StartTracker{epoch, addr}`. The new tracker resends the current device list on connect.

### 3.3 AVD package

```go
// home.go
func ResolveHome(lookup func(string) string, userHome string) string
// home_test: precedence matrix, relative/empty ignored, fallback to ~/.android/avd

// list.go
type Entry struct {
    Name    string
    INIPath string
    Dir     string // parsed absolute path= or <avdHome>/<name>.avd
}
func List(avdHome string) ([]Entry, error)   // missing dir => nil, nil; sorted by Name
func parseIniPath(data []byte) string        // first `path=` value, trimmed

// delete.go
func Delete(entry Entry) error
```

`List` details: `os.ReadDir(avdHome)`; skip directories; keep `*.ini`; skip empty base name;
parse `.ini` for `path=`; use it only if `filepath.IsAbs` (else default `<home>/<name>.avd`);
`sort.Slice` by Name. Dangling/missing ini files still listed (parity with emulator).

`Delete` safety guards: reject empty name / empty dir; `filepath.Clean` dir; refuse if dir
is `/`, `filepath.VolumeName(dir)+string(filepath.Separator)`, the user home dir, or base is
`.`/`..`/separator. `os.Remove(iniPath)` ignoring `os.ErrNotExist`, then `os.RemoveAll(dir)`.

### 3.4 SDK discovery (`internal/sdk`)

```go
type SDK struct { Root, ADBPath, EmulatorPath string }
func Discover(configured string, lookup func(string) string) SDK
```

Root precedence: `configured` (config `androidSDKPath`) → `ANDROID_HOME` → `ANDROID_SDK_ROOT`
→ `platform.DefaultSDKRoot()`.
Paths: `filepath.Join(root, "platform-tools", platform.Exe("adb"))`,
`filepath.Join(root, "emulator", platform.Exe("emulator"))`.
`sdk` is a pure path resolver; missing-binary errors come from the operation that runs it —
the bridge reports `adb not found at <path>`, the launcher reports
`emulator binary not found at <path>`.

### 3.5 Config (`internal/config`)

```go
type Config struct {
    AndroidSDKPath   string   `toml:"androidSDKPath,omitempty"`
    LaunchFlags      []string `toml:"launchFlags,omitempty"`
    ADBServerAddress string   `toml:"adbServerAddress,omitempty"`
    ADBServerPort    int      `toml:"adbServerPort,omitempty"`
}
func Load() (Config, error) // creates default file if missing; malformed TOML -> error with path
func Save(Config) error
func Path() (string, error) // os.UserConfigDir()/droiddock/config.toml
```

Default file contents (all keys visible):

```toml
androidSDKPath = ""
launchFlags = []
adbServerAddress = ""
adbServerPort = 0
```

`Load` ensures dir `0755`, file `0644`; missing file is created then read. Malformed config
becomes the dismissible error banner; app still runs with zero-value config (SDK discovery
falls back to env/defaults). "Edit config file…" ensures the file exists, then
`platform.OpenInEditor(cfgPath)`; a following "Refresh now" applies SDK path / launch flags /
adb address changes.

### 3.6 adb bridge (`internal/adb/bridge.go`)

```go
type Bridge struct { ADBPath string }
func (b Bridge) EnsureServer(ctx) error              // `start-server`, own timeout
func (b Bridge) AvdName(ctx, serial) (string, error) // `-s S emu avd name`; normalised
func (b Bridge) Stop(ctx, serial) error              // kill + poll get-state + grace
```

- Methods take `ctx` for cancellation and own their timeout constants; callers do not pick
  timeouts. Raw `EmuKill` and `State` are internal.
- `AvdName` trims, filters the `"OK"` line and errors when no name is reported.
- `Stop`: `EmuKill`; if the serial is already missing while the server answers, treat as
  gone; poll `State` every 300 ms until error or a 10 s deadline, then a 500 ms grace. A
  `get-state` error means gone only when the adb server still answers (a device-list call
  succeeds); if the server is unreachable, return a distinct error so delete aborts.
- Test seam: an unexported command-runner function and clock/sleep are injected in tests
  with a fake runner (no scripts). `adb not found at <path>` comes from the bridge when
  execution fails.

### 3.7 Emulator launcher (`internal/emulator`)

```go
func LaunchArgs(avdName string, variant Variant, extraFlags []string) []string // pure, tested
func Launch(emulatorPath, avdName string, variant Variant, extraFlags []string, onExit func(error)) error
```

`Launch` builds argv via `LaunchArgs` — `@name`, then the variant's `-no-snapshot` (cold boot)
or `-no-audio` (run without audio), then configured `extraFlags` — and starts through
`platform.StartDetached`. A missing binary returns `emulator binary not found at <path>`; a
non-zero process exit is reported to `onExit` (the controller posts `EmulatorExited`; exit 0
is ignored). Never blocks, never uses a shell.

### 3.8 Platform adapters (`internal/platform`)

Minimal; build tags keep core cross-platform:

| File | Contents |
|---|---|
| `platform.go` | `func Exe(name string) string { return name + exeSuffix() }`; `StartDetached(path, args..., onExit)`: exec, Detach, Start, goroutine Wait/reap, reports non-zero exit to `onExit` |
| `paths_darwin.go` (`darwin`) | `DefaultSDKRoot` = `~/Library/Android/sdk`; `exeSuffix()` `""`; `OpenInEditor(p)` = `open -t p` |
| `paths_windows.go` (`windows`) | `%LOCALAPPDATA%\Android\Sdk` (fallback `~/AppData/Local/Android/Sdk`); suffix `.exe`; `OpenInEditor(p)` = `cmd /c start "" p` |
| `paths_linux.go` (`linux`) | `~/Android/Sdk`; suffix `""`; `OpenInEditor(p)` = `xdg-open p` |
| `paths_other.go` (`!darwin && !windows && !linux`) | linux defaults; `OpenInEditor` returns unsupported error |
| `detach_unix.go` (`!windows`) | `cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}` |
| `detach_windows.go` (`windows`) | `CreationFlags |= CREATE_NEW_PROCESS_GROUP(0x200) \| DETACHED_PROCESS(0x8)`; `HideWindow = true` |

No focus/clipboard/terminal helpers — Fyne clipboard handles copy; no per-OS focus.

---

## 4. Menu specification

Top-level menu (`fyne.Menu` label `"DroidDock"`):

```
⚠ <error>                       [only when the notice is non-empty; click dismisses; not disabled]
────────────
○ Pixel_4                    ▸
● A16_Playstore              ▸
────────────
Settings                     ▸
────────────
Quit
```

- If no AVDs: disabled item `No AVDs found` in place of device items.
- State prefix: `● ` running, `○ ` stopped (plain text — no icon assets needed).
- A device item with children is not clickable itself (macOS opens submenu).

Per-AVD submenu (visibility mirrors MiniSim's `isVisible` rules):

Stopped (not running):

```
Boot                         [CmdBoot]
Cold boot                    [CmdColdBoot]      -> launches with -no-snapshot
Run without audio            [CmdNoAudio]       -> launches with -no-audio
────────────
Copy name                    [CmdCopyName]
────────────
Delete…                      [CmdDelete]        (first click arms confirmation)
```

Running (serial known):

```
Shutdown                     [CmdShutdown, arg=serial]
────────────
Copy name                    [CmdCopyName]
Copy serial                  [CmdCopySerial, arg=serial]
────────────
Delete…                      [CmdDelete]
```

When the AVD is armed for delete confirmation (`PendingDelete`), the delete item label
becomes `Confirm delete <name>`.

Settings submenu:

```
Android SDK: <sdk.Root>      [disabled info; "Android SDK: not found" if empty]
Edit config file…            [CmdEditConfig]
Refresh now                  [CmdRefresh]
```

Command constants (`menu.Command`): `boot`, `cold-boot`, `no-audio`, `shutdown`,
`copy-name`, `copy-serial`, `delete`, `refresh`, `edit-config`,
`dismiss-error`, `quit`.

Model:

```go
type Node struct {
    Label     string   `json:"label,omitempty"`
    Cmd       Command  `json:"cmd,omitempty"`
    Arg       string   `json:"arg,omitempty"`
    Checked   bool     `json:"checked,omitempty"`
    Disabled  bool     `json:"disabled,omitempty"`
    Separator bool     `json:"separator,omitempty"`
    Children  []Node   `json:"children,omitempty"`
}
type AVD struct { Name, Serial string; Running bool }
type State struct {
    SDKPath       string
    Error         string
    PendingDelete string
    AVDs          []AVD
}
func Build(State) []Node
func Hash([]Node) string   // json.Marshal of nodes
```

`session.View(State)` is the only state→menu projection: it maps session state into this
`State` and calls `Build`. Rendering (`controller/render.go`): map `Node` →
`*fyne.MenuItem` (`Label`, `Checked`, `Disabled`, `IsSeparator`, `ChildMenu`), wire
`Action: func(){ dispatch(n.Cmd, n.Arg) }` only for leaf nodes with a command. Root:
`fyne.NewMenu("DroidDock", items...)`.

---

## 5. Action behaviors

`dispatch(cmd, arg)` runs on Fyne's callback goroutine. Quit calls `app.Quit()` directly;
every other command is posted as `session.Command{Cmd, Arg}` to the event loop, where
`session.Apply` produces the next `State` and a list of `Effect`s. Effects execute in
goroutines with copied values (paths, flags, entries), never reading session state; their
completions are posted back as events.

The reducer ignores any async event whose epoch differs from `State.Epoch` (stale tracker,
lookup, stop, delete, timer, scan or editor result), and any delete-timer fire whose name or
generation no longer matches `PendingDelete`.

| Event | Transition → effects |
|---|---|
| `Command dismiss-error` | clear the action notice and tracker status |
| `Command boot` / `cold-boot` / `no-audio` | clear pending delete; `LaunchEmulator{Name, Variant, ExtraFlags}` (variant maps to flags in `emulator`); launch failure → notice `launch <name>: <err>`; tracker marks the AVD running once adb sees the serial |
| `Command shutdown` | clear pending delete; `StopEmulator{Serial}`; failure → notice `shutdown <serial>: <err>` |
| `Command copy-name` / `copy-serial` | `CopyText{Text: arg}` |
| `Command delete` | First click: arm `PendingDelete{Name, Gen}` and emit `ArmDeleteTimer{Name, Gen}`. Second click: clear pending delete; if any live `emulator-*` serial is unmapped (lookup in flight, lookup failed, or state other than `device`) → notice and abort; else `StopEmulator{SerialFor(name)}` when mapped, then `DeleteFiles{Entry}` on success, or `DeleteFiles{Entry}` directly when not running; `OpDone` delete success → `ScanAVDs`; error → notice (including `emulator did not shut down`) |
| `Command refresh` | `LoadEnv` |
| `Command edit-config` | `OpenEditor{Path}` (ensures the config file exists, then opens; failure → notice `open config: <err>`) |
| `EnvLoaded` | on success replace `Env`; on error keep the current `Env` and set notice; increment epoch; `ScanAVDs`; `StartTracker{epoch, current Env.TrackerAddr}` |
| `DevicesChanged` | `Running.Apply(devices)`: drop absent serials and in-flight lookups; emit `LookupAvdName` for eligible unmapped `emulator-*` `device` serials |
| `AvdNameResolved` | apply only if serial is still live, `device`, and unmapped; failed lookup leaves it live and unmapped |
| `TrackerStatus` | set or clear the tracker-status notice (shown only when the action notice is empty) |
| `OpDone` | launch/stop/delete/edit/copy completions; delete success → `ScanAVDs`; failures → notice |
| `EmulatorExited` | non-zero exit → notice |
| `RescanTick` | `ScanAVDs` |
| `Scanned` | replace entries (sorted by name); error → notice |

`ScanAVDs` effect: `avd.List(avdHome)`; error → notice `scan AVDs: <err>`.

Notice precedence lives in `session.View`: action notice, else tracker status. Dismissing
clears both; new errors overwrite. Every action notice emits a `Log` effect appended to
`os.UserCacheDir()/droiddock/droiddock.log` off the loop; tracker status is not logged.
Timeout constants live in the bridge; the 8 s delete-confirmation timer is adapter-side but
its validity is the reducer's name-plus-generation check.

---

## 6. `main.go`

```go
const appID = "io.github.circleous.droiddock"

//go:embed Icon.png
var iconPNG []byte

//go:embed IconTemplate.svg
var iconTemplateSVG []byte

func trayIcon(goos string) fyne.Resource {
    if goos == "darwin" {
        return theme.NewThemedResource(fyne.NewStaticResource("IconTemplate.svg", iconTemplateSVG))
    }
    return fyne.NewStaticResource("Icon.png", iconPNG)
}

func main() {
    // single-instance lock, then:
    a := fyneapp.NewWithID(appID)
    desktopApp, _ := a.(desktop.App)
    if desktopApp != nil {
        desktopApp.SetSystemTrayIcon(trayIcon(runtime.GOOS))
    }
    ctrl := controller.New(a)
    if desktopApp != nil {
        desktopApp.SetSystemTrayMenu(ctrl.Menu())
    }
    go ctrl.Run()
    a.Run()
}
```

- Tray-only: **no `NewWindow` calls anywhere**. Verify `a.Run()` stays alive with zero windows
  (expected: run loop continues until `Quit`; if Fyne ever exits immediately, keep a
  never-shown window handle as workaround — test in milestone 1).
- `FyneApp.toml`:

```toml
Website = "https://github.com/circleous/droiddock"

[Details]
Icon = "Icon.png"
Name = "DroidDock"
ID = "io.github.circleous.droiddock"
Version = "0.1.0"
Build = 1
```

- `Icon.png`: 256×256, generated once by a throwaway Go/Python script (not committed):
  dark rounded square background, Android-green robot head + antennae + white eyes.
- `IconTemplate.svg`: monochrome line-art robot with transparent background. On macOS the tray
  icon wraps it in `theme.ThemedResource`, so Fyne uses `SetTemplateIcon` and macOS renders it
  in the menu bar's current color for light/dark/highlight states. Other OSes use `Icon.png`.
- macOS Dock icon note (packaging, not app logic): unbundled `go run` may show a Dock icon;
  the packaged `.app` should hide it via `LSUIElement` `true` in `Info.plist`
  (edit after `fyne package -os darwin`, re-sign ad-hoc `codesign -s -`), or verify whether
  `fyne package` supports it via metadata. No cgo macOS-specific code in the app.

---

## 7. Testing

Unit tests (platform-neutral, `go test ./...`):

- `avd/home_test.go`: precedence matrix (`ANDROID_AVD_HOME` beats `ANDROID_PREFS_ROOT` beats
  `ANDROID_SDK_HOME`; relative and empty ignored; fallback `<home>/.android/avd`;
  `ANDROID_EMULATOR_HOME`/`ANDROID_USER_HOME` ignored — pass a table-driven fake lookup).
- `avd/list_test.go`: temp dir with `Good.ini`, `BadPath.ini` (path to missing dir),
  `NoPath.ini`, a subdirectory `foo.ini/`, `notes.txt` → sorted names include dangling ones,
  excludes dirs/txt; `path=` absolute parsed into Dir, relative ignored; missing home → nil,nil.
- `avd/delete_test.go`: removes ini + dir; missing ini tolerated; safety guards reject `/`,
  home dir.
- `menu/build_test.go`: stopped vs running submenu item sets & order; copy serial only when
  running; pending delete label; error row present/absent; Settings items; Hash stable for
  equal states and changes when state changes.
- `session/running_test.go`: device-list reconciliation drops absent serials and in-flight
  lookups; only `emulator-*` in `device` state eligible; completion applies only if still
  live/device/unmapped; failed lookup leaves serial live and unmapped; `SerialFor` returns
  the lexicographically lowest mapped serial.
- `session/reduce_test.go`: transition table over commands and events — boot/shutdown/
  copy/delete-arm/confirm/refresh/edit-config/dismiss; delete guard blocks while any
  `emulator-*` serial is unmapped; delete sequencing `StopEmulator` → `DeleteFiles` → `ScanAVDs`;
  timer generation ignores stale fires; stale-epoch events are ignored; notice precedence;
  frozen message strings asserted.
- `session/view_test.go`: state→menu nodes (including running markers, delete-confirm label,
  notice row, Settings) match the menu spec.
- `adb/bridge_test.go`: fake command runner + fake clock; `EnsureServer`; `AvdName` trims,
  filters `"OK"` and errors when absent; `Stop` — kill, poll until gone, grace period,
  "emulator did not shut down" on deadline, and "server unreachable" distinct from "gone".
- `emulator/launcher_test.go`: `LaunchArgs` for boot / cold boot / run without audio with
  configured extra flags and `@name` first.
- `adb/tracker_test.go`:
  - `ParseDevices` fixture (multiple lines, `\r\n`, blank lines, malformed lines).
  - `StreamTrackDevices` against `net.Listen("tcp","127.0.0.1:0")` fake server: assert request
    is `0012host:track-devices`; send `OKAY` + frame 1 (`emulator-5554\tdevice\n`), then
    frame 2 (empty length 0), then frame 3 (two devices); assert callback receives expected
    slices; cancel ctx → returns/connection closes.
  - `ResolveAddr` with fake lookup: config override > env > defaults; non-numeric port ignored.
- `config/config_test.go`: Load creates default file; roundtrip Save/Load; malformed TOML error.
- The controller adapter stays thin and has only the existing tray-icon smoke test; the
  tracker loop policy remains in the adapter (C4 deferred).

Build checks: `go build ./...`, `go vet ./...`, `go test -race ./...`;
also compile-check non-cgo packages for other OSes: `GOOS=windows go build ./internal/...`
and `GOOS=linux go build ./internal/...` (Fyne root `main` won't cross-compile due to cgo —
that's expected; native CI per OS later).

---

## 8. Milestones (implementation order)

1. **Scaffold + skeleton**
   - `Icon.png`, `FyneApp.toml`, `.gitignore`, `main.go`, minimal controller with static menu
     (`No AVDs found`, `Quit`) + embedded icon; verify tray appears and app stays alive with
     zero windows on macOS.
   - `internal/platform` files, `internal/config`, `internal/avd` + tests.
2. **State layer**
   - `internal/sdk`, `internal/adb/{runner,tracker}` + tests, `internal/menu` model + tests.
   - Controller event loop, file scan + 60 s reconcile, tracker loop with reconnect/backoff,
     serial→AVD mapping, menu render + hash-guarded refresh. Menu should show real AVDs and
     live running state with zero subprocesses per menu open.
3. **Actions**
   - `internal/emulator.Launch`, boot/cold-boot/no-audio/shutdown, copy name/serial,
     two-click delete, refresh, edit-config, error row, log file.
4. **Packaging polish (macOS first)**
   - `fyne package -os darwin` → `DroidDock.app`; set `LSUIElement`; ad-hoc codesign;
     `README.md` (usage, config reference, cross-platform build notes, Linux tray deps:
     StatusNotifier/AppIndicator + GTK/GL runtime, Windows `-H=windowsgui` note).
5. **Manual verification on this machine** (2 existing AVDs: `Pixel_4`, `A16_Playstore`,
   SDK at `~/Library/Android/sdk`):
   - Launch from packaged app or `go run .`; tray icon present; no window opens.
   - AVDs listed from `~/.android/avd/*.ini`; menu shows stopped markers.
   - Boot an AVD from menu → emulator starts, menu flips to `●` without touching menu open
     cost; `Shutdown` stops it; `Delete` shows confirm then removes files (test on a
     disposable AVD, not existing ones!).
   - `ps` / activity: open tray menu repeatedly → no `adb`/`emulator` child spawns.
   - `go test -race ./...` green; `gofmt`/`go vet` clean.

---

## 9. Edge cases & notes

- Emulator absent / adb absent: banner explains; boot/shutdown disabled paths show errors,
  no crash.
- adb server not running at launch: tracker dial fails → `adb start-server` (one spawn) →
  reconnect; only the bridge, then pure socket.
- Multiple emulators: map each serial; AVD names unique.
- AVD name resolution returns `OK` line or trailing whitespace — trim/filter.
- Device state `offline` during boot: don't query name; wait for `device`.
- Track payload length 0: treat as empty device list (not EOF).
- Delete while emulator running: kill, wait for `adb get-state` failure (timeout 10 s),
  grace 500 ms, then remove files.
- Malformed config TOML: error banner; defaults used; user can click Edit config file… and
  Refresh now.
- Config changes only applied on "Refresh now" / restart (documented in README).
- Menu rebuild while menu is open is avoided by hash guard; device-state changes only rebuild
  when content differs.
- Fyne systray on macOS: `SetSystemTrayMenu` rebuild calls `systray.ResetMenu`; safe after
  clicks and on state changes; keep rebuilds debounced/rare.
- No `encoding/json` of Fyne types; menu model is pure data.
- Keep all user-facing strings plain ASCII except menu bullets `●`, `○`, `⚠`, `…`.

---

## 10. Reference paths in MiniSim (research only; do not modify)

- `MiniSim/Service/ActionExecutor.swift` — action list & behavior parity
- `MiniSim/MenuItems/SubMenuItem.swift` — visibility rules/groups (`isVisible`)
- `MiniSim/Service/Adb.swift` — `runningEmulators`, `avdmanager` delete
- `MiniSim/Service/DeviceDiscoveryService.swift` — old discovery spawns
- `MiniSim/Service/Shell.swift` — old `/bin/bash -c` + `waitUntilExit` behavior being avoided
- Raw AVD research notes: `~/.omp/agent/sessions/-Code-personal-MiniSim/2026-12-14T15-52-05-747Z_01a27541-0773-7315-ae47-160b9e60ee00/local/avd-discovery.md`
