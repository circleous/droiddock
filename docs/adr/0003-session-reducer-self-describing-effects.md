# Session reducer with self-describing Effects

Every Session state change happens in a pure `internal/session` module, `Apply(State, Event) (State, []Effect)`, so every transition can be tested without Fyne.

Each Effect carries every input its I/O needs. A synchronous executor runs it and returns a raw outcome. The controller then posts one completion event that carries the original Effect and that outcome, and `Apply` decides what it means. No adapter builds result events. So a test that feeds an emitted Effect's outcome back runs the same path the app does.

## Considered options

- **A closure-per-event loop in the controller**, the original design, was rejected. Transitions were reachable only through a live `fyne.App`, and timers and side effects were mixed with state changes.
- **The controller translating each result into its own event kind**, the reducer's first version, was dropped:
  - The seven translations were written by hand in an untested adapter.
  - Session tests built the result events by hand, so a wrong translation would still pass every test. Reporting every stop as a Shutdown, for example, would have done that.
- **Ignoring every asynchronous event whose epoch doesn't match**, also from the first version, was dropped. A Refresh now between a delete's emulator stop and its result left the emulator stopped and the AVD still on disk. One function, `stale`, now holds one rule per event kind:
  - Environment reads, which are scans, name lookups, Tracker reports and refresh results, are stale when their epoch is old.
  - Operation results are never stale.
  - A Delete confirmation timer is stale when its generation is old.
  - Commands and rescans are never stale.
- **A stateful Session object with methods that return effects** was rejected, because tests would need setup state and could not snapshot transitions as easily.
- **Typed event interfaces or a visitor** were rejected, because tagged structs are easier to table-test and compare.

## Consequences

- The controller keeps the event loop, goroutines, timers, the Tracker's start and stop, and Fyne rendering. It receives the executor and "set tray menu" as dependencies, so tests drive it with fakes.
- The adb module supervises its own Tracker connection, including retry delays and starting the adb server. It reports the device list on every frame and the connection state only when it changes. The Session owns all Notice text.
- One environment module resolves the Environment from inputs that `main` gathers. Startup is a Refresh now, so there is one path into the Session.
- A launch completes once, when the emulator exits.
