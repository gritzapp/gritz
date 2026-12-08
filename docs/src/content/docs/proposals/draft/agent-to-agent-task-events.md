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
  capability. A task token holds no `event.create` and no `task.create`, and
  `Task.ScopeAttr()` is just `task.id` and `task.archived`.
- **Custom events.** `POST /webhook/custom`
  ([`customserver.WebhookHandler`](https://github.com/gritzapp/gritz/blob/master/internal/server/customserver/webhook.go))
  is the closest thing to "something emits an event": it requires
  `event.create`, builds a `model.InputEvent` with an empty `UserID`, and
  enqueues it for the caller's org. Every custom event type must be `Public`
  (`ValidateCustomEventTypes`: "custom events have no actor"), so only public
  triggers and public link-kind entries act on them.
- **The `gritz` source.**
  [`gritzevents`](https://github.com/gritzapp/gritz/blob/master/internal/server/gritzevents/gritzevents.go),
  from the [schedule events](/proposals/implemented/schedule-events/)
  proposal, registers source `gritz` into `DefaultSchemaRegistry` with one
  link type, `gritz.schedule` (`gritz://schedule/<id>`), and one event type,
  `schedule.fired` (attrs `name` and `url`, not `Public`). `ScheduleEvent`
  builds it as an `Internal` event with the schedule's `AgentID`, so only that
  agent's triggers consider it, and a `ScheduleMeta` in `Meta`. Its
  `OutcomeHook` decodes that `Meta` to record the schedule's last task, and
  skips events without one. A task can already follow a schedule through a
  `gritz.schedule` link kind.
- **Queued routing.** Since the [event queue](/proposals/implemented/event-queue/)
  proposal, producers don't route.
  [`jobqueue.Client.EnqueueTx`](https://github.com/gritzapp/gritz/blob/master/internal/server/jobqueue/route.go)
  inserts one `route_events` River job per event, in the producer's own
  transaction; an event with a `Key` gets a job unique per org and key. The
  worker runs `Routing.RouteTx`, which calls `Router.Route(ctx, tx, orgID,
  input)` under the resource's advisory lock, runs the source's `OutcomeHook`,
  and completes the job, all in one transaction: any error rolls everything
  back and River retries (5 attempts). `Routing.Route` runs the same body in
  a transaction of its own for the callers that need the outcome
  synchronously, `TestEvent`'s fire mode and `FireSchedule`. The scheduler
  enqueues each occurrence in the transaction that advances `next_run_at`.
- **Routing.** [`eventrouter.Router.Plan`](https://github.com/gritzapp/gritz/blob/master/internal/server/eventrouter/eventrouter.go)
  routes in one org. It computes the event's canonical URL from its type's
  `LinkTypes`, loads the subscribed links on that URL (`FindSubscribedLinks`:
  links with a kind of unarchived tasks), and delivers to each task whose link
  kind, looked up with `agent.Link(link.Kind)`, lists the event type with
  holding conditions, waking it when that entry has `wake`. Independently, it
  picks each agent's first matching trigger (only `input.AgentID`'s when set);
  a trigger with `yield_to` yields while an unarchived task holds one of those
  claims on the URL. `Route` applies the plan with `taskservice.Tx.Attach` and
  `Tx.Create` in the caller's transaction.
- **Membership.** `Plan` routes an `Internal` event as a member's; otherwise
  it asks `Store.IsOrgMember` about the event's `UserID`. A non-member event
  reaches only `public` triggers and entries.
- **`model.InputEvent`** carries `Key` (dedupe), `Internal`, `AgentID`
  (limits triggers to one agent), matchable `Attrs`, persisted `Details`, and
  `Meta`: JSON the router doesn't interpret, decoded by the source's outcome
  hook. It is JSON throughout because events travel in job args.
- **Agents.** `model.Agent` is an `ID` plus a free-text `Name`. Every existing
  reference to an agent is by ID: `Task.AgentID`, `Schedule.AgentID`,
  `InputEvent.AgentID`, `CreateTaskRequest.agent_id`. Tasks copy their agent's
  runner, workspace, auto-archive, variables and features at creation, "so
  editing the agent doesn't move the task".
- **Link kinds** (`model.AgentLink`) name a registered link type, a claim and
  event entries. `ValidateAgent` requires each entry's event type to be of the
  link type's source and to declare that link type. `CreateLink` rejects a
  kind the task's agent doesn't have (`apiserver.newLink`), and writes the
  `task_links` row and its link event with the store directly.
- **Task writes.** Task creation and transitions go through
  [`taskservice`](https://github.com/gritzapp/gritz/blob/master/internal/server/taskservice/taskservice.go):
  `Service.InTx` hands out a `Tx` whose `Create`, `Archive`, `AutoArchive`,
  `ApplyRunnerEvent`, `Attach` and so on write in one transaction and queue
  notifications that publish on commit. `Tx.Create(ctx, actor, CreateParams)`
  creates a task of an agent with an optional trigger event, an optional link
  on the new task, and instructions.
- **Task states.** `model.Task.ApplyRunnerEvent` folds runner events into
  `Pending`, `Running`, `Restarting`, `Cancelling`, `Completed`, `Failed`,
  `Cancelled` (and `Draft` at creation). `Completed` is per run: a run that
  ends with no pending command completes the task, and a later wake starts it
  again (`Task.Start`: `Pending`, version + 1). `Tx.ApplyRunnerEvent` already
  singles out a change to one of the three terminal statuses for channel
  messages, and returns only an error. Archiving is separate (`Tx.Archive`
  from `ArchiveTask`, `Tx.AutoArchive` from the archiver), doesn't change the
  version, and revokes the task token through `task.archived`.

## Design

gritz is already an event source for schedules. This proposal makes tasks
resources of it too: events about a task go on its URL through the existing
queue and router, and nothing reaches a task except through a link on the URL
of the resource the event is about.

An agent says which agents its tasks may create in a new list, its
**delegates**. Each entry also says what the creator hears back from a task
it created: a vocabulary of messages the parent's agent defines, and
lifecycle switches. The caller owns that contract. The created task's agent
declares nothing.

### Resources and link types

`gritzevents` gains a second link type beside `gritz.schedule`:

| Link type | Canonical URL | Resource | Offered under "Follows" |
| --- | --- | --- | --- |
| `gritz.task` | `gritz://task/<id>` | a task | no: only delegate links use it (but see [parent to child](#2-parent-to-child)) |

Task IDs are global, so the URL needs no org, as for schedules: routing is
scoped by the org the event is enqueued for, which for every task event is
the task's.

A task speaks on its own URL and nowhere else. `ValidateAgent` rejects a
`gritz.task` link kind, so the only links on a task's URL are the delegate
links `create_task` writes, and rejects triggers on the task event types, so
a task event can't create a task (every failing task in the org would
otherwise match a `task.failed` trigger).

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
[open question 1](#1-how-agents-are-referenced). In one `taskservice`
transaction, the server:

1. Loads the caller's task, authorizing `task.write` on it, and its agent,
   and finds the delegate entry for the target agent. It fails with the list
   of delegates when there is none.
2. Creates a task of the target agent with `Tx.Create`, exactly as a trigger
   does: the agent's prompt then `prompt` as instructions, and the entry's
   messages in a new `CreateParams.Messages`, stored on the task
   (`Task.Messages`, a new `tasks.messages` column) the way the agent's
   variables and features are.
3. Writes the **delegate link** on the caller: a `task_links` row on
   `gritz://task/<child>` whose kind is the reserved `model.DelegateKind`,
   with its link event on the caller's timeline.

`CreateParams.Link` doesn't fit step 3: it links the task being created. The
link goes on another task, so `taskservice` gains `Tx.AddLink(ctx, actor,
ref, link)`, which loads and authorizes the task, writes the row and its link
event, and queues the `task_links` notification. `CreateLink` moves onto it
too, so a link is written in one place. `Create` locks the target agent and
`AddLink` the caller's row; nothing else in the transaction locks, so the
order is fixed.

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
event is routed: in `plan`'s delivery loop, a link of `DelegateKind` is looked
up with `agent.Delegate(input.Emitter.AgentID)` instead of
`agent.Link(link.Kind)`, where the emitter is the task the event is about,
carried on a new `InputEvent.Emitter` field. The entry stands in for a link
kind with one entry per allowed message and lifecycle switch, all waking, no
conditions:

```go
// Link returns the link kind a delegate link of d behaves as.
func (d AgentDelegate) Link() AgentLink
```

so the rest of the loop (link type check, entry match, wake) runs unchanged.
An entry dropped since the link was made delivers nothing, as a dropped link
kind does today. Lifecycle switches are read live, so editing them takes
effect on the next event.

`Emitter` is a typed field rather than part of `Meta`. `Meta` is opaque to
the router by contract and belongs to the source's outcome hook, and the
`gritz` hook already decodes it as `ScheduleMeta`; delegate resolution is the
router's own reading. It is not `AgentID` either: that field limits triggers
to one agent, and task events create nothing. `Emitter` has JSON tags, since
events travel in job args.

Gritz events are org-internal: every task event is built `Internal`, so `Plan`
routes it as a member's, and no gritz type is `Public`. That's why the editor
never shows a `public` control on delegates. Task events carry no `Meta`, so
the existing `gritz` outcome hook skips them; they need no hook of their own.

### Messages: `emit`

A new agent MCP tool, `emit(message, body)`, backed by a new RPC `EmitEvent`.
`message` must be one of the task's own `Task.Messages`; a task with none, one
no task created, can emit nothing. The check reads only the caller's own row.
The server builds the event; the task supplies only its content:

```go
model.InputEvent{
	Source:   "gritz",
	Type:     "task.message",
	URL:      "gritz://task/<id>", // always the caller's own task
	Data:     req.Body,
	Internal: true,
	Emitter:  &model.TaskRef{ID: task.ID, AgentID: task.AgentID},
	Attrs:    model.Attrs{"message": {req.Message}},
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
emitting as tasks.

`EmitEvent` records the emit on the emitting task's own timeline and enqueues
the event with `EnqueueTx`, in one transaction, and returns once both commit.
Delivery is the worker's, with River's retries, like every other producer's
event. It has no `Key`: each call is a new message. The RPC doesn't report
how many tasks the event reached (see [trade-offs](#trade-offs)).

A task's messages are a snapshot taken at creation, like its variables and
features, so the emit check never leaves the task's own row. Delivery reads the
creator's entry live: when the parent's agent later drops a message, a task
created before the change can still emit it, and it is delivered to nobody.

### Lifecycle events

The server emits `task.completed`, `task.failed` and `task.cancelled` when
`Tx.ApplyRunnerEvent`'s fold changes the status to that terminal status (the
branch that sets `notification.TaskStatus` today), and `task.archived` when
`Tx.Archive` or `Tx.AutoArchive` archives the task. The task's own token never
emits one.

Each is enqueued with `EnqueueTx` in the transaction that changes the status:
`SubmitRunnerEvents`, `ArchiveTask` and the archiver call it inside the
`InTx` closure they already run the transition in. The event commits with the
status change or not at all, so a crash can't lose it, and the runner-event
transaction writes nothing to other tasks: the parent is written by the route
job. To know that the status changed, `Tx.ApplyRunnerEvent` returns the
terminal status it moved to (`TaskStatusUnspecified` for none); `Archive`
already returns the task and `AutoArchive` whether it archived.

`gritzevents.LifecycleEvent` builds them `Internal`, with `Emitter` set and a
`Key` that names the transition:

| Type | Body | Key |
| --- | --- | --- |
| `task.completed` | the run's last `report`, if any | `task/<id>/<version>/task.completed` |
| `task.failed` | the failure reason | `task/<id>/<version>/task.failed` |
| `task.cancelled` | | `task/<id>/<version>/task.cancelled` |
| `task.archived` | | `task/<id>/<version>/task.archived/<archived event id>` |

A run reaches a terminal status once per version, so the version tells runs
apart. Archiving doesn't bump the version, and a task can be archived,
unarchived and archived again within one, so `task.archived` also carries the
ID of the archive's lifecycle event.

Each declares `gritz.task` as its link type. They're emitted for every task,
and reach only delegate links whose entry has the switch on (or, depending on
open question 2, a child's link on its parent). A task no task created has no
link on its URL, so its events route nowhere; enqueueing them anyway keeps the
producers free of a lookup.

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
   `question` is in 101's messages, so the server records the emit on 101's
   timeline and enqueues `gritz:task.message` on `gritz://task/101` with
   `message=question`. The route job finds 100's delegate link, resolves
   Orchestrator's entry for PR Reviewer (101's agent, from `Emitter`), which
   allows `question`, and adds the event to 100, waking it. 101's run ends
   and the fold sets `Completed`, enqueueing `task.completed` (key
   `task/101/1/task.completed`) in the same transaction; the entry doesn't
   switch it on, so 100 hears nothing more.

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

5. **Wrap-up.** Task 100 posts the review on the PR and ends. When the
   archiver auto-archives 101, it enqueues `gritz:task.archived` on
   `gritz://task/101` in the archiving transaction; the entry doesn't switch
   it on, so nothing is delivered. Had 101 failed instead, `task.failed` would have woken 100.

At no step did a task read or write a task row other than its own.

### API

```go
package gritzevents // github.com/gritzapp/gritz/internal/server/gritzevents

// LinkTypeTask is the link type of a task. // new
const LinkTypeTask = "gritz.task"

// The task event types, all of link type gritz.task. // new
const (
	EventTypeTaskMessage   = "task.message"
	EventTypeTaskCompleted = "task.completed"
	EventTypeTaskFailed    = "task.failed"
	EventTypeTaskCancelled = "task.cancelled"
	EventTypeTaskArchived  = "task.archived"
)

// TaskURL returns the canonical URL of task id. // new
func TaskURL(id int64) string

// RegisterSchemas additionally registers gritz.task and the task event
// types. // changed
func RegisterSchemas(r *eventrouter.SchemaRegistry)

// MessageEvent builds the internal event of task emitting message with
// body. // new
func MessageEvent(task *model.Task, message, body string) model.InputEvent

// LifecycleEvent builds the internal event of type typ about task, with its
// Key (see Lifecycle events). archivedEventID is the archive's lifecycle event
// for task.archived, and 0 otherwise. // new
func LifecycleEvent(task *model.Task, typ, body string, archivedEventID int64) model.InputEvent
```

```go
package model

// TaskRef is the task an event is about. // new
type TaskRef struct {
	ID      int64 `json:"id"`
	AgentID int64 `json:"agent_id"`
}

type InputEvent struct {
	// ...
	// Emitter is the task the event is about, for gritz task events; nil
	// otherwise. The router resolves delegate links by its agent. // new
	Emitter *TaskRef `json:"emitter,omitempty"`
}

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
```

```go
package taskservice

type CreateParams struct {
	// ...
	// Messages, when set, are the created task's Messages. // new
	Messages []model.DelegateMessage
}

// AddLink links ref to link.URL: it authorizes task.write on the task, writes
// the task_links row and its link event, and notifies. // new
func (tx *Tx) AddLink(ctx context.Context, a Actor, ref Ref, link *model.Link) error

// ApplyRunnerEvent additionally returns the terminal status the fold changed
// the task to, and TaskStatusUnspecified when it changed to none. // changed
func (tx *Tx) ApplyRunnerEvent(ctx context.Context, a Actor, ref Ref, ev *model.RunnerEvent) (model.TaskStatus, error)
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

**How it fits:** `gritzevents.RegisterSchemas` registers the task link and
event types beside the schedule ones. `DelegateTask` runs `Tx.Create` and
`Tx.AddLink` in one `InTx`. `EmitEvent` checks the message against the
caller's row, records the emit and calls `EnqueueTx` with `MessageEvent` in
one transaction. `SubmitRunnerEvents`, `ArchiveTask` and the archiver call
`EnqueueTx` with `LifecycleEvent` inside the transaction of the transition.
`Router.plan` resolves delegate links with
`Agent.Delegate(input.Emitter.AgentID).Link()`. The agent MCP tools call the
new RPCs with the task token.

Proto additions:

```proto
service GritzService {
  // DelegateTask creates a task of one of the caller task's agent's delegates
  // and links the caller to it.
  rpc DelegateTask(DelegateTaskRequest) returns (DelegateTaskResponse);
  // EmitEvent emits one of the task's messages to its creator. Requires
  // task.emit on the task. The event is routed asynchronously.
  rpc EmitEvent(EmitEventRequest) returns (EmitEventResponse);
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
```

## Implementation Plan

1. **Task resources** — Delivers: `gritz.task` and the task event types in
   `gritzevents`, `InputEvent.Emitter`, and `ValidateAgent` rejecting
   `gritz.task` link kinds, triggers on task events, and the reserved
   `DelegateKind`. Depends on: nothing. Verifiable by: registry and
   validation tests.
2. **Delegates config** — Delivers: `AgentDelegate` in the model, proto and
   store, its `ValidateAgent` checks, and `UpdateAgent`/`put_agent` accepting
   it. Depends on: nothing. Verifiable by: saving an agent with delegates;
   invalid entries rejected.
3. **`create_task`** — Delivers: the `tasks.messages` migration,
   `CreateParams.Messages`, `Tx.AddLink` (with `CreateLink` moved onto it),
   `DelegateTask`, the `create_task` tool, both new `get_my_task` sections,
   and the fan-out and depth bounds chosen in open question 5. Depends on:
   (1), (2). Verifiable by: an e2e test where a task creates a delegate's task
   and sees it in its links, and the child sees its messages.
4. **`emit` and delegate delivery** — Delivers: `OpTaskEmit` in task tokens,
   `EmitEvent`, the `emit` tool, and delegate links resolved in `plan`.
   Depends on: (3). Verifiable by: steps 1, 2 and 4 of the walkthrough as an
   e2e test; an emit outside the task's messages fails.
5. **Lifecycle events** — Delivers: `ApplyRunnerEvent`'s terminal status, and
   the four task events enqueued in the transition's transaction by
   `SubmitRunnerEvents`, `ArchiveTask` and the archiver, with their keys.
   Depends on: (4). Verifiable by: a delegate entry with `task.failed` on
   wakes the parent when the child fails; a rolled-back transition leaves no
   route job.
6. **Parent to child** — Delivers: the answer to open question 2. Depends on:
   (4). Verifiable by: step 3 of the walkthrough.
7. **Web UI** — Delivers: the "Delegates to" section in the agent editor
   (agent picker, messages with descriptions, lifecycle switches, no public,
   conditions or wake controls), and links to created tasks on the task page.
   Depends on: (2). Verifiable by: editing the walkthrough's agents in the UI.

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
  hidden targeting condition, an exactly-one contract on a route that runs
  later in a job, and config on both sides. The delegate list is one-sided by design,
  so none of that is needed.
- **An implicit self-subscription or a `send_message` tool.** Simpler for one
  pair of tasks, but it creates a delivery path that no link controls.
- **Route emits inline.** `EmitEvent` could route with `Routing.Route` and
  return the number of tasks the event reached, as `TestEvent` and
  `FireSchedule` do, so a child would learn that a dropped message reached
  nobody. But the child's request would then lock and write its parent, a
  failed delivery would fail the emit instead of being retried, and the
  count's only use is that rare case. Enqueueing treats an emit like every
  other produced event.
- **Lifecycle events routed after commit.** Routing them inline after the
  status change commits keeps `Tx.ApplyRunnerEvent`'s signature, but a crash
  in between loses the event, and a parent waiting on `task.failed` sleeps
  until something else wakes it. `EnqueueTx` in the same transaction closes
  that gap without the runner-event transaction writing to other tasks.
- **Enqueue lifecycle events inside `taskservice`.** The transitions could
  enqueue themselves, so no caller can forget. But `jobqueue` and
  `gritzevents` both import `taskservice`, so it would need an injected
  enqueuer and event builder; with three callers, each already holding the
  transaction, enqueueing at the call site is simpler.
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

The design refers to an agent in two places: the delegate entry and the
argument of `create_task`. An agent is an `id` plus a free-text `name`: the
`agents` table has no unique constraint on name, `ValidateAgent` checks
neither its format nor its uniqueness, and real agents are named "PR
Reviewer" and "CI Fixer". Existing references are by ID.

An earlier revision had a third place, an `agent` attribute on
`schedule.fired` for conditions. Schedule events dropped it: `ScheduleEvent`
sets `InputEvent.AgentID`, which limits triggers to the schedule's agent
without a condition anyone writes.

Options:

- **By ID.** Unambiguous and rename-proof, and it matches `Task.AgentID`,
  `Schedule.AgentID`, `InputEvent.AgentID` and `CreateTaskRequest.agent_id`.
  - *Delegate entry:* stored as `agent_id`; the editor shows a picker of
    agents by name, so the user never types it.
  - *`create_task`:* the coding agent passes the ID that `get_my_task` lists
    beside each delegate's name. It always reads that list before calling, so
    an opaque number costs little, but a prompt can't say "delegate to the PR
    Reviewer" and have the agent call it without the lookup.
- **Unique names per org.** A migration adds a unique index on
  `(org_id, name)` for live agents, after renaming duplicates.
  - *Delegate entry:* could store the name, but a rename silently breaks it,
    so it would still store the ID and only display the name.
  - *`create_task`:* the coding agent types the name it reads in its prompt or
    `get_my_task` (`create_task(agent: "PR Reviewer")`), matched exactly;
    case and spaces make mistakes likely, and a rename breaks prompts that
    name it.
- **A slug.** Agents gain an immutable, unique, identifier-shaped `slug`
  (`pr-reviewer`), set at creation (derived from the name, editable until
  first use or never).
  - *Delegate entry:* stored as ID or slug, displayed by name.
  - *`create_task`:* the coding agent types the slug, which prompts can name
    and renames don't break.
  - Cost: a new field every agent needs, a migration to fill it, and one more
    thing to show and explain in the editor.

The stored entry holds an ID in every option; the question is what
`create_task` accepts. **Recommendation:** store IDs, and have `create_task`
accept the ID listed by `get_my_task`; the delegate list is short and the
coding agent reads it first. Add a slug only if prompts that name a delegate
directly turn out to matter.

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

**Recommendation:** fan-out and depth in layer 3, since both are checks on the
`create_task` call; acyclicity is attractive but forbids legitimate recursion;
wake rate only if ping-pong shows up.
