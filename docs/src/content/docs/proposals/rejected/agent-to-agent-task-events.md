---
title: Agent-to-agent through task events
description: A task can't create a task of another agent or talk to one, and gritz isn't a source of the events that could carry that conversation.
---

Issue: https://github.com/gritzapp/gritz/issues/2509

> **Status: rejected.** Superseded by
> [Agents calling agents over A2A](/proposals/draft/a2a-agents-calling-agents/).
> This proposal made gritz an event source and carried a conversation between
> tasks through the event router: `gritz://task/<id>` URLs, `gritz.task` link
> kinds, a `create_task` tool and `task.message` events. Since it was written
> the A2A server took A2A out of the router and gave a unit of work its own
> record, the a2atask, with a state the working agent reports, a stop check
> that catches an agent that stops without reporting, and failure when its
> task fails or is archived. A call between two gritz tasks needs exactly
> that, so the replacement reuses it: a call is an a2atask with a caller. It
> needs no task URLs, link kinds, claims or new event types, and an agent sets
> up one list of the agents it may call instead of triggers and link kinds on
> both sides.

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
queue and router, and they reach other tasks only through ordinary links with
ordinary link kinds. Nothing is added beside link kinds: no delegate list, no
reserved link kind, no router branch beyond one hard rule.

An agent declares a link kind of link type `gritz.task`, and that kind lists
the agents its tasks may create. A task creates one with `create_task`; the
server links the creator, the **parent**, to the created task, the **child**,
with that kind. From then on:

- **Child to parent.** Every message written on the child's timeline emits
  `task.message` on the child's URL. The parent's link kind decides, with
  conditions on the message's actor, which of them it receives and which wake
  it: the child's own replies, a user's messages to the child, and so on.
- **Parent to child.** The parent calls `reply(task_id=<child>, text)`, which
  writes an inbound message on the child and wakes it.
- **Lifecycle.** `task.failed`, `task.cancelled`, `task.completed` and
  `task.archived` are ordinary event types; the parent's kind lists the ones
  it wants, each with its own conditions and `wake`.

### Resources and link types

`gritzevents` gains a second link type beside `gritz.schedule`:

| Link type | Canonical URL | Resource |
| --- | --- | --- |
| `gritz.task` | `gritz://task/<id>` | a task |

Task IDs are global, so the URL needs no org, as for schedules: routing is
scoped by the org the event is enqueued for, which for every task event is
the task's.

A task's events go on its own URL and nowhere else. `ValidateAgent` rejects
triggers on the task event types, so a task event can't create a task: every
message and every failing task in the org would otherwise match a trigger.
Since no trigger can fire on a task's URL, nothing can yield to a claim there,
and `ValidateAgent` rejects a `claim` on a `gritz.task` kind.

### `gritz.task` link kinds

`model.AgentLink` gains `Agents`, the agents whose tasks the kind's links may
point at. It is only valid, and required, on a kind of link type `gritz.task`.
Otherwise the kind is an ordinary link kind, shown in the agent editor under
"Follows" with an agent picker beside its event entries:

```yaml
# agent "Orchestrator"
links:
  - type: gritz.task
    kind: reviewer
    description: A PR Reviewer task you created to review a PR.
    agents: [17]          # "PR Reviewer"; see open question 1
    events:
      - type: task.message
        wake: true
        conditions:
          - { attr: actor.kind, op: equals, value: task }
      - type: task.failed
        wake: true
      - type: task.cancelled
        wake: true
```

