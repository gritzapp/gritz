---
title: Agent-to-agent through task events
description: A task can't create a task of another agent or talk to one, and gritz isn't a source of the events that could carry that conversation.
---

Issue: https://github.com/gritzapp/gritz/issues/2509

## Problem

A task can't start work in another agent, hand it context, answer its
questions, or learn that it finished. An orchestrating task that wants a code
review or a migration check done by a dedicated agent has nothing to call.

Child tasks covered part of this once and were removed in #954
(`660266780`, `refactor!: remove child tasks`). They were unused, and they cost
a lot in the auth layer: a `task.parent` scope attribute in `Task.ScopeAttr()`,
parent-scoped `task.read`/`task.write`/`task.create` grants minted by a
`child_tasks` capability (see
[scope-based permissions](/proposals/implemented/scope-based-permissions/),
whose OR-across-scopes discussion exists largely because of `task.parent`),
and four agent MCP tools (`create_child_task`, `list_child_tasks`,
`update_child_task`, `list_child_task_logs`). A replacement must not bring
that back.

The event system already does most of the work: triggers create tasks from
events and link kinds deliver events to tasks. What's missing is gritz as a
source of events about its own resources.

### Today's code

- **Task tokens.**
  [`agentauth.Scopes`](https://github.com/gritzapp/gritz/blob/master/internal/auth/agentauth/scope.go)
  grants `task.read` and `task.write` on the task's own ID, both constrained to
  `task.archived:"false"`, plus `github_token.create` with the GitHub token
  capability. A task token holds no `event.create` and no `task.create`.
- **Custom events.** `POST /webhook/custom`
  ([`customserver.WebhookHandler`](https://github.com/gritzapp/gritz/blob/master/internal/server/customserver/webhook.go))
  is the closest thing to "something emits an event": it requires
  `event.create`, routes with an empty `UserID` and `Orgs: [caller.OrgID]`,
  and every custom event type must be `Public`
  (`ValidateCustomEventTypes`: "custom events have no actor"), so only public
  triggers and public link-kind entries act on them.
- **Routing.** [`eventrouter.Router.Plan`](https://github.com/gritzapp/gritz/blob/master/internal/server/eventrouter/eventrouter.go)
  computes the event's canonical URL from its type's `LinkTypes`, loads the
  subscribed links on that URL (`FindSubscribedLinks`: `l.kind <> ''` and
  `t.archived = FALSE`), and delivers to each task whose link kind lists the
  event type with holding conditions, waking it when that entry has `wake`.
  Independently, it picks each agent's first matching trigger; a trigger with
  `yield_to` yields while an unarchived task holds one of those claims on the
  URL. `Apply` writes the plan best-effort: a failed delivery or creation is
  logged and the rest continue. `Router.create` gives the new task a link of
  the trigger's `link` kind on the event's URL.
- **Membership.** `store.ListAgentsForEvent` marks each org `IsMember` by the
  event's `UserID`; a non-member event reaches only `public` triggers and
  entries.
- **Link kinds** (`model.AgentLink`) name a registered link type, a claim and
  event entries. `ValidateAgent` requires each entry's event type to be of the
  link type's source and to declare that link type. `CreateLink`
  (`apiserver.subscribeLink`) canonicalizes the URL through the kind's link
  type and rejects an unknown kind.
- **Schedules.** [`scheduler.fire`](https://github.com/gritzapp/gritz/blob/master/internal/server/scheduler/scheduler.go)
  creates a task of the schedule's agent directly (`agent.Task`,
  `agent.Events(task, model.ScheduleActor, sched.Prompt)`) in the same
  transaction that advances `next_run_at`, so each occurrence fires exactly
  once. It never touches the router. `RunSchedule` was removed in #2421 with
  nothing replacing it.
- **Task states.** `model.Task.ApplyRunnerEvent` folds runner events into
  `Pending`, `Running`, `Restarting`, `Cancelling`, `Completed`, `Failed`,
  `Cancelled` (and `Draft` at creation). `Completed` is per run: a run that
  ends with no pending command completes the task, and a later wake starts it
  again (`Pending`, version + 1). `SubmitRunnerEvents` already singles out the
  three terminal statuses for channel messages. Archiving is separate
  (`ArchiveTask`, `archiver`) and revokes the task token through
  `task.archived`.

## Design

gritz becomes an event source beside GitHub and Jira. Tasks and schedules are
resources with URLs, events about them go through the existing router, and the
only new delivery rule is the one links already follow: **nothing reaches a
task except through a link with a kind**.

### Resources and link types

A new package registers source `gritz` into `DefaultSchemaRegistry`, the way
`githubserver` and `atlassianserver` register theirs:

| Link type | Canonical URL | Resource |
| --- | --- | --- |
| `gritz.task` | `gritz://task/<id>` | a task |
| `gritz.schedule` | `gritz://schedule/<id>` | a schedule of an agent |

IDs are global, so the URL needs no org: routing is still scoped by the event's
`Orgs`, which for every gritz event is the one org that owns the resource.

Every task speaks on its own URL and nowhere else. A task listens to another
by holding a link on that task's URL. There is no implicit subscription of a
task to its own URL; `CreateLink` rejects a `gritz.task` link on the caller's
own URL.

### Link kinds that name an agent

`model.AgentLink` gains `Agent`, the name of an agent in the same org. It is
required on, and only allowed on, `gritz.task` kinds:

```yaml
# agent "orchestrator"
links:
  - kind: reviewer
    type: gritz.task
    agent: code-review
    events:
      - type: task.completed
        wake: true
      - type: task.failed
        wake: true
      - type: task.message
        wake: true
```

```yaml
# agent "code-review"
links:
  - kind: orchestrator
    type: gritz.task
    agent: orchestrator
    events:
      - type: task.message
        wake: true
      - type: task.archived
        wake: true
```

The kind does three things:

1. **Delivery**, as every kind does: its entries pick which of the other
   task's events reach the holder and which wake it.
2. **Target check.** A link of the kind may only name a task of that agent.
   `subscribeLink` loads the task behind `gritz://task/<id>` (same org) and
   rejects it when its `AgentID` is not the named agent. That's the only
   gritz-specific check `CreateLink` gains.
3. **Permission to create.** Declaring `reviewer` on `orchestrator` is what
   allows orchestrator's tasks to create `code-review` tasks (see
   [`create_task`](#create_task)).

`ValidateAgent` checks that `Agent` names a live agent of the org and that no
two `gritz.task` kinds of the agent name the same one. A kind whose agent is
later deleted works like a kind dropped since a link was made: the router
already skips it (`agent.Link` fails), and creation fails with a clear error.

Parent and child are not stored. A task's children are its links of kinds that
name an agent (already in `get_my_task` and `ListLinks`); its parent is its link
back. There is no parent column and no parent scope attribute.

### Built-in gritz event types

Registered with source `gritz` (see [open question G](#g-event-type-model)):

| Type | URL | Emitted by | Body |
| --- | --- | --- | --- |
| `task.message` | the emitting task's | the task, through `emit` | the message |
| `task.completed` | the task's | the server, when a run ends with `Completed` | the run's last `report`, if any |
| `task.failed` | the task's | the server, on `Failed` | the failure reason |
| `task.cancelled` | the task's | the server, on `Cancelled` | |
| `task.archived` | the task's | the server, on archive (user or auto) | |
| `schedule.fired` | the schedule's | the scheduler | |

Every gritz event carries these attrs: `agent` (the name of the task's or
schedule's agent), `task` or `schedule` (the ID), and for `task.message` any
attrs the emitter passed that the type declares (`topic`, `to`; see
[B](#b-addressing-one-child)). Each type declares `gritz.task` or
`gritz.schedule` as its link type, so `ValidateAgent`'s existing rule ("an
entry's event type is of the link type's source and declares it") admits them
on `gritz.*` kinds and rejects them anywhere else.

`task.created`, `task.running` and the other non-terminal transitions are left
out: the creator already knows, and the runner transitions are noisy for the
same reason `SubmitRunnerEvents` keeps them off the channel. They can be added
later without a design change.

Note that `task.completed` is **per run**. A child that asks its parent a
question usually ends its run, which completes it, and is woken again by the
answer. A parent kind that wakes on `task.completed` is woken at every run
boundary of the child. That is useful (the parent sees the child stopped) but it
means "completed" is not "done"; a child signals "done" with a message (for
example `topic: result`) or by being archived.

### `emit`

A new agent MCP tool, `emit(type, body, attrs)`, backed by a new RPC
`EmitEvent`. The server builds the event; the task supplies only its content:

```go
eventrouter.InputEvent{
	Source: "gritz",
	Type:   req.Type,            // a type a task may emit (see D)
	URL:    "gritz://task/<id>", // always the caller's own task
	Data:   req.Body,
	Orgs:   []int64{task.OrgID},
	Attrs:  {"agent": {agent.Name}, "task": {id}, ...req.Attrs},
}
```

Because the URL is never taken from the caller, a task can't speak as another
task, and the authorization question reduces to "may this task emit at all" (see
[D](#d-what-scopes-emit)). The RPC returns the number of tasks the event reached,
as `/webhook/custom` does.

### Lifecycle events

The server routes `task.completed`, `task.failed` and `task.cancelled` from
`SubmitRunnerEvents` when the fold changes the status to that terminal status
(the same branch that sets `notification.TaskStatus` today), and
`task.archived` from `ArchiveTask` and the archiver. Routing happens after the
status change commits, the way webhook events are routed today. A lifecycle
event is about the task, so the task's own token never emits one: `EmitEvent`
rejects every type but the task-emittable ones.

Lifecycle events give cancellation propagation for free: a child whose kind
lists `task.archived` with `wake` hears its parent being archived and can wrap
up; a parent hears a child fail.

### `create_task`

The parent gets one task-specific tool on top of `emit`:
`create_task(kind, prompt)`, returning the new task's ID. `kind` is a
`gritz.task` kind of the caller's agent; the new task is of the agent it names.
How the call is carried out is [open question A](#a-how-create_task-is-implemented);
both candidates leave the system in the same state afterwards:

- a task of the kind's agent, created from the agent's template exactly as a
  trigger or schedule creates one, with the agent's prompt then `prompt` as
  instructions;
- on the parent, a link of `kind` on `gritz://task/<child>`;
- on the child, a link on `gritz://task/<parent>` of a kind of the child's
  agent, when it has one that fits.

Nothing else records the relationship.

Authorization is on the parent's own task (`task.write` on its ID) plus the
stored config: the parent's agent must have the kind, and the kind names the
target agent. The token carries no `task.create` grant and no reference to the
child's agent, workspace or runner. The org admin who declared the kind
consented to the target agent's workspace being used; that is checked at call
time against the agent as saved, so editing the kind takes effect on the next
call, not on the next token.

### How this stays out of the auth layer

What child tasks needed, and what replaces it:

| Child tasks (#954) | This design |
| --- | --- |
| `task.parent` attribute on every task row's `ScopeAttr()` | none; the relationship is two links |
| `task.create:{task.parent,task.workspace,task.runner}` minted per token | `create_task` checks the caller's agent's kind at call time; the token is unchanged |
| parent-scoped `task.read`/`task.write` to read and steer children | the parent hears the child through its link and speaks through `emit` on its own URL; no cross-task read or write (see [E](#e-reading-a-child)) |
| `create_child_task`, `list_child_tasks`, `update_child_task`, `list_child_task_logs` | `emit`, `create_task`; children are listed by `get_my_task`'s links |

The only token change is the right to emit on the task's own URL. Delivery to
other tasks is done by the router, server-side, against config the org's
admins wrote, so no task ever acts on a row other than its own.

### Schedules as an event source

A schedule becomes a clock: on each occurrence it emits `schedule.fired` on
`gritz://schedule/<id>` with attrs `schedule` (its name) and `agent` (its
agent's name), and creates nothing itself. Agents consume it with triggers,
tasks with links.

**Today's schedules.** Schedules stay declared and edited in their agent
(#2421), keeping their IDs and run state. What creates a task is an explicit
trigger on the same agent:

```yaml
# agent "nightly-deps"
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
    yield_to: [owner]
```

`AgentSchedule.prompt` moves to the trigger's `prompt`, and a data migration
writes one trigger per existing schedule. A task a trigger creates is named
from its event, so `Router.create` names a task created from `schedule.fired`
after the schedule, as `fire` does today. The agent editor can add both when a
schedule is added. A trigger can only match its own agent's schedules: the
router adds the condition `agent equals <the trigger's agent>` to triggers on
`schedule.fired`, so another agent can't start firing on a schedule it doesn't
own. Two things come for free: `yield_to` lets a schedule skip an occurrence
while the previous run still holds a claim, which schedules can't do today, and
conditions on `schedule` let several schedules of one agent share a trigger.

**Exactly once.** The scheduler routes the event inside its claim transaction,
so the occurrence's task and the `next_run_at` advance commit together as
today. That needs `Router.Apply` to run in a caller's transaction; today
`attach` and `create` each open and commit their own (`WithTx(ctx, nil, ...)`
then `tx.Commit()`). The change is to make them join a passed-in `tx` and leave
the commit to the caller, publishing notifications after it.

**Run now.** "Run schedule now" is emitting the schedule's event by hand. The
schedule's agent page gets a "Run now" action backed by a `FireSchedule` RPC
(`org.write`, like `TestEvent`'s fire mode) that routes a `schedule.fired`
without advancing the schedule. It reaches whatever the occurrence would reach,
triggers and links alike, which is what the removed `RunSchedule` promised.

**Woken periodically.** A running task can hold a link on a schedule's URL
through a `gritz.schedule` kind of its agent whose `schedule.fired` entry has
`wake`, and is woken on every occurrence until it's archived. The kind names no
agent, and `CreateLink` checks only that the schedule exists in the org. Two
caveats: such a task completes between occurrences, so its agent's
auto-archive delay must exceed the period or the task is archived and stops
hearing it (`FindSubscribedLinks` skips archived tasks); and the schedule's
own agent's trigger fires too, if it has one, because deliveries and triggers
are independent.

### End-to-end walkthrough

Agents `orchestrator` and `code-review` as configured above. Task 100 is an
`orchestrator` task created from a GitHub PR.

1. **Parent creates the child.** Task 100 calls
   `create_task(kind: "reviewer", prompt: "Review the auth changes in PR #42")`.
   The server checks that `orchestrator` has `reviewer`, which names
   `code-review`, and creates task 101 of `code-review` with the agent's prompt
   and the given prompt as instructions. Links after the call:

   | Task | URL | Kind | Holds because |
   | --- | --- | --- | --- |
   | 100 | `https://github.com/acme/app/pull/42` | `github.pr` | its trigger |
   | 100 | `gritz://task/101` | `reviewer` | `create_task` |
   | 101 | `gritz://task/100` | `orchestrator` | `create_task` (open question A) |

   `create_task` returns `101`.

2. **Child asks a question.** Task 101 calls
   `emit(type: "task.message", body: "Should I review the migration too?")`.
   Event: `gritz:task.message` on `gritz://task/101`, attrs
   `agent=code-review, task=101`. The router finds 100's `reviewer` link on
   that URL; `reviewer` lists `task.message` with `wake`, so the event is added
   to 100 and wakes it. 101's run ends; the fold sets `Completed`, and the
   server routes `gritz:task.completed` on `gritz://task/101`, which also
   reaches 100 through `reviewer`. If 100 hasn't started yet, the second wake
   is a no-op (`Task.Start` on a pending task), and its run sees both events in
   `get_my_task`.

3. **Parent answers.** Task 100 calls
   `emit(type: "task.message", body: "Yes, include it", attrs: {to: ["101"]})`.
   Event: `gritz:task.message` on `gritz://task/100`, attrs
   `agent=orchestrator, task=100, to=101`. The router finds 101's
   `orchestrator` link; the entry lists `task.message` with `wake`, so 101 goes
   from `Completed` to `Pending` (version 2) and runs again with the answer in
   its events. 100's run ends.

4. **Child finishes.** Task 101 emits its findings as `task.message` with
   `topic: result`, then its run ends. Two events reach 100 through `reviewer`,
   the message and `task.completed`, and 100 is woken once.

5. **Parent wraps up.** Task 100 posts the review summary on the PR and ends.
   When 101 is auto-archived, the server routes `gritz:task.archived` on
   `gritz://task/101`; `reviewer` doesn't list it, so nothing is delivered.
   When 100 is archived, `task.archived` on `gritz://task/100` reaches 101's
   link only if 101 is still unarchived.

At no step did a task read or write a task row other than its own.

### API

```go
package gritzevents // github.com/gritzapp/gritz/internal/server/gritzevents (new)

// Source is the event source of gritz's own resources.
const Source = "gritz"

// TaskURL returns the canonical URL of task id.
func TaskURL(id int64) string

// ScheduleURL returns the canonical URL of schedule id.
func ScheduleURL(id int64) string

// RegisterSchemas registers the gritz.task and gritz.schedule link types and
// the built-in gritz event types into r.
func RegisterSchemas(r *eventrouter.SchemaRegistry)

// TaskEvent builds the event of type typ that task, of agent, emits on its own
// URL.
func TaskEvent(task *model.Task, agent *model.Agent, typ, body string, attrs eventrouter.Attrs) eventrouter.InputEvent

// ScheduleEvent builds the schedule.fired event of sched, of agent.
func ScheduleEvent(sched *model.Schedule, agent *model.Agent) eventrouter.InputEvent
```

```go
package model

// AgentLink.Agent names the agent whose tasks a gritz.task link of this kind
// may name, and which tasks of the holder's agent may create. // new
type AgentLink struct {
	// ...
	Agent string `json:"agent,omitempty"` // new
}

// Schedule.Prompt is removed; it moves to the trigger that consumes the
// schedule's events. // removed
```

```go
package eventrouter

// ApplyTx is Apply inside the caller's tx: it writes the plan without
// committing, and returns the notifications to publish after commit. // new
func (r *Router) ApplyTx(ctx context.Context, tx *sql.Tx, input InputEvent, plan *Plan) ([]RouteOutcome, []model.Notification)
```

```go
package agentauth

// Scopes additionally grants task.emit on the task's own id. // changed
func Scopes(opts ScopeOptions) authscope.Scopes
```

```go
package authscope

// OpTaskEmit is the right to emit an event on a task's own URL. // new
var OpTaskEmit = []string{"task", "emit"}
```

```go
package agentmcp

// emit emits an event on the current task's URL. // new tool "emit"
// createTask creates a task of a linked agent and returns its ID. // new tool "create_task"
```

**How it fits:** `server.go` registers `gritzevents` schemas with the other
sources. The `EmitEvent` handler loads the caller's task and agent, builds the
event with `TaskEvent` and calls `Router.Route`. `SubmitRunnerEvents`,
`ArchiveTask` and the archiver call `Route` with `TaskEvent` after commit. The
scheduler's `fire` calls `ApplyTx` with `ScheduleEvent` instead of creating a
task. The agent MCP tools call the new RPCs with the task token.

Proto additions:

```proto
service GritzService {
  // EmitEvent routes an event of type on the task's own URL. Requires
  // task.emit on the task.
  rpc EmitEvent(EmitEventRequest) returns (EmitEventResponse);
  // CreateLinkedTask creates a task of the agent named by kind, a gritz.task
  // link kind of the caller task's agent, and links the two.
  rpc CreateLinkedTask(CreateLinkedTaskRequest) returns (CreateLinkedTaskResponse);
  // FireSchedule routes one schedule.fired event of the schedule without
  // advancing it.
  rpc FireSchedule(FireScheduleRequest) returns (FireScheduleResponse);
}

message AgentLink {
  // ...
  string agent = 7; // gritz.task kinds: the agent of the tasks it names.
}

message AgentSchedule {
  reserved 9; // prompt: moved to the trigger consuming schedule.fired
}
```

## Implementation Plan

1. **gritz source and link types** — Delivers: `gritzevents` with the
   `gritz.task`/`gritz.schedule` link types and built-in event types,
   `AgentLink.Agent` in the model and proto, its `ValidateAgent` checks, and the
   target check in `subscribeLink`. Depends on: nothing. Verifiable by: an
   agent with a `gritz.task` kind saves; `create_link` to a task of the named
   agent succeeds, to another agent's task or the caller's own URL fails.
2. **Lifecycle events** — Delivers: `task.completed`/`failed`/`cancelled`/
   `archived` routed after the status change or archive commits. Depends on:
   (1). Verifiable by: an e2e test where a task linked by hand to another
   task's URL is woken when that task completes.
3. **`emit`** — Delivers: `OpTaskEmit` in task tokens, `EmitEvent`, the `emit`
   MCP tool, and the loop bounds chosen for F. Depends on: (1). Verifiable by:
   two hand-linked tasks exchange `task.message`.
4. **`create_task`** — Delivers: `CreateLinkedTask` and the `create_task` MCP
   tool, per the answer to A. Depends on: (1), (3). Verifiable by: the
   walkthrough as an e2e test against the local backend.
5. **Addressing** — Delivers: the answer to B (the `to` delivery filter).
   Depends on: (3). Verifiable by: a parent with two children reaches one.
6. **Router in a caller's transaction** — Delivers: `ApplyTx`, with `Apply`
   reimplemented on it. Depends on: nothing. Verifiable by: existing router
   tests, plus a rollback test that leaves no task behind.
7. **Schedules emit** — Delivers: `schedule.fired`, the scheduler routing it
   through `ApplyTx`, the migration moving each schedule's prompt into a
   trigger, `FireSchedule` and the "Run now" action. Depends on: (1), (6).
   Verifiable by: the e2e schedule tests rewritten against triggers, and a task
   linked to a schedule woken by a fire.
8. **Web UI** — Delivers: the `agent` field on `gritz.task` kinds in the agent
   editor, schedule triggers in the editor, and links to linked tasks on the
   task page. Depends on: (1), (7). Verifiable by: editing the walkthrough's
   agents in the UI.

## Trade-offs

- **Bring back child tasks.** The previous design worked but every task row
  carried a parent attribute every handler had to authorize on, and steering a
  child meant cross-task writes. Links and events reuse delivery, waking,
  conditions and claims that already exist and are already understood by
  operators.
- **An implicit self-subscription or a `send_message` tool.** Simpler for one
  pair of tasks, but it creates a delivery path no link kind controls, so
  `wake` and conditions would need a second home. Keeping "only through a link
  with a kind" means one rule for GitHub, Jira, custom and gritz events.
- **Schedules keep creating tasks directly.** Less migration, but then
  schedules can't dedupe with `yield_to`, can't wake a running task, and "Run
  now" needs its own code path again (which #2421 just deleted).
- **Task URLs as UI URLs** (`https://gritz.dev/ui/tasks/<id>?org=<org>`).
  Clickable, but they depend on the server's base URL, which tests and the dev
  stack change, and the org query parameter is redundant. `gritz://` URLs are
  stable identifiers; the UI renders them as task links.

## Open Questions

### A. How `create_task` is implemented

**Direct.** `CreateLinkedTask` creates the child and both links in one
transaction. The gate is one-sided: the parent's kind. The child's link to the
parent needs a kind of the child's agent that nothing in the call names.
Options:

1. *The child's agent has a `gritz.task` kind naming the parent's agent*
   (`orchestrator` above). It's found by that name; `ValidateAgent` already
   allows at most one per named agent, so the lookup is unambiguous. No kind,
   no link: the child never hears the parent. No new field and no cross-agent
   reference beyond what kinds already have.
2. *The parent's kind names it* (`child_kind: orchestrator`). Explicit, but a
   reference into another agent's config that must be validated when either
   agent is saved, and that the router must tolerate going stale.
3. *A built-in kind every agent has.* No config, but its events and `wake`
   would be fixed defaults, which is the implicit subscription the settled
   design rules out.

Option 1 can also be made the child's opt-in: refuse creation when the child's
agent has no kind naming the parent's agent. That gives two-sided consent
without triggers, at the cost of children that never need to hear the parent
having to declare a kind anyway.

**As an emit.** `create_task` emits `task.create_requested` on the parent's
URL with attrs `agent` (the parent's) and `target` (the kind's agent), and the
target agent declares a trigger for it. The trigger is the target's opt-in,
names the child's link kind through the existing `link` field (as triggers do
for PRs; the event's URL is the parent's, so the child's link lands on it for
free), and brings conditions and `yield_to`. What it requires:

- *Targeting.* Agents are evaluated independently, so every agent with a
  trigger on `task.create_requested` would fire. The router must add
  `target equals <the trigger's agent>` to these triggers, as for
  `schedule.fired`.
- *Exactly one.* `Apply` is best-effort and returns outcomes, not errors. The
  RPC needs `ApplyTx` (layer 6) so the creation and the parent's link commit
  together, must fail when no trigger matched or it yielded, and reads the
  child's ID from `TriggerMatch.TaskID`.
- *Two-sided config.* Every pairing needs a kind on the parent and a trigger
  on the child.

**Recommendation:** direct with option 1. Every requirement of the emit variant
is a special case in the router (a hidden condition, an exactly-one contract
on an API built to be best-effort), and what it buys (the target's opt-in) is
available from option 1's opt-in variant. The emit variant is the better
choice only if conditions or `yield_to` on child creation turn out to be
needed; `yield_to` can also be had directly by checking the parent kind's claim.

### B. Addressing one child

A parent's emit on its own URL reaches every child linked to it. Options:

1. **A `to` delivery filter.** `task.message` declares a `to` attr; when it's
   set, the router delivers only to tasks it lists, among those whose links
   match. It only ever narrows delivery, so it adds no permission. Cheap: one
   check in `Plan`'s delivery loop.
2. **Conditions on the child's kind** (`to equals ${task.id}`). No router
   change, but conditions have no self-reference today, and every child kind
   must remember to add it.
3. **One URL per conversation** (`gritz://task/100/to/101`). Each child links
   to its own sub-URL. Clean fan-out, but the parent no longer speaks on just
   its own URL, and a broadcast needs a second emit per child.
4. **Broadcast and let children ignore what isn't theirs.** Every message
   wakes every child, paying for a run each.

**Recommendation:** 1. Siblings don't hear each other unless one links to the
other through a kind naming the sibling's agent; the parent can pass sibling
IDs in the prompt.

### C. The actor of gritz events

Gritz events have no user. Options:

1. **No actor, like custom events.** Every gritz type is `Public`, so every
   trigger and entry must say `public: true`. That conflates "from an
   outsider" with "from inside gritz", and `public` stops meaning anything for
   these types.
2. **Org-internal.** An event built by the server for a resource of org X is a
   member event in X: `Plan` treats `Source == "gritz"` as `IsMember` for its
   one org, and gritz types are not `Public`. The emitter is identified by the
   `agent` and `task`/`schedule` attrs, which conditions can use.
3. **The human behind the task.** Tasks store no creating user, and tasks
   created from webhooks or schedules have none.

**Recommendation:** 2. The catch is laundering: a task woken by a public event
(a non-member's PR comment) can emit a member-trusted `task.message`. That is
bounded because the message reaches only tasks whose agents declared a kind
naming the emitter's agent, and it carries the emitter's name, but agents that
accept public events should be treated as speaking for outsiders when choosing
what to link to them.

### D. What scopes `emit`

Which types:

1. **Only `task.message`.** No config; topics travel as an attr. Lifecycle
   types are server-only.
2. **Declared on the agent** (`emits: [review.ready, ...]`). Lets receivers
   select by type rather than attr, but needs G's custom-type route.

Which scope:

1. **Reuse `task.write` on the own ID.** No new op, but every holder of a
   broad `task.write` (an API key) could then emit as any task.
2. **A new `task.emit` op**, granted in task tokens on the own ID with
   `task.archived:"false"` like the other task scopes, so archiving revokes it.

**Recommendation:** `task.message` only, and `task.emit`. `EmitEvent` is only
meaningful from a task, and a separate op keeps keys from acquiring it.

### E. Reading a child

1. **Events only.** The parent learns what the child chooses to tell it, plus
   lifecycle events; `task.completed` carries the run's last `report`.
2. **Read through a link.** `GetTask`, `ListEventsByTask` and
   `ListLogChunksByTask` allow a task token to read a task it holds a
   `gritz.task` link to. That is not a scope attribute, but it is a store
   lookup in every read handler, which today authorize purely on
   `task.ScopeAttr()` after the load: the same shape and the same spread as
   `task.parent`.

**Recommendation:** 1. Add 2 only if real use shows events don't carry enough.

### F. Loop and fan-out bounds

Two agents whose kinds wake each other can ping-pong, and `create_task` can
recurse. Options, not exclusive:

- **Depth.** A task created by `create_task` gets depth = parent's + 1, stored
  as a number on the task (not a reference, so no auth impact); creation fails
  past a limit.
- **Fan-out.** `create_task` fails when the caller already holds N unarchived
  links of agent-naming kinds.
- **Wake rate.** Deliveries of gritz events that would wake a task beyond N per
  hour are added without waking.
- **Per-agent concurrency.** At most N unarchived tasks per agent.

**Recommendation:** depth and fan-out in layer 3/4, since they're checks on a
single call; wake rate only if ping-pong shows up, since each wake is a run the
agent chose to cause.

### G. Event type model

1. **Built-in types only** (the table above). Fixed attrs, no org config,
   validated by `ValidateAgent` like GitHub's.
2. **Org custom types on `gritz.task`.** Orgs declare `review.ready` with their
   own attrs, and tasks emit them. Requires relaxing
   `ValidateCustomEventTypes` (custom types must be source `custom`, `Public`,
   and name only `custom` link types), and agent-declared emit lists (D).

**Recommendation:** 1, with `topic` as a free attr on `task.message` for
conditions. Revisit when two agents need structured payloads a topic can't
carry.

### H. Delivery guarantee for lifecycle events

Lifecycle events are routed after the status change commits, like webhooks. A
crash in between loses the event, and a parent waiting on `task.completed`
sleeps forever. Routing inside the `SubmitRunnerEvents` transaction with
`ApplyTx` closes the gap, at the cost of making a runner event's transaction
write to other tasks. Is the post-commit window acceptable for a first cut?
