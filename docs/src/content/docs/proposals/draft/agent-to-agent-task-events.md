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
  `t.archived = FALSE`), and delivers to each task whose link kind, looked up
  with `agent.Link(link.Kind)`, lists the event type with holding conditions,
  waking it when that entry has `wake`. Independently, it picks each agent's
  first matching trigger; a trigger with `yield_to` yields while an unarchived
  task holds one of those claims on the URL. `Apply` writes the plan
  best-effort: a failed delivery or creation is logged and the rest continue.
- **Membership.** `store.ListAgentsForEvent` marks each org `IsMember` by the
  event's `UserID`; a non-member event reaches only `public` triggers and
  entries.
- **Agents.** `model.Agent` is an `ID` plus a free-text `Name`. Every existing
  reference to an agent is by ID: `Task.AgentID`, `Schedule.AgentID`,
  `CreateTaskRequest.agent_id`. Tasks copy their agent's runner, workspace,
  auto-archive, variables and features at creation, "so editing the agent
  doesn't move the task".
- **Link kinds** (`model.AgentLink`) name a registered link type, a claim and
  event entries. `ValidateAgent` requires each entry's event type to be of the
  link type's source and to declare that link type. `CreateLink`
  (`apiserver.subscribeLink`) rejects a kind the task's agent doesn't have.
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
  again (`Task.Start`: `Pending`, version + 1). `SubmitRunnerEvents` already
  singles out the three terminal statuses for channel messages. Archiving is
  separate (`ArchiveTask`, `archiver`) and revokes the task token through
  `task.archived`.

## Design

gritz becomes an event source beside GitHub and Jira. Tasks and schedules are
resources with URLs, and events about them go through the existing router.
Nothing reaches a task except through a link on the URL of the resource the
event is about.

An agent says which agents its tasks may create in a new list, its
**delegates**. Each entry also says what the creator hears back from a task
it created: a vocabulary of messages the parent's agent defines, and
lifecycle switches. The caller owns that contract. The created task's agent
declares nothing.

### Resources and link types

A new package registers source `gritz` into `DefaultSchemaRegistry`, the way
`githubserver` and `atlassianserver` register theirs:

