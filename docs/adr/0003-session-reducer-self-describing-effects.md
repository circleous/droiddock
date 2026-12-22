# Session reducer with self-describing Effects

Every Session state change happens in a pure `internal/session` module, `Apply(State, Event) (State, []Effect)`, so every transition can be tested without Fyne.

Each Effect carries every input its I/O needs. A synchronous executor runs it and returns a raw outcome. The controller then posts one completion event that carries the original Effect and that outcome, and `Apply` decides what it means. No adapter builds result events. So a test that feeds an emitted Effect's outcome back runs the same path the app does.

## Considered Options

- **A closure-per-event loop in the controller** (the original design). Rejected: transitions were only reachable through a live `fyne.App`, and timers and side effects were entangled with state.
- **The controller translating each result into its own event kind** (this reducer's first version). Dropped:
  - The seven translations were written by hand in an untested adapter.
  - Session tests forged the result events, so a wrong translation would still pass every test. Reporting every stop as a Shutdown, for example, would have done that.
- **Ignoring every async event whose epoch doesn't match** (first version). Dropped: a Refresh now between a delete's emulator stop and its result left the emulator stopped and the AVD still on disk. Staleness is now one table in `Apply`, with one rule per event kind:
  - environment reads (scans, name lookups, Tracker reports, refresh results): stale when the epoch is old;
  - operation results: never stale;
  - the Delete confirmation timer: stale when the generation is old;
  - commands and rescans: never stale.
- **A stateful Session object with methods returning effects.** Rejected: tests need setup state and cannot snapshot transitions as easily.
- **Typed event interfaces or a visitor.** Rejected: tagged structs are easier to table-test and compare.

## Consequences

- The controller keeps the event loop, goroutines, timers, the Tracker's start and stop, and Fyne rendering. It receives the executor and "set tray menu" as dependencies, so tests drive it with fakes.
- The adb module supervises its own Tracker connection: retry delays and starting the server. It reports the device list on every frame and the connection state only when it changes. The Session owns all Notice text.
- One environment module resolves the Environment from inputs that `main` gathers. Startup is a Refresh now, so there is one path into the Session.
- A launch completes once, when the emulator exits.