- **The kind is the whole permission check** for creating a task of a listed
  agent and for messaging one (see [parent to child](#parent-to-child-replytask_id)).
  It is one-sided: the target agent declares nothing.
- **Each event entry is ordinary**: its type, its conditions on the event's
  attributes, and `wake`. `public` is meaningless, since every task event is
  internal (see [routing](#routing-and-the-no-echo-rule)), and the editor hides
  it for `gritz.task` kinds.

`ValidateAgent` checks that `Agents` is non-empty on a `gritz.task` kind and
empty on every other, that each entry names a live agent of the org, and that
no agent is listed by two of the agent's `gritz.task` kinds, since
`create_task` finds the kind by the target agent. An agent may list itself;
loops are [open question 4](#4-loop-and-fan-out-bounds). The kind's event
entries are checked as for any kind: each type must declare the kind's link
type, which only the task event types do.

### `create_task`

A new agent MCP tool, `create_task(agent, prompt)`, backed by a new RPC
`DelegateTask`, returns the child's ID. `agent` names an agent listed by one
of the caller's agent's `gritz.task` kinds; what the coding agent types is
[open question 1](#1-how-agents-are-referenced). In one `taskservice`
transaction, the server:

1. Loads the caller's task, authorizing `task.write` on it, and its agent, and
   finds the `gritz.task` kind that lists the target agent. It fails with the
   listed agents when there is none.
2. Creates a task of the target agent with `Tx.Create` and the actor
   `model.TaskWriter(caller)` (see [actors](#actors)), seeded with two
   messages, the target agent's prompt and then `prompt`, as a trigger seeds
   the agent's and the trigger's prompts. The child gets no link and no
   trigger event.
3. Links the caller to `gritz://task/<child>` with the kind found in step 1:
   an ordinary `task_links` row, titled with the child's agent's name, with its
   link event on the caller's timeline.

`CreateParams.Link` doesn't fit step 3: it links the task being created. The
link goes on another task, so `taskservice` gains `Tx.AddLink(ctx, actor,
ref, link)`, which loads and authorizes the task, writes the row and its link
event, and queues the `task_links` notification. `CreateLink` moves onto it
too, so a link is written in one place. `Create` locks the target agent and
`AddLink` the caller's row; nothing else in the transaction locks, so the
order is fixed.

**Only `create_task` writes `gritz.task` links.** `CreateLink` refuses a kind
whose link type is `gritz.task`, so a task can't subscribe to an arbitrary
task's messages by typing its URL, and the link always names a child the
caller created.

Authorization is `task.write` on the caller's own task plus the stored config:
the agent's kinds as saved when the call is made. The token carries no
`task.create` grant and nothing about the target agent's workspace or runner.
The org admin who listed the agent consented to that agent's workspace being
used.

### `task.message`

Every message written on a task's timeline emits `gritz:task.message` on the
task's URL, in the transaction that writes it: the task's own replies, users'
messages, messages written by other tasks, and seed messages. `taskservice`
writes messages in three places today (`Tx.Create`'s seeds, `Tx.Update`'s
`AddMessages`, `Tx.Reply`); they move onto one `tx.addMessage`, which writes
the event and enqueues its `task.message`, so no write site can forget.

```go
model.InputEvent{
	Source:      "gritz",
	Type:        "task.message",
	URL:         "gritz://task/<id>", // always the task the message is on
	Description: "Message on task <id> from <actor label>",
	Data:        m.Text,
	Internal:    true,
	Attrs: model.Attrs{
		"actor.kind":    {"task"},
		"actor.name":    {...},  // a user's name; absent otherwise
		"actor.task_id": {"100"}, // the writing task; absent otherwise
	},
	FromTaskID: 100, // see routing; 0 when no task wrote it
}
```

It has no `Key`: each message is a new event. The attributes are the
message's actor, so a link kind's conditions select which messages the parent
receives and which wake it:

| The parent wants | Entry for `task.message` |
| --- | --- |
| the child's replies and messages from other tasks | `actor.kind` equals `task` |
| only the child's own replies | `actor.kind` equals `task`, and `actor.task_id` glob `*` negated |
| everything, including what users tell the child | no conditions |
| users' messages only | `actor.kind` equals `user` |

Every task's messages are enqueued, not only a child's. A task no task
created has no link on its URL, so its message events route nowhere;
enqueueing them anyway keeps the write free of a lookup, and the cost is one
route job per message. A delivered message shows in the parent's brief as an
external event from `gritz://task/<child>` with the message as its body.

The URL is never taken from the caller, and the actor is the writer's, so a
task can't speak as another task, and the token needs no new op. Delivery is
the worker's, with River's retries, like every other producer's event. No RPC
reports whether anyone heard a message.

### Routing and the no-echo rule

The router delivers `task.message` and the lifecycle events like any other
event: `Plan` loads the enabled links on the task's URL, and each link's kind,
found with `agent.Link(link.Kind)`, decides by its entries. Task events are
built `Internal`, so `Plan` routes them as a member's, and no gritz type is
`Public`. They carry no `Meta`, so the existing `gritz` outcome hook skips
them.

**A task never receives a `task.message` it wrote.** When a parent messages
its child, or seeds it at creation, the message is written on the child and
emits `task.message` on the child's URL, where the parent's link is. Without
a rule the parent would hear its own words back, and a kind whose condition
is `actor.kind` equals `task` would wake it on them.

The rule is hard, not a condition: `InputEvent` gains `FromTaskID`, the task
that wrote the event, and `plan`'s delivery loop skips a link whose `TaskID`
is the event's `FromTaskID`, before looking at its kind. A misconfigured kind
can't opt into echoes, and the router stays generic: it compares two IDs and
reads no gritz attribute. `FromTaskID` is 0 for every event a task didn't
write, the task's own replies included (they're on the replier's own URL,
where it holds no link).

`FromTaskID` is a typed field rather than part of `Meta` because `Meta` is
opaque to the router by contract and belongs to the source's outcome hook. It
has a JSON tag, since events travel in job args.

### Parent to child: `reply(task_id)`

`reply` gains an optional `task_id`. Without it, the task replies on its own
timeline, as today. With it, the task writes on another task:
`reply(task_id: 101, text: "Yes, review the migration too")`.

`Reply` already takes `ReplyRequest.task_id`; what changes is the rule for a
`task_id` other than the caller's. **It is authorized by config, not by a
link**: a task may message any unarchived task in its org whose agent is
listed by one of its own agent's `gritz.task` kinds, the rule `create_task`
uses. `apiserver.Reply`:

1. Loads the caller's task (its token is valid only while it is unarchived)
   and its agent, and the target task in the caller's org. A target whose
   agent no `gritz.task` kind of the caller's agent lists is
   `permission_denied`.
2. Calls `Tx.Update(ctx, model.TaskWriter(caller), target,
   UpdateParams{AddMessages: [text], Start: true})`: the message lands on the
   target's timeline as an inbound message from the caller, enters its prompt,
   and wakes it, exactly as a user's message from the task page does. An
   archived target fails with `failed_precondition`, as `UpdateTask` does.

The caller's own timeline records nothing; the message lives on the target,
where it is read. It emits `task.message` on the target's URL, which the
no-echo rule keeps from the caller.

**This is a cross-task write**, the one thing #954's child tasks needed scope
machinery for. It stays out of the auth layer because of where the check
lives:

| | Child tasks (#954) | `reply(task_id)` |
| --- | --- | --- |
| What authorizes it | a `task.write` grant scoped to `task.parent`, minted into every parent's token | the caller's agent listing the target's agent in a `gritz.task` kind |
| Where the relationship lives | a `task.parent` scope attribute on every task row's `ScopeAttr()` | the agent config, which only an org admin edits |
| Where it is checked | every task handler, through `ScopeAttr()` | one check in one handler, `Reply` |
| What it allows | every `task.write` on the child: rename, archive, restart, messages | adding one inbound message |
| How it is revoked | archiving the parent | archiving the caller, or removing the agent from the kind |

The token is unchanged, no task row carries a reference to another, and the
target's own handlers (`GetTask`, `UpdateTask`, `ListEventsByTask`, …) still
authorize purely on its `ScopeAttr()`. `Tx.Update` runs with an internal actor
because the caller's scopes don't cover the target; the handler's config check
is the authorization, as a trigger's match is for the router's internal
writes.

The rule reaches further than a parent's own children: an Orchestrator task
can message any PR Reviewer task in the org, including one a trigger or a
user created, and one another Orchestrator task created. That is what the
config says: tasks of this agent may direct tasks of that one. Addressing is
by task ID, so one child among several is reached directly, and a broadcast
is one call per task. Siblings can write to each other only when their agent
lists itself.

**Disabling a link stops delivery only.** `disable_link` applies to a
`gritz.task` link unchanged and is how a parent stops hearing a child, for
example one it has abandoned. The parent can still message the child, and
can't re-link it: `create_link` refuses the link type.

### Actors

Two writes have a new author: the child's seed messages, written by
`create_task`, and messages written with `reply(task_id)`. Both are inbound
messages on one task, written by another. They keep the `task` actor kind, and
`model.Actor` gains `TaskID`, the writing task:

```go
model.Actor{Kind: "task"}              // the task's own reply: outbound, as today
model.Actor{Kind: "task", TaskID: 100} // written by task 100: inbound
```

- `Inbound` becomes `Kind != "task" || TaskID != 0`. Direction stays a
  property of the payload alone: a task never writes on its own timeline with
  a `TaskID` (its own replies don't carry one, and `reply` with its own
  `task_id` is a reply), so a non-zero `TaskID` always means another task.
  Every reply written so far has no `TaskID` and stays outbound.
- `Label` renders a `task` actor with a `TaskID` as `task 100`, so the child's
  prompt reads `### Message from task 100 — …` and the timeline links the
  task.
- The readers that decide direction from the kind today (`model.ToAgent`, the
  driver's `promptEvents`, the web UI timeline) switch to `Inbound`.
- The `CREATED` lifecycle event of the child carries the same actor, as a
  trigger-created task's carries `router`.
- Both seed messages, the agent's prompt included, carry it: the seed
  messages' actor is the creator, as the router is the actor of the agent's
  prompt on a trigger-created task. Their `task.message` events carry
  `FromTaskID` 100, so the parent doesn't hear its own seeds.

### Lifecycle events

The server emits `task.completed`, `task.failed` and `task.cancelled` when
`Tx.ApplyRunnerEvent`'s fold changes the status to that terminal status (the
branch that sets `notification.TaskStatus` today), and `task.archived` when
`Tx.Archive` or `Tx.AutoArchive` archives the task. The task's own token never
emits one.

`taskservice` enqueues them itself, in the transaction that changes the
status, as `tx.addMessage` enqueues `task.message`: `taskservice.Params` gains
an `Events` dependency, an interface with `EnqueueTx`, which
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

Each is built `Internal`, with `FromTaskID` 0 and a `Key` that names the
transition:

| Type | Body | Attrs | Key |
| --- | --- | --- | --- |
| `task.completed` | | `replied` (`true`/`false`) | `task/<id>/<version>/task.completed` |
| `task.failed` | the failure reason | | `task/<id>/<version>/task.failed` |
| `task.cancelled` | | | `task/<id>/<version>/task.cancelled` |
| `task.archived` | | | `task/<id>/<version>/task.archived/<archived event id>` |

`replied` says whether the run wrote a reply: an outbound message after the
run's start command event, read in the transition's transaction (see
[open question 3](#3-taskcompleted)). A run reaches a terminal status once per
version, so the version tells runs apart. Archiving doesn't bump the version,
and a task can be archived, unarchived and archived again within one, so
`task.archived` also carries the ID of the archive's lifecycle event.

Each declares `gritz.task` as its link type and reaches a parent only when the
parent's kind lists it. Like messages, they're enqueued for every task and
route nowhere for a task no task created.

### What the agents see

With `get_my_task` gone, the agents learn the relationship from the first-run
brief and the tool descriptions:

- **The agents a parent may create.** `AgentLink` in the proto gains
  `agents`, and `ListLinksResponse` gains `agents`: the ID and name of every
  agent the caller's `gritz.task` kinds list. The brief lists them with the
  reference `create_task` takes (open question 1): "Agents you may create
  tasks of with gritz:create_task". It leaves `gritz.task` kinds out of the
  kinds it offers for `create_link`. `create_task` fails with the same list
  when given anything else, as `create_link` lists the valid kinds.
- **The parent's children.** Its `gritz.task` links, listed in its links with
  their kind, the child's URL and the child agent's name as the title. The
  `create_task` reply also names the child's ID, which is what
  `reply(task_id)` takes.
- **The child's parent.** The child's seed messages carry task 100 as their
  actor, so its first prompt starts with `### Message from task 100`. When a
  brief message has a `task` actor with a `TaskID`, the brief adds: "Task 100
  wrote to this task. It may receive your replies; answer with gritz:reply as
  usual." The child needs no new field for this, and what the parent receives
  is the parent's config, which the child can't see.
- **Tool descriptions.** `create_task`: "Create a task of one of the agents
  listed in your brief. Depending on your link kind, its messages and
  lifecycle events come back to you as events; message it with
  reply(task_id)." `reply` gains: "Pass task_id to write to another task of an
  agent listed in your brief instead."

### Message types (follow-up)

The first pass selects messages by their actor only. A follow-up adds an
optional `type` to `reply`, carried as a `type` attribute on the reply's
`task.message`, so a parent's conditions can select a child's `result` replies
and leave its progress notes unheard. How the child learns which types to use
is part of that follow-up.

### End-to-end walkthrough

Agent "Orchestrator" has the `reviewer` kind from the
[YAML above](#gritztask-link-kinds): it wakes on messages from tasks and on
`task.failed` and `task.cancelled`. "PR Reviewer" has no configuration for
this. Task 100 is an Orchestrator task created from a GitHub PR.

1. **Parent creates the child.** Task 100's brief lists PR Reviewer under the
   agents it may create tasks of. It calls
   `create_task(agent: <PR Reviewer>, prompt: "Review the auth changes in PR #42")`.
   The server finds the `reviewer` kind, creates task 101 of PR Reviewer with
   the agent's prompt and the given prompt as messages from task 100, and
   links 100 to it:

   | Task | URL | Kind | Holds because |
   | --- | --- | --- | --- |
   | 100 | `https://github.com/acme/app/pull/42` | `github.pr` | its trigger |
   | 100 | `gritz://task/101` | `reviewer` | `create_task` |

   The two seed messages emit `task.message` on `gritz://task/101` with
   `FromTaskID` 100; the route job skips 100's link, and nothing else holds
   one. `create_task` returns `101`.

2. **Child asks a question.** Task 101's brief opens with
   `### Message from task 100`. It calls
   `reply(text: "Should I review the migration too?")`. The server writes the
   reply on 101's timeline and enqueues `task.message` on `gritz://task/101`
   with `actor.kind` `task` and no `actor.task_id`. The route job finds 100's
   `reviewer` link; its `task.message` entry holds and wakes, so the event is
   added to 100 and wakes it. 101's run ends and the fold sets `Completed`,
   enqueueing `task.completed` (key `task/101/1/task.completed`, `replied`
   `true`); `reviewer` doesn't list it, so 100 hears nothing more.

3. **A user steps in.** Someone opens task 101 and writes "Skip the generated
   files." The message wakes 101 and emits `task.message` with `actor.kind`
   `user`; `reviewer`'s condition doesn't hold, so 100 doesn't hear it. A kind
   with no condition on its `task.message` entry would have.

4. **Parent answers.** Task 100 calls
   `reply(task_id: 101, text: "Yes, the migration too.")`. `Reply` loads 101,
   whose agent `reviewer` lists, and adds the message to 101 as task 100 with
   `Start`: 101 goes from `Completed` to `Pending` (version 2) and runs again
   with `### Message from task 100` in its prompt. The message's
   `task.message` carries `FromTaskID` 100 and isn't delivered back.

5. **Child finishes.** Task 101 replies with its review. The event reaches
   100 through its link and wakes it.

6. **Wrap-up.** Task 100 posts the review on the PR, disables its link to 101
   since it's done with it, and ends. When the archiver auto-archives 101, it
   enqueues `task.archived` on `gritz://task/101`; the link is disabled, so
   nothing is delivered. Had 101 failed instead, `task.failed` would have
   woken 100.

Only steps 1 and 4 write a task other than the caller's, each after one check
of the caller's agent's config.

### API

```go
package taskevent // github.com/gritzapp/gritz/internal/server/gritzevents/taskevent

// LinkType is the link type of a task. // new
const LinkType = "gritz.task"

// The task event types, all of link type gritz.task. // new
const (
	TypeMessage   = "task.message"
	TypeCompleted = "task.completed"
	TypeFailed    = "task.failed"
	TypeCancelled = "task.cancelled"
	TypeArchived  = "task.archived"
)

// URL returns the canonical URL of task id. // new
func URL(id int64) string

// Message builds the internal task.message event of m written on task:
// its actor as attrs, and FromTaskID the actor's TaskID. // new
func Message(task *model.Task, m *model.MessagePayload) model.InputEvent

// Lifecycle builds the internal event of type typ about task, with its Key
// (see Lifecycle events). replied is task.completed's attr;
// archivedEventID is the archive's lifecycle event for task.archived, and 0
// otherwise. // new
func Lifecycle(task *model.Task, typ, body string, replied bool, archivedEventID int64) model.InputEvent
```

```go
package gritzevents

// RegisterSchemas additionally registers gritz.task and the task event
// types, with task.message's actor.kind, actor.name and actor.task_id attrs
// and task.completed's replied attr. // changed
func RegisterSchemas(r *eventrouter.SchemaRegistry)
```

```go
package model

type InputEvent struct {
	// ...
	// FromTaskID is the task that wrote the event, 0 for none. The router
	// never delivers the event to it. // new
	FromTaskID int64 `json:"from_task_id,omitempty"`
}

type Actor struct {
	Kind string `json:"kind"`
	Name string `json:"name,omitempty"`
	// TaskID is the writing task for a task actor writing on another task;
	// 0 for a task's own replies and for every other kind. // new
	TaskID int64 `json:"task_id,omitempty"`
}

// TaskWriter returns the actor of task id writing on another task. // new
func TaskWriter(id int64) Actor

// Inbound reports whether the message is written to the task's agent: every
// actor but the task's own, including another task. // changed
func (p *MessagePayload) Inbound() bool // Kind != "task" || TaskID != 0

type AgentLink struct {
	// ...
	// Agents are the agents whose tasks links of a gritz.task kind point at,
	// and which the agent's tasks may create and message. Set on gritz.task
	// kinds only. // new
	Agents []int64 `json:"agents,omitempty"`
}

// TaskKind returns the agent's gritz.task kind that lists agentID, and false
// if none does. // new
func (a *Agent) TaskKind(agentID int64) (AgentLink, bool)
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

// AddLink links ref to link.URL: it authorizes the task, writes the
// task_links row and its link event, and notifies. // new
func (tx *Tx) AddLink(ctx context.Context, a Actor, ref Ref, link *model.Link) error

// Create, Update and Reply write messages through addMessage, which also
// enqueues the message's task.message. // changed

// ApplyRunnerEvent additionally enqueues the lifecycle event of a terminal
// status the fold changes the task to. // changed
func (tx *Tx) ApplyRunnerEvent(ctx context.Context, a Actor, ref Ref, ev *model.RunnerEvent) error

// Archive and AutoArchive additionally enqueue task.archived. // changed
```

```go
package agentmcp

// createTask creates a task of an agent listed by one of the agent's
// gritz.task kinds and returns its ID. // new tool "create_task"
// reply takes an optional task_id: a task of an agent listed the same way. // changed tool "reply"
```

**How it fits:** `jobqueue.ClientModule` provides `taskservice.Events` from
`*jobqueue.Client`. `gritzevents.RegisterSchemas` registers the `taskevent`
link and event types beside the schedule ones. `tx.addMessage` enqueues
`taskevent.Message` and the transitions enqueue `taskevent.Lifecycle`.
`DelegateTask` finds `Agent.TaskKind` and runs `Tx.Create` (actor
`TaskWriter`) and `Tx.AddLink` in one `InTx`. `Reply` with the caller's own
`task_id` runs `Tx.Reply`; with another, it checks `Agent.TaskKind` for the
target's agent and runs `Tx.Update` as `TaskWriter`. `CreateLink` rejects
`gritz.task` kinds. `Router.plan` skips the link of `FromTaskID`. `ListLinks`
returns the listed agents for the brief.

Proto additions:

```proto
service GritzService {
  // DelegateTask creates a task of an agent listed by one of the caller
  // task's agent's gritz.task link kinds and links the caller to it with
  // that kind.
  rpc DelegateTask(DelegateTaskRequest) returns (DelegateTaskResponse);
}

message DelegateTaskRequest {
  int64 task_id = 1;   // The caller's own task.
  int64 agent_id = 2;  // See open question 1.
  string prompt = 3;
}

message DelegateTaskResponse {
  int64 task_id = 1;   // The created task.
}

// ReplyRequest adds a message from the caller's task. With the caller's own
// task_id, it is a reply on its own timeline. With the id of an unarchived
// task of the org whose agent one of the caller's agent's gritz.task link
// kinds lists, it is an inbound message on that task, which wakes it.
message ReplyRequest {
  int64 task_id = 1;
  string text = 2;
}

message Actor {
  // One of "user", "router", "runner" or "task". A task actor without a
  // task_id is the task's own coding agent, whose messages are outbound; with
  // one, it is that other task writing to this one. Empty for messages written
  // as instructions before messages carried an actor; those are inbound.
  string kind = 1;
  string name = 2;     // The user's name for a user actor; empty otherwise.
  int64 task_id = 3;   // The writing task, for a task writing on another; 0 otherwise.
}

message AgentLink {
  // ...
  // For a gritz.task kind: the agents whose tasks the agent's tasks may
  // create with DelegateTask and message with Reply.
  repeated int64 agents = 7;
}

message ListLinksResponse {
  repeated TaskLink links = 1;
  repeated AgentLink kinds = 2;
  // The agents the task's agent's gritz.task kinds list.
  repeated AgentRef agents = 3;
}

message AgentRef {
  int64 id = 1;
  string name = 2;
}
```

## Implementation Plan

1. **Task resources** — Delivers: the `taskevent` package, `gritz.task` and
   the task event types (with their attrs) registered by `gritzevents`,
   `AgentLink.Agents` in the model, proto and store, and `ValidateAgent`'s
   checks: `Agents` on `gritz.task` kinds only, live and listed once, no claim
   on them, no triggers on task events. `UpdateAgent`/`put_agent` accept it.
   Depends on: nothing. Verifiable by: registry and validation tests; saving
   the walkthrough's agent.
2. **Task actors** — Delivers: `Actor.TaskID` in the model and proto,
   `TaskWriter`, the new `Inbound`, the readers switched to it, `Label`,
   prompt rendering and the timeline's link to the task. Depends on: nothing.
   Verifiable by: `model`, `agentprompt` and `protoconv` tests; nothing writes
   a `TaskID` yet.
3. **`task.message`** — Delivers: `taskservice.Events` provided by
   `jobqueue.ClientModule`, `tx.addMessage` with the three write sites moved
   onto it, `InputEvent.FromTaskID`, and the no-echo rule in `plan`. Depends
   on: (1). Verifiable by: unit tests of the router skipping `FromTaskID`'s
   link; a task's messages enqueue `task.message` with its actor's attrs.
4. **`create_task`** — Delivers: `Tx.AddLink` (with `CreateLink` moved onto
   it and refusing `gritz.task`), `DelegateTask`, the `create_task` tool,
   `ListLinksResponse.agents` and both brief additions, and the fan-out and
   depth bounds chosen in open question 4. Depends on: (1), (2), (3).
   Verifiable by: steps 1, 2, 3 and 5 of the walkthrough as an e2e test; the
   parent doesn't receive its seeds; a disabled link delivers nothing.
5. **Messages to another task** — Delivers: `Reply` accepting another task's
   `task_id`, and the `reply` tool's `task_id`. Depends on: (4). Verifiable
   by: step 4 of the walkthrough; a task of an unlisted agent, another org's
   task and an archived caller are rejected; the parent doesn't hear its own
   message.
6. **Lifecycle events** — Delivers: the four lifecycle events enqueued by
   `ApplyRunnerEvent`, `Archive` and `AutoArchive`, with their keys and
   `task.completed`'s `replied`, as open question 3 settles it. Depends on:
   (3). Verifiable by: a kind listing `task.failed` wakes the parent when the
   child fails; a rolled-back transition leaves no route job.
7. **Web UI** — Delivers: the agent picker on `gritz.task` kinds under
   "Follows", the actor attrs in the condition editor (from the registry),
   `gritz.task` links rendered as task links on the task page, and messages
   from another task labelled with it. Depends on: (1), (2). Verifiable by:
   editing the walkthrough's agents in the UI.

## Trade-offs

- **Bring back child tasks.** The previous design worked but every task row
  carried a parent attribute every handler had to authorize on, and steering a
  child was a general cross-task `task.write`. `gritz.task` links reuse
  delivery, waking, conditions and archive handling that already exist, and
  the one cross-task write left, `reply(task_id)`, is checked in one handler
  against the caller's agent's config.
- **A "Delegates to" section** (the previous revision of this proposal). Each
  agent listed its delegates with lifecycle switches; delegate links had a
  reserved `DelegateKind`, and the router resolved them through
  `InputEvent.Emitter` and an `AgentDelegate.Link()` stand-in that waked on
  everything. That added a config section, a reserved kind, a router branch
  and a field just to rebuild what a link kind already is, and it couldn't
  express "hear what users tell the child" or "see a failure without waking".
  A `gritz.task` kind is a link kind with one extra field: the editor, the
  conditions, `wake` and routing are the existing ones.
- **A `parent` actor kind** (the previous revision). A fifth kind would have
  kept direction a function of the kind alone, but its name fits only
  creator-to-child, while `reply(task_id)` now reaches any task of a listed
  agent, created by the caller or not. Keeping `task` with a `TaskID` names
  the writer the same way whatever the relationship, and direction stays a
  property of the payload: a task never writes a `TaskID` on its own
  timeline.
- **A separate `task.reply` event.** Emitting only the task's own replies
  would hide what users and other tasks tell the child, which a parent may
  want. One `task.message` for every message, with the actor as attributes,
  lets the kind choose; selecting only replies is one condition.
- **No echo as a condition.** A kind could exclude its own task with a
  condition, but conditions compare an attribute with a fixed value, and the
  value here is the receiving task. A hard rule in `plan` also means no kind
  can get it wrong.
- **A separate `emit` tool with a message vocabulary** (an earlier revision).
  The child would emit named messages the parent's entry defined, through a
  new `EmitEvent` RPC and a `task.emit` op. `reply` already is "tell whoever
  wrote to you what you did, found or need", and the server already knows who
  calls it. The message-type follow-up brings back filtering by intent as a
  condition.
- **`reply(task_id)` authorized by the link.** Requiring an enabled link
  from the caller to the target limits a task to its own children and lets
  `disable_link` revoke the right. It also makes disabling a link mean two
  things, ties a write right to a row a task can lose and never recreate, and
  needs a second store lookup. The config rule is the one `create_task`
  already checks: if an agent's tasks may create tasks of another, they may
  talk to them.
- **Parent to child as a link on the parent.** The child could hold a link on
  `gritz://task/<parent>` and hear the parent's messages, with a `to` filter
  to pick one child. That keeps every write on the writer's own task, but the
  child's agent would need config for it, and addressing one child needs a
  filter. `reply(task_id)` addresses the target directly.
- **Parent to child as `UpdateTask`.** The parent could call `UpdateTask` on
  the child with `add_messages`. That's the general `task.write` path, which
  authorizes on scopes; letting a task token through it needs either a scope
  on the child or a config check in a handler that does much more than add a
  message. `Reply` only ever writes one message.
- **Recording the parent's message on its own timeline too.** It would make
  the parent's history self-contained, but as an outbound message it would
  read as a reply and emit `task.message` to the parent's own creator. The
  parent's session already holds what it sent.
- **Let `create_link` write `gritz.task` links.** A task could then follow
  any task of a listed agent, not only those it created. Nothing needs it
  yet, and keeping `create_task` the only writer means a `gritz.task` link
  always names a child. Lifting the rule later is a one-line change.
- **`create_task` as an emit.** `create_task` could emit a request event that
  the target agent's trigger picks up, giving the target an opt-in. It needs a
  hidden targeting condition, an exactly-one contract on a route that runs
  later in a job, and config on both sides. The kind is one-sided by design,
  so none of that is needed.
- **Enqueue task events at the call sites.** `apiserver.Reply`,
  `UpdateTask`, the router, `SubmitRunnerEvents`, `ArchiveTask` and the
  archiver could each call `EnqueueTx` with `tx.SQL()`, as the scheduler
  does, keeping `taskservice` free of the queue. With fx the queue is one
  injected interface, and putting it in `addMessage` and the transitions
  means a new caller can't forget; the cost is the `taskevent` leaf package
  to avoid the `gritzevents` import cycle.
- **Task events routed after commit.** Routing them inline after the change
  commits needs no queue in `taskservice`, but a crash in between loses the
  event, and a parent waiting on `task.failed` sleeps until something else
  wakes it.
- **Enqueue only for tasks a task created.** Skipping the enqueue for a task
  with no `gritz.task` link on it saves a route job per message and
  transition, but needs a lookup on every write. The route job's lookup is the
  same query, done once, off the request path.
- **Task URLs as UI URLs** (`https://gritz.dev/ui/tasks/<id>?org=<org>`).
  Clickable, but they depend on the server's base URL, which tests and the dev
  stack change. `gritz://` URLs are stable identifiers; the UI renders them as
  task links.
- **Org-internal trust.** Treating gritz events as member events is what lets
  the editor drop `public` for them. The catch is laundering: a non-member's
  PR comment can wake a child whose reply the parent then hears as a
  member-trusted event, and a parent whose kind has no `actor.kind` condition
  hears a message relayed onto the child's timeline as well. That's bounded:
  it reaches only tasks holding a `gritz.task` link to the child, which only
  its creator does.

## Open Questions

### 1. How agents are referenced

The design refers to an agent in two places: a kind's `agents` and the
argument of `create_task`. An agent is an `id` plus a free-text `name`: the
`agents` table has no unique constraint on name, `ValidateAgent` checks
neither its format nor its uniqueness, and real agents are named "PR
Reviewer" and "CI Fixer". Existing references are by ID.

Options:

- **By ID.** Unambiguous and rename-proof, and it matches `Task.AgentID`,
  `Schedule.AgentID`, `InputEvent.AgentID` and `CreateTaskRequest.agent_id`.
  - *Kind:* stored as `agents: [17]`; the editor shows a picker of agents by
    name, so the user never types it.
  - *`create_task`:* the coding agent passes the ID its brief lists beside
    each agent's name. The list is in its first prompt, so an opaque number
    costs little, but a prompt can't say "delegate to the PR Reviewer" and
    have the agent call it without reading the list, and on a later run the
    list is only in the session's memory.
- **Unique names per org.** A migration adds a unique index on
  `(org_id, name)` for live agents, after renaming duplicates.
  - *Kind:* still stores the ID, since a rename would break a name, and
    displays the name.
  - *`create_task`:* the coding agent types the name
    (`create_task(agent: "PR Reviewer")`), matched exactly; case and spaces
    make mistakes likely, and a rename breaks prompts that name it.
- **A slug.** Agents gain an immutable, unique, identifier-shaped `slug`
  (`pr-reviewer`), set at creation.
  - *Kind:* stored as ID or slug, displayed by name.
  - *`create_task`:* the coding agent types the slug, which prompts can name
    and renames don't break.
  - Cost: a new field every agent needs, a migration to fill it, and one more
    thing to show and explain in the editor.

The stored kind holds IDs in every option; the question is what
`create_task` accepts. **Recommendation:** store IDs, and have `create_task`
accept the ID listed in the brief; a wrong one fails with the list again. Add
a slug only if prompts that name an agent directly turn out to matter.

### 2. Reading a child

- **Events only.** The parent learns what its kind delivers: messages on the
  child's timeline, selected by actor, and lifecycle events.
- **Read by config.** `GetTask`, `ListEventsByTask` and `ListLogChunksByTask`
  allow a task token to read a task whose agent its agent's `gritz.task` kinds
  list. That is not a scope attribute, but unlike `reply(task_id)`, which is
  one check in one handler that only adds a message, it is a config lookup in
  every read handler, which today authorize purely on `task.ScopeAttr()` after
  the load: the same spread as `task.parent`.

**Recommendation:** events only. Since a kind can now deliver every message
on the child, including users', the parent already sees the child's whole
conversation when it asks to. Add reading only if real use shows that isn't
enough.

### 3. `task.completed`

`task.completed` fires at every run boundary of the child. A child that
replies and then ends its run would wake a parent twice, and the parent can't
tell "stopped to wait" from "done" either way. The parent now opts in per
entry, with its own conditions and `wake`, so the question is what the event
carries rather than whether to offer it:

- **Offer it as is.** A parent that wants every stop lists it; one that
  doesn't, doesn't. Listed without `wake`, it is context on the parent's next
  wake and costs nothing; listed with `wake`, it doubles every reply's wake.
- **A `replied` attribute.** The event says whether the run wrote a reply.
  A parent lists `task.completed` with `replied` equals `false` and `wake` to
  hear exactly the runs that ended silently, which replies don't cover,
  without doubling a reply's wake; one that wants every stop leaves the
  condition off. The check is one read of the child's outbound messages since
  its run started.
- **Replace it with "stopped silently"** (the previous recommendation). The
  server emits it only for a run without a reply. With per-entry conditions,
  that is the attribute above with the choice taken away from the parent.
- **Drop it.** The child says it's done with a reply, and `task.failed`,
  `task.cancelled` and `task.archived` cover the other endings. Risk: a child
  that ends without replying leaves the parent asleep until it is archived.

**Recommendation:** the `replied` attribute, as in the
[lifecycle table](#lifecycle-events), with no body: the reply, if any,
already reached the parent as a `task.message` when its kind asks for it.

### 4. Loop and fan-out bounds

Delegation can recurse (an agent listing itself, or A listing B listing A),
and since both directions can wake, a parent and a child can wake each other
indefinitely. Options, not exclusive:

- **No cycles in the agent graph.** `ValidateAgent` rejects a save that makes
  the org's graph of `gritz.task` kinds cyclic. It is config, so this is
  checkable up front, at the cost of reading all the org's agents on save and
  ruling out recursive self-delegation.
- **Depth.** A task created by `create_task` gets depth = parent's + 1, stored
  as a number on the task (not a reference, so no auth impact); creation fails
  past a limit.
- **Fan-out.** `create_task` fails when the caller already holds N enabled
  `gritz.task` links.
- **Wake rate.** Task-event deliveries and `reply(task_id)` messages that
  would wake a task beyond N per hour are added without waking.

**Recommendation:** fan-out and depth in layer 4, since both are checks on the
`create_task` call; acyclicity is attractive but forbids legitimate recursion;
wake rate only if ping-pong shows up.

### 5. Waking on some messages and not others

A kind lists each event type once (`ValidateAgent` rejects a duplicate), and
`wake` is per entry. So a parent can receive users' messages and its child's
replies, or wake on them, but can't wake on replies while only receiving
users' messages. Options:

- **Accept it.** Most parents want either the child's replies alone, which a
  condition gives, or everything, waking.
- **Several entries per type, first match wins**, as triggers already do. It
  changes `AgentLink.Event` and the editor for every kind, not just
  `gritz.task`.

**Recommendation:** accept it for the first pass, and lift the duplicate rule
for all kinds if real parents need the split.
