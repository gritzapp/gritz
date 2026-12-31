---
title: "Agents calling agents over A2A"
description: "A gritz task can't hand work to another agent of its org, answer its questions, or be woken when the work ends."
---

Issue: https://github.com/gritzapp/gritz/issues/2509

Prototype: https://github.com/gritzapp/gritz/pull/2773 (draft, branch
`a2a-agents-calling-agents`, never to be merged). This proposal describes the
design that prototype arrived at, with the changes settled in its review. Where
the two differ, [What changes from the prototype](#what-changes-from-the-prototype)
says how.

## Problem

A task can't start work in another agent, hand it context, answer its
questions, or learn that it finished. An orchestrating task that wants a code
review or a migration check done by a dedicated agent has nothing to call.

Child tasks covered part of this once and were removed in #954. They were
unused and cost a lot in the auth layer: a `task.parent` scope attribute,
parent-scoped read, write and create grants, and four child-task tools. A
replacement must not bring that back.

The first design for this issue,
[agent-to-agent through task events](/proposals/rejected/agent-to-agent-task-events/),
went through the event router. Since then the
[A2A server](/proposals/draft/a2a-external-events/) landed, and it already has
the hard parts of "one agent does a unit of work for someone else": a record
of the work with its own state (the a2atask), a tool the working agent reports
with, a stop check that catches an agent that stops without reporting, and
failure when the working task fails or is archived. Its client is an outside
program that polls. What is missing is a client that is a gritz task: one that
can send without HTTP or credentials, and that is woken instead of polling.

The requirements the prototype was built against:

1. An agent has a list of the agents its tasks may call. It is empty by
   default, and the server enforces it.
2. A called agent doesn't have to be published to outside A2A clients.
3. A task can see whom it may call, send work, answer a question or follow up,
   and cancel.
4. The caller is woken, with the message, when the work needs its input and
   when it ends for any reason.
5. A task can only touch work it started.
6. Archiving the caller cancels the work it has open.
7. Work under way survives unpublishing and edits to the list.
8. Agents that call each other can't deadlock the server or lose a wake-up.
9. The web UI shows all of it.

## Design

### Model

A gritz task, the **caller**, sends a message to another agent of its org with
the `send_a2a_message` tool. The server turns that into an ordinary a2atask
through `a2aservice`, as it does for an outside A2A client. The first message
creates a gritz task of the called agent, which starts with the agent's
prompt and then the message. That task is the a2atask's **responsible task**:
it reports with `update_a2a_task`, the
[stop check](/proposals/draft/a2a-external-events/#stop-check) holds it to
account, and its a2atasks fail when it fails or is archived. None of that
changes.

What makes an a2atask a **call** is one column, `a2a_tasks.caller_task_id`:
the gritz task that started it, NULL for an outside client's. There is no HTTP
between the two tasks and no new entity.

| Term | Meaning |
| --- | --- |
| caller | the gritz task that started an a2atask with `send_a2a_message` |
| responsible task | the gritz task doing the work, as today |
| call | an a2atask that has a caller |
| outside client | an A2A client that isn't a gritz task; "A2A client" in the UI and the prompt now only means this |

The way back is the new part. Whenever a call needs the caller's input or
ends, by any path, the caller gets an entry on its timeline and is woken. The
entry is written by a job, never in the transaction that changed the a2atask
(see [Delivering to another task](#delivering-to-another-task)).

### What an agent sees

Every task has four A2A tools, whatever its agent's settings. The server
checks each call (see [Tools and the task token](#tools-and-the-task-token)).

```
list_a2a_agents()
send_a2a_message(message, agent_id?, a2a_task_id?, context_id?)
cancel_a2a_task(a2a_task_id)
update_a2a_task(a2a_task_id, state, message)      // as today
```

- **`list_a2a_agents`** returns the ID and name of each live agent on the
  calling task's agent's list. With none, the tool says that there is no agent
  the task can send to. It returns no descriptions: agents have none.
- **`send_a2a_message`** has three uses, told apart by its arguments:
  - `agent_id` and `message` start work. The result names the new a2atask and
    its context.
  - `a2a_task_id` and `message` continue open work the task started: an answer
    to the agent's question, or more to do.
  - `agent_id`, `message` and the `context_id` of earlier work follow up on
    work that has ended. The new a2atask goes to the gritz task that did the
    earlier work, if it isn't archived, which still has its session.

  The send returns at once. The agent doesn't wait: it carries on or stops.
- **`cancel_a2a_task`** cancels open work the task started. The task isn't
  told about that work again.
- **`update_a2a_task`** is unchanged, except that its description now says it
  is only for work that arrived as an A2A message, since every task sees it.

There is no section about callable agents in the agent's prompt. A task learns
whom it can call from `list_a2a_agents`, and that it should delegate at all
from its agent's `prompt`, which the operator writes. The four tool
descriptions carry the rest: what each state means, that an answer goes to the
`a2a_task_id`, and that a task which is itself serving an a2atask must report
`waiting` on it before it stops to wait for an agent it called.

**Prompt headings.** A message is headed by who wrote it, as today. The other
side of a call is named by the IDs of its agent and task, which the a2atask's
row holds, so naming it takes no lookup:

| Entry | Heading |
| --- | --- |
| the caller's message, on the responsible task | `### Message from agent #7 (task #41) — <time>` |
| the agent's report, on the caller | `### Message from agent #8 (task #42) [A2A task input-required] — <time>` |
| an outside client's message | `### Message from A2A client — <time>` (unchanged) |

Under each, the text and then the details as the JSON block messages already
print: `a2a_task_id` and `context_id`, and on a report `state`. Those are the
arguments the tools take, so an agent answers a question with the ID printed
under it. An end nobody wrote a message for arrives as an external event of
source `a2a` and type `status`, rendered like any external event: its
description says what happened ("The A2A task you sent agent #8 (task #42)
failed"), its data is the server's reason, and its details carry the same
IDs and the state.

The prompt's standing instruction about where to respond names
`update_a2a_task` "for work an A2A client or another agent sent you".

### What a user sees

**Agent editor.** The A2A section gains "Agents it can call": a row per listed
agent and a picker of the org's agents not yet listed, the agent itself
included. The existing switch now reads as publishing to outside A2A clients
only. The two settings are independent.

**Both timelines.** A call reads as one conversation on both tasks. What
either side writes is a `message` on both:

| Written by | On the caller's timeline | On the responsible task's timeline |
| --- | --- | --- |
| the caller (`send_a2a_message`) | its own message, addressed to the agent's task | a message from the caller's agent and task, which wakes it |
| the responsible task (`update_a2a_task`: a question or an outcome) | a message from the agent's task with a badge of the state, which wakes it | its own message, addressed to the caller, with the state badge |
| the responsible task (`update_a2a_task`: `waiting`) | nothing | its own message, with a `waiting` badge |
| nobody: the responsible task failed or was archived, the stop check gave up, or a user canceled | one line: the agent's name, the state, the reason; it wakes the caller | the `failed` event, as today, or the `cancel` event |
| nobody: the caller canceled, or was archived | nothing | the `cancel` event |

A message of a call has the A2A icon and names the other side by its agent,
linking to the other gritz task. The actor carries the agent's ID: the UI
shows the agent's name, or "Agent #7" for an agent it doesn't find. The state badge links to the a2atask. For an
outside client the name is "A2A client" and links to the a2atask, since there
is no other gritz task.

A responsible task's messages reach the caller through the delivery job, so
they appear a moment after they were written, and two written very close
together can appear in either order (see
[Delivering to another task](#delivering-to-another-task)).

**Task sidebar.** One section, "A2A", lists the a2atasks the task is on either
side of, newest first: those it sent and those it serves. Each card is one
link. For a call it is titled with the other gritz task's name, or with the
call's first message while that task has no name, and links to that task; the
line below has the other side's agent, whether it is this
task's `child` (it does work this task sent) or `parent` (it sent the work
this task serves), and the state. For an outside client's a2atask the card is
titled with the client's first message, says "A2A client", and links to the
a2atask's page. A question waiting for an answer is shown on the card; every
other status message is on the timeline already.

**A2A pages.** The a2atask page gains "Sent by": the caller task, or "An
outside A2A client". The A2A tasks list gains a "From" column. Calls appear on
both with no other change, because they are a2atasks.

### Who may call whom

`agents.a2a_agents` is a list of agent IDs on the calling agent: `Agent.a2a_agents`
in the proto, `model.Agent.A2AAgents`. It is empty by default and saved with
the rest of the agent, by the agent editor and `put_agent`.

- The server reads the list when a call **starts**: `a2aservice.Call` checks
  the caller's agent's current list under the caller's row lock. An agent not
  on it, deleted, or in another org is refused with one error.
- The called agent needs no setting. `Agent.a2a` now means one thing: whether
  outside clients can reach the agent. `Call` never reads it.
- Continuing an a2atask, with `a2a_task_id`, checks only that the caller
  started it. So a question can still be answered after the list changed, the
  called agent was unpublished, or either agent was deleted (requirement 7).
  Removing an agent from a list stops new work, not work under way.
- **An agent may list itself.** Its tasks then hand work to other tasks of the
  same agent, which is a simple way to fan work out.
- **Nothing limits depth or volume.** A can call B, which calls A, and each
  call creates a task. The lists are the only bound, and they are the
  responsibility of whoever sets them up. See [Trade-offs](#trade-offs).

**Saving.** `agentservice` validates the list on every save:

| Entry | Result |
| --- | --- |
| a live agent of the org, the saved agent included | kept |
| an agent of the org that has been deleted | dropped from the saved list, without an error |
| an ID that was never an agent of the org | `InvalidArgument` |
| the same ID twice | `InvalidArgument` |

Deleting an agent doesn't touch the lists that name it. Agents are
soft-deleted, so the ID still tells "deleted" from "never existed", and a
stale entry is inert: `list_a2a_agents` leaves it out and `Call` refuses it.
It is cleaned up the next time the listing agent is saved, and the save
returns the list as stored. That is why a deleted entry is dropped and not
refused: the agent editor and `put_agent` both send the whole agent back, and
neither should fail, or have to edit the list first, because some other agent
was deleted in the meantime. An ID that never existed, or a duplicate, is the
writer's mistake and is reported.

The list stays an array on the agent's row. A join table with a foreign key
would clean up on delete, but agents are never deleted from the table, so the
cascade would never fire; it would take a write to every listing agent in the
delete instead. The array is saved and returned with the agent, in the order
the user added the entries, like the agent's features.

### Sending

`a2aservice.Call` is the caller's `Send`. It takes the calling task, the agent
for a new a2atask, and a message with an optional a2atask ID and context ID.

**A new a2atask** runs in one transaction:

1. Lock the caller's row. An archived caller is refused. The lock makes the
   send wholly before or after the caller's archiving, which cancels what it
   started, and it orders the caller's first messages in a context, which the
   advisory lock does for outside clients.
2. Check the agent against the caller's agent's list, and that it is live.
3. Find the gritz task handling the context for this caller
   (`store.GetA2AContextTaskForUpdate`, which locks it). With one, the message
   is added to it with a start. With none, a gritz task of the agent is
   created with the agent's prompt and the message.
4. Insert the a2atask in `working`, with that task as its responsible task and
   the caller in `caller_task_id` and its agent in `caller_agent_id`.
5. Write the message on the caller's own timeline, addressed to the agent's
   task, with `taskservice.Tx.Reply`.

**A message to an open a2atask** reads the a2atask without a lock and checks
that the caller started it. Then, in one transaction, it locks the caller's
row, refuses an archived caller as a new a2atask does, adds the message to
the responsible task with a start, locks the a2atask
and checks its state again, resumes it (back to `working`, with the status
message, wait and stop-check count cleared, as for an outside client), and
writes the message on the caller's timeline. A terminal a2atask is refused,
and the message rolls back with it.

**A task's own messages are replies.** Every message a task writes on its own
timeline is written with `taskservice.Tx.Reply`, as the task's own actor: a
plain reply, the report `UpdateA2ATask` records, and the message a caller
sends. `taskservice.Message.To` addresses the last two to the other side of
the a2atask. `a2aservice` has no event write of its own for them.

Sending locks two task rows, the caller's and then the responsible task's, and
it stays synchronous:
the caller's tool call returns the a2atask's ID, and the message is on both
timelines when it does.

**A context belongs to whoever opened it.** Routing of a new a2atask is by
(agent, caller, context ID) where it was (agent, context ID). A caller's
contexts are its own: an outside client or another task that sends the same
context ID opens a different context. That is what keeps a task from steering
work it didn't start (requirement 5), and it has a structural consequence the
lock order rests on: a responsible task is always created for a caller that
already existed, so its ID is higher than its caller's (see
[Transactions and lock order](#transactions-and-lock-order)).

**Outside clients can't see calls.** `a2aservice.Get`, which the A2A endpoint
uses for `GetTask`, `SendMessage` with a `taskId` and `CancelTask`, returns
`ErrNotFound` for an a2atask that has a caller. The endpoint answers
`TaskNotFound`. Users see and cancel calls in the web UI like any a2atask.

**Errors**, as the RPC returns them: `NotFound` for an a2atask the task didn't
start, with the same message whether it exists or not; `PermissionDenied` for
an agent the task may not call, and for an archived caller; `FailedPrecondition`
for a terminal a2atask; `InvalidArgument` for a malformed context ID or one
that isn't the a2atask's, for an empty text, and for a message that names
neither an agent nor an a2atask.

### Telling the caller

Every write that makes a call `input-required` or terminal, by anyone but the
caller, enqueues one delivery to the caller in the same transaction:

| Change | Made in | Entry for the caller |
| --- | --- | --- |
| the agent reports `input-required`, `completed`, `failed` or `rejected` | `UpdateA2ATask` | a message from the agent's task: the status message, with `a2a_task_id`, `context_id` and `state` in its details |
| the responsible task fails or is archived | the [task hook](/proposals/draft/a2a-external-events/#task-hook) | an `a2a` `status` event |
| the stop check gives up | the task hook | an `a2a` `status` event |
| a user cancels (`CancelA2ATask`) | `a2aservice.Cancel` | an `a2a` `status` event |
| the agent reports `waiting` | `UpdateA2ATask` | none: the work isn't waiting on the caller |
| the caller cancels, or is archived | `CancelCall`, the task hook | none: it did it itself, or nobody is left to tell |

Every one of them wakes the caller. The `status` event's details are
`a2a_task_id`, `context_id`, `state`, and the `agent_id` and `task_id` of the
side that had the work, which the timeline and the prompt name it by.

The payload is decided when the change is made and travels in the job. The
transaction that makes the change knows whether the state is the agent's own
words or the server's doing, and it has the text. So nothing about the notice
is stored on the a2atask.

**A `waiting` report doesn't show on the caller's timeline.** The delivery job
could write it without a wake, but the caller can do nothing about it, and it
would be one more entry in the caller's next prompt for every run the other
agent stops in. It is on the a2atask and on the responsible task's timeline,
and a user opens the other task to see it.

A question or an end is written in three places in `a2aservice` (`update`,
the hook, `cancel`). Each of them gets the caller's delivery from one unexported
helper next to the store write, so a new way of ending an a2atask has one
obvious thing to call.

### Canceling

A call is canceled by its caller (`cancel_a2a_task`, over `CancelA2ACall`), by
a user (`CancelA2ATask`, as for any a2atask), or by the caller being archived.
An outside client can't cancel one, since it can't see it.

Every cancel, of a call or of an outside client's a2atask, does the same
thing: it locks the a2atask's row, moves it to `canceled`, and enqueues the
`cancel` event for the responsible task, which doesn't wake it. The cancel
transaction no longer locks the responsible task's row. A user's cancel of a
call also enqueues the caller's `status` event.

As today, a cancel doesn't interrupt. The responsible task reads the event
when its next run starts, and a run in progress finds out when its
`update_a2a_task` returns the tool error.

### Archiving and failure

The task hook gains one case. When a task is **archived**, it locks the open
a2atasks the task is responsible for and those it started, in one query and in
ID order. The first kind fail, as today. The second kind are canceled: nobody
is left to answer their questions or to be told how they ended. Each canceled
one gets its `cancel` event delivered to its responsible task. The caller gets
no entry.

A task that **fails** fails the a2atasks it is responsible for, as today, and
keeps the calls it started open. So does a task a user **cancelled**. Only
archiving cancels the calls a task started. A failed or cancelled task can be
restarted and carry on with the answers, and until then the outcome of a call
still wakes it, as any waking event wakes a failed or cancelled task. The
caller is treated like any other task: a call adds no rule about which task
states can be woken.

Each a2atask the hook or the stop check fails has a caller or it doesn't. With
one, the caller's `status` event is enqueued in the hook's transaction.

Two neighbouring issues stay separate and are not designed here:

- An idle caller is a completed task, so auto-archive archives it once its
  delay passes, which cancels the work it is waiting for. #2774 is about
  auto-archive skipping a task that is waiting on another task.
- A caller that is itself serving an a2atask (outside client → A → B) has to
  report `waiting` before it stops to wait for B, or the stop check reminds
  it. #2775 is about loosening the stop check.

### Delivering to another task

`jobqueue` gets one small job kind, next to event routing: **deliver one
message or one external event to one task, and optionally wake it.**

```go
type DeliverArgs struct {
	OrgID   int64                  `json:"org_id"`
	TaskID  int64                  `json:"task_id"`
	Message *model.MessagePayload  `json:"message,omitempty"`
	Event   *model.ExternalPayload `json:"event,omitempty"`
	Wake    bool                   `json:"wake"`
}
```

- **Enqueued in the transaction that makes the change** (`Client.DeliverTx`).
  If the change rolls back, so does the delivery, and a committed change
  always has its delivery.
- **The payload is decided then** and carried in the args, whole: the actor,
  text and details of a message, or the source, type, description, data and
  details of an event. The worker reads nothing but the task.
- **One entry for one task per job.** A change that concerns several tasks
  enqueues several jobs: a user's cancel of a call enqueues the `cancel` event
  for the responsible task and the `status` event for the caller.
- **The worker locks the one task, writes the entry and completes the job in
  one transaction.** A message goes through `taskservice.Tx.Update` (with
  `Start` for a wake) and an event through `Tx.Attach`, so a delivered entry
  is written, notified and woken exactly like one written directly.

**The rule it gives.** A transaction that holds a task's row because of that
task's own change never locks another task's row. What it owes the other task
is a delivery. A report locks the responsible task and delivers to the caller.
The hook runs inside its task's change and delivers to callers and to
responsible tasks. A cancel holds no task row at all.

The rule is about a task's own change reaching for another task. It doesn't
forbid a transaction from locking several task rows on purpose, which two do:
the caller sending work, and the event router delivering one event to several
tasks. Both lock in ascending task ID, which is the invariant that keeps them
safe (see [Transactions and lock order](#transactions-and-lock-order)).

**What it replaces.** The prototype has an `a2a_notice` job that carries only
the a2atask's ID and which of its two tasks to tell, with three columns behind
it: `a2a_tasks.notify_caller`, a flag that the caller is owed a notice;
`a2a_tasks.notify_task`, a flag that the responsible task is owed its cancel
event; and `a2a_tasks.reported`, whether the current state is the agent's own
words. The worker reads the a2atask, writes what the flags say is owed, and
clears them. None of the three is needed once the payload is in the job. What
the prototype already has, and this design keeps, is that every cancel event
is written by the job and a cancel locks only the a2atask.

**Consequences, all accepted:**

- The caller sees every message, not only the latest state. A question
  followed at once by a failure shows as both.
- Two deliveries to one task enqueued very close together can arrive out of
  order. Each entry carries its a2atask's ID and state, and a caller that
  answers a question whose a2atask has since failed gets the tool error naming
  its state. An entry's time on the timeline is when it was delivered.
- A question the caller's own later message made moot is still delivered.
- River can run a rescued job twice (`jobqueue.Client.CompleteTx` documents
  it), so an entry can be written twice. Event routing has the same gap. The
  prototype's flags closed it for A2A alone: each notice cleared its flag
  under the a2atask's lock.

**A task archived in the meantime** gets the entry and isn't woken. The worker
locks the task's row, and passes the wake on only if the task isn't archived.
The entry is the record of what happened to work the task had a side in, and a
user reading an archived task's timeline, or unarchiving it, should find the
answer that arrived a second late. An archived task can't start, and its
token is revoked, so the entry has no other effect.

**A task that no longer exists** completes the job with nothing written.
Nothing deletes a task's row; it only goes with its org, and then there is
nobody to deliver to.

**Its own queue.** Deliveries go on a new `deliveries` queue, with the same
worker count as `events`. A delivery is a wake-up an agent is waiting on, and
a backlog of route jobs after a burst of webhooks shouldn't hold it up. That
is the reason reactions, schedules and the archiver each have a queue.

**Retries.** Route jobs give up after 5 attempts, because a late event is
worth less than a visible failure. A delivery can't be made again by anyone:
the change it reports is already committed. So delivery jobs keep River's
default of 25 attempts, and each attempt is capped at 30 seconds like a route
job. A worker's errors are a database error or a lock timeout, never the
payload. A delivery that still runs out of attempts is discarded by River and
logged, and nothing more: after weeks of failing attempts the server has
larger problems than one missed wake-up, and the outcome is still on the
a2atask and the other task's timeline.

**The event router keeps delivering directly**, inside its own route job. It
needs the IDs of the events it created synchronously, for its outcome and its
outcome hooks, and it is already a job that takes a resource lock and then
task rows one at a time. Moving it is not proposed.

The first user of the job is the `cancel` event that `a2aservice.Cancel`
writes on `master` today, which lets the job land before any of the calling
feature (see the [Implementation Plan](#implementation-plan)).

### Transactions and lock order

Every transaction that touches a2atasks takes its locks in this order, and
stops where it needs no more:

1. the agent and context's advisory lock, for an outside client's new a2atask;
2. `tasks` rows, and of two, the caller's before the responsible task's;
3. `agents` rows (`Tx.Create`'s `LockLiveAgent`);
4. `a2a_tasks` rows, in ascending ID.

| Transaction | Locks |
| --- | --- |
| outside `SendMessage`, new a2atask | 1, the context's task (2) or the agent (3) |
| `Call`, new a2atask | the caller (2), then the context's task (2) or the agent (3) |
| `Call` or outside `SendMessage` to an a2atask | the caller if there is one (2), the responsible task (2), the a2atask (4) |
| `UpdateA2ATask` | the calling task (2), the a2atask (4) |
| any cancel | the a2atask (4) |
| `ApplyRunnerEvent`, `Archive`, `AutoArchive` with the hook | the task (2), then the open a2atasks it is responsible for, and on an archive those it started (4) |
| a delivery | the one task (2) |
| the event router's route job | the event's resource lock, then every task it delivers to (2), in ascending ID |

**The invariant: any transaction that locks more than one task row locks them
in ascending ID order.** Two kinds of transaction lock more than one:

- **The event router.** `Router.apply` attaches the event to every task in
  its plan's deliveries in one transaction, and the plan sorts them by task
  ID.
- **`Call`**, which locks the caller's row and then the responsible task's.
  That is ascending too, by construction and not by sorting. A context belongs
  to the caller that opened it, so the gritz task handling it was created by a
  message of that caller, after the caller existed, and has the higher ID. The
  same holds for a follow-up in an old context and for a message to an open
  a2atask.

Every other transaction here locks at most one task row: a report, the hook, a
delivery, and a cancel, which locks none. With every multi-row transaction
ascending, no cycle of waits between task rows can form, whatever the calls
between agents look like and whatever events arrive meanwhile.

`Call`'s half of the invariant depends on caller-scoped contexts. If a later
change lets an existing task take over a context, `Call` has to sort the two
rows it locks, as the router does.

**Why not lock the caller when the a2atask changes.** The change often happens
while the responsible task's row is already held: its own report, or the hook
inside `ApplyRunnerEvent` or `Archive`. Waking the caller needs the caller's
row, which has the lower ID. That is descending order, and it would deadlock
against a `Call` between the same two tasks, or against a route job delivering
to both.

**A send racing the caller's archive.** Both take the caller's row first. The
send is refused after the archive, and before it the a2atask it started is one
of those the archive cancels.

**A send racing the a2atask's end.** As for an outside client: the message is
added under the responsible task's row, the a2atask is checked again under its
own lock, and a terminal one rolls the message back.

### Tools and the task token

Every task token carries, for its own task and constrained to
`task.archived:"false"` like the task scopes:

- `a2a_task.update`, which `UpdateA2ATask` checks; and
- `a2a_task.call`, which `ListA2AAgents`, `SendA2AMessage` and `CancelA2ACall`
  check.

The scope says "this token acts as this task". What the task may do to a
particular a2atask is checked per call by `a2aservice`: `update_a2a_task` only
on an a2atask the task is responsible for, `send_a2a_message` starting only
with a listed agent and continuing only what the task started,
`cancel_a2a_task` only on what it started.

The `a2a` capability goes. On `master` the agent's `a2a` setting grants it
when the token is minted, the token's capabilities travel back in
`CreateTaskTokenResponse.capabilities` and
`GetRunSpecInputsResponse.capabilities`, and the runner passes them to the
injected MCP server so that it registers `update_a2a_task`. All of that is
removed: `agentauth.CapabilityA2A`, both response fields, and
`specInput.Capabilities`. The runner goes back to passing the workspace's own
capabilities, and `agentmcp` registers the four tools unconditionally.

Granting by capability was tried first in the prototype, from the task's A2A
work and its agent's list. It needed a query per token and rules that were
hard to explain, and a task only got a new tool with a new sandbox, because
the MCP server's arguments are written once per sandbox. A task of an agent
that was added to a call list after its sandbox was created couldn't report on
the work it was sent. The cost of the simple way is four tool descriptions in
every task's context.

### Schema

Two migrations, written by the PRs that need them. The prototype's three
migrations never reach `master`: the first also adds `notify_caller`, and the
other two only add `reported` and `notify_task`, all of which this design
drops.

```sql
-- The agents an agent's tasks may call over A2A, by ID. Empty by default.
ALTER TABLE agents ADD COLUMN a2a_agents bigint[] NOT NULL DEFAULT '{}';
```

```sql
-- The gritz task that started the a2atask with send_a2a_message; NULL for an
-- outside A2A client's. Set when the a2atask is created, and never changed.
ALTER TABLE a2a_tasks ADD COLUMN caller_task_id bigint REFERENCES tasks(id);

-- A caller's a2atasks: newest first for ListA2ATasks, and the open ones when
-- the caller is archived.
CREATE INDEX idx_a2a_tasks_caller ON a2a_tasks(caller_task_id, created_at DESC, id DESC)
    WHERE caller_task_id IS NOT NULL;

-- The agent of the gritz task that started the a2atask, set with
-- caller_task_id and NULL for an outside A2A client's.
ALTER TABLE a2a_tasks ADD COLUMN caller_agent_id bigint REFERENCES agents(id);
```

`caller_task_id` is a plain foreign key like `task_id`: nothing deletes a
task's row. `caller_agent_id` copies the caller's `tasks.agent_id`, which
never changes, so the a2atask's row names both sides of a call, each by agent
and task, and `a2aservice` builds their actors from it without reading the
tasks or the agents. `a2a_tasks.agent_id` and `task_id` stay `NOT NULL`. There is no
`notify_caller`, no `notify_task` and no `reported`.

Queries that change:

- `GetA2AContextTaskForUpdate` also matches
  `caller_task_id IS NOT DISTINCT FROM $caller`, which scopes a context to who
  opened it.
- The archive hook's lookup is the open a2atasks where the task is `task_id`
  or `caller_task_id`, ordered by ID, `FOR UPDATE`.
- `ListA2ATasksPage` gains two filters: the a2atasks a task started, and those
  a task is on either side of.
- `ListAgentsDeleted` says, for a set of IDs, which are agents of the org and
  which of those are deleted, in one query. The save validation uses it.
- `ListCallableAgents` returns the live agents a task's agent lists, in one
  query, for `Callable`.

Delivery jobs live in River's own tables.

### Proto

```proto
service GritzService {
  // ListA2AAgents lists the agents the calling task may send A2A messages
  // to: the live agents its own agent's a2a_agents lists. Called by the
  // `list_a2a_agents` tool.
  rpc ListA2AAgents(ListA2AAgentsRequest) returns (ListA2AAgentsResponse);
  // SendA2AMessage sends a message from the calling task to another agent of
  // its org: it starts an A2A task, or continues one the calling task
  // started. The message is recorded on the calling task's timeline. The
  // calling task is woken when the A2A task needs input or ends. Called by
  // the `send_a2a_message` tool.
  rpc SendA2AMessage(SendA2AMessageRequest) returns (SendA2AMessageResponse);
  // CancelA2ACall cancels an A2A task the calling task started. Called by
  // the `cancel_a2a_task` tool.
  rpc CancelA2ACall(CancelA2ACallRequest) returns (CancelA2ACallResponse);
}

// A2AAgent is an agent a task may send A2A messages to.
message A2AAgent {
  int64 id = 1;
  string name = 2;
}

message ListA2AAgentsRequest {
  int64 task_id = 1;  // The calling task.
}

message ListA2AAgentsResponse {
  repeated A2AAgent agents = 1;
}

message SendA2AMessageRequest {
  int64 task_id = 1;       // The calling task.
  // The agent to send to, which the calling task's agent must list in its
  // a2a_agents. Not needed with a2a_task_id.
  int64 agent_id = 2;
  // An open A2A task the calling task started, to continue it. Empty starts
  // a new A2A task.
  string a2a_task_id = 3;
  // The context of a new A2A task: that of one of the calling task's earlier
  // A2A tasks with the agent. Empty starts a new context.
  string context_id = 4;
  string text = 5;
}

message SendA2AMessageResponse {
  A2ATask a2a_task = 1;
}

message CancelA2ACallRequest {
  int64 task_id = 1;       // The calling task.
  string a2a_task_id = 2;
}

message CancelA2ACallResponse {
  A2ATask a2a_task = 1;
}

message A2ATask {
  // ...
  // The gritz task that started the A2A task with SendA2AMessage; 0 for an
  // outside A2A client's.
  int64 caller_task_id = 12;
  // The agent of caller_task_id; 0 for an outside A2A client's.
  int64 caller_agent_id = 13;
}

message ListA2ATasksRequest {
  // ...
  // Only the A2A tasks this gritz task started; 0 for any.
  int64 caller_task_id = 6;
  // Only the A2A tasks this gritz task is on either side of; 0 for any.
  int64 related_task_id = 7;
}

message Agent {
  // ...
  // The agents of the org its tasks may send A2A messages to, by ID. Empty by
  // default. An agent listed here doesn't need a2a on. A save drops the IDs
  // of agents deleted since.
  repeated int64 a2a_agents = 15;
}

message MessagePayload {
  // ...
  // Who a message from the task is addressed to: the other side of the A2A
  // task it is about. Unset for a plain reply and for every inbound message.
  Actor to = 4;
}

message Actor {
  // ...
  // For an a2a actor, the task on the other side of the A2A task. 0 for an
  // outside A2A client, and for every other kind.
  int64 task_id = 3;
  // For an a2a actor, the agent of task_id. 0 for an outside A2A client, and
  // for every other kind.
  int64 agent_id = 4;
}
```

An `a2a` actor that is a task has no `name`: clients look the agent up by its
ID.
`CreateTaskTokenResponse.capabilities` and
`GetRunSpecInputsResponse.capabilities` are removed.

The RPC is `CancelA2ACall` because `CancelA2ATask` is taken by the user's
cancel, which has different access rules and tells the caller. The tool is
`cancel_a2a_task`, since to the agent it is the a2atask it is canceling.

### API

```go
package jobqueue // github.com/gritzapp/gritz/internal/server/jobqueue

// QueueDeliveries delivers entries to tasks, apart from routing so that a
// backlog of route jobs never delays a wake-up.
var QueueDeliveries = "deliveries" // new

// DeliverArgs is one message or external event, to be written to one task.
// Exactly one of Message and Event is set.
type DeliverArgs struct { // new
	OrgID  int64
	TaskID int64
	// Message is the message to write, from its Actor, which isn't the
	// task's own.
	Message *model.MessagePayload
	// Event is the external event to write.
	Event *model.ExternalPayload
	// Wake starts the task with the entry, unless it is archived.
	Wake bool
}

// Kind names the job kind.
func (DeliverArgs) Kind() string // new

// InsertOpts puts deliveries on the deliveries queue.
func (DeliverArgs) InsertOpts() river.InsertOpts // new

// DeliverTx inserts the delivery in tx, the transaction of the change it
// reports.
func (c *Client) DeliverTx(ctx context.Context, tx pgx.Tx, args DeliverArgs) error // new

// DeliverWorker works DeliverArgs jobs.
type DeliverWorker struct{ ... } // new

// NewDeliverWorker returns a DeliverWorker writing with tasks and completing
// its jobs with c.
func NewDeliverWorker(tasks *taskservice.Service, c *Client) *DeliverWorker // new

// Work writes the entry to its task and completes the job, in one
// transaction.
func (w *DeliverWorker) Work(ctx context.Context, job *river.Job[DeliverArgs]) error // new
```

```go
package a2aservice // github.com/gritzapp/gritz/internal/server/a2aservice

// EventTypeStatus tells a caller task that an a2atask it started ended
// without a report from its agent.
const EventTypeStatus = "status" // new

// ErrNotCallable reports an agent the calling task's agent doesn't list, or
// that doesn't exist.
var ErrNotCallable error // new

// Params are the dependencies of a Service.
type Params struct {
	// ...
	// Jobs enqueues what the service owes other tasks.
	Jobs *jobqueue.Client // new
}

// Call is a message from a gritz task, the caller, to an agent of its org.
type Call struct { // new
	OrgID   int64
	TaskID  int64
	AgentID int64
	Message Message
}

// Callable returns the live agents the task's agent lists in its A2AAgents.
func (s *Service) Callable(ctx context.Context, orgID, taskID int64) ([]*model.Agent, error) // new

// Call sends the caller's message to the agent's task and records it on the
// caller's timeline.
func (s *Service) Call(ctx context.Context, c Call) (*model.A2ATask, error) // new

// CancelCall cancels the a2atask id for the caller task that started it.
func (s *Service) CancelCall(ctx context.Context, orgID, taskID int64, id uuid.UUID) (*model.A2ATask, error) // new

// Get returns the a2atask id of the agent's outside clients.
func (s *Service) Get(ctx context.Context, agent *model.Agent, id uuid.UUID) (*model.A2ATask, error) // changed: ErrNotFound for a call
```

```go
package model // github.com/gritzapp/gritz/internal/model

type A2ATask struct {
	// ...
	// CallerTaskID is the gritz task that started the a2atask; 0 for an
	// outside A2A client's. It never changes.
	CallerTaskID int64 // new
	// CallerAgentID is the agent of CallerTaskID; 0 for an outside A2A
	// client's.
	CallerAgentID int64 // new
}

// Caller returns the actor of who sent the a2atask's work: the gritz task
// that started it, or the outside A2A client.
func (t *A2ATask) Caller() Actor // new

// Worker returns the actor of the gritz task doing the a2atask's work.
func (t *A2ATask) Worker() Actor // new

type Agent struct {
	// ...
	// A2AAgents are the agents of the org the agent's tasks may send A2A
	// messages to, by ID.
	A2AAgents []int64 // new
}

type MessagePayload struct {
	// ...
	// To is who a message from the task is addressed to; zero for a plain
	// reply and for every inbound message.
	To Actor // new
}

type Actor struct {
	// ...
	// AgentID and TaskID are the agent and the gritz task of an a2a actor; 0
	// for an outside A2A client.
	AgentID int64 // new
	TaskID  int64 // new
}

// A2ATaskActor returns the actor of the gritz task taskID of the agent
// agentID, as the other side of an a2atask. Its label is "agent #7 (task
// #42)".
func A2ATaskActor(agentID, taskID int64) Actor // new
```

```go
package taskservice // github.com/gritzapp/gritz/internal/server/taskservice

type Message struct {
	// ...
	// To is who the message is addressed to. Only Reply takes it: a message
	// to the task has no recipient.
	To model.Actor // new
}

// Reply appends a message from the task to its own stream.
func (tx *Tx) Reply(ctx context.Context, a Actor, ref Ref, m Message) error // changed: saves m.To
```

```go
package authscope // github.com/gritzapp/gritz/internal/auth/authscope

// OpA2ATaskCall is the right to send A2A messages to other agents, and to
// cancel the a2atasks they start, as a task.
var OpA2ATaskCall = []string{"a2a_task", "call"} // new
```

```go
package agentauth // github.com/gritzapp/gritz/internal/auth/agentauth

// CapabilityA2A allows updating A2A tasks.
const CapabilityA2A = "a2a" // removed
```

**How it fits:** `jobqueue.ClientModule` registers the `DeliverWorker` beside
the route `Worker`. `a2aservice.New` takes the `jobqueue.Client` and calls
`DeliverTx` from its report, hook and cancel transactions. `apiserver`'s
`ListA2AAgents`, `SendA2AMessage` and `CancelA2ACall` check `a2a_task.call` on
the calling task and hand off to `Callable`, `Call` and `CancelCall`.
`agentmcp` registers the four tools on every task's `gritz` MCP server and
calls those RPCs through the task's `gritzclient`. `agentprompt` renders the
headings from `Actor.Label`. `jobqueue` doesn't import `a2aservice`.

### What changes from the prototype

Settled in review of #2773. The real PRs follow this list where the prototype
disagrees.

| Prototype | This design |
| --- | --- |
| an `a2a_notice` job in `a2aservice` carrying the a2atask's ID and which task to tell; the worker reads the a2atask and writes what its flags say is owed | the generic delivery job in `jobqueue`, with the payload in its args |
| `a2a_tasks.notify_caller`, `notify_task` and `reported`; `model.A2ATask.NotifyCaller`, `NotifyTask`, `Reported`, `Report`, `CancelByCaller`, `CallerNotified` | none of them |
| the caller is told the latest state; a caller's message clears an undelivered question | the caller sees every message |
| a notice job that runs twice writes once | an entry can be written twice |
| notices on the `events` queue | a `deliveries` queue |
| an archived caller's notice is dropped | written, without a wake |
| `a2aservice.say` writes a task's own message of an a2atask | `taskservice.Tx.Reply`, with `Message.To` |

Unchanged from the prototype, at its head (`3ce8ebcef`): one record for both
kinds of client, contexts that belong to who opened them, the synchronous
send, every cancel event written by job with the cancel locking only the
a2atask, saving an agent dropping deleted agents from its call list, every
task getting the four tools, both timelines, the sidebar, no limit on depth or
volume, and no agent descriptions.

**What the prototype cut short**, which the real PRs do properly:

- **Migrations.** There are three, their `down` was never run, and
  `images/schema.svg` wasn't regenerated. The real PRs write their own two
  and test both directions.
- **`a2aservice.Params.Jobs` is optional** there, so a service built without
  it panics on the first call that has a caller. It is required.
- **`testjobqueue` imports `a2aservice`** to dispatch notice jobs per org. The
  delivery job is `jobqueue`'s own, so the test dispatcher and a
  `WaitDeliveries` beside `WaitRoutes` need no such import.
- **`Callable` lists every agent of the org** and filters in Go. It becomes
  one query, `ListCallableAgents`, that joins the task to its agent and the
  live agents on that agent's list.
- **The sidebar fetches the other task of every card** with its own `GetTask`,
  and polls. That is fine at the section's page size, but the list response
  can carry the other task's name and agent.
- **Tests.** They ran locally only, since CI skips drafts, and `-race` covered
  the A2A API tests alone. `TestA2ACall_Mutual` asserts exactly one notice per
  ended a2atask, which was the latest-state rule: it has to assert one entry
  per report instead.
- **Tool descriptions.** With real agents, an instruction to "ask the
  a2a-claude agent" was done by the agent itself until the instruction named
  the tools. With no prompt section, the descriptions and the operator's
  agent prompt are all the model has, so they get a pass with real agents
  before the docs are written.
- **Docs.** None were written.

### Third-party agents

Calling an A2A agent that isn't a gritz agent, and passing files or artifacts,
are out of scope. What this design leaves open for them:

- `a2a_agents` is a list of gritz agent IDs. A remote agent needs an entry
  with a kind: a card URL and credentials.
- `a2a_tasks.agent_id` and `task_id` are `NOT NULL`: an a2atask is work a
  local task is responsible for. A call to a remote agent has neither, so it
  needs nullable columns or a table of its own.
- The caller is told by writes `a2aservice` makes locally. Remote work would
  have to produce the same deliveries from polling or push notifications. The
  delivery job itself doesn't care who enqueues it.
- The tools and RPCs take a numeric `agent_id`. An opaque string handle would
  cover both.

What carries over unchanged is the contract the calling agent sees: the three
tools, the a2atask and context IDs, and how replies arrive.

## Implementation Plan

Each slice lands on `master` on its own. Call lists are empty by default and
the sending tools arrive in slice 8, so nothing before it is reachable by an
agent. Paths are the prototype's files, at the head (`3ce8ebcef`) of
`a2a-agents-calling-agents`.

1. **Delivery job** — Delivers: `jobqueue.DeliverArgs`, `DeliverTx`,
   `DeliverWorker`, the `deliveries` queue, and `testjobqueue`'s dispatcher
   and `WaitDeliveries`, which the e2e harness drains with its routes. Its
   first user: `a2aservice.Cancel` enqueues the `cancel` event instead of
   calling `Tx.Attach`, for the outside client's `CancelTask` and the user's
   `CancelA2ATask` that exist today. Takes from the prototype: `cancel` in
   `a2aservice/task.go` as it is at the head, locking only the a2atask;
   `cancelEvent` and the worker's shape in `a2aservice/notice.go` (one `InTx`
   with `CompleteTx`); the `Jobs` dependency; and the harness changes. It
   doesn't take `NoticeArgs`, `noticeTask`'s read of the a2atask, or
   `notify_task` and its migration: the cancel enqueues the event itself. Depends on:
   nothing. Verifiable by: `jobqueue` tests that a message and an event are
   written and wake, that an archived task gets the entry without a wake, and
   that a missing task completes the job; the existing A2A cancel tests
   passing with the event arriving by job.
2. **A2A tools for every task** — Delivers: `a2a_task.update` on every task
   token; `CapabilityA2A`, the two `capabilities` response fields and
   `specInput.Capabilities` removed; `update_a2a_task` always registered,
   with its new description. Takes: `agentauth/scope.go`, `agentauth/token.go`,
   `apiserver/tasktoken.go`, `apiserver/runspec.go`, `runner/spec.go`,
   `runner/taskmanager.go`, the registration in `agentmcp/xmcp.go`, and their
   tests, without `a2a_task.call`. Depends on: nothing. Verifiable by: the
   scope, token and run-spec tests; a task of an unpublished agent calling
   `UpdateA2ATask` gets `NotFound` for the a2atask, not `PermissionDenied`.
3. **Call list on the agent** — Delivers: the `agents.a2a_agents` migration,
   `model.Agent.A2AAgents`, the store and `protoconv` changes,
   `Agent.a2a_agents`, the save validation that drops deleted agents, and
   `put_agent`'s description. Takes: `validateA2AAgents` in
   `agentservice/agentservice.go` as it is, `ListAgentsDeleted` and the rest
   of `store/agent.go` and `queries/agent.sql`, `mcpserver/agent.go`, and
   `TestA2AAgents_Deleted`. Depends on: nothing.
   Verifiable by: the migration up and down; `TestA2AAgents_Deleted` (a deleted
   agent is dropped, and gone from the returned agent), and `agentservice`
   tests for a live agent, itself, an unknown ID and a duplicate.
4. **Actors and addressed messages** — Delivers: `Actor.TaskID`,
   `MessagePayload.To`, `model.A2ATaskActor` and its label, the proto fields,
   `taskservice.Message.To`, which `Tx.Reply` saves, the prompt heading with
   the reported state, and the `PROMPT.md` line. The report `UpdateA2ATask`
   records on its own task is written with `Tx.Reply` and addressed to the
   A2A client. Takes: `model/event.go`, `protoconv/event.go`,
   `agentprompt/event.go` and `PROMPT.md` with their golden files. It doesn't
   take `say` from `a2aservice/a2aservice.go`: `Tx.Reply` already writes a
   task's own message. Depends on: nothing. Verifiable by: the `agentprompt`
   golden tests and the `protoconv` round trip.
5. **Sending** — Delivers: the `a2a_tasks.caller_task_id` migration and
   index, `model.A2ATask.CallerTaskID`, caller-scoped contexts,
   `a2aservice.Call` and `Callable`, `Get` hiding calls from outside clients,
   the caller's message on its own timeline, written with `Tx.Reply` and
   addressed to the agent's task, `a2a_task.call` on every task
   token, the `ListA2AAgents` and `SendA2AMessage` RPCs,
   `A2ATask.caller_task_id`, and the two `ListA2ATasks` filters. Takes:
   `a2aservice/call.go` without `CancelCall`, `a2aservice/task.go`,
   `store/a2atask.go`, `queries/a2atask.sql`, `apiserver/a2a.go`,
   `authscope/task.go`; from the first prototype migration only the
   `caller_task_id` column and index. Depends on: (3), (4). Verifiable by:
   the migration up and down; from `e2e/api/a2acall_test.go`, the sending
   half of `TestA2ACall`, and `TestA2ACall_NotListed`, `_OnlyOwn`, `_Self`,
   `_SendDoesNotWake`, `_SettingsChanged` and `TestListA2ATasks_Related`.
6. **Telling the caller** — Delivers: the caller's delivery from every write
   that makes a call `input-required` or terminal: the agent's reports, the
   responsible task failing or being archived, the stop check giving up, and
   a user's cancel; `EventTypeStatus`. Takes: `statusEvent` and the message a
   report becomes from `noticeCaller` in `a2aservice/notice.go`, and the call
   sites in `update.go`, `hook.go` and `task.go`, enqueuing with `DeliverTx`
   where the prototype's `save` set `notify_caller`. Depends on: (1), (5). Verifiable by: the rest of
   `TestA2ACall` (a question, an answer, a result), `TestA2ACall_CalleeEnds`,
   the user's cancel in `TestA2ACall_Cancel`, and `TestA2ACall_Mutual`
   adapted to one entry per report, with `-race`.
7. **Canceling and the caller's archive** — Delivers: `a2aservice.CancelCall`,
   the `CancelA2ACall` RPC, and the hook canceling the open a2atasks an
   archived task started, each with its `cancel` event delivered as in
   (1). Takes: `CancelCall` in `a2aservice/call.go`, the archive case in
   `hook.go`, and `ListOpenA2ATasksAndCallsForUpdate`. Depends on: (6). Verifiable by: the
   caller's cancel in `TestA2ACall_Cancel`, `TestA2ACall_CallerArchived` and
   `TestA2ACall_MutualArchive`.
8. **Tools** — Delivers: `list_a2a_agents`, `send_a2a_message` and
   `cancel_a2a_task` on every task's MCP server, with their descriptions.
   This is the slice that makes the feature usable, by an agent whose list
   was set with `put_agent`. Takes: `agentmcp/xmcp.go` and its tests, and
   `e2e/scenario/a2acall_test.go`. Depends on: (7). Verifiable by: the
   `agentmcp` tests; the scenario test, where an idle caller gets a second
   run with the result in its prompt; a chain of three real agents on the dev
   stack.
9. **Web UI: agent editor and A2A pages** — Delivers: "Agents it can call" in
   the agent editor, "Sent by" on the a2atask page, and the "From" column on
   the A2A tasks list. Takes: `agent-form.tsx`, `lib/agents.ts`,
   `routes/a2a.tasks.$id.tsx`, `routes/a2a.tasks.index.tsx`. Depends on: (5).
   Verifiable by: `pnpm lint` and `pnpm test`; saving a list in the browser,
   and an agent that lists a deleted agent saving without it.
10. **Web UI: task page** — Delivers: the conversation on both timelines (the
    other side's name and link, the state badge, the one-line `status`
    event) and the single "A2A" sidebar section with `child` and `parent`
    cards. Takes: `task-timeline.tsx`, `lib/timeline.ts`,
    `task-a2a-tasks.tsx`, `lib/a2a.ts` and their tests. Depends on: (6).
    Verifiable by: `pnpm lint` and `pnpm test`; a call between two tasks on
    the dev stack, read from both task pages.
11. **Docs** — Delivers: one `docs:` PR once the rest is on `master`:
    `concepts/agents` (the call list), `using/agent-tools` (the three tools,
    and `update_a2a_task` being every task's), `integrations/a2a` (the
    setting meaning outside clients only), `using/web-ui`, and `reference/api`
    through the proto comments. Depends on: (1)–(10). Verifiable by:
    `cd docs && pnpm build`.

## Trade-offs

**One record for both kinds of client.** A call is an a2atask with a caller.
Everything the A2A server does for the working agent's side applies
unchanged, the A2A pages show calls with no extra work, and the caller's side
is three entry points on `a2aservice`.

- *A separate `a2a_calls` table for the caller's view* was rejected: two
  records of one unit of work, to be kept in step.
- *The event router with link kinds between tasks*, the
  [rejected proposal](/proposals/rejected/agent-to-agent-task-events/), was
  rejected: tasks have no URLs, and it brings back the trigger, link kind and
  claim setup on both agents that the A2A server had just removed.
- *The runner as a standard A2A client of gritz's own endpoint*, the direction
  the [A2A server proposal](/proposals/draft/a2a-external-events/#follow-up)
  sketched, was rejected for gritz agents. The called agent would have to be
  published (requirement 2), the sandbox would need a credential for the
  endpoint, the caller would poll instead of being woken, and neither timeline
  would know about the other. It remains the likely shape for third-party
  agents.

**The other task is told by a job.** See
[Transactions and lock order](#transactions-and-lock-order) for why not in
the same transaction.

- *Locking both task rows in ID order* was rejected: the hook already holds
  its task's row when it learns who the caller is, so it can't order them
  without `taskservice` knowing about callers.
- *Delivering after commit, in process* was rejected: a crash between the
  commit and the delivery loses a wake-up, and the caller waits forever.
- *A poller over a flag column* works, but River already gives a
  transactional enqueue, retries and completion.

**The payload travels in the job.** The prototype made the a2atask the outbox:
the job carried its ID and delivered whatever state it was in when the job
ran, if `notify_caller` was still set. That made delivery idempotent and
order-proof for caller notices: of two jobs, the first delivered the latest
state and the second found nothing owed, and a job River ran twice wrote
once. It cost three columns, three model methods, a job that only A2A could
use, and a caller that could miss a question. Carrying the payload gives one mechanism
any service can use and a caller that sees everything said to it. The price
is the two gaps listed under
[Delivering to another task](#delivering-to-another-task): order between
deliveries very close together, and a rescued job applying twice. Event
routing already lives with the second.

- *One worker on the deliveries queue, for order* was rejected: it orders
  nothing across server replicas, and River doesn't promise order within a
  queue either.
- *A unique key per delivery, against the double apply* was not pursued: the
  rescued run's writes and its completion commit together, so a key on the job
  doesn't stop them. Stopping it needs a key on the event row, which routing
  would want too. It is a separate change.

**Check the list when work starts, not on every message.** An operator who
empties a list to stop an agent may expect everything to stop. Checking on
every message would strand questions already asked and leave open work to be
canceled by hand, and requirement 7 asks for the opposite. Canceling is the
way to stop work under way.

**No limit on depth or volume.** A limit needs a number, a place to count
(per chain, per caller, per org), and an answer to what a refused call tells
the agent. None of it is needed to make the feature safe by default: lists
are empty until someone fills them, and every call is a visible task. An
agent listing itself makes a runaway easier and fanning out simpler, and is
allowed for the second reason.

**No agent descriptions.** `list_a2a_agents` returns IDs and names, which is
little for a model to choose by. A description field on the agent is a
feature of its own (the agent card would use it too), and a prompt section
listing callable agents would spend context in every task of a calling agent
whether or not it delegates. The operator's agent prompt says whom to call
for what.

**Every task gets the tools.** See
[Tools and the task token](#tools-and-the-task-token).

**A conversation, not events.** The prototype first wrote an external event
for every notice. It hid what the caller had sent, and showed the other
agent's words as a system event. Messages on both timelines, with an event
only for an end nobody wrote words for, read as what happened.

**Not waking the responsible task on a cancel.** Unchanged from outside
clients: canceled work keeps running until its run ends or it reports.
Interrupting a run is a bigger change than this feature.
