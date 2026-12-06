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
  claims due schedules with `ClaimDueSchedules` (`FOR UPDATE SKIP LOCKED`) and,
  for each, `fire` locks the agent (`LockLiveAgent`), creates
  `agent.Task(sched.Name)`, seeds `agent.Events(task, model.ScheduleActor,
  sched.Prompt)` and calls `AdvanceSchedule` (`last_run_at`, `last_task_id`,
  `next_run_at`), all in one transaction. A fire that fails rolls back the
  whole tick. Notifications are published after commit.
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
  writes the plan best-effort: `attach` and `create` each open and commit
  their own transaction (`WithTx(ctx, nil, ...)` then `tx.Commit()`), and a
  failure is logged and skipped. `create` leaves the task unnamed and records
  `RouterActor` on its created event.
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
occurrence's task and the `next_run_at` advance commit together, as today.

`Router` gets `ApplyTx`, which is `Apply` inside a caller's
`taskservice.Tx`: each delivery and creation joins it instead of opening a
transaction of its own, and queues its notifications on it, to be published
when the caller's transaction commits. `Apply` runs the same code with a
transaction of its own per delivery and creation, as today, so its behaviour
doesn't change.

`ApplyTx` keeps `Apply`'s best-effort contract: each delivery and creation runs
under a savepoint (`taskservice.Tx.Savepoint`: `SAVEPOINT` / `ROLLBACK TO
SAVEPOINT`, dropping the notifications queued since), so one that fails is
logged and rolled back alone, and doesn't abort the scheduler's transaction.
`Plan` stays outside the transaction; it only reads.

`fire` becomes:

1. Route `gritzevents.ScheduleEvent(sched)` with `Plan` and `ApplyTx` in the
   tick's transaction.
2. `AdvanceSchedule` with `LastRunAt` now and `LastTaskID` set to the task the
   schedule's agent's trigger created, or nil when none did (it yielded, or no
   trigger matched).
3. The notifications are queued on the tick's `taskservice.Tx`, which
   publishes them after commit as it does today.

`fire` no longer locks or reads the agent: `Router.create` already does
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
func ScheduleEvent(sched *model.Schedule) eventrouter.InputEvent
```

```go
package eventrouter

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

// ApplyTx is Apply inside the caller's tx: it writes the plan without
// committing, and queues its notifications on tx. // new
func (r *Router) ApplyTx(ctx context.Context, tx *taskservice.Tx, input InputEvent, plan *Plan) []RouteOutcome
```

```go
package model

type Schedule struct {
	// ...
	// Prompt string // removed: moves to the trigger on schedule.fired
}

// ScheduleActor // removed: scheduled tasks are created by the router
```

```go
package scheduler

// Options gains the router fire routes through. // changed
type Options struct {
	// ...
	Router *eventrouter.Router // new
}

// Store loses CreateTask, CreateEvent, GetAgent and LockLiveAgent: the
// router writes the task. // changed
type Store interface{ ... }
```

**How it fits:** `gritzevents` registers its schemas from `init`. The server
constructs the scheduler with a `Router` on `DefaultSchemaRegistry`. `fire`
calls `Router.Plan` and `Router.ApplyTx` with `ScheduleEvent`, then
`AdvanceSchedule`. The `FireSchedule` handler loads the schedule in the
caller's org and calls `Router.Route`. `apiserver.validateAgent` checks schedule names.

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

1. **Router in a caller's transaction** — Delivers: `ApplyTx` with savepoints,
   `attach`/`create` joining a passed-in `tx`, and `Apply` reimplemented on
   it. Depends on: nothing. Verifiable by: the existing router tests; a test
   where one failing delivery inside `ApplyTx` leaves the others and the
   caller's transaction intact; a rolled-back caller transaction leaves no
   task.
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
4. **Schedules emit** — Delivers: `fire` routing `schedule.fired` through
   `ApplyTx`, the migration moving each schedule's prompt into a prepended
   trigger and dropping `schedules.prompt`, the proto field reserved, and
   `ScheduleActor` removed. Depends on: (1), (2), (3). Verifiable by: the
   scheduler and e2e schedule tests rewritten against triggers, producing the
   same tasks; a schedule whose trigger yields to a held claim creates none.
5. **Fire now** — Delivers: `FireSchedule` and the `fire_schedule` MCP tool.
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
- **Route outside the claim transaction**, after commit. No `ApplyTx`, but a
  crash between the commit and the routing loses the occurrence, and routing
  before the commit duplicates it on retry. Exactly-once is the scheduler's
  existing guarantee.
- **Fail the tick on any routing error** instead of savepoints. Simpler, but
  one broken delivery to a linked task would wedge the schedule, and every
  other due schedule in the batch, on every tick.

## Open Questions

1. **What a skipped occurrence records.** When the trigger yields, this
   proposal still advances the schedule and sets `last_run_at`, with no
   `last_task_id`, and the editor shows the run as "no task created". That
   doesn't say whether it yielded (and to which task), matched no trigger, or
   only woke linked tasks. Is that enough, or should the outcome be stored?
2. **`fire_schedule` in `gritz mcp`.** Worth a tool, or is the editor's
   **Fire now** enough for a first cut?
