---
title: "A2A context ID for every task"
description: "A gritz task has no address that an outside A2A client or another task can send work to, unless that sender started A2A work on it first."
---

Issue: https://github.com/gritzapp/gritz/issues/2838

Prototype: https://github.com/gritzapp/gritz/pull/2839 (closed, never to be
merged; fetch `pull/2839/head` if the branch is gone). This proposal describes
its final commit, `3d89f995`. The earlier commits and the first review rounds
have things that were removed on purpose; [Trade-offs](#trade-offs) lists them.

## Problem

A2A work can only reach a specific gritz task if the sender already started
A2A work on that task:

- A task gets a context only when its first A2A task arrives. A task that a
  user, a trigger or a schedule created has none, so its agent has no address
  to give anyone.
- A context belongs to whoever opened it. Lookup is by agent, caller and
  context ID, so an outside client or another task that learns a context ID
  opens its own context under that ID and gets a different gritz task.
- A context isn't tied to one task. Once its gritz task is archived, the next
  message with that context ID creates a new task.
- An unknown or mistyped context ID quietly creates a new task.

So a running task can't tell another task, or somebody outside gritz, "send
follow-up work to me".

## Design

**A context is a gritz task.** Every task gets a permanent A2A context ID when
it is created. Naming that ID is the only way to send a new A2A task to an
existing gritz task. Clients no longer choose context IDs, and a context no
longer belongs to whoever opened it.

### Schema

```sql
-- migrate:up
ALTER TABLE tasks ADD COLUMN context_id uuid NOT NULL DEFAULT gen_random_uuid();
CREATE UNIQUE INDEX idx_tasks_context_id ON tasks(context_id);

-- An a2atask's context is its responsible task's.
UPDATE a2a_tasks SET context_id = tasks.context_id::text
FROM tasks WHERE tasks.id = a2a_tasks.task_id;
```

The column default is the only thing that writes the column. It backfills
existing tasks (a volatile default is evaluated per row) and covers every way a
task gets created, so no creation path has to remember to set it. Nothing ever
updates it. `CreateTask` returns it along with the ID, and every task `SELECT`
reads it into `model.Task.ContextID`.

`a2a_tasks.context_id` stays `text`, and its queries stay as they are. It is
set from the responsible task when the a2atask is created. The `UPDATE` above
rewrites existing rows to their task's ID, so the context IDs clients chose
before stop working. A task that served several of those old contexts now
shows them all as one.

The store loses `LockA2AContext` and `GetA2AContextTaskForUpdate`, and gains
`GetTaskByContextID(ctx, tx, orgID, contextID)`, which returns the org's task
with that ID whether it is archived or not.

### Sending

`Send` (outside clients) and `Call` (gritz tasks) become one-line wrappers
around `a2aservice.send`:

1. Find the target without a lock: the a2atask's responsible task for a
   message to an a2atask, or `contextTask` for a context ID. An a2atask's task
   and a task's context ID never change, so an unlocked read is safe.
2. `lockTasks` locks the caller's row and the target's row in ascending ID, in
   one step, and returns both.
3. Check that neither is archived, then start or continue the A2A task. For a
   caller, also record the message on its timeline (`sent`).

The two kinds of sender differ only in who they are, what they can reach, and
the record on the caller's timeline:

| Message names | Outside client | Gritz task |
| --- | --- | --- |
| an A2A task | continue it, if the agent's outside clients started it | continue it, if the caller started it |
| a context ID | new A2A task on that task, if it is an unarchived task of the endpoint's agent | new A2A task on that task, if it is an unarchived task of the org and not the caller |
| neither | new gritz task of the endpoint's agent | new gritz task of `agent_id`, which the caller's agent must list in `a2a_agents` |

A context ID reaches any task of the org, of any agent. `a2a_agents` only
controls which agents a task may *create* new tasks of. Knowing a context ID
gives no access to A2A tasks somebody else started: `Get` and `getForCaller`
check ownership the same way they do today.

`SendA2AMessage` refuses `agent_id` combined with `context_id` or
`a2a_task_id`, because a second selector only adds a way to be wrong.
`ListA2ATasks.context_id` no longer needs `agent_id`, since one context ID now
names one gritz task.

**Rejections say why**, and write nothing:

| Context ID | Outside client (JSON-RPC `InvalidParams`) | Gritz task (Connect code) |
| --- | --- | --- |
| unknown, not a UUID, or another org's task (`ErrContextNotFound`) | "not a known context" | `NotFound` |
| an archived task (`ErrContextArchived`) | "the context of an archived task" | `FailedPrecondition` |
| a task of another agent of the org (`ErrContextAgent`) | "a context of another agent", without naming it | n/a |
| the sender's own (`ErrSelf`) | n/a | `InvalidArgument` |

`ErrInvalidContextID` and `contextIDPattern` go away.

### Lock order

The [lock order of agents calling agents](/proposals/draft/a2a-agents-calling-agents/#transactions-and-lock-order)
loses its first step, the per-context advisory lock, and becomes: `tasks` rows
in ascending ID (`lockTasks`), then `agents` rows, then `a2a_tasks` rows in
ascending ID.

`Call` used to meet the ascending-ID rule by construction: a caller's context
was always handled by a task created after the caller. Once any task can be
reached by its context ID, either task can be the older one. That proposal
already said that in this case `Call` would have to sort the two rows, and
`lockTasks` is where that sorting happens. Nothing else in the send path picks
a lock order. Archived is checked again under the lock, so archiving the target
between the read and the lock is rejected the same way as an archived target.

Ordered row locks were chosen over delivering by job. A job would avoid taking
the second lock, but the sender could no longer be told synchronously whether
the message was delivered or the target was archived.

### What the agent sees

The header of a task's first-run prompt gains two lines, label and value only,
like the lines above them:

```
# Task 1302 · Fix the login page

- Workspace: gritz
- Task: https://gritz.dev/ui/tasks/1302?org=12
- A2A context ID: 0b9d4c1e-0000-4000-8000-000000000000
- A2A card: https://gritz.dev/a2a/12/7/.well-known/agent-card.json
```

`A2A card` only appears when the task's agent has A2A on. The card is where an
A2A client starts: it already has the endpoint URL and says how to
authenticate. The driver gets the URL from a new `GetTaskResponse.a2a_card_url`.
It goes on the response rather than on `Task` because it belongs to the agent,
and only the driver's one read needs it. A woken task doesn't get the header
again, and the card line can go out of date if the agent's A2A setting changes.
Both are acceptable.

The `send_a2a_message` description explains the three selectors: pass
`message` and exactly one of `agent_id`, `context_id` and `a2a_task_id`.
`context_id` is any other unarchived task of the org, given to the caller by
that task or taken from an earlier result. The tool's result already includes
the new A2A task's `context_id`. The `put_agent` description of `a2a_agents`
says the list doesn't limit sending by context ID.

**Message details carry `a2a_task_id` only**, on both timelines.
`A2ATask.Details()` drops `context_id`. The receiver's context ID is its own,
which it has from its prompt. The caller gets the target's context ID in the
tool result. The receiver isn't told the sender's context ID: a sender that
wants work sent back can put its own context ID in the message text.

### Web UI

The task page shows the task's context ID with a copy button, next to the
task's other details in the sidebar. This matters most for tasks that had
their first run before the change, and for any task whose agent needs to be
told its address. The A2A task page already shows a context ID with a copy
button, and this follows that pattern.

### Proto

```proto
message Task {
  // The task's A2A context ID: its permanent address for A2A work, a UUID
  // the server generates. A gritz task of the org sends work to the task
  // with it (SendA2AMessage), and so does an outside A2A client of the
  // task's agent, if the agent is published over A2A.
  string context_id = 22; // new
}

message GetTaskResponse {
  Task task = 1;
  // The URL of the A2A card of the task's agent; empty unless the agent is
  // published over A2A. The driver puts it in the task's first prompt.
  string a2a_card_url = 2; // new
}
```

The comments on `A2ATask.context_id`, `ListA2ATasksRequest.context_id`,
`SendA2AMessageRequest.agent_id` and `SendA2AMessageRequest.context_id` are
rewritten to the new meaning.

### Compat

No compat number changes. `SendA2AMessageRequest.context_id` changes meaning,
from "one of my own contexts with this agent" to "the address of any task",
and the driver calls that RPC. Even so, the `driver` number stays at 1. The
compat numbers aren't in any release yet, so there is no released `driver/1`
to reject. `Task.context_id` and `GetTaskResponse.a2a_card_url` are additions.
If a release that carries compat numbers ships before layer 3 lands, layer 3
bumps `driver`'s `Current` and `Min` instead.

### API

```go
package model // github.com/gritzapp/gritz/internal/model

type Task struct {
	// ContextID is the task's A2A context ID, its permanent address. // new
	ContextID string
}

// A2ACardURL returns the URL of the A2A agent card of the org's agent. // new
func A2ACardURL(baseURL string, orgID, agentID int64) string

// Details returns the a2atask's ID, for messages and events about it. // changed: no context_id
func (t *A2ATask) Details() map[string]string
```

```go
package store // github.com/gritzapp/gritz/internal/store

// GetTaskByContextID returns the org's task with the context ID, archived or not. // new
func (s *Store) GetTaskByContextID(ctx context.Context, tx pgx.Tx, orgID int64, contextID string) (*model.Task, error)

func (s *Store) LockA2AContext(...)              // removed
func (s *Store) GetA2AContextTaskForUpdate(...)  // removed
```

```go
package a2aservice // github.com/gritzapp/gritz/internal/server/a2aservice

var (
	ErrContextNotFound = errors.New(...) // new: unknown, malformed, or another org's
	ErrContextArchived = errors.New(...) // new
	ErrContextAgent    = errors.New(...) // new: outside client, another agent's task
	ErrSelf            = errors.New(...) // new: a task's own context ID
	ErrInvalidContextID                  // removed
)

// Send hands an outside client's message to a task of the agent. // changed: routes by Task.ContextID
func (s *Service) Send(ctx context.Context, agent *model.Agent, m Message) (*model.A2ATask, error)

// Call hands a caller task's message to another task of its org. // changed: routes by Task.ContextID
func (s *Service) Call(ctx context.Context, c Call) (*model.A2ATask, error)
```

```go
package agentprompt // github.com/gritzapp/gritz/internal/runner/agent/agentprompt

type Options struct {
	// A2ACard is the URL of the A2A card of the task's agent, if it has one. // new
	A2ACard string
}
```

**How it fits:** `a2aserver` calls `Send` and `apiserver.SendA2AMessage` calls
`Call`. Both go through the unexported `send`, `contextTask` and `lockTasks`.
`apiserver.GetTask` fills `a2a_card_url` with `model.A2ACardURL`. The driver
passes it to `agentprompt.Options.A2ACard`.

## Changes to agents calling agents

[Agents calling agents over A2A](/proposals/draft/a2a-agents-calling-agents/)
is still a draft, and this proposal overrides these parts of it:

- **"A context belongs to whoever opened it"** ([Sending](/proposals/draft/a2a-agents-calling-agents/#sending))
  is reversed. A context is a gritz task, reachable by anyone in the org who
  has its ID. What stays is requirement 5, that a task can't steer work it
  didn't start: that rule protects A2A tasks, and it still holds because it
  is checked on A2A tasks, not contexts.
- **Lock order** ([Transactions and lock order](/proposals/draft/a2a-agents-calling-agents/#transactions-and-lock-order)):
  the advisory lock is gone, and `Call` sorts its two rows instead of relying
  on caller-scoped contexts. That proposal already anticipated this change.
- **`GetA2AContextTaskForUpdate`** ([Schema](/proposals/draft/a2a-agents-calling-agents/#schema))
  and its `caller_task_id IS NOT DISTINCT FROM` scope are removed, replaced by
  `GetTaskByContextID`.
- **`send_a2a_message`** ([What an agent sees](/proposals/draft/a2a-agents-calling-agents/#what-an-agent-sees)):
  `context_id` is any task's address rather than a follow-up on the caller's
  own earlier work, and it can't be combined with `agent_id`.
- **Errors**: a malformed context ID is `NotFound`, like an unknown one, and
  not `InvalidArgument`. An archived target is `FailedPrecondition`, and the
  caller's own context ID is `InvalidArgument`.
- **Details** ([Telling the caller](/proposals/draft/a2a-agents-calling-agents/#telling-the-caller)):
  reports and `status` events carry `a2a_task_id` and `state`, without
  `context_id`.

That proposal isn't edited here. When it moves to `implemented/`, it should
say what this one changed.

## Implementation Plan

Each layer is one small PR that leaves `master` working. Tests extend the
ones that already exist. The prototype's concurrency tests that depended on
timing were deleted, and none are planned: the lock order should be clear
from reading the code.

1. **Context ID out of details.** Delivers: `A2ATask.Details()` with
   `a2a_task_id` only. From the prototype: `model/a2atask.go`. Depends on:
   nothing, since `send_a2a_message` already returns the context ID.
   Verifiable by: `TestA2ATaskDetails`, `TestA2ATaskReportDetails` and
   `hook_test.go` expectations.
2. **Task context ID.** Delivers: the first migration (the column and its
   unique index only), `model.Task.ContextID`, the store's `CreateTask`
   `RETURNING` and task `SELECT`s, `Task.context_id` in the proto and
   `protoconv`. From the prototype: `task.sql`, `store/task.go` (without
   `GetTaskByContextID`), `model/task.go`, `protoconv/task.go`, the proto
   field. Nothing routes by it yet. Depends on: nothing. Verifiable by: the
   context-ID lines added to `TestCreateTask` (`internal/e2e/api/task_test.go`)
   and the event router and scheduler tests, and the migration run up and down
   over existing tasks.
3. **Route by context ID.** Delivers: the second migration (rewriting
   `a2a_tasks.context_id`), `GetTaskByContextID`, `send`, `contextTask` and
   `lockTasks` in `a2aservice`, the four errors and their mapping in
   `a2aserver.toError` and `apiserver.SendA2AMessage`, the `agent_id`
   exclusivity check, `ListA2ATasks` without the `agent_id` requirement, the
   proto comments (including `Task.context_id`'s, which layer 2 writes
   without the routing it doesn't have yet), the `send_a2a_message` and
   `put_agent` descriptions, and the package doc's lock order. It removes the advisory lock, the context
   lookup and `contextIDPattern`. From the prototype: `a2aservice/{a2aservice,call,task}.go`,
   `a2aserver/handler.go`, `apiserver/a2a.go`, `agentmcp/xmcp.go`,
   `mcpserver/agent.go`, `a2atask.sql`, `store/a2atask.go`. Depends on: (2).
   Verifiable by: adapted `TestA2ASendMessage`, `TestA2ASendMessage_NewContext`,
   `TestA2ACall`, `TestA2ACall_OnlyOwn`, `TestA2ACall_SettingsChanged` and
   `TestA2ACall_Mutual`; the task-side rejections as cases in
   `TestSendA2AMessage_Invalid`; one new test, `TestA2ASendMessage_ContextRejected`,
   for the outside-client rejections; the store test of the old lookup
   deleted along with the lookup, and `TestA2ASendMessage_Concurrent`
   along with the advisory lock whose race it exercised.
4. **Prompt header.** Delivers: `GetTaskResponse.a2a_card_url`,
   `model.A2ACardURL`, `apiserver.GetTask` filling it, the driver passing it
   through, and the two header lines. From the prototype: `apiserver/task.go`,
   `model/url.go`, `runner/agent/driver.go`, `agentprompt/{agentprompt.go,PROMPT.md}`.
   Depends on: (3), so the address in the prompt actually routes. Verifiable
   by: the updated prompt goldens, the new scenario `TestStart_A2AAddress`,
   and one run with a real agent (see below).
5. **Web UI.** Delivers: the context ID with a `CopyButton` on the task page's
   sidebar, and the agent form's A2A hint rewritten for the new behaviour. The
   prototype has neither: it only regenerated types. Depends on: (2) for the
   field, (3) for the hint. Verifiable by: `pnpm lint`, and looking at a
   task's page on `mise run dev`.
6. **Docs.** Delivers: `integrations/a2a` (contexts, `SendMessage`'s
   `contextId`, "Which task a message reaches", errors), `using/agent-tools`
   (`send_a2a_message`), `concepts/agents` (`a2a_agents` and contexts), and
   `using/web-ui` (the context ID on the task page). Depends on: (1)–(5).
   Verifiable by: `cd docs && pnpm build`.

### What the real PRs have to settle

- **`idx_a2a_tasks_agent_context`.** The index on `a2a_tasks(agent_id,
  context_id, created_at DESC)` served the context lookup that layer 3
  removes. The only remaining query that filters by `context_id` is
  `ListA2ATasksPage`, and now it does so without `agent_id`. Layer 3 should
  check whether any query plan still uses the index, then drop it or replace
  it with one on `context_id`, in a new migration. Layer 3 replaced it with
  `idx_a2a_tasks_context` on `(context_id, created_at DESC, id DESC)`:
  without an index on `context_id`, listing by context scans the whole
  org's a2atasks. Listing by `agent_id` also used the old index, and is as
  fast with `idx_a2a_tasks_org_created`.
- **The agent form's A2A hint** (`webui/src/components/agent-form.tsx`) still
  says a client's message "wakes the task already handling that A2A task or
  context". The prototype left it unchanged. Layer 5 rewrites it, and
  `A2AAgentsEditor`'s hint should say that the list doesn't limit sending by
  context ID.
- **Wording with a real agent.** The prototype never ran a model. In layer 4,
  run a real agent on `mise run dev` with two tasks: have one learn its context
  ID from the prompt header and pass it to the other, and have the other send
  work back with `send_a2a_message`. Adjust the header labels and the tool
  description if the agent misreads them.

## Trade-offs

Rejected along the way, in the prototype or its review:

- **A `get_a2a_address` tool and `GetA2AAddress` RPC.** The first revision
  gave agents a tool to look up their own address. Putting it in the prompt
  header, next to the task's ID and URL, costs no tool and no RPC. The cost is
  that a task whose first run came before the change never sees it, which the
  web UI covers.
- **A composite foreign key on `a2a_tasks(task_id, context_id)`** referencing
  `tasks(id, context_id)`, with a `tasks_id_context_id_key` to support it.
  `a2a_tasks.context_id` is only ever set from the task, and neither side
  changes afterwards, so the constraint guarded against something no code
  does.
- **Context IDs in message details.** The receiver's own ID is already in its
  prompt, and the caller's comes back in the tool result. Carrying it in
  details also needed `CreateParams.TaskMessages` to get it into a new task's
  first message, plus separate `CallerDetails` and `CallerReportDetails`.
- **One generic error for every rejected context ID**, which the first
  requirements specified. It hid mistakes a sender can fix: an archived task,
  or the wrong agent's endpoint. Only an unknown ID and another org's ID share
  an error, so a sender can't confirm that another org's task exists.
- **Client-chosen context IDs.** If clients could still pick IDs, a context
  would need an owner again, which brings back the problem this proposal
  fixes. Every context is a task's, and the server generates every ID.
- **A driver compat bump.** The first revision raised `driver` to 2. With no
  release carrying compat numbers, it would only have failed existing
  sandboxes for nothing.
- **A `contexts` table.** One context per task, forever, fits in a column.
- **The ID generated in Go.** The database default covers every way a task
  is created, along with the backfill.

## Open Questions

- **Outside clients act as one principal.** Two outside clients of the same
  agent can read and cancel each other's A2A tasks, as they can today.
  Per-client credentials are out of scope.
- **Anyone holding a context ID can wake a finished task** until it is
  archived, as A2A messages already could. How this interacts with
  [auto-archive](https://github.com/gritzapp/gritz/issues/2774) is left alone.
- **Unarchiving** makes a context reachable again. That seems right, but
  nothing decided it.
- **An error ordering changed.** An archived caller that names an A2A task it
  didn't start gets `NotFound` rather than `PermissionDenied`, because the
  target is resolved before anything is locked. No test depended on the old
  order.
