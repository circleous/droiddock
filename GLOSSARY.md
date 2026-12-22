# DroidDock

A tray-only manager for Android emulators (AVDs) on a developer's machine. It lists AVDs, starts and stops them, and deletes them.

## Language

**AVD**:
An Android Virtual Device, which is a named emulator configuration in the **AVD home**.
_Avoid_: virtual device, instance, image

**AVD home**:
The directory that the Android emulator reads AVDs from. DroidDock reads this directory itself instead of asking the emulator.
_Avoid_: AVD folder, emulator directory

**SDK root**:
The Android SDK installation directory. DroidDock finds adb and the emulator program in it.
_Avoid_: SDK path, toolchain

**Environment**:
The **SDK root**, **AVD home**, adb server address and launch flags that a **Session** runs with. DroidDock resolves it from the config file, the `ANDROID_*` variables and platform defaults, and resolves it again on Refresh now.
_Avoid_: settings, configuration (the config file is only one input), env

**Serial**:
adb's identifier for one live emulator, such as `emulator-5554`.
_Avoid_: device id, port

**Running**:
An AVD is running when an emulator in the adb device list reports that AVD's name. DroidDock learns this from the **Tracker** and never from files on disk.
_Avoid_: booted, active, online, open

**Launch variant**:
How an AVD is started. It is a normal boot, a **cold boot** that ignores snapshots, or a **run without audio**.
_Avoid_: launch mode, launch type, flags

**Tracker**:
The adb device-list stream that reports live **serials** and their adb state.
_Avoid_: watcher, poller, monitor

**Delete confirmation**:
The two-step delete. A first click arms the delete of one AVD, and a second click on the confirmation item deletes the AVD. An armed delete expires if the user does not confirm it in time.
_Avoid_: pending delete, trash, removal prompt

**Notice**:
The single message at the top of the menu when something needs the user's attention: an action failed, the adb server can't be reached, or adb is missing. Dismissing it clears it until the problem happens again.
_Avoid_: banner, alert, error row, toast

**Start at login**:
Whether the OS starts DroidDock when the user logs in. No OS starts a tray program before a user logs in, so login is the earliest start there is.
_Avoid_: start at boot, autostart, launch on startup

**Session**:
The live state of one DroidDock run: its **Environment**, discovered AVDs, which are **Running**, any armed **delete confirmation**, the current **notice**, and whether **start at login** is on.
_Avoid_: app state, controller, model, store
