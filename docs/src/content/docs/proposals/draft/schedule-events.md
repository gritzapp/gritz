---
title: Schedules as an event source
description: Schedules create tasks directly instead of going through the event router, so they can't dedupe, wake a running task, or be fired on demand.
---

Issue: https://github.com/gritzapp/gritz/issues/2534

Extracted from the agent-to-agent proposal
([#2510](https://github.com/gritzapp/gritz/pull/2510), issue
[#2509](https://github.com/gritzapp/gritz/issues/2509)), to be implemented
first. That proposal makes gritz a source of events about its own resources;
this one does it for schedules alone, and lays down the `gritz` source, the
`gritzevents` package and the router changes the agent-to-agent work then
builds on.

## Problem

A schedule creates a task of its agent on a cron, and nothing else. It never
goes through the event router, so it gets none of what triggers and link kinds
give every other source:

- **No dedupe.** Every occurrence creates a new task, even while the last one
  is still running. A trigger can skip with `yield_to` while a task holds a
  claim on its resource, but a schedule has no resource to hold a claim on.
- **No waking a running task.** A task can't be woken on a cron. Links deliver
  events, and a schedule emits none and has no URL to link to.
- **No "fire this schedule now".** `RunSchedule` was removed in #2421. The
  agent's **Run** button opens a task of the agent, which skips the schedule's
  prompt and anything else an occurrence would do.
- **Two paths that create tasks.** `scheduler.fire` builds and seeds the task
  itself, next to `eventrouter.Router.create`, so what one learns (links,
  claims, conditions) the other doesn't.

### Today's code

- **Scheduler.** [`scheduler.Tick`](https://github.com/gritzapp/gritz/blob/master/internal/server/scheduler/scheduler.go)
  runs in one `taskservice.Service.InTx` transaction: it claims due schedules
  with `ClaimDueSchedules` (`FOR UPDATE SKIP LOCKED`, oldest `next_run_at`
  first) and, for each, `fire` reads the agent, creates the task with
  `taskservice.Tx.Create` (which share-locks the agent with `LockLiveAgent`)
  as `ScheduleActor`, and calls `AdvanceSchedule` (`last_run_at`,
  `last_task_id`, `next_run_at`). A fire that fails rolls back the whole
  tick, and its schedules stay due. The `taskservice.Tx` queues the
  notifications and publishes them after commit.
- **Schedules** (`model.Schedule`, edited inside the agent since
  [agent schedules](/proposals/implemented/agent-schedules/)) have an `ID`,
  `AgentID`, an optional `Name` (the name of every task they create), a cron
  spec, `Enabled`, a `Prompt` added in #2437, and run state. Nothing makes
  names unique within an agent.
- **Router.** [`eventrouter.Router`](https://github.com/gritzapp/gritz/blob/master/internal/server/eventrouter/eventrouter.go)
  `Plan` loads the agents of `input.Orgs` (`ListAgentsForEvent`, which marks
  each org `IsMember` by `input.UserID`), delivers to subscribed links on the
  event's canonical URL, and picks each agent's first matching trigger, which
  yields while a task holds one of its `yield_to` claims on the URL. `Apply`
  writes the plan best-effort: each delivery (`taskservice.Tx.Attach`) and
  each creation (`Router.create`, then `Tx.Create`) runs in its own
  `Tasks.InTxValue` transaction, and a failure is logged and skipped. Its
  callers are `Route` (the webhooks) and `TestEvent`'s fire mode. `create`
  leaves the task unnamed and records `RouterActor` on its created event.
- **Sources** register link and event types into
  `eventrouter.DefaultSchemaRegistry` from `init` (`githubserver`,
  `atlassianserver`, `pagerdutyserver`, `customserver`). An event type with
  `Public` set arrives with no actor, and only `public` triggers and link-kind
  entries can select it (`validatePublic`).
- **Links.** `CreateLink` (`apiserver.subscribeLink`) requires a kind of the
  task's agent and canonicalizes the URL with the kind's link type; it
  doesn't check that the resource exists.

## Design

A schedule becomes a clock. On each occurrence it emits one `schedule.fired`
event on its own URL, `gritz://schedule/<id>`, and creates nothing itself.
Agents turn it into tasks with triggers; tasks hear it through links. The
scheduler keeps its claim and its exactly-once guarantee by routing the event
inside the claim transaction.

### The `gritz` source

A new package, `internal/server/gritzevents`, registers source `gritz` into
`DefaultSchemaRegistry` the way the other sources do:

| Link type | Canonical URL | Label |
| --- | --- | --- |
| `gritz.schedule` | `gritz://schedule/<id>` | gritz: Schedule |

| Event type | Link types | Attrs |
| --- | --- | --- |
| `schedule.fired` | `gritz.schedule` | `schedule` (the schedule's name), `url` |

The event's `Description` is `Schedule "<name>" fired` and its `Data` is
empty: what the occurrence asks for is the trigger's prompt. Schedule IDs are
global, so the URL carries no org; routing is scoped by the event's `Orgs`,
which is always the one org that owns the schedule. The Web UI renders a
`gritz://schedule/<id>` link as a link to the schedule's agent.

`gritz.schedule` and `schedule.fired` are offered in the agent editor like any
other link type and event type. The agent-to-agent proposal adds `gritz.task`
and the task events to this same package.

### Internal events are member events

A schedule has no actor. Marking `schedule.fired` `Public` would make every
trigger and link-kind entry on it carry a `public` switch that means nothing:
the server itself produced the event. Instead `InputEvent` gets an `Internal`
flag, and `Plan` treats every org in `Orgs` as a member org for an internal
event. `schedule.fired` is not `Public`, so the editor shows no **Public**
switch for gritz events, on triggers or on link kind entries.

### Triggers create the tasks

What creates a task on an occurrence is an ordinary trigger of the schedule's
agent:

```yaml
# agent "Nightly Deps"
schedules:
  - name: nightly
    cron_expr: "0 3 * * *"
triggers:
  - source: gritz
    type: schedule.fired
    conditions:
      - attr: schedule
        op: equals
        value: nightly
    prompt: Check for outdated dependencies and open one PR.   # was the schedule's prompt
```

- **The prompt moves.** `Schedule.Prompt` is removed and becomes the trigger's
  `prompt`. The task's instructions are the agent's prompt, then the
  trigger's, exactly as for a schedule today.
- **Only the schedule's agent.** A trigger only matches the schedules of its
  own agent. `InputEvent` gets an `AgentID`: when set, `Plan` considers only
  that agent's triggers. `ScheduleEvent` sets it to the schedule's agent.
  Deliveries are unaffected: a link names a schedule explicitly.
- **Schedules are named.** The `schedule` condition is how a trigger tells an
  agent's schedules apart, so `apiserver.validateAgent`, which already runs
  `Schedule.Validate` on each, requires every schedule to have a non-empty
  name, unique within its agent. Names stay the task name too. A trigger with no
  `schedule` condition fires on every schedule of its agent; a condition on
  `schedule` is how one schedule gets its own prompt.
- **Task name.** `InputEvent` gets a `TaskName`, which `Router.create` sets on
  the task it creates. `ScheduleEvent` sets it to the schedule's name, so
  scheduled tasks keep today's names. The created event's actor becomes
  `RouterActor`, like every other triggered task; `ScheduleActor` is removed.
- **A schedule with no trigger** is valid. It creates nothing, and its
  occurrences reach only the tasks linked to it (see
  [below](#two-things-this-buys)). A task gets such a link from a trigger's
  `link`, or by calling `create_link`; linking every task of an agent to a
  schedule when it is created is the
  [link on create](https://github.com/gritzapp/gritz/pull/2538) proposal.

### Agent editor

A schedule no longer creates anything, so it moves out of **Starts on**. The
agent page's sections become Template, **Schedules**, **Starts on** (triggers
only), and Follows.

- **The schedule form** loses its prompt. Its name is required, and the
  editor rejects an empty or duplicate one before saving, as
  `validateAgent` does. A new schedule gets a free name (`schedule`,
  `schedule-2`, ...).
- **Adding a schedule adds a trigger** on `schedule.fired` with **no
  condition**, so it fires on every schedule of the agent, and its prompt is
  where the instruction goes. A schedule added when a trigger already matches
  it adds none: under first-match-wins a second unconditioned trigger would
  never fire.
- **Removing a schedule** removes the `schedule.fired` triggers that match
  none of the schedules left.
- **Renaming a schedule** renames the value in `schedule` conditions, on
  triggers and on link kind entries, that equal the old name.
- **The `schedule` attribute** offers the agent's schedule names as a
  dropdown in conditions.
- **What an occurrence reaches.** Each schedule shows, from the draft, the
  trigger that creates a task (and the claims it yields to), and the link
  kinds that deliver the event, marked when they wake.
- **Run state.** A saved schedule shows its last and next run; a last run
  that created no task shows as "no task created".
- **Fire now** is a button on each saved schedule (see [Fire now](#fire-now)).

The migration still writes one trigger per schedule, conditioned on its name,
since each carries that schedule's prompt.

### Two things this buys

**Skip while the last run is going.** A trigger that links the task it
creates to the schedule, with a claim, and yields to that claim, creates no
task while the previous one is unarchived:

```yaml
links:
  - type: gritz.schedule
    kind: schedule
    claim: owner
triggers:
  - source: gritz
    type: schedule.fired
    conditions:
      - { attr: schedule, op: equals, value: nightly }
    prompt: Check for outdated dependencies and open one PR.
    link: schedule
    yield_to: [owner]
```

**Wake one long-lived task.** Give that kind a waking `schedule.fired` entry
and the same task is woken on every occurrence instead, while `yield_to` keeps
a second one from being created:

```yaml
links:
  - type: gritz.schedule
    kind: schedule
    claim: owner
    events:
      - type: schedule.fired
        wake: true
```

A task can also create such a link itself with `create_link`, given the
schedule's URL. `CreateLink` doesn't check that the schedule exists, as for
every other link type: a link to a schedule that doesn't exist, or belongs to
another org, never receives an event, because a schedule's events route only
in its own org.

Two caveats, both visible in the config: a task woken this way completes
between occurrences, so its auto-archive delay must exceed the period or it is
archived and stops hearing it (`FindSubscribedLinks` skips archived tasks);
and deliveries and triggers are independent, so without `yield_to` the trigger
still creates a task beside the woken one.

### Exactly once

The scheduler routes the event inside its claim transaction, so an
occurrence's task and its `next_run_at` advance commit together, as today.

That works because the router's write half always runs in its caller's
transaction. `Router.Apply` takes a `*taskservice.Tx` and never opens, commits
or rolls back a transaction itself. Every caller opens one with
`taskservice.Service.InTx` and passes it in:

| Caller | Transaction |
| --- | --- |
| `Router.Route` (the webhooks, `FireSchedule`) | its own, around `Apply` alone |
| `TestEvent`'s fire mode | its own, around `Apply` alone |
| `scheduler.fire` | the tick's, which also holds the claim and the advance |

It is a `taskservice.Tx` rather than a `*sql.Tx` because task writes go
through it: `Attach` and `Create` are its methods, and it queues their
notifications and publishes them after commit. `Tick` already runs in one.

`Plan` stays outside the transaction, because it only reads. `Apply` writes
every delivery and creation of the plan in the one transaction it is given,
and returns the outcomes with the IDs of the rows it wrote. Those IDs are real
only once the caller commits. Every caller uses them either after commit
(`Route`'s `OnRouteOutcome`, `TestEvent`'s response) or inside the same
transaction (`fire`'s `last_task_id`).

#### What fails a plan

Postgres aborts a transaction on any error, so in a shared transaction a step
can't fail on its own while the rest of the plan stays writable. `Apply` sorts
what can go wrong into two cases:

- **Races with the plan are skipped.** `Plan` reads without locks, so a planned
  task or a matched agent can be deleted before `Apply` writes. `Tx.Create`
  already detects a deleted agent: `LockLiveAgent` is a `SELECT` that finds
  no row, and returns `ErrAgentDeleted`. `Tx.Attach` loads the task with
  `GetTaskForUpdate` on both of its paths, not only when it wakes, so a
  deleted task is `ErrNotFound` instead of a foreign-key violation on the
  event insert. Neither of these aborts the transaction. `Apply` logs the
  step, leaves its `EventID` or `TaskID` zero, and moves on.
- **Any other error fails the plan.** `Apply` returns it right away and the
  caller's `InTx` rolls back, so nothing of the plan is written and nothing is
  published. What's left is a failure that doesn't belong to one step: a lost
  connection, a deadlock, a bug. Retrying the whole plan handles it as well as
  anything.

For the webhooks, `Route` returns the error and the handler answers 500, as
it does today when `Plan` fails. Since nothing committed, a redelivery (for
example GitHub's **Redeliver**) routes the whole event again without
duplicating part of it. For the scheduler, a failed plan fails `fire` and
with it the tick. The tick's schedules stay due and fire on the next tick,
as a failed fire does today.

#### One transaction per plan

Today `Apply` commits each step separately. In one transaction, four things
change for `Route` and `TestEvent`:

- **All or nothing.** An event's deliveries and creations commit together,
  and a failed commit loses all of them.
- **Notifications after the plan.** The runner wake channel and the Web UI
  hear about each task once the whole plan commits, not step by step. A
  plan is a handful of rows, so the delay is milliseconds.
- **Locks held to the end.** A delivery's task row lock (`GetTaskForUpdate`,
  `FOR UPDATE`) and a creation's `LockLiveAgent` (`FOR SHARE`) last until the
  plan commits instead of until the end of their step. Until then, a runner's
  report on a delivered task (`ApplyRunnerEvent`) waits for the plan, and so
  do `UpdateAgent` and `DeleteAgent` on a matched agent.
- **Lock order.** Two events that reach the same tasks lock them in plan
  order. `Plan` orders deliveries by canonical URL, then by org, task and link
  (`FindSubscribedLinks`), and trigger matches by org, agent name and ID
  (`ListAgentsForEvent`). That is deterministic, but it isn't one total order.
  When an event's orgs canonicalize its URL differently (only custom event
  types can), deliveries are grouped by URL first. Two such events can then
  reach the same two tasks in opposite orders and deadlock. So `Plan` sorts
  its deliveries by org and task ID at the end, and any two plans lock tasks
  in the same order. Trigger matches take only share locks on agents, which
  don't conflict with each other, and every plan takes its task locks before
  its agent locks.

A scheduler tick holds its locks longer: across every occurrence in its batch,
in claim order. Two ticks on different servers never claim the same schedule,
but their batches can reach the same tasks in opposite orders, for example a
task linked to two schedules. Postgres detects the deadlock and aborts one of
the ticks, and that tick's schedules stay due for its next run. The tick
takes the schedule locks from `ClaimDueSchedules` before the agent lock from
`LockLiveAgent`, as it does today. `UpdateAgent` locks the agent row before
its schedule rows, which is the opposite order, so `fire` can already
deadlock with it. This design doesn't add that risk.

`fire` becomes:

1. Route `gritzevents.ScheduleEvent(sched)`: `Router.Plan`, then
   `Router.Apply` in the tick's transaction. An error from `Apply` fails the
   tick.
2. `AdvanceSchedule` with `LastRunAt` set to now and `LastTaskID` set to the
   task the schedule's agent's trigger created. `LastTaskID` is nil when no
   task was created: the trigger yielded, no trigger matched, or the agent
   was deleted after the plan.
3. The notifications are queued on the tick's `taskservice.Tx`, which
   publishes them after commit, as today.

`fire` no longer reads or locks the agent, because `Tx.Create` does
`LockLiveAgent` in the transaction it is given.

### Fire now

`FireSchedule` (`org.write`, like `TestEvent`'s fire mode) routes one
`schedule.fired` of a schedule with `Router.Route`, without touching its run
state. It reaches whatever a real occurrence would, triggers and links alike,
which is what the removed `RunSchedule` promised. The agent editor shows a
**Fire now** button on each saved schedule, and `gritz mcp` gets a
`fire_schedule` tool beside `put_agent`.

### Migration

A data migration rewrites every agent with schedules:

- A schedule with an empty name is named `schedule <id>`, and a duplicate
  name within its agent gets ` <id>` appended.
- Each schedule gets a trigger `{source: gritz, type: schedule.fired,
  conditions: [schedule equals <name>], prompt: <its prompt>}`, **prepended**
  to the agent's triggers. A trigger is matched first-wins, and an existing
  trigger with an empty source or type is a wildcard that would otherwise now
  win for `schedule.fired`.
- The `schedules.prompt` column is dropped.

The result fires the same tasks as today, with the same names and
instructions: no `yield_to` and no link, so occurrences still run side by
side until an admin opts in.

### API

```go
package gritzevents // github.com/gritzapp/gritz/internal/server/gritzevents (new)

// Source is the event source of gritz's own resources.
const Source = "gritz"

// LinkTypeSchedule is the link type of a schedule.
const LinkTypeSchedule = "gritz.schedule"

// EventTypeScheduleFired is the event a schedule emits on each occurrence.
const EventTypeScheduleFired = "schedule.fired"

// ScheduleURL returns the canonical URL of schedule id.
func ScheduleURL(id int64) string

// RegisterSchemas registers the gritz link and event types into r.
func RegisterSchemas(r *eventrouter.SchemaRegistry)

// ScheduleEvent builds the schedule.fired event of sched.
func ScheduleEvent(sched *model.Schedule) model.InputEvent
```

```go
package model

type InputEvent struct {
	// ...
	// Internal marks an event the server produced: every org in Orgs
	// routes it as a member's. // new
	Internal bool
	// AgentID, when set, limits triggers to that agent's. // new
	AgentID int64
	// TaskName names a task a trigger creates from the event. // new
	TaskName string
}
```

```go
package eventrouter

// Plan routes the event without side effects. Its deliveries are sorted by
// org and task ID, the order Apply locks their tasks in. // changed
func (r *Router) Plan(ctx context.Context, input model.InputEvent) (*Plan, error)

// Apply writes the plan in the caller's tx without committing it, and queues
// its notifications on tx. A delivery to a task or a creation for an agent
// deleted since the plan is skipped; any other error is returned, and the
// caller rolls tx back. // changed: takes tx, returns an error
func (r *Router) Apply(ctx context.Context, tx *taskservice.Tx, input model.InputEvent, plan *Plan) ([]RouteOutcome, error)

// Route plans the event, applies the plan in a transaction of its own, and
// hands each org's outcome to OnRouteOutcome after commit. // changed: one transaction
func (r *Router) Route(ctx context.Context, input model.InputEvent) (int, error)
```

```go
package taskservice

// Attach loads the task for update before it appends the event, whether or
// not the event wakes it, so a deleted task is ErrNotFound. // changed
func (tx *Tx) Attach(ctx context.Context, ref Ref, ev *model.ExternalPayload, wake bool) (*model.Event, error)

// ScheduleActor // removed: scheduled tasks are created by the router
```

```go
package model

type Schedule struct {
	// ...
	// Prompt string // removed: moves to the trigger on schedule.fired
}
```

```go
package scheduler

// Options gains the router fire routes through. // changed
type Options struct {
	// ...
	Router *eventrouter.Router // new
}

// Store loses GetAgent: the router reads the agents. // changed
type Store interface{ ... }
```

**How it fits:** `gritzevents` registers its schemas from `init`. The server
constructs the scheduler with the `Router` it gives the webhooks, on
`DefaultSchemaRegistry`. Every `Router.Apply` runs in a transaction its caller
opened with `taskservice.Service.InTx`. `Router.Route` opens one around
`Apply` alone, for the webhooks and for `FireSchedule`, whose handler loads
the schedule in the caller's org and calls `Route`. `TestEvent`'s fire mode
opens one around `Apply`. `Tick` opens one per batch, and in it `fire` calls
`Router.Plan` and `Router.Apply` with `ScheduleEvent`, then
`AdvanceSchedule`. `apiserver.validateAgent` checks schedule names.

Proto changes:

```proto
service GritzService {
  // FireSchedule routes one schedule.fired event of the schedule, as an
  // occurrence would, without moving its next or last run. Requires org.write.
  rpc FireSchedule(FireScheduleRequest) returns (FireScheduleResponse);
}

message FireScheduleRequest {
  int64 schedule_id = 1;
}

message FireScheduleResponse {
  // The tasks the event created or was delivered to.
  repeated int64 task_ids = 1;
}

message AgentSchedule {
  // Required, and unique within the agent; also the name of every task it
  // creates. // changed
  string name = 2;
  reserved 9;  // prompt: moved to the trigger on schedule.fired
}
```

## Implementation Plan

1. **Router in the caller's transaction** — Delivers: `Router.Apply` taking
   a `*taskservice.Tx` and returning an error, with no transaction of its
   own; `Route` and `TestEvent`'s fire mode each running `Apply` in one
   `Tasks.InTx`, and `Route` calling `OnRouteOutcome` after commit; deleted
   tasks and agents skipped (`ErrNotFound`, `ErrAgentDeleted`) and any other
   error returned; `Tx.Attach` loading the task on both paths; `Plan` sorting
   deliveries by org and task ID. Depends on: nothing. Verifiable by: the
   existing router tests, moved onto a caller's transaction; a test where a
   planned task and a matched agent are deleted between `Plan` and `Apply`,
   and the other deliveries and creations commit with only their
   notifications published; a rolled-back caller transaction leaves no task
   and publishes nothing.
2. **The `gritz` source** — Delivers: `gritzevents` with `gritz.schedule` and
   `schedule.fired`, `InputEvent.Internal`, `AgentID` and `TaskName` in
   `Plan` and `create`, and the Web UI rendering `gritz://schedule/` links.
   Depends on: nothing. Verifiable by: registry tests, and router tests that
   an internal event reaches non-public triggers and only the named agent's
   triggers.
3. **Named schedules** — Delivers: `apiserver.validateAgent` requiring non-empty
   schedule names unique within the agent, and the migration naming existing
   ones. Depends on: nothing. Verifiable by: saving an agent with a duplicate
   or empty schedule name fails.
4. **Schedules emit** — Delivers: `fire` routing `schedule.fired` with
   `Router.Apply` in the tick's transaction, the scheduler's `Router` option,
   the migration moving each schedule's prompt into a prepended
   trigger and dropping `schedules.prompt`, the proto field reserved, and
   `ScheduleActor` removed. Depends on: (1), (2), (3). Verifiable by: the
   scheduler and e2e schedule tests rewritten against triggers, producing the
   same tasks; a schedule whose trigger yields to a held claim creates none.
5. **Fire now** — Delivers: `FireSchedule` through `Router.Route` (which
   opens the transaction), and the `fire_schedule` MCP tool in `gritz mcp`.
   Depends on: (4). Verifiable by: an e2e test that fires a schedule, gets a
   task, and finds its `next_run_at` unchanged; a task linked to the schedule
   with a waking kind is woken.
6. **Web UI** — Delivers: the **Schedules** section without a prompt and
   with required names, the unconditioned trigger added with a schedule and
   removed with the last one it matches, renames followed in conditions, the
   `schedule` dropdown, what each occurrence reaches, "no task created", no
   **Public** switch on gritz events, and **Fire now**. Depends on: (4), (5).
   Verifiable by: building the examples above in the editor.

## Trade-offs

- **Schedules keep creating tasks directly.** No migration, but schedules
  can't dedupe with `yield_to`, can't wake a running task, and "fire now"
  needs its own code path again, which #2421 just deleted. It also leaves the
  agent-to-agent work without a first, small gritz source to build on.
- **Keep the prompt on the schedule**, sent as the event's body. Less
  migration, and no schedule-to-trigger pairing in the editor. But a body is
  data, not an instruction: the created task would see it as an event rather
  than an instruction, and every trigger on the event would get the same text.
  Moving it to the trigger keeps one place that says what a created task is
  told.
- **`schedule.fired` as a `Public` event type**, like custom and PagerDuty
  events. No new `InputEvent` field, but every trigger and link kind on it
  would need `public: true`, a control that means nothing for an event the
  server itself emits.
- **Any agent's trigger may fire on any schedule.** Everything is written by
  the same org's admins, so it would be safe, but schedule names are only
  unique within an agent, the editor adds a schedule's trigger to the same
  agent, and the agent-schedules design made a schedule part of its
  agent. Restricting triggers with `AgentID` keeps that. Links aren't
  restricted, so another agent's task can still listen.
- **Add a trigger conditioned on the new schedule's name.** Each schedule
  would carry its own prompt, as today, but an agent with several schedules
  that should do the same thing would need one identical trigger each. An
  unconditioned trigger covers them all, and a condition is still there for a
  schedule that needs its own prompt.
- **Reference a schedule by ID in conditions.** Stable across renames, but a
  schedule has no ID until the agent is saved, so the editor couldn't write
  the trigger for a new schedule in the same save.
- **Route outside the claim transaction**, after commit. `Apply` could keep
  its own transactions, but a crash between the commit and the routing loses
  the occurrence, and routing before the commit duplicates it on retry.
  Exactly-once is the scheduler's existing guarantee.
- **A savepoint per step**, so a delivery or creation that fails rolls back
  alone and the rest of the plan commits, keeping today's best-effort
  `Apply`. The reachable failures that belong to one step, a task or agent
  deleted after the plan, are already skipped without aborting the
  transaction. A savepoint would isolate only the rest: lost connections,
  deadlocks and bugs, which aren't confined to one step. In exchange, every
  step pays a `SAVEPOINT` round trip and has to drop the notifications it
  queued when it rolls back. A scheduler tick of 100 occurrences would also
  open hundreds of subtransactions, more than the 64 Postgres caches per
  backend, and past that point every snapshot taken anywhere in the database
  has to consult `pg_subtrans` until the tick ends. For webhooks, a
  half-applied event can't be redelivered without duplicating the half that
  committed.
- **A transaction per step for webhooks, the caller's only for the
  scheduler.** This would leave the webhooks' behaviour as it is today. But
  `Apply` would need two modes, its own transactions or the caller's, chosen
  by a callback, and its IDs and notifications would mean different things
  depending on the caller. One contract, in which the caller always owns the
  transaction, is simpler, and the webhooks gain all-or-nothing events.
- **Isolate a broken occurrence from the rest of its tick.** A deterministic
  error in one occurrence fails its tick on every retry, together with up to
  the batch size of other due schedules claimed with it. Running each
  occurrence in its own transaction would contain that, but `ClaimDueSchedules`
  claims the whole batch in one, which is today's design and today's failure
  mode: a fire that fails already rolls back the whole tick. The error is
  logged on every tick, and fixing the bug clears it.

## Open Questions

1. **What a skipped occurrence records.** When the trigger yields, this
   proposal still advances the schedule and sets `last_run_at`, with no
   `last_task_id`, and the editor shows the run as "no task created". That
   doesn't say whether it yielded (and to which task), matched no trigger, or
   only woke linked tasks. Is that enough, or should the outcome be stored?
