---
title: "Experimental A2A server"
description: "An A2A client has no way to hand work to gritz and poll it to completion, and an A2A task's lifecycle matches neither a gritz task's nor a run's."
---

Issue: https://github.com/gritzapp/gritz/issues/2259

## Problem

An [A2A](https://a2a-protocol.org) client should be able to hand work to gritz
and poll it until it's done. A2A's "task" doesn't line up with a gritz task. A
gritz task is long-lived: it takes many messages and events, and it passes
through `COMPLETED` each time a run's sandbox exits, until an event wakes it
again. An A2A task is one unit of work. It ends once, and after that it can't
change.

Take an A2A task to fix some code. The agent opens a PR, works through review
comments over several runs, and declares the A2A task complete only when the PR
is merged. Neither the gritz task's status nor a run can tell us the A2A task's
state. It needs its own state, and the agent moves it.

That leaves one gap. An agent that opens the PR, ends its run and waits for the
merge looks, from outside, exactly like an agent that stopped because it forgot
to finish or report. Both leave the A2A task open with no run. The agent needs
a way to say "I know I'm not done", and the server needs to catch the agent
that stops without saying anything.

This is an experiment. An a2atask is an entity of its own, owned by the new
`a2aservice`, and the event router has no part in it. A setting on the agent
publishes it, and `a2aservice` picks the gritz task for each message from the
a2atasks the agent already has, then creates, messages or wakes it through
`taskservice`. Outside the new `a2aservice` and `a2aserver` packages the
additions are the agent setting, one actor kind, one RPC, one agent tool, the
capability the setting grants, and one hook in the task service, called when a
run completes and when a task fails or is archived.

This proposal is the server half only. gritz acting as an A2A client is a
separate, later proposal (see [Follow-up](#follow-up)).

## Design

### Model

| A2A | gritz |
| --- | --- |
| agent | a gritz [agent](/concepts/agents/) with its `a2a` setting on, addressed by ID in the endpoint path |
| context (`contextId`) | the gritz task of the agent's latest a2atask in the context whose gritz task isn't archived |
| task (`id`) | an **a2atask**: a row in `a2a_tasks`, owned by `a2aservice` |
| user message | a `message` event on the gritz task, from an actor of kind `a2a` |
| `CancelTask` | an external event, source `a2a`, type `cancel`, written to the gritz task |
| `status.message` | the message the agent passed with its last state change |

- "Task" keeps its gritz meaning, and "agent" means the gritz agent. The new
  entity is `A2ATask` / `a2a_task` in code, and "a2atask" in prose.
- An a2atask belongs to one context, one gritz agent and one gritz task, and
  spans any number of runs. A context can have several open at once.
- The gritz task model doesn't change. A client's message is a `message`
  event like a user's, with the a2atask's ID and context in its details. The
  cancel, the [stop check](#stop-check)'s reminders and the server's failures
  are external events written straight to the gritz task. No trigger, link
  kind or link is involved.
- Each a2atask has one **responsible** gritz task: the one its first message
  reached, which the server holds to account for it when a run stops (see
  [Responsible task](#responsible-task)).

### States

An a2atask's states are A2A's `TaskState` names, and gritz uses six of them:

| State | Terminal | Entered by |
| --- | --- | --- |
| `working` | no | creation; a client message to an `input-required` a2atask; the agent declaring a [wait](#waiting) |
| `input-required` | no | the agent |
| `completed` | yes | the agent |
| `rejected` | yes | the agent |
| `failed` | yes | the agent; the [stop check](#stop-check) giving up; the responsible gritz task failing or being archived |
| `canceled` | yes | the client's `CancelTask` |

`canceled` only ever means the client called `CancelTask`. An a2atask is created
in `working`: sandbox starts and exits don't move it, so `submitted` would be a
state nothing ever leaves. `auth-required` is never used. On the wire the states
are A2A 1.0's `TASK_STATE_*` values.

Once an a2atask is terminal, nothing moves it again.

### Waiting

The states describe the work. Waiting describes a run: the agent knows the
a2atask isn't done and is stopping on purpose this time, with a reason such as
"PR #42 is open, waiting for it to merge". So it isn't a state. It is a mark on
a `working` a2atask that says which run declared it:

- The agent calls `update_a2a_task` with `waiting` and a reason. The server
  leaves the a2atask in `working`, stores the reason as its status message,
  and sets `a2a_tasks.waiting_run` to the calling task's version, which is
  its run number
  ([task run versions](/proposals/implemented/task-run-versions/)).
- **A wait counts for the run that declared it and no other.** The
  [stop check](#stop-check) passes over a `working` a2atask whose
  `waiting_run` is the version of the run that just completed. In any later
  run the number no longer matches, so the agent has to declare the wait
  again before it stops. Otherwise an agent woken by the merge that then
  forgets to report would pass the check on a declaration it made a run ago.
  Nothing is reset when a run starts: an old declaration stops counting by
  itself.
- The server takes the declaration at face value. It doesn't check that
  anything exists to wake the task.
- A client sees `TASK_STATE_WORKING` with the reason as the status message.
  The reason stays until something replaces or clears it, so a client can
  still read it during a later run in which the agent hasn't reported yet.
- Every other write to the a2atask clears `waiting_run`: the agent setting a
  state, and a client message.

A user's restart of a running task moves its version on before the old run has
stopped. A wait that run declares in its last moments is stamped with the new
run's number and counts for it. That is one run that may stop without
repeating a wait a moment old.

### Endpoint and agent card

```
GET  /a2a/{org_id}/{agent_id}/.well-known/agent-card.json   public
POST /a2a/{org_id}/{agent_id}                               JSON-RPC 2.0, Bearer
```

`{agent_id}` is the ID of a live agent of the org. An agent is published over
A2A when its `a2a` setting is on; the setting is the operator's opt-in. For any
other ID (unknown, deleted, in another org, or an agent with the setting off)
both routes return HTTP 404. The path takes the ID, not the name:
agent names are free text and not unique within an org.

The org is in the path because the card is fetched before the client has a
token. A client is given the card's URL: A2A's default location is
`/.well-known/agent-card.json` at the domain root, which can't name one agent
among many. The JSON-RPC route is wrapped in `RequireResourceAuth`, like
`/mcp`, so an unauthenticated request gets the 401 challenge that starts the
OAuth flow the server already runs for MCP clients. Both an org API key and an
OAuth token are bound to one org, and a path `org_id` other than the caller's
returns 404.

The card is static apart from the URLs and the agent's name:

```json
{
  "name": "<agent name>",
  "description": "A gritz agent. Each message is delivered to a coding agent running in a sandbox; poll GetTask for the outcome.",
  "version": "<gritz version>",
  "supportedInterfaces": [
    {"url": "https://gritz.dev/a2a/12/<agent_id>", "protocolBinding": "JSONRPC", "protocolVersion": "1.0"}
  ],
  "capabilities": {"streaming": false, "pushNotifications": false},
  "defaultInputModes": ["text/plain"],
  "defaultOutputModes": ["text/plain"],
  "skills": [{"id": "task", "name": "<agent name>", "description": "Hand a unit of work to a gritz agent.", "tags": ["gritz"]}],
  "securitySchemes": {
    "apiKey": {"httpAuthSecurityScheme": {"scheme": "Bearer", "description": "A gritz org API key."}},
    "oauth": {"oauth2SecurityScheme": {"oauth2MetadataUrl": "https://gritz.dev/.well-known/oauth-authorization-server", "flows": {"authorizationCode": {
      "authorizationUrl": "https://gritz.dev/oauth/authorize",
      "tokenUrl": "https://gritz.dev/oauth/token",
      "scopes": {},
      "pkceRequired": true
    }}}}
  },
  "securityRequirements": [{"schemes": {"apiKey": {}}}, {"schemes": {"oauth": {}}}]
}
```

The `oauth` scheme and its requirement are present only when the server has
OAuth configured, which is also when it serves the OAuth routes.

### Agent setting

`model.Agent` gains `A2A bool`: the `agents.a2a` column, off by default, and
`Agent.a2a` in the proto. It is edited like any other field of the agent:
`put_agent` takes and returns it, and the web UI's agent editor carries it
through a save, since saving replaces the whole agent. With it on, the
endpoint serves the agent and every task of the agent gets `update_a2a_task`
(see [Agent side](#agent-side)).

Nothing else is set up. The agent's `prompt` is the first message of the gritz
tasks A2A creates, as it is for those its triggers and schedules create, and
is where an operator tells the coding agent it is serving an A2A client. The
agent's triggers, link kinds and schedules work as before and don't interact
with A2A: `a2aservice` sends a message only to a gritz task an a2atask names,
and the router never sees it.

Nothing is registered on `eventrouter.DefaultSchemaRegistry`. There is no A2A
link type or event type, so no trigger or link kind can select A2A traffic.
The `cancel`, `unreported` and `failed` external events are written straight
to the task that has to see them.

**Existing agents** are converted by the migration that adds the column. An
agent with an `a2a:message` trigger gets the setting on. Every agent loses its
triggers of source `a2a`, its link kinds of type `a2a.context`, and the `link`
of any trigger that names one of those kinds. The links of type `a2a.context`
are deleted from `task_links`: the type is no longer registered, and looking
up an unregistered link type panics.

### Requests

The endpoint handles `SendMessage`, `GetTask` and `CancelTask`. The other A2A
methods return `-32004` (UnsupportedOperationError), or `-32003`
(PushNotificationNotSupportedError) for the push notification config methods,
and an unknown method returns `-32601`. A2A carries its version in the
`A2A-Version` HTTP header and treats a request without one as 0.3, so a request
whose header isn't `1.0` returns `-32009` (VersionNotSupportedError). Each A2A
error carries a `google.rpc.ErrorInfo` in `error.data` with the spec's reason
(`TASK_NOT_FOUND`, …) and the domain `a2a-protocol.org`. `SendMessage` and
`CancelTask` need `event.create`, as `/webhook/custom` does; `GetTask` needs
`event.read`.

The message's `text` parts are joined with blank lines. A message with a `raw`,
`url` or `data` part returns `-32005` (ContentTypeNotSupportedError).
`message.metadata`, `referenceTaskIds`, `configuration`, `tenant` and
`historyLength` are ignored: `SendMessage` always returns at once, and
`history` is always empty (see [Trade-offs](#trade-offs)).

A client's message is written to its gritz task as a `message`, like a
user's:

| Field | Value |
| --- | --- |
| `Actor` | kind `a2a`, labelled "A2A client" |
| `Text` | the message text |
| `Details` | `a2a_task_id`, `context_id` |

The agent's prompt renders a message's details as the JSON block it already
prints for an external event's, so the agent reads the a2atask's ID next to
the text. A gritz task A2A creates starts with the agent's `prompt`, if it has
one, then the client's message. The task's creation and the prompt are the
router's, as on the tasks triggers create, since the prompt is the operator's
instructions; only the client's message is written with the `a2a` actor.

**Routing is `a2aservice`'s own.** Each request runs in one
`taskservice.InTx`, which writes the a2atask's row and the gritz task's change
together, or nothing. An error rolls everything back and is returned as
`-32603`; the client retries, as it would any failed request.

- **`SendMessage`, no `taskId`:** a new a2atask. If the message has no
  `contextId`, `a2aservice` generates a UUID. A client-supplied `contextId` is
  accepted if it matches `^[A-Za-z0-9._-]{1,128}$` and returns `-32602`
  (invalid params) otherwise. Under the agent and context's advisory lock (see
  [Transactions and lock order](#transactions-and-lock-order)):
  - The context's gritz task is the task of the agent's latest a2atask in the
    context whose gritz task isn't archived. It gets the message, and a start
    (`Tx.Update` with `Start`), which wakes it or queues a run behind the
    current one.
  - Otherwise `a2aservice` creates a gritz task of the agent (`Tx.Create`),
    with the agent's prompt and the message.

  The a2atask is inserted in `working`, with that gritz task as its
  responsible task. The result is `{"task": <Task>}`, A2A's
  `SendMessageResponse`.
- **`SendMessage`, `taskId`:** a message to an existing a2atask. An unknown ID
  returns `-32001` (TaskNotFoundError), a terminal a2atask returns `-32004`
  (UnsupportedOperationError), and a `contextId` other than the a2atask's
  returns `-32602`. The message goes to the a2atask's gritz task, with a
  start. An `input-required` a2atask moves back to `working`, and for any
  a2atask the status message, the wait mark and the stop-check count are
  cleared. The agent's question or reason has been answered by a message it
  hasn't yet read. Its gritz task is never archived while it is open (see
  [Failure and archiving](#failure-and-archiving)), so the message always has
  somewhere to go.
- **`GetTask`:** returns the a2atask. It is a plain read.
- **`CancelTask`:** moves the a2atask to `canceled` and writes a `cancel`
  external event to its gritz task, without waking it. The gritz task and its
  current run carry on, and the agent reads the event when its next run
  starts, whatever causes that. A run in progress carries on unaware, and its
  `update_a2a_task` on the cancelled a2atask returns the tool error. A
  terminal a2atask returns `-32002` (TaskNotCancelableError).

A message to an agent with A2A on always reaches a gritz task, so no a2atask
fails for want of one.

An a2atask in another org or of another agent than the path's returns `-32001`.

`GetTask` and `CancelTask` return the `Task` itself:

```json
{
  "id": "<a2atask uuid>",
  "contextId": "<contextId>",
  "status": {
    "state": "TASK_STATE_INPUT_REQUIRED",
    "message": {"messageId": "<status_message_id>", "role": "ROLE_AGENT", "parts": [{"text": "<status_message>"}]},
    "timestamp": "<updated_at>"
  }
}
```

`status.message` is left out while the a2atask has none.

### Agent side

The agent's `a2a` setting gates both additions, for every task of the agent,
through a capability, `a2a`, as `github_token` gates `get_github_token`. Only
the setting grants it:

- `agentauth.CapabilityA2A = "a2a"`. `ValidCapability` refuses it, so a
  workspace can't declare it in its `capabilities:`, and a caller of
  `GetRunSpecInputs` or `CreateTaskToken` can't request it.
- When the task's agent has the setting on, `CreateTaskToken`, which
  `GetRunSpecInputs` calls, adds `a2a` to the requested capabilities before
  it mints the task token.
  `agentauth.Scopes` adds `a2a_task.update` with it, constrained to the
  task's ID and `task.archived:"false"` like the task scopes.
- `CreateTaskTokenResponse.capabilities` returns the capabilities the token
  was minted with, and `GetRunSpecInputsResponse.capabilities` copies them. The runner passes them to the injected `gritz` MCP server
  with its `--capability` flags, in place of the workspace's, and `agentmcp`
  registers `update_a2a_task` only when they include `a2a`.

The MCP server's arguments and token are written once per sandbox, so a task
keeps what the setting was when its sandbox was created. That is enough: A2A
messages only reach gritz tasks that A2A created, which had the setting on.

The tool:

```
update_a2a_task(a2a_task_id: string, state: "completed" | "failed" | "rejected" | "input-required" | "waiting", message: string)
```

`message` is required. It becomes the A2A `status.message`, the only way a
result, a reason for failing, a question or a reason for waiting reaches the
client. There is no separate tool for waiting. A terminal a2atask, including
one the client cancelled, returns a tool error naming its state. `waiting`
is not a state of the a2atask (see [Waiting](#waiting)); it is in the tool's
`state` list because, to the agent, it is one more thing to say about an
a2atask before stopping.

The tool's description is where the agent learns what each state is for:

> Report the state of an A2A task (a2atask) you are serving. The ID is the
> `a2a_task_id` in the details of the A2A client's message. `message` is shown to the
> client and is required. Before you stop, report one of these for every
> a2atask you are serving:
>
> - `completed`: the work is done. The message is the result.
> - `failed`: you tried and could not finish. This is a normal, honest outcome,
>   and far better than claiming success or stopping silently. Say what you
>   tried and what stopped you.
> - `rejected`: you won't do this work. Say why.
> - `input-required`: you need something from the client. The message is your
>   question; the client's answer arrives as a new message from the A2A
>   client.
> - `waiting`: you are not done, and you are stopping until something else
>   happens, such as a PR merging. Say what you are waiting for. This counts
>   for the current run only: every time you run, declare it again before you
>   stop.

The agent learns about a2atasks only from what its task receives: the
client's messages, with their details, and the `cancel` and `unreported`
events, which render like any external event, with the details as the JSON
block `agentprompt` already prints. The agent's `prompt` is where an operator
tells the coding agent it is serving an A2A client. The prompt's standing
instruction to respond where the most recent event came from names
`update_a2a_task` for a message from an A2A client, so it still makes sense
for a task whose only input is one.

The tool calls the new RPC through the task's `gritzclient`, like
`create_link`. `apiserver` implements it by checking the scope and handing off
to `a2aservice`:

```proto
service GritzService {
  // ...

  // UpdateA2ATask moves an A2A task to a state the agent sets, or marks it
  // as waiting. The calling task must be the A2A task's responsible task.
  // Called by the `update_a2a_task` tool, with the token of a task whose
  // agent has A2A on.
  rpc UpdateA2ATask(UpdateA2ATaskRequest) returns (UpdateA2ATaskResponse);
}

// A2ATaskState is what an agent can report about an A2A task.
enum A2ATaskState {
  A2A_TASK_STATE_UNSPECIFIED = 0;
  A2A_TASK_STATE_COMPLETED = 1;
  A2A_TASK_STATE_FAILED = 2;
  A2A_TASK_STATE_INPUT_REQUIRED = 3;
  A2A_TASK_STATE_REJECTED = 4;
  // Not a state of the A2A task: it stays working, marked as waiting for the
  // calling task's current run, with the message as the reason.
  A2A_TASK_STATE_WAITING = 5;
}

message UpdateA2ATaskRequest {
  int64 task_id = 1;         // The calling task.
  string a2a_task_id = 2;    // The A2A task's ID, from the details of the A2A client's message.
  A2ATaskState state = 3;
  string message = 4;        // Shown to the A2A client as the status message. Required.
}

message UpdateA2ATaskResponse {}
```

Errors: `PermissionDenied` without `a2a_task.update` on `task_id`, which
includes an archived task's own token, since the scope constrains
`task.archived:"false"`; `NotFound` for an a2atask outside the caller's org,
or one `task_id` isn't responsible for; `FailedPrecondition` for a terminal
a2atask, which every a2atask of a failed or archived task is (see
[Failure and archiving](#failure-and-archiving)); `InvalidArgument` for an
unspecified state or an empty message.

The call locks the calling task's row, then the a2atask's, and reads the
task's version under its lock for `waiting_run`. Every accepted call resets
the a2atask's stop-check count.

### Responsible task

`a2a_tasks.task_id` names the one gritz task the server holds to account for
an a2atask. The stop check finds a task's a2atasks by this column, and so
does the failure of a task's a2atasks when it fails or is archived.

It is set once, when the a2atask is created, to the gritz task its first
message reached, and never changes. Every a2atask has one. Later messages and
the cancel go to it, and only it can update the a2atask. No other gritz task
can join a context or take an a2atask over.

The same column is what routes a new a2atask: the context's gritz task is the
responsible task of the agent's latest a2atask in the context whose gritz
task isn't archived. A context therefore keeps one gritz task until that task
is archived, and the next a2atask in it creates a fresh one, which later
a2atasks in the context then follow.

The task an open a2atask names is never archived: archiving, under the task's
row lock, fails the a2atasks it has.

### Task hook

Two things about a gritz task matter to its a2atasks: a run ending with nothing
said, and the task reaching a state nothing will run it from. Both happen
inside `taskservice` transactions, so `taskservice` gains one interface,
`Hook`, with one method, `TaskChanged(prev, task)`, and `Service.AddHook` to
register implementations of it. `taskservice` calls every registered hook, in
the order they were added, for every change it makes to an existing task, in
the transaction that makes it, after the task is changed and before its row is
written. The first error stops the rest and fails the change.

What a change means is named on `model.Task`, beside `CommandEvent(prev)`, so a
hook interprets no status itself:

| Method | True when |
| --- | --- |
| `task.JustCompleted(prev)` | the task became `Completed`: a runner's report that its run exited on its own, with no command queued |
| `task.JustFailed(prev)` | the task became `Failed`: a runner's `failed` report |
| `task.JustArchived(prev)` | the task became archived: `Tx.Archive` or `Tx.AutoArchive` |

Each is true only when `prev` wasn't already in that state.

A hook may return external events (`model.ExternalPayload`) only for a change
where `task.JustCompleted(prev)` is true; events for any other change panic.
`taskservice` writes the events of every hook to the task, in hook order, each
with `wake` set, and with any, the task restarts once.

`a2aservice.Service` implements the hook, and `a2aservice.Module` registers
the service with `AddHook`. Its `TaskChanged`:

- when the task **just completed** runs the [stop check](#stop-check): it
  returns the events to restart the task with, or none;
- when the task **just failed** or was **just archived** fails the task's
  open a2atasks, with a status message saying which (see
  [Failure and archiving](#failure-and-archiving));
- on any other change returns at once, without a query.

A run starting needs nothing: a wait is tied to the run that declared it, so
there is nothing to reset.

Nothing in the driver, the runner or the wire between them changes: the hook
reacts to the `stopped` and `failed` reports they already send, and to the
archive the server already performs. A change that changes nothing isn't
passed to the hooks: a report the task's state rejects (a stale version, a
duplicate), or an `AutoArchive` that finds the task already archived or at
another version.

**Debug shells are runs like any other.** `OpenShell` starts a finished task
with a `ShellSession`, the run gets the next version, and its exit is a
`stopped` report. The server can't tell it from an agent's exit: the session
is cleared when the shell's connection closes, which is before the runner
reports the run stopped. So the stop check makes no exception, and closing a debug
shell runs the stop check. A wait declared by the task's last agent run
carries that run's number, not the shell run's, so it no longer counts. The
effect is that closing a debug shell on a task with `working` a2atasks,
waiting or not, restarts the agent once: it gets an `unreported` event for
each, declares its waits again, and stops. That includes a cancelled task, whose a2atasks are
still open. A shell run that fails leaves the task `Failed`, and its
a2atasks fail like on any other failure.

### Stop check

When a run of a gritz task completes and an a2atask it is responsible for is
still `working` with no wait declared in that run, the agent stopped without
saying anything about it.
The server starts the task again with an event about each of those a2atasks.

When the task just completed, `TaskChanged` locks the open a2atasks the task is responsible for and looks at
the **unreported** ones: those in `working` whose `waiting_run` isn't the
task's version, which at this point is still the number of the run that
completed.

1. With none, it returns nothing, and the task completes as it does today. A
   task with no a2atasks, or whose a2atasks are all `input-required`, waiting
   as of this run, or terminal, is unaffected.
2. An a2atask whose `stop_checks` is already 2 moves to `failed` with the
   status message `agent stopped without finishing`.
3. Every other one has its `stop_checks` incremented. If there are any, the
   hook returns the restart events below.

When the hooks return events, `ApplyRunnerEvent` writes each as an external
event with `wake` set, and calls `Task.Start`. The task
goes `Running` → `Completed` → `Pending` at the next version inside one fold,
which is what the stream already shows when a start was queued behind the run:
the `sandbox_exited` lifecycle event records `RUNNING` → `PENDING`, the command
event carries the new version, and no "completed" notification is published.

**The restart events** are one external event per a2atask. Each has source
`a2a`, type `unreported`, and `a2a_task_id` and `context_id` in its details,
as the client's messages and the `cancel` event do:

| For | `Description` | `Data` |
| --- | --- | --- |
| an a2atask the check counted | `Your run ended without reporting on this A2A task (reminder 1 of 2)`, with its own `stop_checks` | call `update_a2a_task` for it before stopping again; it is marked failed if left unreported after the last reminder |
| an a2atask waiting as of the completed run | its wait lapsed because the task was restarted | report on it again before stopping, and what it was waiting for |

There is an event for every a2atask the run will have to report: those that
caused the check, and the ones this run declared a wait for, whose declaration
won't count for the restarted run. Leaving those out would have the restarted
run pass over them and be restarted once more. The waiting ones get an event
only when the task restarts. Each counted a2atask carries its own reminder,
since the count is kept per a2atask. The states aren't explained again: the
tool's description has them.

The events are written straight to the task: it is the one that has to
report. They render like the `cancel` event the agent already reads, with the
a2atask's ID in the details block.

The stop check is the only time the server lists a task's open a2atasks. A run
that starts for any other reason isn't told that its waits have lapsed: the
agent knows from its session and the tool's description,
and the stop check is the backstop.

**The count.** `a2a_tasks.stop_checks` is the number of runs in a row that
completed with the a2atask still in `working`. It is per a2atask, not per
task: one that arrives while another is being chased starts at zero. It is
reset by the agent's `update_a2a_task` on it and by a client message to it,
and by nothing else. Reporting on it is the only way to reset it without the
client's help, and an a2atask reported in a run causes no restart at that
run's end, so each
a2atask causes at most two restarts between two things actually happening to
it, and the task can't loop. On the third completed run, the client gets its
answer: `failed`. The limit of two is a constant in `a2aservice`.

**What doesn't trigger it:**

- **A start already queued.** A `stopped` report on a task with a start
  command goes `Running` → `Pending`, not `Completed`. The task runs again as
  it does today, for whatever queued the start, and no run completed, so
  there is no check. That run's own exit is checked.
- **A user's cancel.** The run ends `Cancelled`. Someone stopped the task on
  purpose, and restarting it would undo that. The task neither just
  completed, failed nor was archived, so the hook does nothing:
  the a2atasks stay open and their counts don't change, so the task can be
  restarted and carry on.
- **A failed run.** The run ends `Failed`, the task just failed, and the hook
  fails the a2atasks instead.

### Failure and archiving

An open a2atask needs a gritz task that can still report on it. Two changes
take that away, and `TaskChanged` fails the task's open a2atasks (`working`,
waiting or not, and `input-required`) in the transaction that makes either:

- **The gritz task fails.** A runner's `failed` report moves it to `FAILED`,
  from any status that accepts one. The a2atasks get the status message
  `the gritz task working on this failed`. The outcome no longer depends on
  when a client polls: a task that fails and is restarted a second later has
  still failed its a2atasks, and the client sends the work again if it wants
  it done.
- **The gritz task is archived**, by a user (`Tx.Archive`) or the archiver
  (`Tx.AutoArchive`). Archiving revokes the task's token, so it could never
  report on them again, and the next a2atask in the context creates a new
  gritz task. The status message
  is `the gritz task working on this was archived`. The archiver doesn't skip
  a task with open a2atasks, and there is no new task status: an agent that
  declares waits needs an auto-archive delay longer than its waits, which
  the integration page says. Unarchiving the task doesn't reopen them.

Each failed a2atask also gets a `failed` external event on the gritz task,
with its state in the details, which doesn't wake it.

**Cancelling doesn't.** A `CANCELLED` gritz task keeps its a2atasks open, as
they were. Restarting it lets the agent carry on, and its next completed run is
checked. If nobody restarts it, archiving it closes them.

**Deleting has no handling, because nothing deletes a task.** No RPC or worker
deletes a task's row: `store.DeleteTask` has no caller outside tests, and the
only other way a row goes is with its org, whose `ON DELETE CASCADE` removes
the org's a2atasks in the same statement. So `a2a_tasks.task_id` is a plain
foreign key, and deleting a task that has a2atasks fails on it. A task delete
RPC, if one is added, has to settle the a2atasks first, and the constraint is
what says so.

`GetTask` is a plain read. A client that never polls and one that polls every
second see the same outcome.

### Transactions and lock order

Every transaction that touches a2atasks takes its locks in this order, and
stops where it needs no more:

1. the agent and context's advisory lock (`store.LockA2AContext`);
2. `tasks` rows;
3. `agents` rows (`Tx.Create`'s `LockLiveAgent`);
4. `a2a_tasks` rows, in ascending ID.

| Transaction | Locks |
| --- | --- |
| `SendMessage`, no `taskId` | 1, then the context's gritz task (2, `store.LockA2AContextTask`), or the agent (3) when it creates one; the new a2atask's row is inserted |
| `SendMessage` with a `taskId`, `CancelTask` | the a2atask's gritz task (2, in `Tx.Update` or `Tx.Attach`), then the a2atask's row (4) |
| `UpdateA2ATask` | the calling task's row (2), then the a2atask's row (4) |
| `ApplyRunnerEvent`, `Archive`, `AutoArchive` with the hook | the task's row (2), then its a2atasks (4) |
| `GetTask` | none |

**Two first messages in one context** must end on one gritz task. Both take
the agent and context's advisory lock, a transaction-scoped
`pg_advisory_xact_lock` on a hash of the agent ID and context ID, as the event
router locks an event's resource. The second waits until the first commits,
then finds the first's a2atask and goes to its gritz task. Without the lock
both would find no a2atask in the context and each create a gritz task. The
lock is per agent: the same context ID at two agents names two contexts.

**A new a2atask racing an archive.** `LockA2AContextTask` picks the context's
gritz task with `FOR UPDATE OF tasks`. If an archive holds the row, the lookup
waits, and Postgres re-checks `NOT archived` on the row it then reads: an
archived task is skipped, and the message creates a new task instead of
going to one that can no longer report.

**A message or cancel to an existing a2atask** first reads the a2atask without
a lock, for its gritz task and context, then locks the task's row through
`Tx.Update` or `Tx.Attach`, then locks the a2atask's row and checks it again.
If it turned terminal in between, because the client cancelled it, its task
reported or failed, or its task was archived, the request fails with its
usual error and the message rolls back with it. Since archiving and failing
take the task's row first and then fail its a2atasks, the re-check sees their
result.

`UpdateA2ATask` locks the calling task before the a2atask, as everything does,
and reads the task's version for `waiting_run` under that lock.

The hook runs in the transaction that changes the task, so the restart, the
counts and the failures commit with the task's status or not at all.

### Schema

```sql
ALTER TABLE agents ADD COLUMN a2a boolean NOT NULL DEFAULT false;

-- A2A tasks. See proposals/draft/a2a-external-events.md.
CREATE TABLE a2a_tasks (
    id                uuid PRIMARY KEY,
    org_id            bigint NOT NULL REFERENCES orgs(id) ON DELETE CASCADE,
    agent_id          bigint NOT NULL REFERENCES agents(id), -- the {agent_id} path segment
    context_id        text NOT NULL,
    task_id           bigint NOT NULL REFERENCES tasks(id), -- the responsible gritz task
    state             text NOT NULL,           -- working, input-required, completed, ...
    status_message    text NOT NULL DEFAULT '',
    status_message_id uuid,                    -- the A2A messageId of status_message; NULL while it is empty
    waiting_run       bigint,                  -- the version of task_id whose run declared a wait; NULL for none
    stop_checks       smallint NOT NULL DEFAULT 0, -- runs in a row that completed with this unreported
    created_at        timestamptz NOT NULL DEFAULT now(),
    updated_at        timestamptz NOT NULL DEFAULT now()
);
-- Routing: the agent's latest a2atask in a context.
CREATE INDEX idx_a2a_tasks_agent_context ON a2a_tasks(agent_id, context_id, created_at DESC);
-- The stop check's lookup: a task's open a2atasks.
CREATE INDEX idx_a2a_tasks_open ON a2a_tasks(task_id)
    WHERE state IN ('working', 'input-required');
```

The migration that takes A2A out of the router adds `agents.a2a`, converts
existing agents (see [Agent setting](#agent-setting)), deletes the a2atasks
with no gritz task, which are all `failed` and can't be routed to, sets
`task_id` `NOT NULL`, and replaces the `(org_id, context_id)` index with the
routing one.

Agents are soft-deleted (`deleted_at`), so the foreign key to `agents` holds
for the a2atasks of a deleted agent, which the endpoint no longer serves. The
runner's SQLite state doesn't change.

### API

```go
package model // github.com/gritzapp/gritz/internal/model

type Agent struct {
	// ...

	// A2A publishes the agent over A2A: its card and endpoint are served, a
	// client's messages create and wake its tasks, and its tasks can report
	// on their A2A tasks.
	A2A bool // new
}

const ActorKindA2A = "a2a" // new, labelled "A2A client"

// A2AActor is the actor of an A2A client's messages.
var A2AActor = Actor{Kind: ActorKindA2A} // new

// A2ATaskState is an A2A task's state, named after A2A's TaskState.
type A2ATaskState string // new

const ( // new
	A2ATaskStateWorking       A2ATaskState = "working"
	A2ATaskStateInputRequired A2ATaskState = "input-required"
	A2ATaskStateCompleted     A2ATaskState = "completed"
	A2ATaskStateFailed        A2ATaskState = "failed"
	A2ATaskStateCanceled      A2ATaskState = "canceled"
	A2ATaskStateRejected      A2ATaskState = "rejected"
)

// IsTerminal reports whether no further change can move the state.
func (s A2ATaskState) IsTerminal() bool // new

// A2ATask is a unit of work an A2A client handed to an agent in a context.
type A2ATask struct { // new
	ID        uuid.UUID
	OrgID     int64
	AgentID   int64
	ContextID string
	// TaskID is the responsible gritz task, the one its first message
	// reached. It never changes.
	TaskID          int64
	State           A2ATaskState
	StatusMessage   string
	StatusMessageID uuid.UUID
	// WaitingRun is the version of the responsible task whose run declared a
	// wait; 0 for none.
	WaitingRun int64
	// StopChecks counts the runs in a row that completed with the a2atask
	// unreported.
	StopChecks int
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

// SetState moves the a2atask to state with a status message, as the agent or the server reporting an outcome, and clears its wait. It panics on a terminal a2atask.
func (t *A2ATask) SetState(state A2ATaskState, message string) // new

// Wait marks the a2atask as waiting for run, with reason as its status message, and moves it to working.
func (t *A2ATask) Wait(run int64, reason string) // new

// Resume applies a client's message: it moves the a2atask to working and clears its status message, wait and stop-check count.
func (t *A2ATask) Resume() // new

// Unreported reports whether a run at version run completed without the agent saying anything about the a2atask: it is working, with no wait declared in that run.
func (t *A2ATask) Unreported(run int64) bool // new

// JustCompleted reports whether the change from prev, the task before the change, made the task Completed.
func (t *Task) JustCompleted(prev *Task) bool // new

// JustFailed reports whether the change from prev made the task Failed.
func (t *Task) JustFailed(prev *Task) bool // new

// JustArchived reports whether the change from prev archived the task.
func (t *Task) JustArchived(prev *Task) bool // new
```

```go
package store // github.com/gritzapp/gritz/internal/store

// CreateA2ATask inserts t.
func (s *Store) CreateA2ATask(ctx context.Context, tx pgx.Tx, t *model.A2ATask) error // new

// GetA2ATask returns the org's a2atask by ID.
func (s *Store) GetA2ATask(ctx context.Context, tx pgx.Tx, id uuid.UUID, orgID int64) (*model.A2ATask, error) // new

// GetA2ATaskForUpdate returns the org's a2atask by ID, locking its row.
func (s *Store) GetA2ATaskForUpdate(ctx context.Context, tx pgx.Tx, id uuid.UUID, orgID int64) (*model.A2ATask, error) // new

// UpdateA2ATask writes t's state, status message, wait and stop-check count.
func (s *Store) UpdateA2ATask(ctx context.Context, tx pgx.Tx, t *model.A2ATask) error // new

// ListOpenA2ATasksForUpdate returns the non-terminal a2atasks taskID is responsible for, by ID, locking their rows.
func (s *Store) ListOpenA2ATasksForUpdate(ctx context.Context, tx pgx.Tx, taskID int64) ([]*model.A2ATask, error) // new

// LockA2AContext takes the lock of the agent's context, held until tx ends. Whoever holds it decides which gritz task handles the context.
func (s *Store) LockA2AContext(ctx context.Context, tx pgx.Tx, agentID int64, contextID string) error // new

// LockA2AContextTask returns the unarchived gritz task that handles the agent's context, the task of its newest a2atask, and locks its row. It returns pgx.ErrNoRows when there is none.
func (s *Store) LockA2AContextTask(ctx context.Context, tx pgx.Tx, agentID int64, contextID string) (int64, error) // new

// AgentA2A reports whether A2A is on for the org's agent, deleted or not.
func (s *Store) AgentA2A(ctx context.Context, tx pgx.Tx, orgID, id int64) (bool, error) // new
```

```go
package taskservice // github.com/gritzapp/gritz/internal/server/taskservice

// Hook is told of every change the Service makes to an existing task. Hooks are called in the order they were added; the first error stops the rest and fails the change.
type Hook interface { // new
	// TaskChanged is called after task changed from prev, in the change's transaction and before the row is written. It may return external events only when task.JustCompleted(prev): the task then gets the events of every hook as wakes, in hook order, and starts again once instead of completing. Events for any other change panic.
	TaskChanged(ctx context.Context, tx *Tx, prev, task *model.Task) ([]*model.ExternalPayload, error)
}

// AddHook adds h to the hooks told of task changes. It is for construction only and takes no lock: it must be called before the Service is used. A Service with no hooks calls nothing.
func (s *Service) AddHook(h Hook) // new

// ApplyRunnerEvent, like every Tx method that changes a task, additionally calls the hooks, and restarts the task with the events they return for a completed run. // changed
func (tx *Tx) ApplyRunnerEvent(ctx context.Context, a Actor, ref Ref, ev *model.RunnerEvent) error

type Message struct {
	// ...
	Details map[string]string // new: written to the message event's details
	Actor   *model.Actor      // new: when set, written in place of the creating actor; Create only
}
```

```go
package a2aservice // github.com/gritzapp/gritz/internal/server/a2aservice

// Source is the source of the external events the service writes to a gritz task about its a2atasks.
const Source = "a2a"

// The types of those events, each written to the a2atask's gritz task directly; none is registered.
const (
	EventTypeCancel     = "cancel"     // the client cancelled the a2atask
	EventTypeUnreported = "unreported" // a stop check's reminder, which restarts the task
	EventTypeFailed     = "failed"     // the server failed the a2atask
)

var (
	ErrNotFound         error // the agent, or the gritz task, has no such a2atask
	ErrTerminal         error // the a2atask is in a terminal state
	ErrInvalidContextID error // a context ID that isn't ^[A-Za-z0-9._-]{1,128}$
	ErrContextMismatch  error // a message whose context isn't its a2atask's
)

// Module provides the Service, and registers it as a hook with taskservice.Service.AddHook.
var Module fx.Option

// Params are the dependencies of a Service.
type Params struct {
	fx.In

	Store *store.Store
	Tasks *taskservice.Service
}

// Service makes every change to an a2atask, and owns the a2a_tasks table.
type Service struct{ ... }

// New returns a new Service.
func New(params Params) *Service

// Message is a client's message to an agent.
type Message struct {
	TaskID    uuid.UUID // the a2atask it continues; uuid.Nil for a new one
	ContextID string
	Text      string
}

// Get returns the agent's a2atask, read without a lock.
func (s *Service) Get(ctx context.Context, agent *model.Agent, id uuid.UUID) (*model.A2ATask, error)

// Send writes m to a new a2atask in its context, on the context's gritz task or a new one, or to the a2atask it names, which it resumes. Each wakes the gritz task.
func (s *Service) Send(ctx context.Context, agent *model.Agent, m Message) (*model.A2ATask, error)

// Cancel cancels the a2atask, read by Get, and writes a cancel event to its gritz task without waking it.
func (s *Service) Cancel(ctx context.Context, t *model.A2ATask) (*model.A2ATask, error)

// Update applies the agent's state change to an a2atask the task is responsible for.
func (s *Service) Update(ctx context.Context, orgID, taskID int64, id uuid.UUID, state model.A2ATaskState, message string) error

// Wait marks such an a2atask as waiting for the task's current run.
func (s *Service) Wait(ctx context.Context, orgID, taskID int64, id uuid.UUID, reason string) error

// TaskChanged is the taskservice.Hook. When the task just completed it fails the task's unreported a2atasks that are out of checks and, if any others were counted, returns an a2a:unreported event for each of them and each a2atask waiting as of the completed run; when it just failed or was just archived it fails the task's open a2atasks; on any other change it returns without a query.
func (s *Service) TaskChanged(ctx context.Context, tx *taskservice.Tx, prev, task *model.Task) ([]*model.ExternalPayload, error)
```

```go
package a2aserver // github.com/gritzapp/gritz/internal/server/a2aserver

// Route is the mux pattern of the JSON-RPC endpoint.
const Route = "POST /a2a/{org}/{agent}"

// CardRoute is the mux pattern of the agent card.
const CardRoute = "GET /a2a/{org}/{agent}/.well-known/agent-card.json"

// Module provides the Server.
var Module fx.Option

// Config is the Server's settings.
type Config struct {
	// BaseURL is the server's public URL, for the card.
	BaseURL string
	// OAuth is whether the card offers the OAuth scheme.
	OAuth bool
}

// Params are the dependencies of a Server.
type Params struct {
	fx.In

	Config Config
	Log    *slog.Logger `optional:"true"`
	Store  *store.Store
	A2A    *a2aservice.Service
}

// Server serves the A2A endpoint and the agent card.
type Server struct{ ... }

// New returns a new Server.
func New(params Params) *Server

// Handler serves the JSON-RPC endpoint. It must be mounted behind apiauth's RequireResourceAuth.
func (s *Server) Handler() http.Handler

// CardHandler serves the agent card.
func (s *Server) CardHandler() http.Handler
```

```go
package apiserver // github.com/gritzapp/gritz/internal/server/apiserver

type Options struct {
	// ...
	A2A *a2aservice.Service // new
}

// UpdateA2ATask checks a2a_task.update on the task and hands the change to Options.A2A.
func (s *Server) UpdateA2ATask(ctx context.Context, req *gritzv1.UpdateA2ATaskRequest) (*gritzv1.UpdateA2ATaskResponse, error) // new
```

```go
package server // github.com/gritzapp/gritz/internal/server

type Params struct {
	// ...
	A2A      *a2aserver.Server   // new
	A2ATasks *a2aservice.Service // new
}
```

```go
package agentauth // github.com/gritzapp/gritz/internal/auth/agentauth

// CapabilityA2A allows updating A2A tasks via the UpdateA2ATask RPC. Only the task's agent's A2A setting grants it: the server adds it when it mints the task's token.
const CapabilityA2A = "a2a" // new

// ValidCapability reports whether capability is a capability a workspace may declare and a caller may request for a task's token. CapabilityA2A isn't. // changed
func ValidCapability(capability string) bool
```

```go
package authscope // github.com/gritzapp/gritz/internal/auth/authscope

// OpA2ATaskUpdate is the right to move an A2A task as a task.
var OpA2ATaskUpdate = []string{"a2a_task", "update"} // new
```

```go
package agentmcp // github.com/gritzapp/gritz/internal/runner/agentmcp

// AddTools registers update_a2a_task when the token's capabilities, from the run spec, include a2a.
func (s *Server) AddTools(server *mcp.Server) // changed
```

**How it fits:** the work is split between two packages, as `agentservice`
and `taskservice` make every change to their entities and the transports call
them.

- **`a2aservice` makes every change to an a2atask** and owns `a2a_tasks`. It
  takes and returns `model` types and has its own errors, and doesn't import
  the A2A SDK or `net/http`. `Send` picks the gritz task and creates,
  messages or wakes it with `Tx.Create` and `Tx.Update`, and `Cancel` writes
  its event with `Tx.Attach`; each writes `a2a_tasks` through the store with
  `tx.SQL()`, in one `Tasks.InTx`, and checks an existing a2atask again under
  its row lock. `Update` and `Wait` lock the task and then the a2atask, check
  the task is responsible, and write the a2atask, in one transaction. It is
  also `taskservice`'s hook: `Module` registers it with `Tasks.AddHook`, and
  its `TaskChanged` reads and writes only `a2a_tasks` and the task's events,
  in the task's transaction. It uses neither the event router nor its
  schema registry.
- **`a2aserver` is the protocol only.** Both its handlers load the path agent
  with `store.GetAgent` and check its `A2A` setting. The
  JSON-RPC handler checks the path org against `apiauth.MustCaller` and the
  method's scope, then hands the request to its `a2asrv.RequestHandler`, which
  validates the A2A message, gets its text, calls the service, and maps its
  results and errors to A2A's. It opens no transaction.

`servercli.App` lists `a2aservice.Module` and `a2aserver.Module`, and supplies
the server's `Config`. `a2aservice.Module` provides the `Service` and, with an
`fx.Invoke`, registers it as a hook on the `taskservice.Service`, so
`taskservice` doesn't depend on `a2aservice` to be constructed. `server.New` takes
the `Server` as `Params.A2A` and the `Service` as `Params.A2ATasks`, hands the
`Service` to `apiserver.New` as `Options.A2A`, and `server.Handler` mounts
`CardHandler` publicly and `Handler` behind `RequireResourceAuth`. In the
sandbox, `update_a2a_task` calls `UpdateA2ATask` with the task token;
`apiserver` loads the task for its scope attributes, checks `OpA2ATaskUpdate`,
and calls `a2aservice.Update`, or `Wait` for `waiting`.
`SubmitRunnerEvents`, `ArchiveTask` and the archiver are unchanged: they call
`Tx.ApplyRunnerEvent`, `Tx.Archive` and `Tx.AutoArchive`, which, like every
`Tx` method that changes a task, call the hooks.

### Wire types

`a2aserver` uses the official Go SDK, `github.com/a2aproject/a2a-go/v2`, for the
protocol layer: the `a2a` package's types for the messages, tasks, agent card and
errors, and `a2asrv.NewJSONRPCHandler` for the JSON-RPC binding. It implements
`a2asrv.RequestHandler` itself, wrapped in `a2asrv.InterceptedHandler` for the
SDK's `A2A-Version` check and error sanitizer. It doesn't use `a2asrv.NewHandler`
or its `AgentExecutor`, task store and queues: `a2a_tasks` is the only record of
an a2atask, and each method calls `a2aservice`. The SDK is imported by
`a2aserver` and `internal/x/a2ax` only.

### Follow-up

gritz as an A2A client is a separate proposal. The direction is that the runner
acts as a standard A2A client and treats this endpoint like any other A2A
server, with the agents a task may call picked in the agent editor. Nothing
here is shaped for it: the endpoint authenticates with an org API key or OAuth
and speaks plain A2A 1.0, and a wait is never more than `working` with a
status message on the wire.

## Implementation Plan

1. **Schema and store.** Delivers: the `a2a_tasks` migration, `model.A2ATask`
   and its states, and the store methods. Depends on: nothing. Verifiable by:
   model tests for `SetState`, `Wait`, `Resume`, `SetTask` and `Unreported`; store tests against
   Postgres, including `ListOpenA2ATasksForUpdate` and the foreign key
   refusing to delete a task that has a2atasks.
2. **Event and link types.** Delivers: the `a2aserver` package with
   `RegisterSchemas` (the `a2a.context` link type and its canonical form, the
   two `Public` event types). Depends on: nothing. Verifiable by:
   `ValidateAgent` accepting the example agent and rejecting it without
   `public`; `CreateLink` accepting a context URN for an `a2a.context` kind
   and rejecting a malformed one; the types show in the agent editor.
3. **A2A endpoint.** Delivers: `a2aservice` with `Send`, `Get` and `Cancel`
   (inline routing and the responsible task), taking over `RegisterSchemas`
   from `a2aserver`; `a2aserver` with the card and `SendMessage`, `GetTask`
   and `CancelTask` over the service; both modules and the mounts in
   `server.Handler`. Depends on: (1), (2). Verifiable by:
   handler tests for each method and error code, and for the 404 on an agent
   without an `a2a:message` trigger; an e2e test where the agent's trigger
   creates a gritz task for a new context, a second message wakes the same
   task through the link, another agent's `a2a:message` trigger in the org
   creates nothing, and a message no task accepts returns a `failed` a2atask.
4. **Agent side.** Delivers: the `a2a` capability and scope, the
   `UpdateA2ATask` RPC with the four states and `waiting`, calling
   `a2aservice.Update` and `Wait`, and `update_a2a_task` with its
   description. Depends on: (3). Verifiable by:
   apiserver tests (no capability, neither responsible nor linked, terminal
   a2atask, an archived or failed caller, takeover by a second holder clearing
   the first's wait); agentmcp tests that the tool is registered only with
   the capability; an e2e test in which a fake agent completes an a2atask and
   `GetTask` returns `completed`, and one where a wait reads as
   `TASK_STATE_WORKING` with the reason and `waiting_run` is the task's
   version.
5. **Task hook.** Delivers: `taskservice.Hook` with `TaskChanged`, and
   `Service.AddHook`, the hooks called for every change to an existing task;
   `model.Task.JustCompleted`, `JustFailed` and `JustArchived`;
   `a2aservice.Service` registered as a hook by `a2aservice.Module`, with `TaskChanged`
   failing the open a2atasks of a task that just failed or was just archived,
   and returning nothing for one that just completed. Depends on: (4). Verifiable by:
   e2e tests where a failed gritz task and an archived one each leave their
   a2atasks `failed` with no poll in between, a cancelled one leaves them
   open, and an `UpdateA2ATask` racing an archive never leaves an open
   a2atask on the archived task. Events returned for a task that just completed
   restarting the task are first exercised by (6)'s tests.
6. **Stop check.** Delivers: the `JustCompleted` branch of `a2aservice.Service.TaskChanged`, with the count, the
   `a2a:unreported` restart events and the failure after two ignored restarts. Depends on: (5).
   Verifiable by: an e2e test with a fake agent that stops silently three
   times and ends with a `failed` a2atask and a `COMPLETED` gritz task; one
   that answers the first restart with `waiting` and is restarted again only
   after its next run stops without repeating it; one where closing a debug
   shell on a waiting task restarts the agent once; and unit tests that
   `input-required` a2atasks, a wait declared in the completed run, one from
   an earlier run, another task's a2atasks and a client message's reset
   behave as specified, and that a restart has an event for an unreported
   a2atask and one for a waiting one.
7. **Docs.** Delivers: an `integrations/a2a` page (endpoint, card, auth, the
   agent setup with the `a2a` claim, the states, waiting, the stop
   check, what failing, cancelling and archiving a task do to its a2atasks,
   auto-archive and waits, debug shells restarting a waiting agent, what's
   unsupported); the `a2a` capability in
   `operators/workspaces-yaml`; `update_a2a_task` in `using/agent-tools`; the
   two event types and the link type in `reference/event-types`. Depends on:
   (6). Verifiable by: `pnpm build`; pointing a real A2A client at the dev
   stack by following the page.
8. **Out of the event router**
   ([#2764](https://github.com/gritzapp/gritz/issues/2764)). Delivers: the
   agent's `a2a` setting and the migration converting existing agents;
   `a2aservice` routing through `a2a_tasks` under the agent and context's
   lock; client messages as `message` events from the `a2a` actor, with their
   details in the prompt; the `a2a` capability granted by the setting
   instead of the workspace; and the removal of the `a2a.context` link type,
   the context URN, the registered event types and the takeover. Steps 1–7 above describe what
   they delivered at the time; this section's design supersedes them where
   they differ. Depends on: (7). Verifiable by: e2e tests that a second
   a2atask in a context wakes the same gritz task, another agent's context
   of the same ID gets its own, an archived task's context gets a new one,
   and concurrent first messages in a context end on one gritz task; a store
   test that the context's task is locked and skips archived tasks;
   `GetRunSpecInputs` returning the `a2a` capability and a token that can
   update, and refusing a request for it; the
   migration run on agents with the old setup. The user docs follow in a
   separate change.

## Trade-offs

- **An entity of the A2A service vs a first-class entity in the main API**
  ([#2260](https://github.com/gritzapp/gritz/pull/2260)). That design added RPCs
  for every A2A operation, lifecycle hooks in `CancelTask` and
  `SubmitRunnerEvents`, and an `a2a_tasks` list on the task. Here the main API
  gains one RPC and one agent field, and a2atasks reach their gritz tasks as
  messages and external events the prompt already renders.
- **`a2aservice`'s own routing vs the event router.** Earlier revisions routed
  A2A messages as external events through agent triggers and link kinds: an
  `a2a:message` trigger created the task with a link to the context's URN, and
  the link delivered the context's later messages. But an a2atask already
  records its gritz task, and the setup was fragile: a trigger, a link kind, a
  claim, `yield_to` and `wake` all had to agree, or follow-ups created more
  tasks, went nowhere or didn't wake, and a message could reach no task at
  all. Looking the task up in `a2a_tasks` needs no setup, always reaches a
  task, and answers `SendMessage` in the same transaction. What it gives up
  came with the trigger and the link: conditions on the message text and a
  prompt only for A2A tasks; a second gritz task joining a context or taking
  over an a2atask; an agent listening on a fixed, named context through
  autolinks; and the agent choosing whether messages and cancels wake it.
- **A lock per agent and context vs relying on the row locks.** Two first
  messages in a new context have no row to lock: neither finds an a2atask.
  The advisory lock, like the router's lock on an event's resource, puts the
  second behind the first's commit. It costs one lock per new a2atask, and
  none for a message to an existing one.
- **The hook costs some of that isolation.** Earlier revisions of this
  proposal kept every line of A2A code out of the task's own transactions.
  Catching an agent that stops silently, and closing a2atasks the moment
  their task fails or is archived, can't be done from outside them: it has to
  happen where the change is made, or a poller has to rediscover it later. So
  `taskservice` now calls its hooks from `ApplyRunnerEvent`, `Archive` and
  `AutoArchive`, and an error from one fails the runner's report or the
  archive. It is kept narrow: one interface with one method that knows
  nothing of A2A; `model.Task` names the transitions, so the implementation
  interprets no task status; the implementation reads and writes only
  `a2a_tasks`; and the one thing it can ask of the task, a restart, is
  `taskservice`'s own start. Every other change returns from the hook
  without a query, and a task with no a2atasks pays one indexed lookup when
  a run completes or the task fails or is archived.
- **One generic method vs one per transition.** A method for a completed
  run and one for a failed or archived task would have `taskservice` decide which changes a
  hook hears about, and every new kind of change a hook needed would be a
  new method and a new call site. One `TaskChanged(prev, task)` on every
  change keeps `taskservice` to one call per change, and the hook still
  interprets no status: the transitions are named on `model.Task`
  (`JustCompleted(prev)`, `JustFailed(prev)`, `JustArchived(prev)`),
  beside `CommandEvent(prev)`, where the state machine lives. The cost is a
  call on changes no hook cares about, which return at once.
- **A hook in `taskservice` vs calls in the `apiserver` handlers and the
  archiver.** Each caller could call `a2aservice` after its `taskservice`
  change, in the same `InTx`, and leave `taskservice` alone. That is three
  call sites that can each forget, `ApplyRunnerEvent` would have to return
  what the fold did, and the restart would be a second change to a task that
  was just written as `Completed`, with its notification already queued.
  Inside the fold it is one transition.
- **Checking on the server vs in the driver.** The driver sees the agent CLI
  exit and could refuse to end the run while a2atasks are open, as a stop hook
  would. But the a2atask's state lives on the server, the count has to survive
  the sandbox, and each coding agent integration would need its own version.
  The server already hears about every run that stops.
- **Waiting as a mark on the run vs a state.** An earlier revision had a
  seventh state, `waiting`, mapped to `working` on the wire and moved back to
  `working` by a hook method when the next run started. That put a gritz
  state among A2A's, needed a wire mapping, and needed a third hook method
  whose only job was to undo it. Stamping the run number makes an old
  declaration lapse by itself: the states stay A2A's own and the hook loses a
  method. The cost is that the mark is only meaningful beside the responsible
  task's version, so every other write to the a2atask has to clear it, and a
  run the server can't recognize as a shell's lapses it too.
- **No separate tool for waiting.** It would take the same arguments as
  `update_a2a_task`, and to the agent a wait is one of the things it can say
  about an a2atask before stopping. The tool's `state` list carries it even
  though the a2atask's states don't.
- **A wait counts for one run vs until the agent changes it.** A standing
  wait is less work for the agent, which would otherwise repeat itself on
  every wake that isn't the one it wants. But it makes the check useless on
  exactly the run that matters: the one after the merge. Repeating the
  declaration is one tool call, and forgetting it costs one restart.
- **Checking debug shell exits.** Skipping the check for a shell run would
  save restarting a waiting agent each time someone closes a shell on its
  task. The server has nothing reliable to skip on: `shell_session` is cleared
  before the exit is reported, and shell runs are deliberately recorded like
  agent runs. Keeping the session until the exit, or marking the run, would
  change the shell's design for an A2A edge. One extra agent run that
  repeats its waits is accepted.
- **Locking the calling task in `UpdateA2ATask`.** It makes every agent
  report take its own task's row lock, which a runner report or a message to
  the same task can briefly hold. It keeps the lock order every other
  transaction follows, and reads the version a wait is stamped with under the
  same lock that a runner report moves it under.
- **Not verifying a wait.** The server could require a waiting task to hold
  an enabled link that wakes it. It can't tell which link the agent means, an
  agent may be waiting on a person, a schedule or another context message, and
  a wrong guess would reject an honest declaration. The agent's word is taken;
  the client can cancel.
- **A count per a2atask vs per gritz task.** A task-level count needs a column
  on `tasks`, and a new a2atask arriving during a chase would inherit a count
  it didn't earn or reset one that was earned. Per a2atask, the bound is local
  and the main table is untouched.
- **A fixed responsible task vs letting another task take over.** Earlier
  revisions let any task holding the context's link update an a2atask, and
  made it responsible. Without links there is nothing to say which other
  task may, and a column that never changes means no update can race a
  failure or an archive for the a2atask.
- **External events vs messages for the server's reminders and failures.**
  A client's message is a `message` from the `a2a` actor, because it is
  someone writing to the task, as a user would. The cancel, the stop check's
  reminders and the failures come from the server, not the client: each is
  an external event of source `a2a`, written to the task, which renders with
  the a2atask's ID in its details and carries its own reminder.
- **Writing inline vs the event queue.** Enqueueing the message and settling
  the a2atask later would give A2A messages the queue's retries. But
  `SendMessage` would no longer answer with the a2atask as written, and an A2A
  client is a synchronous caller that can retry, unlike a webhook sender. The
  cost is that a retried `SendMessage` whose first attempt did commit creates
  a second a2atask.
- **Publishing an agent by a setting vs by its `a2a:message` trigger.** The
  trigger carried the link kind, the claim and the prompt, which the setting
  doesn't need: the a2atask names its task, and the agent's prompt serves.
  A switch is what an operator expects to turn A2A on with.
- **Agent ID vs name in the path.** Agent names are free text and not unique
  in an org, so they can't address one. The ID is stable across renames, at
  the cost of a URL that doesn't say what it serves; the card does. The public
  card reveals the name of a published agent to anyone who guesses its org and
  ID, which is no more than publishing it means.
- **Failing a2atasks with the gritz task vs lazily on `GetTask`.** Earlier
  revisions had `GetTask` look at the gritz task's status, which needed no
  hook. The outcome then depended on timing: a task that failed and was
  restarted before a poll kept its a2atasks, and the same task polled a
  second earlier lost them. Failing them in the task's own transaction gives
  one answer, makes `GetTask` a plain read, and costs the restarted task a
  chance to finish work the client has now been told failed.
- **Cancel keeps a2atasks open, failure and archive close them.** A cancel is
  a person stopping a run they can start again, and the a2atasks wait for
  that. A failure is nobody's decision, and an archive means the task is
  done with. Not blocking the archive of a task with open a2atasks, and not
  adding a task status for it, keeps A2A out of the archiver's rules; the
  cost is that a wait longer than the auto-archive delay fails the a2atask.
- **No list of open a2atasks at every run start.** The server could write
  the task's open a2atasks as a message on each start, so the agent needn't
  remember that its waits have lapsed. It would need a transition for a
  run's start, and messages on a change other than a completed run. It would add a
  message to every run of every A2A task, and the stop check already makes
  the outcome correct at the cost of one extra run.
- **A wait isn't shown to clients as one.** `Task.metadata` could carry it
  without leaving the spec. No client needs it yet, the status message
  already says what the agent is waiting for, and adding it later breaks
  nothing.
- **Text parts only.** Jira's remote-agent messages carry a `data` part
  (`invocationType`, among others), which this proposal rejects with
  `-32005`. Passing other parts through as JSON in `details` can come later,
  with a real client to test against.
- **Returning at once from `SendMessage`.** A2A 1.0 makes `SendMessage` block
  until a terminal or interrupted state unless the client sets
  `returnImmediately`. A gritz a2atask can take days, longer than any HTTP
  request, so the server always returns `working` at once and the client polls.
  This deviates from the spec for clients that don't set `returnImmediately`.
- **Empty `history`.** Returning the a2atask's messages would mean querying
  events by a detail value. The status message carries what a polling client
  needs.
- **a2a-go's types and JSON-RPC handler, with our own `RequestHandler`, vs its
  default handler or hand-written types.** a2a-go's default request handler
  (`a2asrv.NewHandler`) assumes an in-process task store and event queue, driven
  by an `AgentExecutor`, which don't fit gritz tasks. Its types and
  JSON-RPC handler don't need them: `a2aserver` implements `RequestHandler`
  over `a2aservice`, and leaves the wire format to the SDK. Generating
  from `a2a.proto` with `buf` would add googleapis dependencies to the proto
  module for about ten messages.
- **One tool with a `state` enum vs one tool per state.** The five tools would
  take the same parameters.
- **Mapping an A2A task to a run**, **to a message event**, or **renaming
  the gritz task** were ruled out in the issue.

## Open Questions

None. The questions earlier revisions listed were settled in review and are
recorded above: an archived task fails its a2atasks
([Failure and archiving](#failure-and-archiving)); the limit of two restarts is
a constant and open a2atasks are listed only in the restart events
([Stop check](#stop-check)); and waiting in metadata and non-text parts are
under [Trade-offs](#trade-offs).
