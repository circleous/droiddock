# Session reducer for DroidDock state

`PLAN.md` §3.1 put all state in the controller and mutated it from closures posted on an events channel, with each handler running its own goroutines, timers and adb calls. No state transition could be tested without a live Fyne app, and stale timers, stale tracker posts and failed name lookups broke the transitions unnoticed. State transitions now live in a pure `internal/session` module — `Apply(State, Event) (State, []Effect)` — and the controller is an adapter that executes the returned effects and feeds results back as events. Every async event carries the state's epoch and is ignored if stale.

## Considered Options

- **Closure-per-event loop in the controller** (`PLAN.md` §3.1) — rejected: transitions are only reachable through a live `fyne.App`, and timers and side effects are entangled with state.
- **A stateful `Session` object with methods returning effects** — rejected: tests need setup state and cannot snapshot transitions as easily; a value in and two values out keeps the interface smallest.
- **Typed event interfaces / visitor** — rejected: the codebase already favours tagged structs (`menu.Node`); tagged `Event`/`Effect` structs are easier to table-test and compare.

## Consequences

- `session` imports `menu`, `avd`, `adb`, `config` and `sdk` as value types and owns the state→menu projection (`View`).
- The controller keeps the event loop, goroutines, timers, Fyne rendering, the tracker loop and effect execution; it no longer mutates session state directly.
- `Running` (serial↔AVD mapping) lives in `session`; delete sequencing, the armed-delete timer with its generation and the unresolved-serial guard live in `session` transitions.
- `adb` becomes a semantic bridge (`EnsureServer`, `AvdName`, `Stop`) that owns command conventions and timeouts; `sdk` becomes a pure path resolver.
- One `platform.StartDetached` adapter owns process detachment; `emulator` owns launch-variant argument mapping and reports non-zero exits.
