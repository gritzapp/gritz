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
events and link kinds deliver events to tasks. A task already talks with
`reply`, and the server already knows which task is calling. What's missing is
gritz as a source of events about its own tasks, and a way for one task to
create another.

### Today's code

- **Task tokens.**
  [`agentauth.Scopes`](https://github.com/gritzapp/gritz/blob/master/internal/auth/agentauth/scope.go)
  grants `task.read` and `task.write` on the task's own ID, both constrained to
  `task.archived:"false"`, plus `github_token.create` with the GitHub token
  capability. A task token holds no `event.create` and no `task.create`, and
  `Task.ScopeAttr()` is just `task.id` and `task.archived`. Since #2677 the
  token also names its task: `AppClaims.TaskID`, carried onto the caller as
  `apiauth.UserInfo.TaskID`, and `taskservice.Caller` returns the `task` actor
  for it.
- **Messages and replies.** Since
  [task messages](/proposals/implemented/task-messages/) (#2677–#2690), text
  written to a task is one `message` event (`model.MessagePayload{Text,
  Actor}`). The actor alone decides direction: `MessagePayload.Inbound` is
  `Actor.Kind != "task"`. Inbound messages (actors `user`, `router`, or
  unspecified) enter the agent's prompt and wake it; `task` messages are the
  agent's replies, outbound, and never do. `model.Actor` is `{Kind, Name}`;
  the `task` kind has no name, because a reply only ever lives on its own task.
- **`reply`.** The agent's `reply` tool
  ([`agentmcp/xmcp.go`](https://github.com/gritzapp/gritz/blob/master/internal/runner/agentmcp/xmcp.go))
  calls the `Reply` RPC with `ReplyRequest{task_id, text}`.
  [`apiserver.Reply`](https://github.com/gritzapp/gritz/blob/master/internal/server/apiserver/message.go)
  rejects any caller whose `TaskID` isn't `req.task_id`, then runs
  `taskservice.Tx.Reply`, which writes the message on the task's own timeline
  and publishes `appended task_events`. A reply reaches no other task.
- **Agent tools.** `create_link`, `disable_link`, `reply`, `update_my_task`,
  and `get_github_token` with its capability. `get_my_task` was removed in
  #2655: the agent learns its task from the first-run brief, which the driver
  renders from the task's events and `ListLinks` (its links, and its agent's
  link kinds as `ListLinksResponse.kinds`).
- **`disable_link`.** Since
  [disable_link](/proposals/implemented/disable-link/), a task can disable one
  of its own links (`DisableLink`, `task_links.disabled_at`). A disabled link
  stays on the task as history but receives no events and holds no claim;
  `FindSubscribedLinks` skips it. It is one-way: the task calls `create_link`
  again to resubscribe.
- **Custom events.** `POST /webhook/custom`
  ([`customserver.WebhookHandler`](https://github.com/gritzapp/gritz/blob/master/internal/server/customserver/webhook.go))
  requires `event.create`, builds a `model.InputEvent` with an empty `UserID`,
  and enqueues it for the caller's org. Every custom event type must be
  `Public` (`ValidateCustomEventTypes`: "custom events have no actor").
- **The `gritz` source.**
  [`gritzevents`](https://github.com/gritzapp/gritz/blob/master/internal/server/gritzevents/gritzevents.go),
  from the [schedule events](/proposals/implemented/schedule-events/)
  proposal, registers source `gritz` into `DefaultSchemaRegistry` with one
  link type, `gritz.schedule` (`gritz://schedule/<id>`), and one event type,
  `schedule.fired` (not `Public`). `ScheduleEvent` builds it as an `Internal`
  event with the schedule's `AgentID` and a `ScheduleMeta` in `Meta`, which its
  `OutcomeHook` decodes to record the schedule's last task. `gritzevents`
  imports `taskservice` (the hook takes a `*taskservice.Tx`).
- **Queued routing.** Since the [event queue](/proposals/implemented/event-queue/)
  proposal, producers don't route.
  [`jobqueue.Client.EnqueueTx`](https://github.com/gritzapp/gritz/blob/master/internal/server/jobqueue/route.go)
  inserts one `route_events` River job per event, in the producer's own
  transaction; an event with a `Key` gets a job unique per org and key. The
  worker runs `Routing.RouteTx`: `Router.Route` under the resource's advisory
  lock, the source's `OutcomeHook`, and the job's completion, in one
  transaction that River retries on error. The scheduler enqueues each
  occurrence with `tx.SQL()` inside its `taskservice` transaction, through a
  narrow `Events` interface its fx module provides from `*jobqueue.Client`.
- **fx.** Since #2651 the server is an fx graph: each package exports a
  `Module` (`taskservice.Module`, `jobqueue.Module`/`ClientModule`,
  `scheduler.Module`, …), and a dependency is an interface provided where the
  concrete type lives. `jobqueue` imports `taskservice` (`Routing` runs the
  hooks with a `*taskservice.Tx`), so `taskservice` can take the queue only as
  an interface supplied from outside.
- **Routing.** [`eventrouter.Router.Plan`](https://github.com/gritzapp/gritz/blob/master/internal/server/eventrouter/eventrouter.go)
  computes the event's canonical URL from its type's `LinkTypes`, loads the
  subscribed links on it (`FindSubscribedLinks`: enabled links with a kind, of
  unarchived tasks), and delivers to each task whose link kind, looked up with
  `agent.Link(link.Kind)`, lists the event type with holding conditions,
  waking it when that entry has `wake`. Independently, it picks each agent's
  first matching trigger. An `Internal` event routes as a member's.
- **Agents.** `model.Agent` is an `ID` plus a free-text `Name`. Every existing
  reference to an agent is by ID. Tasks copy their agent's runner, workspace,
  auto-archive, variables and features at creation.
- **Task writes.** [`taskservice`](https://github.com/gritzapp/gritz/blob/master/internal/server/taskservice/taskservice.go):
  `Service.InTx` hands out a `Tx`. `Tx.Create(ctx, actor, CreateParams)`
  creates a task of an agent with an optional trigger event, an optional link
  on the new task, and seed `Messages`, each written with the creating actor
  (the router writes the agent's and the trigger's prompts as `router`
  messages). `Tx.Update` with `AddMessages` and `Start` adds inbound messages
  and starts the task, which is how a user's message wakes it. A
  `taskservice.Actor` with nil `Scopes` is internal and skips the scope check.
- **Task states.** `model.Task.ApplyRunnerEvent` folds runner events into
  `Pending`, `Running`, `Restarting`, `Cancelling`, `Completed`, `Failed`,
  `Cancelled` (and `Draft`). `Completed` is per run: a later wake starts the
  task again (`Task.Start`: `Pending`, version + 1). Archiving is separate
  (`Tx.Archive`, `Tx.AutoArchive`), doesn't change the version, and revokes
  the task token through `task.archived`.

## Design

gritz is already an event source for schedules. This proposal makes tasks
resources of it too: events about a task go on its URL through the existing
queue and router, and nothing reaches a task except through a link on the URL
of the resource the event is about, or a message written by someone allowed to
write it.

An agent lists the agents its tasks may create, its **delegates**. A task
creates one with `create_task`; the server links the creator, the **parent**,
to the created task, the **child**, with a **delegate link**. The two then
talk with the `reply` they already have:

- **Child to parent.** Every reply of the child reaches the parent through the
  delegate link and wakes it.
- **Parent to child.** The parent calls `reply(task_id=<child>, text)`, which
  writes an inbound message on the child and wakes it.

### Resources and link types

`gritzevents` gains a second link type beside `gritz.schedule`:

| Link type | Canonical URL | Resource | Offered under "Follows" |
| --- | --- | --- | --- |
| `gritz.task` | `gritz://task/<id>` | a task | no: only delegate links use it |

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
kinds). Each entry names one agent whose tasks this agent's tasks may create,
and the lifecycle events the parent hears beside the child's replies:

```yaml
# agent "Orchestrator"
delegates:
  - agent: 17             # "PR Reviewer"; see open question 1
    lifecycle: [task.failed, task.cancelled]
```

- **The entry is the whole permission check** for creating a task of that
  agent, and it is one-sided: the target agent declares nothing to be
  creatable.
- **Lifecycle** holds one switch per server-emitted lifecycle event
  (completed, failed, cancelled, archived; what completed means is
  [open question 3](#3-the-completed-switch)). On means the parent hears it.
- **Everything the parent hears through the entry wakes it**: every reply and
  every lifecycle event switched on. An entry has no `public` flag, no
  conditions and no `wake` flag.

`ValidateAgent` checks that each entry names a live agent of the org, that no
two entries name the same agent (the entry is found by the child's agent), and
that lifecycle lists only the four lifecycle events. An agent may delegate to
itself; loops are [open question 4](#4-loop-and-fan-out-bounds).

The entry is a struct, not a bare agent ID, so [typed
replies](#typed-replies-follow-up) add a field to it rather than reshaping it.

### `create_task`

A new agent MCP tool, `create_task(agent, prompt)`, backed by a new RPC
`DelegateTask`, returns the child's ID. `agent` names one of the caller's
agent's delegates; what the coding agent types is
[open question 1](#1-how-agents-are-referenced). In one `taskservice`
transaction, the server:

1. Loads the caller's task, authorizing `task.write` on it, and its agent,
   and finds the delegate entry for the target agent. It fails with the list
   of delegates when there is none.
2. Creates a task of the target agent with `Tx.Create` and the actor
   `ParentActor(caller)` (see [actors](#actors)), seeded with two messages, the
   target agent's prompt and then `prompt`, as a trigger seeds the agent's and
   the trigger's prompts. The child gets no link and no trigger event.
3. Writes the **delegate link** on the caller: a `task_links` row on
   `gritz://task/<child>` whose kind is the reserved `model.DelegateKind`,
   titled with the child's agent's name, with its link event on the caller's
   timeline.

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
its delegate links: listed by `ListLinks` and the first-run brief like any
other link, skipped once the parent is archived because `FindSubscribedLinks`
already skips archived tasks, and skipped once disabled (see
[disabling a delegate link](#disabling-a-delegate-link)). Its kind is the
reserved `DelegateKind`, which no agent can declare (`ValidateAgent` rejects
the name) and `CreateLink` can't write: only `DelegateTask` creates one. It
holds no claim.

The delegate entry isn't stored on the link. The router resolves it when an
event is routed: in `plan`'s delivery loop, a link of `DelegateKind` is looked
up with `agent.Delegate(input.Emitter.AgentID)` instead of
`agent.Link(link.Kind)`, where the emitter is the task the event is about,
carried on a new `InputEvent.Emitter` field. The entry stands in for a link
kind with one entry for `task.reply` and one per lifecycle switch, all waking,
no conditions:

```go
// Link returns the link kind a delegate link of d behaves as.
func (d AgentDelegate) Link() AgentLink
```

so the rest of the loop (link type check, entry match, wake) runs unchanged.
An entry dropped since the link was made delivers nothing, as a dropped link
kind does today. The entry is read live, so editing its switches takes effect
on the next event.

`Emitter` is a typed field rather than part of `Meta`. `Meta` is opaque to
the router by contract and belongs to the source's outcome hook, and the
`gritz` hook already decodes it as `ScheduleMeta`; delegate resolution is the
router's own reading. It is not `AgentID` either: that field limits triggers
to one agent, and task events create nothing. `Emitter` has JSON tags, since
events travel in job args.

Gritz events are org-internal: every task event is built `Internal`, so `Plan`
routes it as a member's, and no gritz type is `Public`. Task events carry no
`Meta`, so the existing `gritz` outcome hook skips them.

### Child to parent: `reply`

There is no new tool for the child. `Tx.Reply` keeps writing the reply on the
task's own timeline, and additionally enqueues, in the same transaction, a
`gritz:task.reply` event on the task's own URL:

```go
model.InputEvent{
	Source:      "gritz",
	Type:        "task.reply",
	URL:         "gritz://task/<id>", // always the replying task's own
	Description: "Reply from task <id>",
	Data:        m.Text,
	Internal:    true,
	Emitter:     &model.TaskRef{ID: task.ID, AgentID: task.AgentID},
}
```

It has no `Key`: each reply is a new event. Every task's replies are
enqueued, not only a child's. A task no task created has no link on its URL,
so its reply events route nowhere; enqueueing them anyway keeps `Reply` free
of a lookup, and the cost is one route job per reply. A child's reply reaches
its parent through the delegate link and wakes it; the parent's brief shows it
as an external event from `gritz://task/<child>` with the reply as its body.

The URL is never taken from the caller and the reply is always the caller's
own, so a task can't speak as another task, and the token needs no new op:
`Reply` already requires the caller to be the task. Delivery is the worker's,
with River's retries, like every other producer's event. The RPC doesn't
report whether anyone heard the reply.

What the child replies to doesn't matter: a reply to a user who wrote on the
child's timeline reaches the parent too. The child's brief says so (see
[what the agents see](#what-the-agents-see)).

### Parent to child: `reply(task_id)`

`reply` gains an optional `task_id`. Without it, the task replies on its own
timeline, as above. With it, the parent writes to one of its children:
`reply(task_id: 101, text: "Yes, review the migration too")`.

`Reply` already takes `ReplyRequest.task_id`; what changes is the rule for a
`task_id` other than the caller's. `apiserver.Reply` then:

1. Looks up an enabled `DelegateKind` link on `gritz://task/<task_id>` held by
   the caller's task, where the caller's task is unarchived (one store query,
   `FindDelegateLink`). None is `permission_denied`.
2. Calls `Tx.Update(ctx, ParentActor(caller), child, UpdateParams{AddMessages:
   [text], Start: true})`: the message lands on the child's timeline as an
   inbound message from the parent, enters its prompt, and wakes it, exactly
   as a user's message from the task page does. An archived child fails with
   `failed_precondition`, as `UpdateTask` does.

The parent's own timeline records nothing; the message lives on the child,
where it is read. It enqueues no `task.reply` event: a message to a child is
not a reply to the parent's own creator.

**This is a cross-task write**, the one thing #954's child tasks needed scope
machinery for. It stays out of the auth layer because of where the check
lives:

| | Child tasks (#954) | `reply(task_id)` |
| --- | --- | --- |
| What authorizes it | a `task.write` grant scoped to `task.parent`, minted into every parent's token | an enabled delegate link on the child's URL, held by the caller |
| Where the relationship lives | a `task.parent` scope attribute on every task row's `ScopeAttr()` | one `task_links` row only the server writes, on `DelegateTask` |
| Where it is checked | every task handler, through `ScopeAttr()` | one lookup in one handler, `Reply` |
| What it allows | every `task.write` on the child: rename, archive, restart, messages | adding one inbound message |
| How it is revoked | archiving the parent | archiving the parent, or disabling the delegate link |

The token is unchanged, no task row carries a reference to another, and the
child's own handlers (`GetTask`, `UpdateTask`, `ListEventsByTask`, …) still
authorize purely on the child's `ScopeAttr()`. `Tx.Update` runs with an
internal actor because the caller's scopes don't cover the child; the
handler's link lookup is the authorization, as a trigger's match is for the
router's internal writes.

Addressing is by task ID, so one child among several is reached directly, and
a broadcast is one call per child. Siblings can't write to each other: neither
holds a delegate link on the other. The parent relays.

### Actors

Two writes have a new author: the child's seed messages, written by
`create_task`, and the parent's messages to a child. Both are inbound messages
on the child, written by another task. They get a new actor kind, **`parent`**,
whose `Actor` carries the parent's ID in a new `TaskID` field:

```go
model.Actor{Kind: "parent", TaskID: 100}
```

- `Label` renders it as `task 100`, so the child's prompt reads
  `### Message from task 100 — …` and the timeline links the task.
- `Inbound` is unchanged: `parent` isn't `task`, so the messages are inbound,
  enter the brief and wake.
- The `CREATED` lifecycle event of the child carries the same actor, as a
  trigger-created task's carries `router`.
- Both seed messages, the agent's prompt included, carry the parent actor: the
  seed messages' actor is the creator, as the router is the actor of the
  agent's prompt on a trigger-created task.

The alternative is the existing `task` kind with a `TaskID` set to the
writing task. It reads naturally ("a task wrote this") and adds no kind, but
`task` is today the one kind that makes a message outbound, and direction is a
function of the kind alone (`MessagePayload.Inbound`, `model.ToAgent`, the
driver's `promptEvents`, the web UI timeline, `protoconv.UpgradeEvent` for
old replies). With `task` plus an ID, direction would become "`task` and the
ID is this event's task", so every reader would need the event's task ID
beside the payload, and a reply without an ID (every reply written so far)
would need a rule of its own. A new kind keeps direction a property of the
payload. Its cost is a fifth kind, and a name that fits only the
parent-to-child relationship; a later peer relationship would need its own.

### Lifecycle events

The server emits `task.completed`, `task.failed` and `task.cancelled` when
`Tx.ApplyRunnerEvent`'s fold changes the status to that terminal status (the
branch that sets `notification.TaskStatus` today), and `task.archived` when
`Tx.Archive` or `Tx.AutoArchive` archives the task. The task's own token never
emits one.

`taskservice` enqueues them itself, in the transaction that changes the
status, as `Tx.Reply` enqueues replies: `taskservice.Params` gains an
`Events` dependency, an interface with `EnqueueTx`, which
`jobqueue.ClientModule` provides from `*jobqueue.Client` (the e2e harness
supplies its own `Client`, as it does today). With fx, the queue is one more
provided interface, and enqueueing inside the transitions means no caller
(`SubmitRunnerEvents`, `ArchiveTask`, the archiver) can forget. The event
commits with the status change or not at all, so a crash can't lose it, and
the runner-event transaction writes nothing to other tasks: the parent is
written by the route job.

`taskservice` can't import `gritzevents`, which imports it, so the task event
types and their builders live in a new leaf package,
`internal/server/gritzevents/taskevent`, that imports only `model`.
`gritzevents.RegisterSchemas` registers them from there.

Each is built `Internal`, with `Emitter` set and a `Key` that names the
transition:

| Type | Body | Key |
| --- | --- | --- |
| `task.completed` | the run's last reply, if any | `task/<id>/<version>/task.completed` |
| `task.failed` | the failure reason | `task/<id>/<version>/task.failed` |
| `task.cancelled` | | `task/<id>/<version>/task.cancelled` |
| `task.archived` | | `task/<id>/<version>/task.archived/<archived event id>` |

The run's last reply is the last outbound message after the run's start
command event, read in the transition's transaction. A run reaches a terminal
status once per version, so the version tells runs apart. Archiving doesn't
bump the version, and a task can be archived, unarchived and archived again
within one, so `task.archived` also carries the ID of the archive's lifecycle
event.

Each declares `gritz.task` as its link type, and reaches only delegate links
whose entry has the switch on. Like replies, they're enqueued for every task
and route nowhere for a task no task created.

### What the agents see

With `get_my_task` gone, the agents learn the relationship from the first-run
brief and the tool descriptions:

- **The parent's delegates.** `ListLinksResponse` gains `delegates`: the
  caller's agent's entries, each with the reference `create_task` takes (open
  question 1) and the agent's name. The brief lists them beside the link
  kinds: "Agents you may delegate to with gritz:create_task". `create_task`
  fails with the same list when given anything else, as `create_link` lists
  the valid kinds.
- **The parent's children.** Its delegate links, listed in its links with
  kind `delegate`, the child's URL and the child agent's name as the title.
  The `create_task` reply also names the child's ID, which is what
  `reply(task_id)` takes.
- **The child's parent.** The child's seed messages carry the `parent` actor,
  so its first prompt starts with `### Message from task 100`. When any brief
  message has a `parent` actor, the brief adds: "Task 100 created this task.
  Every reply you make with gritz:reply is delivered to it and wakes it; it
  may message you back." The child needs no new field for this.
- **Tool descriptions.** `create_task`: "Create a task of one of your agent's
  delegates, listed in your brief. Its replies come back to you as events;
  message it with reply(task_id)." `reply` gains: "Pass task_id to message a
  task you created instead."

### Disabling a delegate link

`disable_link` applies to delegate links unchanged: `DisableLink` disables any
enabled link of the caller's task, and a delegate link is one. It is how a
parent stops hearing a child, for example a child it has abandoned or one
that keeps replying. Disabling it:

- stops delivery of the child's replies and lifecycle events
  (`FindSubscribedLinks` skips it), and
- revokes `reply(task_id)` to that child (`FindDelegateLink` reads only
  enabled links).

The child is not archived or stopped; it runs on and its replies route
nowhere. Unlike other links, a disabled delegate link can't be recreated:
`create_link` can't write `DelegateKind`. That is intended, since the link is
also the parent's right to write to the child.

### Typed replies (follow-up)

The first pass delivers every reply. A follow-up lets the parent's agent name
the replies it wants and describe when to send each:

```yaml
delegates:
  - agent: 17
    replies:
      - type: result
        description: Your findings, once the review is done.
      - type: question
        description: Ask when you cannot continue without an answer.
    lifecycle: [task.failed]
```

- `reply` takes an optional `type`. The reply event carries it as a `type`
  attr.
- The parent hears only declared types. An entry that declares none hears
  every reply, which is the first-pass behaviour, so existing entries keep
  working.
- The child learns its types from its brief. At creation, `DelegateTask`
  copies the entry's reply types onto the child (`Task.ReplyTypes`, a new
  column), as tasks copy variables and features, so `Reply` checks `type`
  against the caller's own row and the brief reads its own task. An unknown
  type fails with the list; an untyped reply stays allowed and reaches the
  parent only when the entry declares no types.

The first pass leaves room for this without reshaping it:

| Follow-up needs | First pass has |
| --- | --- |
| a reply type per entry | `AgentDelegate` is a struct with room for `Replies` |
| filtering by type | one `task.reply` event type whose stand-in entry gains a `type` condition; the router is unchanged |
| a type on the reply | `reply`'s `text` param and `ReplyRequest` gain an optional field |
| the child knowing the types | the brief's "Task 100 created this task" line gains the list |

### End-to-end walkthrough

Agent "Orchestrator" delegates to "PR Reviewer" as in the
[delegates](#delegates) YAML (lifecycle `task.failed` and `task.cancelled`).
"PR Reviewer" has no configuration for this. Task 100 is an Orchestrator task
created from a GitHub PR.

1. **Parent creates the child.** Task 100's brief lists PR Reviewer under the
   agents it may delegate to. It calls
   `create_task(agent: <PR Reviewer>, prompt: "Review the auth changes in PR #42")`.
   The server finds Orchestrator's entry for PR Reviewer, creates task 101 of
   PR Reviewer with the agent's prompt and the given prompt as messages from
   `parent` 100, and writes the delegate link:

   | Task | URL | Kind | Holds because |
   | --- | --- | --- | --- |
   | 100 | `https://github.com/acme/app/pull/42` | `github.pr` | its trigger |
   | 100 | `gritz://task/101` | `DelegateKind` | `create_task` |

   `create_task` returns `101`.

2. **Child asks a question.** Task 101's brief opens with
   `### Message from task 100` and the line saying its replies go to task 100.
   It calls `reply(text: "Should I review the migration too?")`. The server
   writes the reply on 101's timeline and enqueues `gritz:task.reply` on
   `gritz://task/101`. The route job finds 100's delegate link, resolves
   Orchestrator's entry for PR Reviewer (101's agent, from `Emitter`), and adds
   the event to 100, waking it. 101's run ends and the fold sets `Completed`,
   enqueueing `task.completed` (key `task/101/1/task.completed`, body the
   question); the entry doesn't switch it on, so 100 hears nothing more.

3. **Parent answers.** Task 100 calls
   `reply(task_id: 101, text: "Yes, the migration too.")`. `Reply` finds 100's
   enabled delegate link on `gritz://task/101` and adds the message to 101 as
   `parent` 100 with `Start`: 101 goes from `Completed` to `Pending`
   (version 2) and runs again with `### Message from task 100` in its prompt.

4. **Child finishes.** Task 101 replies with its review. The event reaches
   100 through the delegate link and wakes it.

5. **Wrap-up.** Task 100 posts the review on the PR, disables its delegate
   link to 101 since it's done with it, and ends. When the archiver
   auto-archives 101, it enqueues `gritz:task.archived` on `gritz://task/101`;
   the link is disabled, so nothing is delivered. Had 101 failed instead,
   `task.failed` would have woken 100.

Only step 3 writes a task other than the caller's, through one lookup of a
link the server wrote in step 1.

### API

```go
package taskevent // github.com/gritzapp/gritz/internal/server/gritzevents/taskevent

// LinkType is the link type of a task. // new
const LinkType = "gritz.task"

// The task event types, all of link type gritz.task. // new
const (
	TypeReply     = "task.reply"
	TypeCompleted = "task.completed"
	TypeFailed    = "task.failed"
	TypeCancelled = "task.cancelled"
	TypeArchived  = "task.archived"
)

// URL returns the canonical URL of task id. // new
func URL(id int64) string

// Reply builds the internal event of task replying text. // new
func Reply(task *model.Task, text string) model.InputEvent

// Lifecycle builds the internal event of type typ about task, with its Key
// (see Lifecycle events). archivedEventID is the archive's lifecycle event for
// task.archived, and 0 otherwise. // new
func Lifecycle(task *model.Task, typ, body string, archivedEventID int64) model.InputEvent
```

```go
package gritzevents

// RegisterSchemas additionally registers gritz.task and the task event
// types. // changed
func RegisterSchemas(r *eventrouter.SchemaRegistry)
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

// ActorKindParent is the kind of a task writing to a task it created. // new
const ActorKindParent = "parent"

type Actor struct {
	Kind string `json:"kind"`
	Name string `json:"name,omitempty"`
	// TaskID is the writing task, for a parent actor; 0 otherwise. // new
	TaskID int64 `json:"task_id,omitempty"`
}

// ParentActor returns the actor of task id writing to a task it created. // new
func ParentActor(id int64) Actor

// DelegateKind is the reserved kind of the link a task holds on a task it
// created. No agent declares it. // new
const DelegateKind = "delegate"

// AgentDelegate is an agent whose tasks the agent's tasks may create, and the
// lifecycle events the creator hears beside their replies. // new
type AgentDelegate struct {
	// AgentID is the agent created tasks are of.
	AgentID int64 `json:"agent_id"`
	// Lifecycle are the task event types the creator hears, e.g. "task.failed".
	Lifecycle []string `json:"lifecycle,omitempty"`
}

// Link returns the link kind a delegate link of d behaves as: task.reply and
// every switched-on lifecycle event, all waking. // new
func (d AgentDelegate) Link() AgentLink

type Agent struct {
	// ...
	Delegates []AgentDelegate // new
}

// Delegate returns the entry for agentID, and false if a has none. // new
func (a *Agent) Delegate(agentID int64) (AgentDelegate, bool)
```

```go
package taskservice

// Events enqueues events for routing in a task change's transaction. // new
type Events interface {
	EnqueueTx(ctx context.Context, tx pgx.Tx, orgID int64, events []model.InputEvent) error
}

type Params struct {
	// ...
	Events Events // new
}

// ParentActor returns the internal Actor of task id writing to a task it
// created; its Scopes are nil, so the caller authorizes the write. // new
func ParentActor(id int64) Actor

// AddLink links ref to link.URL: it authorizes the task, writes the
// task_links row and its link event, and notifies. // new
func (tx *Tx) AddLink(ctx context.Context, a Actor, ref Ref, link *model.Link) error

// Reply additionally enqueues the reply's task.reply event. // changed
func (tx *Tx) Reply(ctx context.Context, a Actor, ref Ref, m Message) error

// ApplyRunnerEvent additionally enqueues the lifecycle event of a terminal
// status the fold changes the task to. // changed
func (tx *Tx) ApplyRunnerEvent(ctx context.Context, a Actor, ref Ref, ev *model.RunnerEvent) error

// Archive and AutoArchive additionally enqueue task.archived. // changed
```

```go
package store

// FindDelegateLink returns taskID's enabled delegate link on url, when the
// task is unarchived. // new
func (s *Store) FindDelegateLink(ctx context.Context, tx pgx.Tx, taskID int64, url string) (*model.Link, error)
```

```go
package agentmcp

// createTask creates a task of one of the agent's delegates and returns its ID. // new tool "create_task"
// reply takes an optional task_id: a task the caller created. // changed tool "reply"
```

**How it fits:** `jobqueue.ClientModule` provides `taskservice.Events` from
`*jobqueue.Client`. `gritzevents.RegisterSchemas` registers the
`taskevent` link and event types beside the schedule ones. `DelegateTask` runs
`Tx.Create` (actor `ParentActor`) and `Tx.AddLink` in one `InTx`. `Reply` with
the caller's own `task_id` runs `Tx.Reply`, which enqueues
`taskevent.Reply`; with a child's, it checks `FindDelegateLink` and runs
`Tx.Update` as `ParentActor`. The transitions enqueue `taskevent.Lifecycle`.
`Router.plan` resolves delegate links with
`Agent.Delegate(input.Emitter.AgentID).Link()`. `ListLinks` returns the
agent's delegates for the brief.

Proto additions:

```proto
service GritzService {
  // DelegateTask creates a task of one of the caller task's agent's delegates
  // and links the caller to it.
  rpc DelegateTask(DelegateTaskRequest) returns (DelegateTaskResponse);
}

message DelegateTaskRequest {
  int64 task_id = 1;   // The caller's own task.
  int64 agent_id = 2;  // One of its agent's delegates; see open question 1.
  string prompt = 3;
}

message DelegateTaskResponse {
  int64 task_id = 1;   // The created task.
}

// ReplyRequest adds a message from the caller's task. With the caller's own
// task_id, it is a reply on its own timeline, delivered to its creator if a
// task created it. With the id of a task the caller created and still holds an
// enabled delegate link to, it is an inbound message on that task, which wakes
// it.
message ReplyRequest {
  int64 task_id = 1;
  string text = 2;
}

message Actor {
  // One of "user", "router", "runner", "task" (the task's own coding agent,
  // the only kind whose messages are outbound) or "parent" (a task writing to
  // a task it created). Empty for messages written as instructions before
  // messages carried an actor; those are inbound.
  string kind = 1;
  string name = 2;     // The user's name for a user actor; empty otherwise.
  int64 task_id = 3;   // The writing task for a parent actor; 0 otherwise.
}

message Agent {
  // ...
  // Agents whose tasks the agent's tasks may create. Shown as "Delegates to".
  repeated AgentDelegate delegates = 14;
}

message AgentDelegate {
  int64 agent_id = 1;
  // The lifecycle events the creator hears beside the created task's replies:
  // task.completed, task.failed, task.cancelled, task.archived.
  repeated string lifecycle = 2;
}

message ListLinksResponse {
  repeated TaskLink links = 1;
  repeated AgentLink kinds = 2;
  // The delegates of the task's agent: the agents DelegateTask accepts.
  repeated DelegateInfo delegates = 3;
}

message DelegateInfo {
  int64 agent_id = 1;
  string name = 2;
}
```

## Implementation Plan

1. **Task resources** — Delivers: the `taskevent` package, `gritz.task` and
   the task event types registered by `gritzevents`, `InputEvent.Emitter`, and
   `ValidateAgent` rejecting `gritz.task` link kinds, triggers on task events,
   and the reserved `DelegateKind`. Depends on: nothing. Verifiable by:
   registry and validation tests.
2. **Delegates config** — Delivers: `AgentDelegate` in the model, proto and
   store, its `ValidateAgent` checks, and `UpdateAgent`/`put_agent` accepting
   it. Depends on: nothing. Verifiable by: saving an agent with delegates;
   invalid entries rejected.
3. **The `parent` actor** — Delivers: `ActorKindParent`, `Actor.TaskID` in the
   model and proto, `Label`, prompt rendering and the timeline's link to the
   task. Depends on: nothing. Verifiable by: `agentprompt` and `protoconv`
   tests; nothing writes it yet.
4. **`create_task`** — Delivers: `Tx.AddLink` (with `CreateLink` moved onto
   it), `DelegateTask`, the `create_task` tool, `ListLinksResponse.delegates`
   and both brief additions, and the fan-out and depth bounds chosen in open
   question 4. Depends on: (1), (2), (3). Verifiable by: an e2e test where a
   task creates a delegate's task, sees it in its links, and the child's
   prompt names its parent.
5. **Replies to the parent** — Delivers: `taskservice.Events` provided by
   `jobqueue.ClientModule`, `Tx.Reply` enqueueing `task.reply`, and delegate
   links resolved in `plan`. Depends on: (4). Verifiable by: steps 1, 2 and 4
   of the walkthrough as an e2e test; a reply of a task no task created
   routes nowhere; a disabled delegate link delivers nothing.
6. **Messages to a child** — Delivers: `FindDelegateLink`, `Reply` accepting a
   child's `task_id`, and the `reply` tool's `task_id`. Depends on: (4).
   Verifiable by: step 3 of the walkthrough; a non-delegate task ID, a
   disabled delegate link and an archived parent are `permission_denied`.
7. **Lifecycle events** — Delivers: the four lifecycle events enqueued by
   `ApplyRunnerEvent`, `Archive` and `AutoArchive`, with their keys and
   `task.completed`'s last reply, as open question 3 settles it. Depends on:
   (5). Verifiable by: a delegate entry with `task.failed` on wakes the parent
   when the child fails; a rolled-back transition leaves no route job.
8. **Web UI** — Delivers: the "Delegates to" section in the agent editor
   (agent picker and lifecycle switches, no public, conditions or wake
   controls), delegate links rendered as task links on the task page, and
   `parent` messages labelled with the task. Depends on: (2), (3).
   Verifiable by: editing the walkthrough's agents in the UI.
9. **Typed replies (follow-up)** — Delivers: `AgentDelegate.Replies`, the
   `tasks.reply_types` migration copied at creation, `reply`'s `type` and the
   `type` attr on `task.reply`, the stand-in entry's `type` condition, the
   child's brief listing its types, and the editor's reply-type list. Depends
   on: (5), (8). Verifiable by: a parent declaring `result` hears a `result`
   reply and not an untyped one; an unknown type fails with the list.

## Trade-offs

- **Bring back child tasks.** The previous design worked but every task row
  carried a parent attribute every handler had to authorize on, and steering a
  child was a general cross-task `task.write`. Delegate links reuse delivery,
  waking and archive handling that already exist, and the one cross-task write
  left, `reply(task_id)`, is checked in one handler against one row.
- **A separate `emit` tool with a message vocabulary** (the previous revision
  of this proposal). The child would emit named messages the parent's entry
  defined, through a new `EmitEvent` RPC and a `task.emit` op, with the
  vocabulary copied onto the child. `reply` already is "tell whoever wrote to
  you what you did, found or need", and the server already knows which task
  calls it. Making every reply reach the parent gives the conversation without
  a second tool, op or vocabulary; the typed-reply follow-up brings back the
  filtering where a parent wants it.
- **Every reply reaches the parent.** A child can't reply to a user on its
  own timeline without the parent hearing it. Children are created by tasks
  and mostly talk to them, so this is rarely wrong, and the parent can disable
  the link. Typed replies narrow it when it is.
- **Parent to child as a link on the parent.** The child could hold a link on
  `gritz://task/<parent>` and hear the parent's own replies, or a generic
  message on the parent's URL, with a `to` filter to pick one child. That
  keeps every write on the writer's own task, but the parent's replies would
  then mean two things (an answer to its own creator, a message to children),
  the child's agent or the entry would need config for the child side, and
  addressing one child needs a filter. `reply(task_id)` addresses the child
  directly, and its authorization is the delegate link the parent already
  holds.
- **Parent to child as `UpdateTask`.** The parent could call `UpdateTask` on
  the child with `add_messages`. That's the general `task.write` path, which
  authorizes on scopes; letting a task token through it needs either a scope
  on the child or a link lookup in a handler that does much more than add a
  message. `Reply` only ever writes one message.
- **Recording the parent's message on its own timeline too.** It would make
  the parent's history self-contained, but as an outbound message it would
  read as a reply to the parent's own creator and be delivered there. The
  parent's session already holds what it sent.
- **A separate table for delegate links.** A `task_delegations` row would
  avoid a reserved kind, but routing, `ListLinks`, the brief, `disable_link`
  and the archived-task filter would all need a second path. A reserved kind
  reuses them, with one branch in `Plan` and one query in `Reply`.
- **`create_task` as an emit.** `create_task` could emit a request event that
  the target agent's trigger picks up, giving the target an opt-in. It needs a
  hidden targeting condition, an exactly-one contract on a route that runs
  later in a job, and config on both sides. The delegate list is one-sided by
  design, so none of that is needed.
- **Enqueue reply and lifecycle events at the call sites.** `apiserver.Reply`,
  `SubmitRunnerEvents`, `ArchiveTask` and the archiver could each call
  `EnqueueTx` with `tx.SQL()`, as the scheduler does, keeping `taskservice`
  free of the queue. With fx the queue is one injected interface, and putting
  it in the transitions means a fourth caller can't forget; the cost is the
  `taskevent` leaf package to avoid the `gritzevents` import cycle.
- **Lifecycle events routed after commit.** Routing them inline after the
  status change commits needs no queue in `taskservice`, but a crash in
  between loses the event, and a parent waiting on `task.failed` sleeps until
  something else wakes it.
- **Enqueue only for tasks a task created.** Skipping the enqueue for a task
  with no parent saves a route job per reply and transition, but needs a
  lookup (or a stored parent reference) on every reply and every transition.
  The route job's lookup is the same query, done once, off the request path.
- **Task URLs as UI URLs** (`https://gritz.dev/ui/tasks/<id>?org=<org>`).
  Clickable, but they depend on the server's base URL, which tests and the dev
  stack change. `gritz://` URLs are stable identifiers; the UI renders them as
  task links.
- **Org-internal trust.** Treating gritz events as member events is what lets
  the editor drop `public` for them. The catch is laundering: a child woken by
  a non-member's PR comment can reply, and the parent hears a member-trusted
  event. That's bounded: the reply reaches only the child's creator, which
  chose to create it.

## Open Questions

### 1. How agents are referenced

The design refers to an agent in two places: the delegate entry and the
argument of `create_task`. An agent is an `id` plus a free-text `name`: the
`agents` table has no unique constraint on name, `ValidateAgent` checks
neither its format nor its uniqueness, and real agents are named "PR
Reviewer" and "CI Fixer". Existing references are by ID.

Options:

- **By ID.** Unambiguous and rename-proof, and it matches `Task.AgentID`,
  `Schedule.AgentID`, `InputEvent.AgentID` and `CreateTaskRequest.agent_id`.
  - *Delegate entry:* stored as `agent_id`; the editor shows a picker of
    agents by name, so the user never types it.
  - *`create_task`:* the coding agent passes the ID its brief lists beside
    each delegate's name. The list is in its first prompt, so an opaque number
    costs little, but a prompt can't say "delegate to the PR Reviewer" and
    have the agent call it without reading the list, and on a later run the
    list is only in the session's memory.
- **Unique names per org.** A migration adds a unique index on
  `(org_id, name)` for live agents, after renaming duplicates.
  - *Delegate entry:* still stores the ID, since a rename would break a name,
    and displays the name.
  - *`create_task`:* the coding agent types the name
    (`create_task(agent: "PR Reviewer")`), matched exactly; case and spaces
    make mistakes likely, and a rename breaks prompts that name it.
- **A slug.** Agents gain an immutable, unique, identifier-shaped `slug`
  (`pr-reviewer`), set at creation.
  - *Delegate entry:* stored as ID or slug, displayed by name.
  - *`create_task`:* the coding agent types the slug, which prompts can name
    and renames don't break.
  - Cost: a new field every agent needs, a migration to fill it, and one more
    thing to show and explain in the editor.

The stored entry holds an ID in every option; the question is what
`create_task` accepts. **Recommendation:** store IDs, and have `create_task`
accept the ID listed in the brief; a wrong one fails with the list again. Add
a slug only if prompts that name a delegate directly turn out to matter.

### 2. Reading a child

- **Events only.** The parent learns what the child replies, plus lifecycle
  events; `task.completed` carries the run's last reply.
- **Read through a delegate link.** `GetTask`, `ListEventsByTask` and
  `ListLogChunksByTask` allow a task token to read a task it holds an enabled
  delegate link to. That is not a scope attribute, but unlike
  `reply(task_id)`, which is one lookup in one handler that only adds a
  message, it is a store lookup in every read handler, which today authorize
  purely on `task.ScopeAttr()` after the load: the same shape and the same
  spread as `task.parent`.

**Recommendation:** events only. Add reading only if real use shows replies
don't carry enough.

### 3. The "completed" switch

`task.completed` fires at every run boundary of the child. A child that
replies and then ends its run wakes the parent twice: once for the reply,
once for the completion, whose body repeats that reply. The parent can't tell
"stopped to wait" from "done" either way. Options:

- **Offer it as is.** Some parents want to know every stop; the editor
  explains that it fires after every run. The body makes the event readable on
  its own, but duplicates the reply the parent already got.
- **Drop it.** The child says it's done with a reply, and `task.failed`,
  `task.cancelled` and `task.archived` cover the other endings. Risk: a child
  that ends without replying leaves the parent asleep until it is archived.
- **Replace it with "stopped silently".** The server emits `task.completed`
  only when the run ended without a reply, which is exactly the case "drop it"
  misses, and never doubles a reply's wake. The check is the same read that
  finds the last reply: the child's outbound messages since its run started.
  The body is then always empty and can go.

**Recommendation:** "stopped silently", named for what it means in the
editor.

### 4. Loop and fan-out bounds

Delegation can recurse (an agent delegating to itself, or A to B to A), and
since both directions wake, a parent and a child can wake each other
indefinitely. Options, not exclusive:

- **No cycles in the delegate graph.** `ValidateAgent` rejects a save that
  makes the org's delegate graph cyclic. Delegation is config, so this is
  checkable up front, at the cost of reading all the org's agents on save and
  ruling out recursive self-delegation.
- **Depth.** A task created by `create_task` gets depth = parent's + 1, stored
  as a number on the task (not a reference, so no auth impact); creation fails
  past a limit.
- **Fan-out.** `create_task` fails when the caller already holds N enabled
  delegate links.
- **Wake rate.** Gritz deliveries and parent messages that would wake a task
  beyond N per hour are added without waking.

**Recommendation:** fan-out and depth in layer 4, since both are checks on the
`create_task` call; acyclicity is attractive but forbids legitimate recursion;
wake rate only if ping-pong shows up.
