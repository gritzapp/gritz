---
title: Service packages, starting with taskservice
description: Task creation and state changes are written straight to the store from the API server, the event router, the scheduler and the archiver, so the rules for changing a task are copied across a dozen call sites, and gritz server's wiring is a long hand-written function.
---

Issue: https://github.com/gritzapp/gritz/issues/2266

## Problem

A task changes in two steps: a method on `model.Task` decides the transition
(`Start`, `Cancel`, `Restart`, `Reset`, `Archive`, `Unarchive`,
`ApplyRunnerEvent`), and the caller writes the result. Writing it is the same
sequence everywhere: open a transaction, `GetTaskForUpdate`, authorize, clone
the task, apply, `UpdateTask`, append a `LifecyclePayload` event, append
`Task.CommandEvent(from)`, commit, then publish a `change` notification.
Creating a task is a second sequence: lock the task's agent with
`LockLiveAgent` so a concurrent `DeleteAgent` sees the new task, `CreateTask`,
then seed the stream. Each caller writes these itself, against `*store.Store`:

| Site | Change |
| --- | --- |
| [`apiserver.CreateTask`](https://github.com/gritzapp/gritz/blob/master/internal/server/apiserver/task.go) | create from an agent (draft or pending): agent lock, created + command + instruction events |
| `apiserver.UpdateTask` | name, auto-archive, instructions, `Start` |
| `apiserver.ArchiveTask`, `CancelTask`, `RestartTask` | one transition each |
| `apiserver.UnarchiveTask` | `Unarchive`, plus the agent lock |
| `apiserver.ResetSandbox` | `Reset`, recorded as `reset_requested` |
| [`apiserver.OpenShell`](https://github.com/gritzapp/gritz/blob/master/internal/server/apiserver/shell.go) | `Start` plus `ShellSession`, recorded as `restarted` |
| [`apiserver.SubmitRunnerEvents`](https://github.com/gritzapp/gritz/blob/master/internal/server/apiserver/runner.go) | `ApplyRunnerEvent`, sandbox lifecycle + command events |
| [`eventrouter.Router.create`](https://github.com/gritzapp/gritz/blob/master/internal/server/eventrouter/eventrouter.go) (from `Apply`, for a trigger) | create from an agent: agent lock, the trigger event, created + command events, the trigger's link, the agent's and the trigger's prompts |
| `eventrouter.Router.attach` (from `Apply`, for a delivery) | external event, and `Start` if the link kind's event entry wakes |
| [`scheduler.Scheduler.fire`](https://github.com/gritzapp/gritz/blob/master/internal/server/scheduler/scheduler.go) (from `Tick`) | create from an agent: agent lock, `model.Agent.Task` and `model.Agent.Events` (the agent's and the schedule's prompts), beside the schedule's advance |
| [`archiver.archive`](https://github.com/gritzapp/gritz/blob/master/internal/server/archiver/archiver.go) | auto-archive, guarded by the version it listed |
| [`server.New`'s `onShellClose`](https://github.com/gritzapp/gritz/blob/master/internal/server/server.go) | `ClearShellSession` |

The copies have already drifted:

- The three create paths build the task three ways (`apiserver` and the router
  inline, the scheduler with `model.Agent.Task`) and seed it three ways
  (`apiserver` and the router inline, the scheduler with
  `model.Agent.Events`). Each takes the agent lock on its own.
- A rejected transition is `Internal` in `CancelTask`, `RestartTask`,
  `ArchiveTask` and `UnarchiveTask`, and `FailedPrecondition` in `OpenShell`
  and `ResetSandbox`.
- Every copy builds its notification's resources and channel message
  differently.

The task state machine ([proposal](/proposals/draft/task-state-machine/), #2264)
would have to touch every site again, and so would the two router changes in
flight: schedules as events (#2535) and the `yield_to` race fix (#2558).

Wiring has a matching problem. `gritz server`'s `Action`
([`internal/command/server.go`](https://github.com/gritzapp/gritz/blob/master/internal/command/server.go))
builds about fifteen components by hand, in dependency order, and starts the
archiver, the scheduler and the HTTP server in their own goroutines.
`server.New` builds more on the inside (the shell registry, the API server, the
`TestEvent` router), and the four webhook servers (custom, GitHub, Atlassian,
PagerDuty) each build their own `eventrouter.Router`. The e2e harness
([`internal/e2e/harness/e2e.go`](https://github.com/gritzapp/gritz/blob/master/internal/e2e/harness/e2e.go))
repeats a subset of the same wiring.

## Design

### Service packages

A **service** is a package that owns the writes for one resource: it opens the
transaction, applies the domain rules, writes the rows and events, and
publishes the notifications. Transports (Connect handlers, webhook servers) and
workers (the archiver, the scheduler) call it. Below it, `internal/store` stays
a persistence layer with no rules. `model` keeps its pure decision methods
(`Task.Start`, `Task.Cancel`, ...), and the service is the only thing that
calls them on a stored task.

Services are server-only, so they live under `internal/server/`, beside
`apiserver`, `eventrouter`, `scheduler` and `archiver`, and are named
`<resource>service` so they don't read as transports.

The service is write-side only. Reads (`GetTask`, `ListTasksPage`,
`ListRunnerEvents`, the router's `Plan`) stay on the store: they have no rules
to share.

The first service is `internal/server/taskservice`. Other resources follow the
same shape later (see [Follow-ups](#follow-ups)); this proposal moves tasks
only.

### Transactions

The callers don't all need the same transaction. Most handlers change one task
and nothing else. Others change a task beside writes or locks of their own:

- the scheduler fires a batch of schedules and advances each one in the
  transaction that claimed them;
- the `yield_to` race fix (#2558) takes an advisory lock and re-checks claim
  holders in the router's create transaction, before the task is created;
- schedules as events (#2535) routes an event inside the scheduler's claim
  transaction (see [Routing inside a caller's transaction](#routing-inside-a-callers-transaction)).

So the service has one entry point, `InTx`, and every change is a method on the
`Tx` it hands out. `InTx` begins the transaction, runs the callback, commits if
the callback returns nil, and only then publishes the notifications the changes
queued. Callers no longer write `return tx.Commit()` or publish anything
themselves. A caller's own writes and locks go through `Tx.SQL()` and the store
as before, and a caller with a notification of its own (the scheduler's
"agent updated") queues it with `Tx.Notify`, so it is published after commit
too. There is one path, not a with-tx and a without-tx variant of each method.

The same contract applies to every caller: publish after commit, so a
subscriber never sees a change that rolled back. Today the scheduler does this
by collecting notifications through its tick; the handlers publish after
`WithTx` returns, which is the same thing, written out by hand at each site.

### Routing inside a caller's transaction

The router's `Apply` is best-effort: each delivery (`attach`) and each trigger
creation (`create`) runs in a transaction of its own, and one that fails is
logged without stopping the rest. Schedules as events (#2535) needs `Apply`
inside the scheduler's claim transaction, so an occurrence's task and its
`next_run_at` advance commit together, while each delivery and creation stays
best-effort. That proposal adds `Router.ApplyTx` with savepoints for it. This
design is the mechanism `ApplyTx` builds on, instead of one of its own:

- After layer (5), `attach` and `create` take a `*taskservice.Tx` and open no
  transaction. `Apply` runs each in its own `Tasks.InTx`, so its behaviour
  doesn't change.
- `ApplyTx(ctx, tx *taskservice.Tx, input, plan)` runs each of them under
  `tx.Savepoint`, which issues `SAVEPOINT`, runs the callback, and on error
  issues `ROLLBACK TO SAVEPOINT` and drops the notifications queued since the
  savepoint. A failed delivery or creation is logged and undone alone, and the
  scheduler's transaction stays usable.
- The notifications of the deliveries and creations that succeeded are already
  queued on the scheduler's `Tx`, and `InTx` publishes them after the tick
  commits. `ApplyTx` doesn't return notifications, and `Tick` stops collecting
  them.

`Tx.Savepoint` is specified here so #2535 can be rewritten on top of it, and is
delivered with `ApplyTx` in #2535's first layer: nothing in this plan calls it.

The `yield_to` fix (#2558) fits the same shape. `Router.create`'s body becomes
a callback on a `taskservice.Tx`, so the advisory lock (`pg_advisory_xact_lock`
through `tx.SQL()`) and the claim re-check are router code that runs before
`tx.Create`, in the same transaction. `taskservice` knows nothing about claims
and takes no locks beyond the agent lock and the task rows, so it puts no
constraint on where the router takes its lock. Under `ApplyTx`, a successful
creation holds the lock until the scheduler's transaction commits, which is
what the re-check needs.

### Actors and authorization

The handlers authorize in two steps: a coarse `AllowOp` gate before the
transaction, then `Scopes.Allow(OpTaskWrite, task.ScopeAttr()...)` against the
row loaded `FOR UPDATE`. The coarse gate stays in the handler; it needs no row.
The instance check moves into the service, because the service is what loads the
row.

`CreateTask` is the exception: there is no row yet, so it authorizes
`OpTaskCreate` on the agent's workspace and runner before the transaction, and
that stays in the handler with the agent read, the workspace read,
`taskvar.Resolve` and `CheckFeatures`.

Each change takes an `Actor`: who to record on the lifecycle event, who to stamp
on the notification (`UserID`, `ClientID`), and, for a user, the scopes to check
the task against. A server-internal actor (router, schedule, archiver) carries
no scopes and is not checked. Scopes are a pointer, so an authenticated caller
with an empty scope list is denied, never mistaken for a system actor.

### Errors

The service returns four sentinel errors (wrapped, with today's messages):
`ErrNotFound`, `ErrPermissionDenied`, `ErrInvalidTransition` and
`ErrAgentDeleted`. The handlers map them to the Connect codes they return
today:

- `ErrNotFound` → `NotFound`;
- `ErrPermissionDenied` → `PermissionDenied` ("cannot write task", or "cannot
  submit runner events");
- `ErrInvalidTransition` → `Internal`, except `FailedPrecondition` in
  `OpenShell` and `ResetSandbox`;
- `ErrAgentDeleted` (the agent lock found no live agent) → `NotFound` ("agent
  %d not found") in `CreateTask`, `FailedPrecondition` in `UnarchiveTask`.

A rejected transition is the caller's error, not the server's, so every
`ErrInvalidTransition` comes to map to `FailedPrecondition`: cancelling a finished
task or archiving a running one stops reporting `Internal`. That changes what
clients see, so it is its own `fix:` step (3), right after the user transitions
move, and the move itself stays behaviour-preserving. Once every handler maps
the sentinel the same way, the mapping is one shared function in `apiserver`.

### What moves where

- **Create.** `Tx.Create` takes the agent and the task's seed and writes, in
  today's order: the agent lock, the row, the trigger external event (router
  only), the `created` lifecycle event, the command event, the link and its
  event (router only), then one instruction event per instruction. Without a
  trigger or a link, that is exactly the order `CreateTask` and the scheduler
  write now, and with them it is exactly the router's. The task's attributes
  come from `model.Agent.Task`, and `Create` sets `Status`, `Command` and
  `Version` from `Draft`, so the three hand-built tasks become one.
  `model.Agent.Events` is deleted. Instructions are the caller's: `CreateTask`
  passes the request's (the web UI pre-fills the agent's prompt), and the router
  and the scheduler pass the agent's prompt followed by the trigger's or the
  schedule's. `CreateParams.Variables` replaces the agent's variables when set,
  which only `CreateTask` does, with the resolved ones.

  The two kinds of create differ on purpose. `CreateTask` has a caller to
  return an error to, so before the transaction it re-checks the agent against
  its workspace (`taskvar.Resolve`, `CheckFeatures`), which may have changed
  since the agent was saved, and rejects the request with
  `FailedPrecondition`. A trigger or a schedule has nobody to tell, so the task
  is created with the agent's variables as saved and fails on the runner,
  where the error shows on the task. `Create` keeps the split: the re-check
  stays in the handler, and `Create` stores whichever variables it is given.
- **User transitions.** `CancelTask`, `RestartTask`, `ArchiveTask`,
  `UnarchiveTask`, `ResetSandbox` and `UpdateTask` become a coarse gate, one
  `Tx` call and error mapping. `Unarchive` takes the agent lock. The
  notifications and channel messages they build (for example "Task %d restart
  requested.") move with them.
- **Shell.** `OpenShell` calls `Tx.OpenShell`, which keeps the terminal-status
  precondition and sets `ShellSession` in the same transaction. Seeding the
  rendezvous (`shells.Seed`) stays in the handler, after `InTx` returns.
  `onShellClose` calls `Tx.ClearShellSession`.
- **Runner events.** `SubmitRunnerEvents` keeps its per-event loop and runs one
  `InTx` per event. `Tx.ApplyRunnerEvent` does the fold, the sandbox lifecycle
  and command events, the terminal `TaskStatus`/channel message, the
  `Ignore`-on-rejection notification and the "runner event received" log line.
- **Router.** `Router` gets a `Tasks *taskservice.Service` field; its `Store`
  field stays for `Plan`'s reads. `create` takes a `*taskservice.Tx` and calls
  `Tx.Create` with the trigger event, the trigger's link and the prompts.
  `attach` takes a `*taskservice.Tx` and calls `Tx.Attach`, which writes the
  external event and, when it wakes, starts the task; the "woken by event"
  channel message and the no-wake notification move with it. A wake writes no
  lifecycle event, as today: the external event already shows why the task
  woke. `Apply` runs each
  in its own `Tasks.InTx`. `Plan`, `Route`, `RouteOutcome` and
  `OnRouteOutcome` don't change, so neither do `TestEvent` and the webhook
  servers' callers.
- **Scheduler.** `Tick` runs its batch in one `InTx`. `ClaimDueSchedules`,
  `GetAgent` and `AdvanceSchedule` go through `tx.SQL()`. `fire` takes a
  `*taskservice.Tx`, calls `Tx.Create`, and queues the "agent updated"
  notification with `Tx.Notify`; it no longer returns a notification, and
  `Tick` no longer publishes. `scheduler.Store` loses `WithTx`, `CreateTask`,
  `CreateEvent` and `LockLiveAgent`.
- **Archiver.** `archive` becomes `Tx.AutoArchive(ctx, ref, version)`, which
  keeps the version guard and reports whether it archived.

Each transition method is a thin wrapper over one private helper that does the
shared sequence: load the row `FOR UPDATE`, authorize, clone, apply, write the
row, write the lifecycle and command events, and queue the notification. That
helper is where the state machine plugs in (see below).

Log lines like "task created" and "task cancelled" move into the service along
with the writes.

### API

```go
package taskservice // github.com/gritzapp/gritz/internal/server/taskservice

// ErrNotFound reports that the task does not exist in the org.
var ErrNotFound = errors.New("task not found")

// ErrPermissionDenied reports that the actor's scopes do not allow the change.
var ErrPermissionDenied = errors.New("permission denied")

// ErrInvalidTransition reports that the task's state does not allow the change.
var ErrInvalidTransition = errors.New("invalid transition")

// ErrAgentDeleted reports that the task's agent is deleted.
var ErrAgentDeleted = errors.New("agent deleted")

// Options configures a Service.
type Options struct {
	Log       *slog.Logger
	Store     *store.Store
	Publisher pubsub.Publisher
}

// Service makes every change to a task and the events that record it.
type Service struct{ ... }

// New returns a Service.
func New(opts Options) *Service

// InTx runs f in one transaction, commits it if f returns nil, then publishes the notifications queued in it.
func (s *Service) InTx(ctx context.Context, f func(tx *Tx) error) error

// Tx is a transaction in which tasks are changed.
type Tx struct{ ... }

// SQL returns the underlying transaction, for the caller's own writes and locks beside its task changes.
func (tx *Tx) SQL() *sql.Tx

// Notify queues a notification of the caller's own, published with the changes' after commit.
func (tx *Tx) Notify(n model.Notification)

// Savepoint runs f under a savepoint, rolling back to it and dropping the notifications queued since if f fails.
// Delivered with Router.ApplyTx (#2535).
func (tx *Tx) Savepoint(ctx context.Context, f func() error) error

// Actor is who makes a change.
type Actor struct {
	// Actor is recorded on the lifecycle events the change writes.
	Actor model.Actor
	// UserID and ClientID are stamped on the change's notification.
	UserID   string
	ClientID string
	// Scopes, when set, must allow the change on the task.
	Scopes *authscope.Scopes
}

// User returns the Actor for an authenticated caller.
func User(u *apiauth.UserInfo) Actor

// RouterActor, ScheduleActor and ArchiverActor are the server-internal actors.
var (
	RouterActor   = Actor{Actor: model.RouterActor}
	ScheduleActor = Actor{Actor: model.ScheduleActor}
	ArchiverActor = Actor{Actor: model.RunnerActor}
)

// Ref names a task within an org.
type Ref struct {
	ID    int64
	OrgID int64
}

// CreateParams describes a task to create from an agent.
type CreateParams struct {
	Agent *model.Agent
	Name  string
	// Variables, when set, replace the agent's.
	Variables map[string]string
	// Draft creates the task without starting it.
	Draft bool
	// Trigger, when set, is the external event that caused the task, written first.
	Trigger *model.ExternalPayload
	// Link, when set, is linked to the task before its instructions.
	Link *model.Link
	// Instructions seed the task's stream.
	Instructions []model.InstructionPayload
	// ChannelMessage replaces the default "Task N created on runner/workspace." line.
	ChannelMessage string
}

// Create locks the agent, creates a task of it and seeds its stream.
func (tx *Tx) Create(ctx context.Context, a Actor, p CreateParams) (*model.Task, error)

// UpdateParams is a partial update; zero fields are left alone.
type UpdateParams struct {
	Name            string
	AutoArchive     *time.Duration
	AddInstructions []model.InstructionPayload
	// Start starts the task after the instructions are added.
	Start bool
}

// Update changes a task's attributes and optionally starts it.
func (tx *Tx) Update(ctx context.Context, a Actor, ref Ref, p UpdateParams) (*model.Task, error)

// Cancel cancels a task.
func (tx *Tx) Cancel(ctx context.Context, a Actor, ref Ref) (*model.Task, error)

// Restart restarts a task.
func (tx *Tx) Restart(ctx context.Context, a Actor, ref Ref) (*model.Task, error)

// Reset asks the task's runner to delete its sandbox.
func (tx *Tx) Reset(ctx context.Context, a Actor, ref Ref) (*model.Task, error)

// Archive archives a task.
func (tx *Tx) Archive(ctx context.Context, a Actor, ref Ref) (*model.Task, error)

// Unarchive unarchives a task of a live agent.
func (tx *Tx) Unarchive(ctx context.Context, a Actor, ref Ref) (*model.Task, error)

// AutoArchive archives a task if it is still at version, reporting whether it did.
func (tx *Tx) AutoArchive(ctx context.Context, ref Ref, version int64) (bool, error)

// OpenShell starts a finished task with the given debug-shell session.
func (tx *Tx) OpenShell(ctx context.Context, a Actor, ref Ref, session string) (*model.Task, error)

// ClearShellSession clears a closed debug-shell session from its task.
func (tx *Tx) ClearShellSession(ctx context.Context, session string, orgID int64) error

// Attach appends an external event to a task and starts it if the event wakes.
func (tx *Tx) Attach(ctx context.Context, ref Ref, ev *model.ExternalPayload, wake bool) (*model.Event, error)

// ApplyRunnerEvent folds a runner's report into its task, reporting whether it was accepted.
func (tx *Tx) ApplyRunnerEvent(ctx context.Context, a Actor, ev *model.RunnerEvent) (bool, error)
```

```go
package scheduler // github.com/gritzapp/gritz/internal/server/scheduler

// Store is the subset of *store.Store the scheduler uses.
type Store interface {
	ClaimDueSchedules(ctx context.Context, tx *sql.Tx, limit int) ([]*model.Schedule, error)
	AdvanceSchedule(ctx context.Context, tx *sql.Tx, id int64, orgID int64, adv store.ScheduleAdvance) error
	GetAgent(ctx context.Context, tx *sql.Tx, orgID, id int64) (*model.Agent, error)
	// WithTx, CreateTask, CreateEvent, LockLiveAgent: removed
}

// Options configures the Scheduler.
type Options struct {
	Tasks *taskservice.Service // new; replaces Publisher
	// Store, Interval, BatchSize, Log unchanged
}

// fire creates the task for one occurrence of sched in tx and advances it.
func (s *Scheduler) fire(ctx context.Context, tx *taskservice.Tx, sched *model.Schedule) error // changed: takes a taskservice.Tx, returns no notification
```

```go
package eventrouter // github.com/gritzapp/gritz/internal/server/eventrouter

type Router struct {
	Tasks *taskservice.Service // new
	// Log, Store, Publisher, Registry, OnRouteOutcome unchanged
}

func (r *Router) attach(ctx context.Context, tx *taskservice.Tx, d Delivery, input InputEvent) (*model.Event, error) // changed: joins tx
func (r *Router) create(ctx context.Context, tx *taskservice.Tx, input InputEvent, match TriggerMatch) (*model.Task, *model.Event, error) // changed: joins tx
```

`Router.Publisher` stays only until (5) moves the last publish into the
service; it is removed there.

```go
package archiver // github.com/gritzapp/gritz/internal/server/archiver

type Options struct {
	Tasks *taskservice.Service // new; replaces Publisher
	// Store stays, for ListTasksDueForArchive
}
```

```go
package model // github.com/gritzapp/gritz/internal/model

// removed
func (a *Agent) Events(task *Task, actor Actor, prompt string) []*Event
```

`apiserver.Options`, `server.Options`, `customserver.Options`,
`githubserver.Options`, `atlassianserver.Options` and
`pagerdutyserver.Options` each gain `Tasks *taskservice.Service`.

**How it fits:** `gritz server` (and the e2e harness) constructs one
`taskservice.Service` from the store and the publisher it already has, and
passes it to `server.New`, the webhook servers, the archiver and the scheduler.
`server.New` passes it to the API server and to the router it builds for
`TestEvent`, and its `onShellClose` uses it. The webhook servers pass it to the
routers they build. Handlers keep the coarse scope gate and error mapping, and
call `Tasks.InTx`. The router calls `InTx` once per delivery and creation, and
the scheduler once per tick, with its claim and advance beside the creations.

### Tests

Tests go through the existing public surfaces. The refactor is verified by the
suites that already exercise these paths. Their assertions don't change; only
the construction of a `Router`, `Archiver` or `Scheduler` gains a `Tasks` field:

- `internal/e2e/api`: `task_test`, `lifecycle_test`, `command_test`,
  `taskscope_test`, `shell_test`, `reset_test`, `runner_test`, `publish_test`,
  `schedule_test`, `agent_test`, `event_test`, `custom_event_test`,
  `github_test`, `pagerduty_test` and `test_event_test`;
- `internal/server/eventrouter`'s `route_test`, `internal/server/archiver`'s
  `Tick` tests, and the runner scenarios in `internal/e2e/scenario`.

`taskservice` gets no unit tests of its own that duplicate these. The one
change to tests: `internal/server/scheduler`'s `Tick` tests use a `StoreMock`
that stubs `WithTx`, `CreateTask`, `CreateEvent` and `LockLiveAgent`. They
move to `teststore`, like the archiver's, and `store_moq_test.go` and the
`go:generate` line go away.

### Relation to the task state machine

The [task state machine proposal](/proposals/draft/task-state-machine/)
(#2264) changes *what* a task change writes: one `transition` event, with
state as a fold, instead of a lifecycle event beside a command event. This
proposal changes *where* that write happens. They fit together:

- **The `Tx` methods are the transition kinds.** `Create` is `create` (plus
  `start`), `Update` with `Start`, `Attach` with a wake and `OpenShell` are
  `start`, `Restart` is `restart`, `Cancel` is `cancel`, `Archive`,
  `AutoArchive` and `Unarchive` are their kinds, and `ApplyRunnerEvent` is the
  `run_*` kinds. `Reset` has no kind in that proposal yet; whatever it becomes
  lives in the same helper. "A rejected input writes nothing" is already the
  service's `ErrInvalidTransition` (or `ApplyRunnerEvent`'s `false`). The state
  machine's open question about name updates is whether `Update` without
  `Start` is a transition.
- **The fold plugs into one helper.** The state machine's layer 2 ("append a
  transition at every site that changes a task: task API, shell, runner events,
  event router, archiver, schedules") and layer 5 ("stop writing lifecycle and
  command events") each touch the fourteen sites in the table above. With the
  service in place, each touches the private helper and `Create` in
  `taskservice` and nothing else. Its backfill check ("folding a task's
  transitions reproduces its row after each RPC") has a single write path to
  check.

**taskservice comes first.** It is mechanical and changes no behaviour, so its
layers are small and safe to land. Landing the state machine first would rewrite
the fourteen sites once for transitions and then again to move them into the
service, and its reviewers would read fourteen copies of the same change. The
state machine's open questions don't block the service: its API is shaped by
the transition kinds, which that proposal has settled. Its states and table are
still open, but they live inside the helper. The same holds for schedules as
events (#2535), which is on hold behind this proposal and lands on its
layer (5).

### fx

[go.uber.org/fx](https://pkg.go.dev/go.uber.org/fx) is a reflection-based
dependency injection framework: components register constructors
(`fx.Provide`), fx builds them in dependency order, and `fx.Lifecycle` hooks
start and stop them.

**What it would replace in `gritz server`:**

- the ordering in `Action`: `store.New`, the user resolver, `apiauth.New`,
  `oauthflow.New`, `pubsub.NewLocalPubSub`, `notifyserver.New`, the four webhook
  servers, `server.New`, and now `taskservice.New`, become `fx.Provide` entries;
- the archiver's, the scheduler's and the HTTP server's `go func` blocks, the
  `signal.NotifyContext`, and the 30s `Shutdown`, which become `OnStart`/`OnStop`
  hooks and `app.Run()`;
- `defer db.Close()` and the OpenTelemetry shutdown, which become `OnStop` hooks.

**What it would not replace:**

- flag parsing: urfave/cli stays and supplies a config value;
- the conditional parts: GitHub and Atlassian when their client IDs are set,
  the archiver and the scheduler when their poll interval is non-zero, and the
  `--no-auth` dev user and key. These become `fx.Options` assembled with the
  same `if` statements, or optional dependencies. The typed-nil interface trap
  `server.New` already guards against (`apiOpts.GitHub`) becomes easier to hit
  with optional injection;
- `server.New`'s own internal wiring (the shell registry, the API server, the
  `TestEvent` router), unless it is split into providers too.

**What it costs:**

- **Errors move from compile time to start-up.** A missing or duplicate
  provider is a runtime error with a `dig` trace. It takes an `fx.ValidateApp`
  test to get that back before deploy.
- **Constructors don't fit as they are.** Every component takes an `Options`
  struct with optional fields defaulted by `cmp.Or`. Each needs an adapter
  function or an `fx.In` struct, which ties the package to fx.
- **Wiring is no longer readable top to bottom.** "Who builds X, from what" is
  answered by searching for providers of a type, not by reading one function.
- **New dependencies:** `go.uber.org/fx` and `go.uber.org/dig` (`zap` is already
  indirect). A slog-backed `fxevent` logger is needed to keep its start-up log
  out of a second format.
- **Lifecycle details:** `OnStart` hooks have a start timeout, so
  `ListenAndServe` and the workers still run in goroutines started by the hooks.

**What it would buy:** the e2e harness could build the server from the same
module as `gritz server` (`fxtest.New(t, ...)`, swapping in `teststore` and the
`Wrap` hook with `fx.Decorate`) instead of keeping a second wiring list in step.
That is the strongest argument for fx, and it grows with each service.

**Recommendation: don't adopt fx now.** The graph is about fifteen nodes, built
once, in one function. The taskservice adds one node and about five edges, which
plain constructors handle in a few lines. Paying for fx's runtime errors,
adapters and indirection to save that isn't worth it yet. Revisit fx when
follow-up services make the harness and `gritz server` wiring lists hard to keep
in step, or when `Action` no longer reads top to bottom. The decision is
separable: nothing in the taskservice depends on how it is constructed, and if
fx is adopted later, `taskservice.New(Options)` becomes one more provider.

A smaller step that doesn't need fx can go with the taskservice wiring: build
one `eventrouter.Router` in `gritz server` and pass it to the webhook servers
and `server.New`, instead of five `&eventrouter.Router{...}` literals that each
need `Tasks` added. That is listed as an optional layer below.

### Follow-ups

Not part of this plan, but they would use the same shape once `taskservice`
has set it:

- **Schedules**: the scheduler's claim/advance half and the schedule writes in
  `apiserver/agent.go` (a `scheduleservice` calling `taskservice.Tx.Create`, or
  routing through `ApplyTx` once #2535 lands);
- **Links**: `apiserver.CreateLink` and the router's create both write the
  `task_links` row and its event;
- **Orgs, members and keys**: `apiserver/org.go`, `apiserver/key.go`, and the
  user resolver's provisioning;
- **Events**: instruction and report events written outside a task change
  (`apiserver/log.go`'s report).

## Implementation Plan

Every layer but (3) is behaviour-preserving: the existing suites pass with the
same assertions, and only their construction of the moved components changes,
plus the scheduler test move in (4). (3) is the one change clients see, kept
apart so it is reviewed as one.

1. **taskservice with Create, for the API** — Delivers:
   `internal/server/taskservice` with `Service`, `InTx`, `Tx`, `Notify`,
   `Actor`, `Ref`, the error sentinels and `Create` (agent lock included).
   `apiserver.CreateTask` calls it. `gritz server`, `server.New` and the e2e
   harness construct and pass the service. Depends on: nothing. Verifiable by:
   `internal/e2e/api` `task_test`, `taskscope_test`, `agent_test` and
   `publish_test`.
2. **User transitions** — Delivers: `Update`, `Cancel`, `Restart`, `Reset`,
   `Archive`, `Unarchive` and the shared private helper. The six `apiserver`
   handlers call them, keeping today's error codes. Depends on: (1).
   Verifiable by: `lifecycle_test`, `command_test`, `taskscope_test`,
   `reset_test`, `agent_test` (unarchiving a deleted agent's task), and the
   runner scenarios that restart and cancel.
3. **`FailedPrecondition` for rejected transitions** (`fix:`) — Delivers: one
   error mapping in `apiserver` that turns every `ErrInvalidTransition` into
   `FailedPrecondition`, used by every task handler; `CancelTask`,
   `RestartTask`, `ArchiveTask` and `UnarchiveTask` stop returning `Internal`
   for a task whose state doesn't allow the change. Depends on: (2).
   Verifiable by: `lifecycle_test` asserting `FailedPrecondition` for
   cancelling a finished task, archiving a running one, and unarchiving one
   that isn't archived.
4. **Scheduled creates** — Delivers: `fire` on a `taskservice.Tx`, `Tick` in
   one `InTx`, and the smaller `scheduler.Store`. `model.Agent.Events` is
   deleted, and the scheduler's `Tick` tests move from `StoreMock` to
   `teststore`. Depends on: (1). Verifiable by: the scheduler tests and
   `internal/e2e/api` `schedule_test`.
5. **Router** — Delivers: `Tx.Create` with `Trigger` and `Link`, and
   `Tx.Attach`. `Router.create` and `Router.attach` take a `taskservice.Tx`,
   `Apply` runs each in its own `InTx`, and `Router` gains `Tasks` (and loses
   `Publisher`), threaded through `customserver`, `githubserver`,
   `atlassianserver`, `pagerdutyserver` and `server.New`. Depends on: (2)
   (`Attach` wakes through the helper). Verifiable by: `eventrouter`'s
   `route_test`, and `internal/e2e/api` `custom_event_test`, `event_test`,
   `github_test`, `pagerduty_test` and `test_event_test`.
6. **Runner events and shell** — Delivers: `ApplyRunnerEvent`, `OpenShell` and
   `ClearShellSession`. `SubmitRunnerEvents`, `OpenShell` and `onShellClose`
   call them. Depends on: (2). Verifiable by: `internal/e2e/api` `runner_test`
   and `shell_test`, and the `internal/e2e/scenario` suite.
7. **Archiver** — Delivers: `AutoArchive`. `archiver.archive` calls it, and
   `archiver.Options.Publisher` is removed. Depends on: (2). Verifiable by: the
   archiver's `Tick` tests.
8. **One router (optional)** — Delivers: `gritz server` and the harness build one
   `eventrouter.Router` and pass it to the webhook servers and `server.New`,
   replacing the five literals. Depends on: (5). Verifiable by: the same suites
   as (5). **Not done:** layers (1) to (7) landed (#2566, #2568, #2569, #2570,
   #2571, #2577, #2579); this one was deliberately left out, and each webhook
   server and `server.New` still builds its own `eventrouter.Router`.

(3) to (7) are independent of each other once their dependency has landed, and
can be reviewed in parallel. Once (2) and (4) to (7) have landed, every task
write goes through `taskservice`; nothing enforces that beyond review, which
has one obvious place to point at.

Work that lands on top of this plan:

- **Schedules as events (#2535)** after (4) and (5): `Tx.Savepoint` and
  `Router.ApplyTx` as described above, then `fire` routing through them.
- **The `yield_to` race fix (#2558)** after (5), as router code inside
  `create`'s `taskservice.Tx`. If it lands first, (5) carries its lock and
  re-check over unchanged.
- **The state machine's layer 2** after (2) and (4) to (7).

If fx is adopted later, it is its own stack: an fx module for `gritz server`
with an `fx.ValidateApp` test; then lifecycle hooks replacing the goroutines and
the shutdown; then the e2e harness building from the same module with
`fxtest`.

## Trade-offs

**Methods on `Tx` rather than on `Service`.** Single-call methods on `Service`
(`s.tasks.Cancel(ctx, ...)`) would read one line shorter in the handlers. But
the scheduler (and, with #2535, the router inside it) needs several writes in
one transaction, so a `Service` method set would need a second, tx-taking
variant of `Create` and `Attach`, plus a way to defer their notifications until
the caller commits. One surface with `InTx` covers both, and the "publish after
commit" rule lives in one place.

**`tx *sql.Tx` parameters, like the store.** The store's convention (nil opens
a transaction, non-nil joins one) could carry over. Then each method would have
two behaviours, and a caller that passes its own transaction would have to
collect and publish the notifications itself, which is the duplication this
removes. It is also what #2535's `ApplyTx` would have had to do, returning
`[]model.Notification` for the scheduler to publish.

**Savepoints in the service rather than the router.** `ApplyTx` could issue
`SAVEPOINT` itself through `tx.SQL()`. It would then also have to undo the
notifications a failed delivery queued, which only the `Tx` can do. Keeping
`Savepoint` on the `Tx` keeps rows and notifications rolled back together.

**Authorization in the service.** The instance check could stay in the handlers
if the service took a `func(*model.Task) error` hook. Every user-facing caller
would pass the same hook, and the router, scheduler and archiver would pass
nil. `Actor` names that distinction instead. The coarse `AllowOp` gate stays in
the handlers because it needs no row.

**The agent lock in `Create`.** Each create path takes `LockLiveAgent` today, so
a concurrent `DeleteAgent` sees the new task. Moving it into `Create` makes it
impossible to forget, at the price of one more sentinel (`ErrAgentDeleted`)
that two handlers map differently.

**An interface for the service.** Callers take `*taskservice.Service`, not an
interface: everything that uses it is tested against `teststore`, so there is
nothing to mock. That is also why the scheduler's store mock goes away.

**Moving the decision methods off `model.Task`.** `Start`, `Cancel` and the rest
could move into the service too. They are pure and the runner side reads the
same model, and the state machine will replace them with the fold anyway, so
they stay where they are.

## Open Questions

None. The questions raised in review are settled in the design above.
