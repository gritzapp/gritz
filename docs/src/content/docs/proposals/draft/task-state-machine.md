---
title: Model tasks as a state machine of transition events
description: A task's stream carries lifecycle and command events that describe the same state changes in two overlapping, mismatched ways, so no single event type is a complete record of what happened to the task.
---

Issue: https://github.com/gritzapp/gritz/issues/2264

## Problem

A task's event stream has two kinds of event that describe its state changes:

- **Lifecycle** events (`model.LifecyclePayload`): `created`, `updated`, `cancelled`, `restarted`, `archived`, `unarchived`, `auto_archived`, `sandbox_started`, `sandbox_exited`, `sandbox_failed`, `reset_requested` and `sandbox_reset`. They are history: an actor, a from and a to status, rendered in the timeline.
- **Command** events (`model.CommandPayload`: command, version, runner, workspace). One is written whenever `Task.Command` or `Task.Version` changes (`Task.CommandEvent`). They are hidden from history views; the runner and the driver act on the latest one. The runner also reads archive state, which it takes from the `archived`, `auto_archived` and `unarchived` lifecycle kinds (`runnerstore.TaskChanges`).

Every write to a task now goes through [`internal/server/taskservice`](https://github.com/gritzapp/gritz/tree/master/internal/server/taskservice) ([proposal](/proposals/implemented/taskservice/)). The user transitions (`Update`, `Cancel`, `Restart`, `Reset`, `Archive`, `Unarchive`, `OpenShell`) share one helper, `change`: `load` the row `FOR UPDATE` and authorize, `apply` the `model.Task` method, write the lifecycle event the method's `record` names, then `writeCommandEvent`. `Create`, `Attach`, `ApplyRunnerEvent` and `AutoArchive` each write their own pair. So the two events of a transition are written in one package, in one transaction, but they still don't line up one-to-one:

- A wake (`Attach` with `wake`) writes a command event and no lifecycle event.
- A runner event that clears the command, or moves a start queued on a running task to the next run's version, writes a command event beside its sandbox lifecycle event.
- A name or auto-archive update, `Archive`, `AutoArchive` and `Unarchive` write a lifecycle event and no command event.
- A manual reset writes `reset_requested` and a `RESET` command, and the runner's report writes `sandbox_reset` and the command's clear. An automatic reset (the runner found the sandbox gone at boot, under `auto_reset`) writes `sandbox_reset` with equal from and to statuses and no command event: nothing about the task changed.
- Starting a draft is recorded as `updated`, and `Update` with `Start` lists `status` among the changed fields even when `Task.Start` rejected the start.
- Opening a debug shell is a start, recorded as `restarted`.

Neither kind is a complete record. The state machine itself exists only as the methods on `model.Task` (`Start`, `Restart`, `Cancel`, `Reset`, `Archive`, `Unarchive`, `ApplyRunnerEvent`) and their `Can*` gates, which `protoconv` turns into the task's `TaskActions`, plus gates of `taskservice`'s own (`OpenShell` requires a terminal status, `AutoArchive` the version its deadline was read at). `Task.Status`, `Task.Command`, `Task.Version` and `Task.Archived` are the only place its state is written down in full. Its states are status/command/archived triples, which hide what is actually going on: whether a run is live, and what has been asked of it.

The rejections are as uneven. A user transition the task's state rejects returns `ErrInvalidTransition`, which `errconv` maps to `FailedPrecondition`. A wake, and `Update`'s `Start`, ignore `Task.Start`'s result: the event or instruction is written and the task is left as it was.

## Design

### The model

A task is a state machine. Its event stream is the source of truth, and each event that changes the task's state is a **transition**.

- **One event type.** Lifecycle and command events collapse into a single event type, `transition`. Command events go away.
- **Transitions carry inputs, not outcomes.** A transition carries its kind and its inputs: the actor, the run version a runner report is scoped to, a failure reason. It does not carry the resulting state, because the outcome depends on the state it applies to. `run_exited` from Running goes to Done; from RunningWithPendingStart, to PendingStart at the next version.
- **State is a projection.** The state, the version and the outcome are a fold over the task's transitions. They exist to gate which transitions are possible next: a transition is accepted if the state has an edge for it, and nothing else is consulted.
- **Rejected inputs leave no trace.** An input with no edge from the current state (a start on a pending task, a run report for a stale version, a duplicate report) produces no transition. The stream only holds transitions that changed the projection. How the caller hears about it is unchanged: a user transition returns `ErrInvalidTransition` (`FailedPrecondition`); a wake, `Update`'s `Start` and a runner report are dropped silently, as they are today.
- **Everyone folds the same transitions.** The server, the runner and the driver fold the same stream with the same function, and each acts on the states it cares about.

What were command-event semantics become things a transition does to the projection. "Command cleared" is what `run_started` does to PendingStart, and what `sandbox_reset` does to PendingReset. The run boundary is what `run_exited` does to a state with a start pending. A wake on a running task is an ordinary `start` transition.

Events that aren't transitions (instructions, external events, links, reports) stay as they are; the fold skips them.

### States

A state names what is happening to the live run and what is pending. "Pending" means requested but not yet done: the server records it before the runner acts on it.

| State | Live run | Pending | Runner action |
| --- | --- | --- | --- |
| `none` | no | — (task not created yet; the zero value) | none |
| `Draft` | no | nothing until started | none |
| `PendingStart` | no | start run `v` | start run `v` |
| `Running` | yes, run `v` | nothing | none |
| `RunningWithPendingStart` | yes, run `v` | start `v+1` once run `v` exits | none |
| `PendingStop` | yes, run `v` | stop | stop |
| `PendingRestart` | yes, run `v` | stop, then start | stop |
| `Done` | no | nothing | none |
| `PendingReset` | no | delete the sandbox | destroy the sandbox |
| `Fault` | a run nobody asked for | stop | stop |
| `Archived` | no | — | destroy the sandbox |
| `ArchivedDraft` | no | — | destroy the sandbox |
| `ArchivedFault` | a run nobody asked for | stop | stop |

Beside the state, the projection holds the version `v` (the run counter, as in [task run versions](/proposals/implemented/task-run-versions/)) and, in `Done` and the states reached from it, the **outcome**: completed, failed or cancelled.

- **Done and its outcome.** Completed, Failed and Cancelled have the same outgoing edges, so they are one state. The outcome is set by the transition that enters `Done`: `run_exited` from Running is completed, `run_failed` is failed, `cancel` from PendingStart and `run_exited` from PendingStop are cancelled. Leaving `Fault` or `PendingReset` keeps the outcome it had.
- **A start waits in two places.** PendingStart has no live run; RunningWithPendingStart has one left to finish. Both end up starting the next run through the same PendingStart.
- **A stop waits in two places.** PendingStop and PendingRestart both have a live run being stopped. They differ only in whether a start follows.
- **A reset is a pending state of a finished task.** [Resetting the sandbox](/proposals/implemented/reset-task-sandbox/) is only allowed from `Done`, changes neither the version nor the outcome, and returns to `Done` when the runner reports the sandbox deleted. Today it is the `RESET` command on a terminal status, and `CanArchive` and `CanReset` check the command to keep it from being overlapped; here PendingReset simply has no `archive` or `reset` edge.
- **Archived is part of the state.** There are only three archived states, because only resting states can be archived. Archiving destroys the task's sandbox, which the runner does on entering `Archived` or `ArchivedDraft`.

The user-facing status is projected from the state and the outcome:

| State | Status |
| --- | --- |
| `Draft`, `ArchivedDraft` | draft |
| `PendingStart` | pending |
| `Running`, `RunningWithPendingStart` | running |
| `PendingRestart` | restarting |
| `PendingStop` | cancelling |
| `Done`, `PendingReset`, `Fault`, `Archived`, `ArchivedFault` | the outcome |

`Fault` shows the outcome rather than cancelling: stopping a run nobody asked for is the runner cleaning up, not something a user did. The archived flag shown in the UI, and the `task.archived` scope attribute (`Task.ScopeAttr`), is whether the state is one of the three archived ones.

### Transitions

The transition kinds are `create`, `start`, `restart`, `cancel`, `reset`, `archive`, `auto_archive`, `unarchive`, `run_started`, `run_exited`, `run_failed` and `sandbox_reset`. The three `run_*` kinds are the runner's reports about a run, not about a sandbox: a restart in place keeps the sandbox and starts a new run in it. `run_failed` includes a run that failed to start, for example on an image pull or a gone sandbox without `auto_reset`. `sandbox_reset` is the runner's report that it deleted the sandbox a `reset` asked for. Each runner report carries the run version it reports on and is accepted only if that is the task's current version (0 stays the unscoped bypass).

Rows are states, columns are transition kinds, and each cell is the state the transition leads to. `+v` means the version moves to the next run. `?` marks an open decision.

| State | create | start | restart | cancel | reset | archive | auto_archive | unarchive | run_started | run_exited | run_failed | sandbox_reset |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| `none` | Draft | | | | | | | | | | | |
| `Draft` | | PendingStart +v | | | | ArchivedDraft | | | | | | |
| `PendingStart` | | | | Done | | | | | Running | | Done | |
| `Running` | | RunningWithPendingStart | PendingRestart | PendingStop | | | | | | Done | Done | |
| `RunningWithPendingStart` | | | PendingRestart | PendingStop | | | | | ? | PendingStart +v | Done ? | |
| `PendingStop` | | | | | | | | | | Done | Done | |
| `PendingRestart` | | | | PendingStop | | | | | | PendingStart +v | Done | |
| `Done` | | PendingStart +v | PendingStart +v | | PendingReset | Archived | Archived | | Fault | | | |
| `PendingReset` | | ? | ? | | | | | | | | | Done |
| `Fault` | | | | | | | | | | Done | Done | |
| `Archived` | | | | | | | | Done | ArchivedFault | | | |
| `ArchivedDraft` | | | | | | | | Draft | | | | |
| `ArchivedFault` | | | | | | | | | | Archived | Archived | |

How to read it:

- **A blank cell is a rejection.** The transition is not accepted and nothing is written. The blank cells are where the bugs hide: each one is a claim that the input can't happen or should be ignored, and the table makes every such claim visible.
- **The gates are the table.** `Can(kind)`, which decides the task's `TaskActions` and so the UI's buttons, is "is this cell non-blank". "Archived blocks start, restart and cancel" and "a command in flight blocks archive and reset" aren't checks of their own: those rows have no such cells.
- **`start` and `restart` from `Done` are identical.** There is no run to stop, so both go to PendingStart at the next version. The transition keeps its kind, so the timeline still says "restarted", but there is no separate pending-restart state.
- **`run_started` on `Done` covers every finished task.** Today only Cancelled accepts a run starting after the task left it; Completed and Failed reject it, and the run is left alone.
- **A task always starts as a draft.** `create` leads to Draft at version 0, and a task created to run writes `create` and `start` in the same transaction. The version only moves on `start` and on a run's exit.
- **A debug shell is a `start` from `Done`.** `OpenShell` stays stricter than the table: it accepts only `Done`, not `Draft` or `PendingReset`, because a shell inspects a finished run's preserved filesystem.
- **`auto_archive` is `archive` from `Done` only.** A draft is never auto-archived, as today (`ListTasksDueForArchive` lists only terminal tasks with no command, which becomes "state is `Done`"). The archiver keeps its version guard: it archives only if the task is still at the version its deadline was read at.

`unarchive` also clears the auto-archive delay, as it does today, so the archiver doesn't archive the task again on its next tick.

The automatic reset is not in the table: the runner replaces a gone sandbox at boot, during PendingStart, and the run carries on, so it changes nothing in the projection. How it is recorded is an open question.

### What the states change

- **Restart in place goes through PendingStart.** Restart on a live run (Running or RunningWithPendingStart) goes to PendingRestart. This is a path users take: it is what the UI's Restart button does on a running task. The runner stops the run; its exit moves the task to PendingStart at `v+1`; the runner starts it. Today the driver's loop does both halves itself on a `RESTART` command, and the old run's exit report is rejected as stale.
- **The version stays with the live run.** Neither `start` on a running task nor `restart` bumps the version when it is recorded. The bump happens when the live run ends, on the edge both "start follows" states share: `run_exited` → PendingStart at `v+1` → `run_started` → Running. Today a restart bumps the version up front, so a cancel during a restart leaves the task in Cancelling at `v+1` while the run being stopped reports its exit at `v`. That report is stale and rejected; the task only reaches Cancelled because the runner, once the driver goes idle at `v`, sees a stop newer than any it has reported and reports `stopped` at `v+1` itself. Here, `cancel` from PendingRestart goes to PendingStop at `v`, the live run's exit carries `v`, and it lands in Done without that fallback.
- **A run nobody asked for is a Fault, not a cancel.** A run that starts after its task left it (a container coming up after a pending task was cancelled) goes to `Fault`, and the runner stops it. Today it goes to Cancelling, so the timeline shows a cancel nobody asked for. On an archived task it goes to `ArchivedFault`, which returns to `Archived` once the run is gone. A draft has never had a run, so `run_started` on `Draft` or `ArchivedDraft` is rejected.
- **`start` on RunningWithPendingStart is rejected.** A start is already pending; today it passes `CanStart` and changes nothing, and through `Update` still writes an `updated` event listing `status`.
- **A start no longer silently drops a pending reset.** Today `CanStart` and `CanRestart` look only at the status, so a start or restart (a wake included) on a task with a reset in flight replaces the `RESET` command, and the sandbox is never deleted. PendingReset makes that a decision rather than an accident (see Open Questions).
- **Every transition is a state change.** The exceptions today, where the command changed without the status, are now distinct states.

The `?` cells are decisions this proposal leaves open (see Open Questions): what a duplicate `run_started` and a `run_failed` do to RunningWithPendingStart, and what `start` and `restart` do to PendingReset. Today the first two drop the pending start, and the last two drop the pending reset.

### Projections and who acts on them

The **server** stores the projection in the `tasks` row. It is a cache of the fold, updated in the same transaction as the transition is appended, so the gates and task listings never refold history. `taskservice` is the only writer, so this is one place: the transition is appended where `change`, `Create`, `Attach`, `ApplyRunnerEvent` and `AutoArchive` append their lifecycle and command events today. A notification's `Runner` (today `Task.PendingRunner`) is the task's runner when its state has a runner action.

The **runner** and the **driver** fold the same transitions into their own projection and act on the state, not on a command:

| State | Action |
| --- | --- |
| `PendingStart`, at `v` | Start run `v` |
| `PendingStop`, `PendingRestart`, `Fault`, `ArchivedFault` | Stop the live run |
| `PendingReset` (runner only) | Destroy the sandbox, report `sandbox_reset` |
| `Archived`, `ArchivedDraft` (runner only) | Destroy the sandbox |
| Anything else | Nothing |

RunningWithPendingStart needs no runner action: the pending start is server-side until the run exits. PendingRestart needs only a stop: the start that follows arrives as an ordinary PendingStart.

The runner and driver already see the whole stream. The runner keeps its projection in its local replica ([runner event replica](/proposals/implemented/runner-event-replica/)): `runnerstore.TaskChanges` folds each page of events into the `tasks` table's command, version, workspace and archived columns, and `TaskRunner.next` acts on the result. The driver's `loop` keeps the latest command event in its event file. Both become one fold, and the runner's `tasks` table stores the projection instead. The runner keys its reset on the transition's event, as it keys it on the report's sequence today, since two resets of the same run are both legitimate.

### API

```go
package model // github.com/gritzapp/gritz/internal/model

// TaskState is a state of the task state machine. // new
type TaskState int32

// Outcome is how a task's last run ended. // new
type Outcome int32

// TransitionKind is the kind of a transition. // new
type TransitionKind int32

// TransitionPayload is the body of a transition event. // new
type TransitionPayload struct {
	Kind  TransitionKind
	Actor Actor
	// Version is the run a runner report is scoped to; 0 otherwise.
	Version int64
	// Reason is the failure detail of run_failed.
	Reason string
	// Runner and Workspace are set on create only.
	Runner, Workspace string
}

// Projection is the fold of a task's transitions. // new
type Projection struct {
	State   TaskState
	Version int64
	Outcome Outcome
}

// Apply applies tr and reports whether the state has an edge for it. // new
func (p *Projection) Apply(tr *TransitionPayload) bool

// Can reports whether the state has an edge for kind. // new
func (p Projection) Can(kind TransitionKind) bool

// Status returns the user-facing status. // new
func (p Projection) Status() TaskStatus

// Archived reports whether the state is an archived one. // new
func (p Projection) Archived() bool

// Fold folds the transitions among events onto the zero projection. // new
func Fold(events []*Event) Projection

// Task gains Projection; Status, Command and Archived go. // changed
type Task struct{ ...; Projection Projection }

type CommandPayload   // removed
type LifecyclePayload // removed
type TaskCommand      // removed
func (t *Task) CommandEvent(prev *Task) (*Event, bool) // removed
func (e RunnerEvent) LifecycleEvent(task *Task, from TaskStatus) (*Event, bool) // removed
```

**How it fits:** `taskservice`'s `record` names a `TransitionKind` instead of a `LifecycleKind`; `change` applies it to `Task.Projection`, writes the row and appends the `TransitionPayload`, and `writeCommandEvent` goes. `Task.Start`, `Cancel` and the rest become `Projection.Apply` calls, and `protoconv`'s `TaskActions` come from `Projection.Can`. `protoconv`'s event type switch gains a `TransitionPayload` arm and loses the lifecycle and command arms. The runner's `runnerstore` and the driver's `loop` call `Projection.Apply` on the `gritzv1.TransitionPayload` they convert back with `protoconv`.

### Mapping from today

Transitions, by the `taskservice` method that writes them:

- `Create` → `create`, followed by `start` unless the task was created as a draft. The runner and workspace move from the command event to `create`; they never change afterwards.
- `Update` with `Start`, `Attach` with `wake`, and `OpenShell` → `start`. `Update` without `Start` writes no transition (see Open Questions).
- `Restart` → `restart`.
- `Cancel` → `cancel`.
- `Reset` → `reset`.
- `Archive` → `archive`, `AutoArchive` → `auto_archive`, `Unarchive` → `unarchive`.
- `ApplyRunnerEvent`: `started` → `run_started`, `stopped` → `run_exited`, `failed` → `run_failed`, `reset` → `sandbox_reset` when a reset is pending; an automatic reset is not a transition.
- Command events have no replacement.

States, for the backfill:

| Status / command today | State |
| --- | --- |
| Draft | `Draft` |
| Pending / start, Pending / restart, at `v` | `PendingStart`, at `v` |
| Running | `Running` |
| Running / start | `RunningWithPendingStart` |
| Restarting / restart, at `v` | `PendingRestart`, at `v-1` |
| Cancelling / stop, entered by `cancelled` from Running | `PendingStop` |
| Cancelling / stop, entered by `cancelled` from Restarting, at `v` | `PendingStop`, at `v-1` |
| Cancelling / stop, entered by `sandbox_started` | `Fault` |
| Completed, Failed, Cancelled | `Done`, with that outcome |
| Completed, Failed, Cancelled / reset | `PendingReset`, with that outcome |
| any of the above, archived | the archived state for it |

The lifecycle event that entered Cancelling tells the three Cancelling rows apart: its kind and its `from_status`.

The timeline shows transitions. Its from and to statuses are no longer stored: the server folds the stream when it returns history and attaches the state before and after each transition.

## Implementation Plan

1. **Fold** — Delivers: `TaskState`, `Outcome`, `TransitionKind`, `TransitionPayload` and `Projection` in `internal/model`, with `Apply`, `Can`, `Status`, `Archived` and `Fold`. Nothing calls them yet. Depends on: nothing. Verifiable by: unit tests covering every cell of the transition table, blank cells included.
2. **State columns** — Delivers: a migration adding the projection's columns to `tasks`, backfilled from status, command, version and archived by the backfill table above; the store reads and writes them, and `UpdateTask` keeps them derived from today's fields, so nothing reads them for decisions yet. Depends on: (1). Verifiable by: the migration on a copy of production data, and store tests that every reachable status/command/archived combination maps to a state.
3. **Server decides by the fold** — Delivers: `model.Task`'s transition methods and `Can*` gates become calls into `Projection`, and the projection is authoritative; `Status`, `Command` and `Archived` are projected from it so lifecycle and command events keep being written as today. Command projection: PendingStart is `START v`; PendingStop, PendingRestart, Fault and ArchivedFault are `STOP v`; PendingReset is `RESET v`; anything else is none. `RESTART` is no longer issued, so a restart in place is a stop and then a start, which today's runner and driver already carry out. The behaviour changes in "What the states change" land here. Depends on: (2). Verifiable by: `model` and `taskservice` tests per edge, and the e2e suite, with restart-in-place and cancel-during-restart cases.
4. **Transition events** — Delivers: the `transition` payload in `gritz.proto`, `protoconv` and the store's payload decoding; `taskservice` appends one per accepted transition in the places named above, beside today's events and hidden from the timeline and from `get_my_task`. Depends on: (3). Verifiable by: `taskservice` tests asserting that folding a task's transitions reproduces its `tasks` row after each method.
5. **Backfill transitions** — Delivers: a migration that writes transitions into existing streams (see Trade-offs) and checks the fold against each `tasks` row. Depends on: (4). Verifiable by: the migration on a copy of production data, failing on any task whose fold disagrees.
6. **Runner folds transitions** — Delivers: `runnerstore` folds transitions into its `tasks` table instead of `TaskChanges`' command and archive events, and `TaskRunner.next` acts on the state, taking the workspace from `create`. Depends on: (5). Verifiable by: the `runnerstore` and runner tests, and the e2e suite.
7. **Driver folds transitions** — Delivers: the driver's `loop` acts on its folded state instead of the latest command event; its `RESTART` branch goes. Depends on: (5). Verifiable by: the `driverserver` tests and the e2e suite.
8. **Timeline renders transitions** — Delivers: the server attaches the state before and after each transition when it returns history; the web UI timeline (`webui/src/lib/timeline.ts`) and the `get_my_task` summary render transitions; the command badge becomes a state badge. Depends on: (5). Verifiable by: the timeline against a task that went through each edge, and `timeline.test.ts`.
9. **Drop lifecycle and command events** — Delivers: `taskservice` stops writing both and `writeCommandEvent` goes; a migration deletes both from existing streams and drops the `tasks` status, command and archived columns; `LifecyclePayload`, `CommandPayload`, `TaskCommand` and `Task.command` are deleted from the proto and the model. Depends on: (6), (7), (8). Verifiable by: the e2e suite, and a build with the deleted types gone.

## Trade-offs

**Restart in place costs a round trip.** Today the driver stops the old run and starts the new one itself. Here the old run's exit goes to the server, which records PendingStart at `v+1`, and only then does the driver start the new run. In exchange, a restart has no state of its own that can strand the task, the version always belongs to the live run, and the runner and driver only ever start from PendingStart.

**Carry the resulting state on each transition.** Stamping each transition with its resulting state and version would let a consumer read the latest event instead of folding, which is what command events do today. It is rejected because it records the same thing twice, the input and the outcome, and lets them disagree: an event's stored outcome is only right if the writer applied the same rules the reader would. Folding costs little: per-task streams are short, and both the runner and the driver already process the whole stream.

**Keep command events as a derived, internal stream.** Command events could stay as the runner's and driver's view, written from the fold. Layer (3) does exactly this for a while, so the runner and driver can move one at a time. As the end state it keeps today's mismatch in a new form: two event types to keep in step, one of which is a lossy summary of the other.

**Keep Completed, Failed and Cancelled as states.** They have identical outgoing edges, so splitting them triples the edges into and out of them (and into PendingReset and the archived states) without gating anything differently. The outcome is still projected, so the UI loses nothing.

**Make archived a flag.** Archived could stay a flag beside the state, as today. Making it part of the state turns "archived blocks start, restart and cancel" from a check in every gate into missing edges, and makes a run starting on an archived task its own state rather than a special case of `run_started`.

**Make a pending reset a flag.** The reset could stay a flag on `Done`, as the `RESET` command is today. A state of its own makes the edges it blocks (archive, a second reset) and the ones it doesn't explicit in the table, instead of a command check in `CanArchive` and `CanReset` that `CanStart` and `CanRestart` forgot.

**Backfill old streams rather than start fresh.** The runner and driver fold from the start of a stream, so a task created before (4) needs transitions for its whole history. Neither old event type is enough alone: wakes left no lifecycle event, and an `updated` with a rejected start records a start that never happened. Together they are: every command change wrote a command event, and every other transition wrote a lifecycle event, in the same transaction. The backfill groups the events each transaction wrote by `events.xid` (events from before that column share the migration's xid, and fall back to the task, adjacent ids and an equal `created_at`), maps each group to one transition (or none, for an `updated` that changed nothing or an automatic `sandbox_reset`), and checks that the fold reproduces the state the `tasks` row maps to. The alternative, archiving every live task at deploy and starting only new tasks on transitions, is simpler but interrupts running work.

## Open Questions

- **`none`.** Keep `none` as the zero-value state that `create` leaves, or treat `create` as a constructor so every stream starts in `Draft`? Nothing else depends on the choice; if `none` stays, is it named `none`, `Initial` or `New`?
- **`Fault` and `ArchivedFault`.** Keep them as states, or move to a **level-triggered runner**? It would compare what its folded state wants (a live run in PendingStart, Running and RunningWithPendingStart; none elsewhere) against whether it holds a run, and stop any run the state doesn't want; the server would reject `run_started` on Done and Archived, and both Fault states disappear. The runner is partly there already: it reports `stopped` itself for a stop no driver is open to report. The cost is that a run nobody asked for no longer appears in the timeline.
- **Duplicate `run_started` on RunningWithPendingStart.** Reject it and keep the pending start, or go to Running and drop it, as today?
- **`run_failed` on RunningWithPendingStart.** Go to Done (failed) and drop the pending start, as today, or to PendingStart at `v+1` like `run_exited`, since the start was asked for explicitly? A failing sandbox can't loop: run `v+1` fails too and lands in Done.
- **`start` and `restart` on PendingReset.** Reject them, so a wake on a task being reset is attached without starting it, or go to PendingStart at `v+1` and drop the reset, as today?
- **Changes that don't move the state.** A name or auto-archive update, and the runner's automatic reset, leave the state as it is. Record them as transitions every state loops on, or as an event type of their own that the runner and driver don't fold?
- **The shell session.** Should `OpenShell`'s session ride on its `start` transition, so the run's shell is in the stream the driver folds, or stay the `tasks.shell_session` column that `ClearShellSession` writes outside the stream?

## Affected areas

- `internal/model/task.go`, `internal/model/event.go`
- `proto/gritz/v1/gritz.proto` (`LifecyclePayload`, `CommandPayload`, `TaskCommand`, `Task.command`), `internal/protoconv/event.go`, `internal/protoconv/task.go`
- `internal/server/taskservice` (`transition.go`, `create.go`, `attach.go`, `runner.go`, `shell.go`)
- `internal/store` (task columns, `ListTasksDueForArchive`, payload decoding, migrations)
- `internal/runner/runnerstore`, `internal/runner/taskrunner.go`
- `internal/runner/driverserver/loop.go`
- `webui/src/lib/timeline.ts`, `webui/src/components/command-badge.tsx`

The API handlers, the event router, the scheduler and the archiver call `taskservice` and no longer change tasks themselves, so they need no change.