| Link type | Canonical URL | Resource | Offered under "Follows" |
| --- | --- | --- | --- |
| `gritz.task` | `gritz://task/<id>` | a task | no: only delegate links use it (but see [parent to child](#2-parent-to-child)) |
| `gritz.schedule` | `gritz://schedule/<id>` | a schedule of an agent | yes |

IDs are global, so the URL needs no org: routing is still scoped by the event's
`Orgs`, which for every gritz event is the one org that owns the resource.

A task speaks on its own URL and nowhere else. `ValidateAgent` rejects a
`gritz.task` link kind, so the only links on a task's URL are the delegate
links `create_task` writes.

### Delegates

`model.Agent` gains `Delegates`. The agent editor shows them as their own
section, **Delegates to**, between "Starts on" (triggers) and "Follows" (link
kinds). Each entry names one agent whose tasks this agent's tasks may create:

```yaml
# agent "Orchestrator"
delegates:
  - agent: 17             # "PR Reviewer"; see open question 1
    messages:
      - name: result
        description: Your findings, once the review is done.
      - name: question
        description: Ask when you cannot continue without an answer.
    lifecycle: [task.failed, task.cancelled]
```

- **The entry is the whole permission check** for creating a task of that
  agent, and it is one-sided: the target agent declares nothing to be
  creatable. A link kind is no longer involved.
- **Messages** are the only messages a task created under the entry may emit
  to its creator. The description tells the created task when to emit each.
- **Lifecycle** holds one switch per server-emitted task event (completed,
  failed, cancelled, archived; whether completed is offered is
  [open question 3](#3-the-completed-switch)). On means the creator hears it.
- **Everything the creator hears through the entry wakes it**: every allowed
  message and every lifecycle event switched on. An entry has no `public` flag,
  no conditions and no `wake` flag.

`ValidateAgent` checks that each entry names a live agent of the org, that no
two entries name the same agent (the entry is found by the created task's
agent), that message names are unique in the entry and match the custom-name
pattern (`reCustomName`), that each has a description, and that lifecycle
lists only the four task events. An agent may delegate to itself; loops are
[open question 5](#5-loop-and-fan-out-bounds).

Because the caller owns the vocabulary, the same agent can be given different
messages by different parents, and its prompt can't hardcode message names.
The created task is shown its messages at run time (see
[`get_my_task`](#get_my_task)).

### `create_task`

A new agent MCP tool, `create_task(agent, prompt)`, backed by a new RPC
`DelegateTask`, returns the new task's ID. `agent` names one of the caller's
agent's delegates; what the coding agent types is
[open question 1](#1-how-agents-are-referenced). In one transaction, the
server:

1. Finds the caller's agent's delegate entry for the target agent, and fails
   with the list of delegates when there is none.
2. Creates a task of the target agent from its template, exactly as a trigger
   or schedule does, with the agent's prompt then `prompt` as instructions.
3. Copies the entry's messages onto the new task (`Task.Messages`, a new
   `tasks.messages` column), the way it copies the agent's variables and
   features.
4. Writes the **delegate link** on the caller: a `task_links` row on
   `gritz://task/<child>` whose kind is the reserved `model.DelegateKind`.

Authorization is `task.write` on the caller's own task plus the stored config:
the delegate list as saved when the call is made. The token carries no
`task.create` grant and nothing about the target agent's workspace or runner.
The org admin who added the delegate consented to that agent's workspace being
used.

### Delegate links and routing

A delegate link is an ordinary `task_links` row, so the parent's children are
its delegate links, listed by `ListLinks` and `get_my_task` like any other
link, and an archived parent stops hearing them because `FindSubscribedLinks`
already skips archived tasks. Its kind is the reserved `DelegateKind`, which no
agent can declare (`ValidateAgent` rejects the name) and `CreateLink` can't
write: only `DelegateTask` creates one. It holds no claim.

The delegate entry isn't stored on the link. The router resolves it when an
event arrives: in `Plan`'s delivery loop, a link of `DelegateKind` is looked
up with `agent.Delegate(emitter.AgentID)` instead of `agent.Link(link.Kind)`,
where `emitter` is the task the event is about, carried on a new
`InputEvent.Task` field. The entry stands in for a link kind with one entry per
allowed message and lifecycle switch, all waking, no conditions:

```go
// Link returns the link kind a delegate link of d behaves as.
func (d AgentDelegate) Link() AgentLink
```

so the rest of the loop (link type check, entry match, wake) runs unchanged.
An entry dropped since the link was made delivers nothing, as a dropped link
kind does today. Lifecycle switches are read live, so editing them takes
effect on the next event.

Gritz events are org-internal: an event the server builds about a resource of
org X is a member event in X (`Plan` treats `Source == "gritz"` as `IsMember`
for its one org), and no gritz type is `Public`. That's why the editor never
shows a `public` control for gritz events, on delegates, on `gritz.schedule`
link kinds, or on `schedule.fired` triggers.

### Messages: `emit`

A new agent MCP tool, `emit(message, body)`, backed by a new RPC `EmitEvent`.
`message` must be one of the task's own `Task.Messages`; a task with none, one
no task created, can emit nothing. The check reads only the caller's own row.
The server builds the event; the task supplies only its content:

```go
eventrouter.InputEvent{
	Source: "gritz",
	Type:   "task.message",
	URL:    "gritz://task/<id>", // always the caller's own task
	Data:   req.Body,
	Orgs:   []int64{task.OrgID},
	Task:   &eventrouter.TaskRef{ID: task.ID, AgentID: task.AgentID},
	Attrs:  {"message": {req.Message}},
}
```

`task.message` is the single registered type that carries every message on
the wire; the `message` attr is matched by the delegate link's stand-in kind,
which lists exactly the entry's messages. Neither shows up in any editor. What
a user configures and a coding agent sees is the named messages of a delegate
entry; there is no generic message type and no `topic` attribute to set.

The URL is never taken from the caller, so a task can't speak as another task.
`EmitEvent` needs a new `task.emit` op, which task tokens get on their own ID
with `task.archived:"false"` like their other task scopes, so archiving
revokes it. A separate op keeps API keys with a broad `task.write` from
emitting as tasks. The RPC returns the number of tasks the event reached. The
emit is also recorded on the emitting task's own timeline.

A task's messages are a snapshot taken at creation, like its variables and
features, so the emit check never leaves the task's own row. Delivery reads the
creator's entry live: when the parent's agent later drops a message, a task
created before the change can still emit it, and it is delivered to nobody
(`EmitEvent` returns 0).

### Lifecycle events

The server routes `task.completed`, `task.failed` and `task.cancelled` from
`SubmitRunnerEvents` when the fold changes the status to that terminal status
(the branch that sets `notification.TaskStatus` today), and `task.archived`
from `ArchiveTask` and the archiver. Routing happens after the status change
commits, the way webhook events are routed today (see
[open question 6](#6-delivery-guarantee-for-lifecycle-events)). The task's own
token never emits one.

| Type | Body |
| --- | --- |
| `task.completed` | the run's last `report`, if any |
| `task.failed` | the failure reason |
| `task.cancelled` | |
| `task.archived` | |

Each declares `gritz.task` as its link type. They're emitted for every task,
and reach only delegate links whose entry has the switch on (or, depending on
open question 2, a child's link on its parent).

### `get_my_task`

The contract has to be visible at run time, so `get_my_task` gains two
sections, both read from the caller's own task and agent:

- **Messages you may emit to your creator**: `Task.Messages`, names with
  descriptions. Absent for a task no task created.
- **Agents you may delegate to**: the caller's agent's delegates, each with
  the reference `create_task` takes (open question 1), the agent's name, and
  the messages a task created under it may send back.

The child's tasks, the parent's delegate links, are already in its links.

### How this stays out of the auth layer

| Child tasks (#954) | This design |
| --- | --- |
| `task.parent` attribute on every task row's `ScopeAttr()` | none; the relationship is the parent's delegate link |
| `task.create:{task.parent,task.workspace,task.runner}` minted per token | `create_task` checks the caller's agent's delegates at call time; the token is unchanged |
| parent-scoped `task.read`/`task.write` to read and steer children | the parent hears the child through its delegate link; no cross-task read or write (see [open question 4](#4-reading-a-child)) |
| the child's rights derived from its parent | the child's emit check reads its own row (`Task.Messages`) |
| `create_child_task`, `list_child_tasks`, `update_child_task`, `list_child_task_logs` | `create_task`, `emit`; children are listed by `get_my_task`'s links |

The only token change is `task.emit` on the task's own ID. Delivery to other
tasks is done by the router, server-side, against config the org's admins
wrote, so no task ever acts on a row other than its own.

### Schedules as an event source

A schedule becomes a clock: on each occurrence it emits `schedule.fired` on
`gritz://schedule/<id>` with attrs `schedule` (its name) and `agent` (its
agent), and creates nothing itself. Agents consume it with triggers, tasks
with links.

**Today's schedules.** Schedules stay declared and edited in their agent
(#2421), keeping their IDs and run state. What creates a task is an explicit
trigger on the same agent:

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
`wake`, and is woken on every occurrence until it's archived. `CreateLink`
checks only that the schedule exists in the org. Two caveats: such a task
completes between occurrences, so its agent's auto-archive delay must exceed
the period or the task is archived and stops hearing it
(`FindSubscribedLinks` skips archived tasks); and the schedule's own agent's
trigger fires too, if it has one, because deliveries and triggers are
independent.

### End-to-end walkthrough

Agent "Orchestrator" delegates to "PR Reviewer" as in the YAML above
(messages `result` and `question`; lifecycle `task.failed` and
`task.cancelled`). "PR Reviewer" has no configuration for this. Task 100 is an
Orchestrator task created from a GitHub PR.

1. **Parent creates the child.** Task 100's `get_my_task` lists PR Reviewer
   under the agents it may delegate to. It calls
   `create_task(agent: <PR Reviewer>, prompt: "Review the auth changes in PR #42")`.
   The server finds Orchestrator's entry for PR Reviewer, creates task 101 of
   PR Reviewer with the agent's prompt and the given prompt, copies `result`
   and `question` onto 101's messages, and writes the delegate link:

   | Task | URL | Kind | Holds because |
   | --- | --- | --- | --- |
   | 100 | `https://github.com/acme/app/pull/42` | `github.pr` | its trigger |
   | 100 | `gritz://task/101` | `DelegateKind` | `create_task` |

   `create_task` returns `101`.

2. **Child asks a question.** Task 101's `get_my_task` shows it may emit
   `result` ("Your findings, once the review is done.") and `question` ("Ask
   when you cannot continue without an answer."). It calls
   `emit(message: "question", body: "Should I review the migration too?")`.
   `question` is in 101's messages, so the server routes `gritz:task.message`
   on `gritz://task/101` with `message=question`. The router finds 100's
   delegate link, resolves Orchestrator's entry for PR Reviewer (101's agent),
   which allows `question`, and adds the event to 100, waking it. 101's run
   ends and the fold sets `Completed`; the entry doesn't switch on
   `task.completed`, so 100 hears nothing more.

3. **Parent answers.** How 100 reaches 101 is
   [open question 2](#2-parent-to-child). With the placeholder from the editor
   mock (option a: 101 holds a "Parent task" link on `gritz://task/100` that
   lists a generic message), 100 emits that message on its own URL, it is
   delivered to 101 and wakes it: 101 goes from `Completed` to `Pending`
   (version 2) and runs again with the answer in its events.

4. **Child finishes.** Task 101 calls `emit(message: "result", body: ...)`.
   The event reaches 100 through the delegate link and wakes it. If 101 had
   tried `emit(message: "summary", ...)`, `EmitEvent` would have failed with
   the list of its messages.

5. **Wrap-up.** Task 100 posts the review on the PR and ends. When 101 is
   auto-archived, the server routes `gritz:task.archived` on
   `gritz://task/101`; the entry doesn't switch it on, so nothing is
   delivered. Had 101 failed instead, `task.failed` would have woken 100.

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

// MessageEvent builds the event of task emitting message with body.
func MessageEvent(task *model.Task, message, body string) eventrouter.InputEvent

// LifecycleEvent builds the event of type typ about task.
func LifecycleEvent(task *model.Task, typ, body string) eventrouter.InputEvent

// ScheduleEvent builds the schedule.fired event of sched, of agent.
func ScheduleEvent(sched *model.Schedule, agent *model.Agent) eventrouter.InputEvent
```

```go
package model

// DelegateKind is the reserved kind of the link a task holds on a task it
// created. No agent declares it. // new
const DelegateKind = "delegate"

// AgentDelegate is an agent whose tasks the agent's tasks may create, and what
// the creator hears back from them. // new
type AgentDelegate struct {
	// AgentID is the agent created tasks are of.
	AgentID int64 `json:"agent_id"`
	// Messages are the only messages a task created under the entry may emit
	// to its creator.
	Messages []DelegateMessage `json:"messages,omitempty"`
	// Lifecycle are the task event types the creator hears, e.g. "task.failed".
	Lifecycle []string `json:"lifecycle,omitempty"`
}

// DelegateMessage is a message a created task may emit, and when to emit it. // new
type DelegateMessage struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

// Link returns the link kind a delegate link of d behaves as: every message
// and switched-on lifecycle event, all waking. // new
func (d AgentDelegate) Link() AgentLink

type Agent struct {
	// ...
	Delegates []AgentDelegate // new
}

// Delegate returns the entry for agentID, and false if a has none. // new
func (a *Agent) Delegate(agentID int64) (AgentDelegate, bool)

type Task struct {
	// ...
	// Messages are the messages the task may emit to its creator, copied from
	// the creator's delegate entry at creation. Nil when no task created it. // new
	Messages []DelegateMessage
}

// Schedule.Prompt is removed; it moves to the trigger that consumes the
// schedule's events. // removed
```

```go
package eventrouter

// TaskRef is the task a gritz task event is about. // new
type TaskRef struct{ ID, AgentID int64 }

type InputEvent struct {
	// ...
	// Task is the task the event is about, for gritz task events; nil
	// otherwise. Delegate links resolve their entry by its agent. // new
	Task *TaskRef
}

// ApplyTx is Apply inside the caller's tx: it writes the plan without
// committing, and returns the notifications to publish after commit. // new
func (r *Router) ApplyTx(ctx context.Context, tx *sql.Tx, input InputEvent, plan *Plan) ([]RouteOutcome, []model.Notification)
```

```go
package authscope

// OpTaskEmit is the right to emit an event on a task's own URL. // new
var OpTaskEmit = []string{"task", "emit"}
```

```go
package agentauth

// Scopes additionally grants task.emit on the task's own id. // changed
func Scopes(opts ScopeOptions) authscope.Scopes
```

```go
package agentmcp

// createTask creates a task of one of the agent's delegates and returns its ID. // new tool "create_task"
// emit emits one of the task's messages to its creator. // new tool "emit"
```

**How it fits:** `server.go` registers `gritzevents` schemas with the other
sources. `DelegateTask` reads the caller's agent, creates the task, copies the
messages and writes the delegate link in one transaction. `EmitEvent` checks
the message against the caller's row, builds `MessageEvent` and calls
`Router.Route`. `SubmitRunnerEvents`, `ArchiveTask` and the archiver call
`Route` with `LifecycleEvent` after commit. `Router.Plan` resolves delegate
links with `Agent.Delegate(input.Task.AgentID).Link()`. The scheduler's `fire`
calls `ApplyTx` with `ScheduleEvent` instead of creating a task. The agent MCP
tools call the new RPCs with the task token.

Proto additions:

```proto
service GritzService {
  // DelegateTask creates a task of one of the caller task's agent's delegates
  // and links the caller to it.
  rpc DelegateTask(DelegateTaskRequest) returns (DelegateTaskResponse);
  // EmitEvent emits one of the task's messages to its creator. Requires
  // task.emit on the task.
  rpc EmitEvent(EmitEventRequest) returns (EmitEventResponse);
  // FireSchedule routes one schedule.fired event of the schedule without
  // advancing it.
  rpc FireSchedule(FireScheduleRequest) returns (FireScheduleResponse);
}

message Agent {
  // ...
  // Agents whose tasks the agent's tasks may create, and what the creator
  // hears back. Shown as "Delegates to".
  repeated AgentDelegate delegates = 14;
}

message AgentDelegate {
  int64 agent_id = 1;
  repeated DelegateMessage messages = 2;
  repeated string lifecycle = 3;  // task.completed, task.failed, task.cancelled, task.archived
}

message DelegateMessage {
  string name = 1;
  string description = 2;  // When the created task should emit it.
}

message Task {
  // ...
  repeated DelegateMessage messages = 22;  // Set on a task another task created.
}

message AgentSchedule {
  reserved 9; // prompt: moved to the trigger consuming schedule.fired
}
```

## Implementation Plan

1. **gritz source** — Delivers: `gritzevents` with the `gritz.task` and
   `gritz.schedule` link types and the built-in event types, gritz events
   treated as member events, and `ValidateAgent` rejecting `gritz.task` link
   kinds and the reserved `DelegateKind`. Depends on: nothing. Verifiable by:
   registry and validation tests.
2. **Delegates config** — Delivers: `AgentDelegate` in the model, proto and
   store, its `ValidateAgent` checks, and `UpdateAgent`/`put_agent` accepting
   it. Depends on: nothing. Verifiable by: saving an agent with delegates;
   invalid entries rejected.
3. **`create_task`** — Delivers: the `tasks.messages` migration,
   `DelegateTask`, the delegate link, the `create_task` tool, and both new
   `get_my_task` sections. Depends on: (1), (2). Verifiable by: an e2e test
   where a task creates a delegate's task and sees it in its links, and the
   child sees its messages.
4. **`emit` and delegate delivery** — Delivers: `OpTaskEmit` in task tokens,
   `EmitEvent`, the `emit` tool, `InputEvent.Task`, and delegate links
   resolved in `Plan`, plus the loop bounds chosen in open question 5.
   Depends on: (3). Verifiable by: steps 1, 2 and 4 of the walkthrough as an
   e2e test; an emit outside the task's messages fails.
5. **Lifecycle events** — Delivers: the four task events routed after commit
   and delivered per the entry's switches. Depends on: (4). Verifiable by: a
   delegate entry with `task.failed` on wakes the parent when the child fails.
6. **Parent to child** — Delivers: the answer to open question 2. Depends on:
   (4). Verifiable by: step 3 of the walkthrough.
7. **Router in a caller's transaction** — Delivers: `ApplyTx`, with `Apply`
   reimplemented on it. Depends on: nothing. Verifiable by: existing router
   tests, plus a rollback test that leaves no task behind.
8. **Schedules emit** — Delivers: `schedule.fired`, the scheduler routing it
   through `ApplyTx`, the migration moving each schedule's prompt into a
   trigger, `FireSchedule` and the "Run now" action. Depends on: (1), (7).
   Verifiable by: the e2e schedule tests rewritten against triggers, and a task
   linked to a schedule woken by a fire.
9. **Web UI** — Delivers: the "Delegates to" section in the agent editor
   (agent picker, messages with descriptions, lifecycle switches, no public,
   conditions or wake controls), schedule triggers in the editor, and links
   to created tasks on the task page. Depends on: (2), (8). Verifiable by:
   editing the walkthrough's agents in the UI.

## Trade-offs

- **Bring back child tasks.** The previous design worked but every task row
  carried a parent attribute every handler had to authorize on, and steering a
  child meant cross-task writes. Delegate links reuse delivery, waking and
  archive handling that already exist.
- **A link kind that names an agent** (the previous revision of this
  proposal). One config element did three jobs: what the parent hears, which
  tasks a link may name, and permission to create. It needed a matching kind on
  the child's agent for the child's side, and it exposed `public`, conditions
  and `wake` controls that mean nothing for a conversation between two tasks
  of one org. A separate delegate list gives the permission one obvious home,
  and its fixed shape (messages, switches, always wake) is all the editor has
  to show.
- **Callee-owned messages.** The created task's agent could declare what it
  emits, so its prompt could name its messages. But then one agent offers one
  vocabulary to every caller, and the caller has to read another agent's
  config to know what it will hear. With the caller owning the contract, the
  parent's config alone says what it will be woken by, and the created task
  learns its vocabulary at run time.
- **Read the creator's entry live for the emit check.** The check would then
  follow config edits exactly, but it needs the child's creator: either a
  parent reference on the task, or a lookup of the delegate link on the
  child's URL and a read of another task's agent on every emit. Copying the
  messages at creation follows the variables and features precedent and keeps
  the check on the caller's own row; the cost is that a dropped message can
  still be emitted and is then delivered to nobody.
- **A separate table for delegate links.** A `task_delegations` row would
  avoid a reserved kind, but routing, `ListLinks`, `get_my_task` and the
  archived-task filter would all need a second path. A reserved kind reuses
  them, with one branch in `Plan`.
- **`create_task` as an emit.** `create_task` could emit a request event that
  the target agent's trigger picks up, giving the target an opt-in. It needs a
  hidden targeting condition, an exactly-one contract on the best-effort
  `Apply`, and config on both sides. The delegate list is one-sided by design,
  so none of that is needed.
- **An implicit self-subscription or a `send_message` tool.** Simpler for one
  pair of tasks, but it creates a delivery path that no link controls.
- **Schedules keep creating tasks directly.** Less migration, but then
  schedules can't dedupe with `yield_to`, can't wake a running task, and "Run
  now" needs its own code path again (which #2421 just deleted).
- **Task URLs as UI URLs** (`https://gritz.dev/ui/tasks/<id>?org=<org>`).
  Clickable, but they depend on the server's base URL, which tests and the dev
  stack change, and the org query parameter is redundant. `gritz://` URLs are
  stable identifiers; the UI renders them as task links.
- **Org-internal trust.** Treating gritz events as member events is what lets
  the editor drop `public` for them. The catch is laundering: a task woken by
  a non-member's PR comment can emit a member-trusted message. That's bounded:
  the message reaches only the task's creator, through an entry whose
  vocabulary the creator's agent defined.

## Open Questions

### 1. How agents are referenced

The design refers to an agent in three places: the delegate entry, the
argument of `create_task`, and the `agent` attribute on gritz events
(`schedule.fired`, and conditions a user writes on it). An agent is an `id`
plus a free-text `name`: the `agents` table has no unique constraint on name,
`ValidateAgent` checks neither its format nor its uniqueness, and real agents
are named "PR Reviewer" and "CI Fixer". Existing references are by ID.

Options:

- **By ID.** Unambiguous and rename-proof, and it matches `Task.AgentID`,
  `Schedule.AgentID` and `CreateTaskRequest.agent_id`.
  - *Delegate entry:* stored as `agent_id`; the editor shows a picker of
    agents by name, so the user never types it.
  - *`create_task`:* the coding agent passes the ID that `get_my_task` lists
    beside each delegate's name. It always reads that list before calling, so
    an opaque number costs little, but a prompt can't say "delegate to the PR
    Reviewer" and have the agent call it without the lookup.
  - *`agent` attribute:* the value is an ID, so a hand-written condition
    (`agent equals 17`) is unreadable; the editor would need a picker for
    this attr, which `AttrDef.Values` (a static, org-independent list) can't
    supply today.
- **Unique names per org.** A migration adds a unique index on
  `(org_id, name)` for live agents, after renaming duplicates.
  - *Delegate entry:* could store the name, but a rename silently breaks it,
    so it would still store the ID and only display the name.
  - *`create_task`:* the coding agent types the name it reads in its prompt or
    `get_my_task` (`create_task(agent: "PR Reviewer")`), matched exactly;
    case and spaces make mistakes likely, and a rename breaks prompts that
    name it.
  - *`agent` attribute:* readable conditions, broken by a rename.
- **A slug.** Agents gain an immutable, unique, identifier-shaped `slug`
  (`pr-reviewer`), set at creation (derived from the name, editable until
  first use or never).
  - *Delegate entry:* stored as ID or slug, displayed by name.
  - *`create_task`:* the coding agent types the slug, which prompts can name
    and renames don't break.
  - *`agent` attribute:* readable, stable conditions.
  - Cost: a new field every agent needs, a migration to fill it, and one more
    thing to show and explain in the editor.

The places can mix: an ID in the stored entry in every option, with the
question being what `create_task` and the `agent` attribute accept.
**Recommendation:** store IDs everywhere, and have `create_task` accept the ID
listed by `get_my_task`; the delegate list is short and the coding agent reads
it first. Add a slug only if prompts that name a delegate directly turn out to
matter, and use it for the `agent` attribute at the same time.

### 2. Parent to child

What the parent may say to a task it created, and how the child is set up to
hear it, is not designed. The editor mock keeps a link kind on the child under
"Follows" of a new link type, "Parent task", listing a generic task message
and task archived. That is a placeholder, not a decision.

- **(a) A "Parent task" link type on the child's agent.** It means "the task
  that created this one, whichever agent it is of". `create_task` gives the
  child a link of that kind on the parent's URL when the child's agent has
  one; without one, the child never hears its parent. The parent speaks with a
  generic message on its own URL. The child's agent decides which events wake
  it, with the usual entry controls. Costs: the child side is config on the
  callee again, which the delegate design otherwise avoids; the generic
  message has no vocabulary, so the asymmetry with child-to-parent messages
  needs explaining; and the parent's agent can't tell whether a delegate will
  hear it at all.
- **(b) The delegate entry also declares what the parent may send.** A second
  message list on the entry (for example `answer`, "Reply to a question"), and
  `create_task` gives the child a delegate-style link on the parent's URL
  whose stand-in kind lists those messages, all waking. The caller owns both
  directions, the child is shown both lists, and the child's agent configures
  nothing. Costs: a second list per entry; the child holds a link on the
  parent, so its creator's ID is in its links (which is information, not a
  right).
- **(c) Instructions instead of events.** The parent adds an instruction to
  the child with a new `instruct_task(id, text)`. Instructions already wake.
  But that's a write to another task's row, which is the parent-scoped
  `task.write` that #954 removed.

Addressing one child among several (the old question B) applies to (a) and
(b), because a parent's emit on its own URL reaches every child linked to it:

- **A `to` delivery filter.** An emit may name task IDs; the router delivers
  only to those among the matching links. It only narrows delivery, so it adds
  no permission.
- **Per-child URLs** (`gritz://task/100/to/101`). Each child links to its own
  sub-URL. Clean, but the parent no longer speaks only on its own URL, and a
  broadcast needs one emit per child.
- **Broadcast**, with children ignoring what isn't for them. Every message
  wakes every child, each a run.

**Recommendation:** (b) with the `to` filter. It keeps the contract in one
place, the entry the parent's agent owns, and mirrors the child-to-parent
direction. Siblings don't hear each other in any option; the parent relays.

### 3. The "completed" switch

`task.completed` fires at every run boundary of the child, and with delegate
entries on means wake. A child that asks a question ends its run, so the parent
is woken twice for one exchange (the run sees both events, but the second wake
can start a second run if the first has already begun), and a parent can't
tell "stopped to wait" from "done". Options:

- **Offer it as is.** Simple, and some parents want to know every stop; the
  editor explains that it fires after every run.
- **Drop it.** The child says it's done with a message (`result`), and
  `task.failed`, `task.cancelled` and `task.archived` cover the other endings.
  Risk: a child that ends without emitting anything leaves the parent asleep
  until it is archived.
- **Replace it with "stopped silently".** The server emits `task.completed`
  only when the run that ended emitted none of its messages, which is exactly
  the case the "drop it" option misses. The emit is on the child's own
  timeline, so the check reads only the child's events since its run started.

**Recommendation:** "stopped silently", named for what it means in the
editor.

### 4. Reading a child

- **Events only.** The parent learns what the child emits, plus lifecycle
  events; `task.completed` carries the run's last `report`.
- **Read through a delegate link.** `GetTask`, `ListEventsByTask` and
  `ListLogChunksByTask` allow a task token to read a task it holds a delegate
  link to. That is not a scope attribute, but it is a store lookup in every
  read handler, which today authorize purely on `task.ScopeAttr()` after the
  load: the same shape and the same spread as `task.parent`.

**Recommendation:** events only. Add reading only if real use shows messages
don't carry enough.

### 5. Loop and fan-out bounds

Delegation can recurse (an agent delegating to itself, or A to B to A), and if
parent-to-child messages wake (question 2), two tasks can wake each other
indefinitely. Options, not exclusive:

- **No cycles in the delegate graph.** `ValidateAgent` rejects a save that
  makes the org's delegate graph cyclic. Delegation is config, so this is
  checkable up front, at the cost of reading all the org's agents on save and
  ruling out recursive self-delegation.
- **Depth.** A task created by `create_task` gets depth = parent's + 1, stored
  as a number on the task (not a reference, so no auth impact); creation fails
  past a limit.
- **Fan-out.** `create_task` fails when the caller already holds N unarchived
  delegate links.
- **Wake rate.** Gritz deliveries that would wake a task beyond N per hour are
  added without waking.

**Recommendation:** fan-out and depth in layers 3 and 4, since both are checks
on a single call; acyclicity is attractive but forbids legitimate recursion;
wake rate only if ping-pong shows up.

### 6. Delivery guarantee for lifecycle events

Lifecycle events are routed after the status change commits, like webhooks. A
crash in between loses the event, and a parent waiting on `task.failed` sleeps
until something else wakes it. Routing inside the `SubmitRunnerEvents`
transaction with `ApplyTx` closes the gap, at the cost of making a runner
event's transaction write to other tasks. Is the post-commit window acceptable
for a first cut?
