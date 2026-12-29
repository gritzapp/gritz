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

This is an experiment. A2A messages arrive as external events, the way GitHub
and Jira webhooks do, and reach tasks through the same agent triggers and link
kinds. Outside the new `a2aservice` and `a2aserver` packages the additions are
one RPC, one agent tool, the workspace capability that gates them, and one hook
in the task service, called when a run starts or completes and when a task fails or is
archived.

This proposal is the server half only. gritz acting as an A2A client is a
separate, later proposal (see [Follow-up](#follow-up)).

## Design

### Model

| A2A | gritz |
| --- | --- |
| agent | a gritz [agent](/concepts/agents/) with an `a2a:message` trigger, addressed by ID in the endpoint path |
| context (`contextId`) | a gritz task holding a link to `urn:gritz:a2a:context:{contextId}`, of a kind whose type is `a2a.context` |
| task (`id`) | an **a2atask**: a row in `a2a_tasks`, owned by `a2aservice` |
| user message | an external event, source `a2a`, type `message` |
| `CancelTask` | an external event, source `a2a`, type `cancel` |
| `status.message` | the message the agent passed with its last state change |

- "Task" keeps its gritz meaning, and "agent" means the gritz agent. The new
  entity is `A2ATask` / `a2a_task` in code, and "a2atask" in prose.
- An a2atask belongs to one context and one gritz agent, spans any number of
  runs, and a context can have several open at once.
- The gritz task model, the main proto messages and the event payloads don't
  change. The context appears on the gritz task as an ordinary link, and A2A
  messages appear as ordinary external events.
- The agent's trigger creates the gritz task for a new context, and the link
  kind the trigger names delivers every later event of the context to it.
- A gritz task created from the UI, the CLI or a schedule joins a context by
  creating a link of an `a2a.context` kind of its agent to the context's URN.
- Each open a2atask has one **responsible** gritz task: the one the server
  holds to account for it when a run stops (see
  [Responsible task](#responsible-task)).

### States

An a2atask's states are A2A's `TaskState` names, and gritz uses six of them:

| State | Terminal | Entered by |
| --- | --- | --- |
| `working` | no | creation; a client message to an `input-required` a2atask; the agent declaring a [wait](#waiting) |
| `input-required` | no | the agent |
| `completed` | yes | the agent |
| `rejected` | yes | the agent |
| `failed` | yes | the agent; the [stop check](#stop-check) giving up; the responsible gritz task failing or being archived; the message not reaching any task |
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
- `waiting_run` means something only for the responsible task that declared
  it. Every other write to the a2atask clears it: the agent setting a state,
  a client message, and a change of responsible task.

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
A2A when it has a trigger on `a2a:message`; that trigger is the operator's
opt-in. For any other ID (unknown, deleted, in another org, or an agent with no
such trigger) both routes return HTTP 404. The path takes the ID, not the name:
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

### Event types, link type and agent setup

`a2aservice` registers on `eventrouter.DefaultSchemaRegistry` from its `init`, as
`githubserver`, `atlassianserver`, `customserver` and `gritzevents` do:

- the link type `a2a.context` (source `a2a`, label "A2A: Context"), whose
  `Canonical` accepts `urn:gritz:a2a:context:{contextId}` with a `contextId`
  matching `^[A-Za-z0-9._-]{1,128}$` and returns it unchanged;
- `a2a:message` (label "A2A: Message"), attrs `body` and `url`, link types
  `[a2a.context]`, `Public`;
- `a2a:cancel` (label "A2A: Cancel"), attr `url`, link types `[a2a.context]`,
  `Public`.

Both types are `Public` in the registry's sense: their events carry no actor
(see [Requests](#requests)), so `ValidateAgent` already rejects a trigger or a
link-kind entry that selects one without `public`, as it does for custom
events.

The [stop check](#stop-check)'s `a2a:unreported` events aren't registered:
they are written straight to the task that has to see them, and no trigger or
link kind should match them.

An agent published over A2A looks like this, in the agent's JSON fields:

```yaml
name: fixer
workspace: gritz
runner: default
triggers:
  - source: a2a
    type: message
    public: true
    link: a2a
    yield_to: [a2a]
    prompt: >-
      You are serving an A2A client. Each a2a event names an a2atask in its
      details. Before you stop, report every a2atask with update_a2a_task.
links:
  - type: a2a.context
    kind: a2a
    claim: a2a
    description: The A2A context this task serves.
    events:
      - {type: message, public: true, wake: true}
      - {type: cancel, public: true}
```

The trigger creates the gritz task for a new context with a link of kind `a2a`
to the context's URN, and yields while an unarchived task holds the `a2a`
claim on that URN through an enabled link, so a later message to the context
is delivered through the link instead of creating a second task. The cancel
entry doesn't wake: a client's cancel doesn't start a run. Events reach the
agent only when a run starts, so it reads the cancel at the start of its next
run, whatever causes that. A run in progress carries on unaware, and its
`update_a2a_task` on the cancelled a2atask returns the tool error.

Beyond `public`, nothing checks that an agent is set up this way: a
misconfigured agent just doesn't work, which is fine for an experiment. The
integration page documents the setup and what each part is for:

- **`link` and `yield_to`** on the trigger, naming a kind and its claim.
  Without them, every follow-up message to a context creates another gritz
  task.
- **`wake`** on the `message` entry. Without it, a follow-up message waits
  until something else wakes the task.
- **No trigger on `a2a:cancel`.** A cancel is routed like a message, so such a
  trigger would create a task for it when no task holds the context.
- **`disable_link`** on the context link stops the task receiving the
  context's events and gives up the claim, so the next message creates a fresh
  task. The task stays responsible for the a2atasks it had (see
  [Responsible task](#responsible-task)) and should settle them first.
- **The claim `a2a`** on every `a2a.context` kind in the org, so that any
  agent's trigger yields to any task already serving the context.
- **An auto-archive delay longer than the agent's waits.** Archiving a task
  fails its open a2atasks (see [Failure and archiving](#failure-and-archiving)).
- **`autolink`** works on an `a2a.context` kind as on any other: every task of
  the agent is linked to the listed context URNs when it is created. That puts
  several tasks on one context, each of which receives its messages. Nothing
  forbids it and nothing here needs it.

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

Every event `a2aservice` routes is a `model.InputEvent` with:

| Field | Value |
| --- | --- |
| `Source` | `a2a` |
| `Type` | `message` or `cancel` |
| `URL` | `urn:gritz:a2a:context:{contextId}` |
| `Description` | `A2A message` or `A2A cancel` |
| `Data` | the message text; for a cancel, a fixed sentence telling the agent the client cancelled the a2atask |
| `Details` | `a2a_task_id`, `context_id` |
| `AgentID` | the path's agent, so only its triggers are considered; deliveries aren't limited |
| `UserID` | empty, so only public triggers and public link-kind entries admit it, as for custom events |

**Routing is inline.** Webhook producers enqueue their events
(`jobqueue.Client.EnqueueTx`) and a River job routes them later. `a2aservice`
doesn't: a request's answer depends on what routing did, so it calls
`jobqueue.Routing.RouteTx` in a `taskservice.InTx` of its own, as `TestEvent`
fire and `FireSchedule` route theirs. `RouteTx` runs `Router.Route`, which
takes the context URN's advisory lock, plans and applies. The a2atask's row is
written in the same transaction, so a request either commits the a2atask, the
event on the gritz task and the task it created together, or nothing. An error
rolls everything back and is returned as `-32603`; the client retries, as it
would any failed request.

The event *reached a task* when the returned `RouteOutcome` has a delivery with
an `EventID` or a trigger match with a `TaskID`. `InputEvent.AgentID` is what
restricts triggers to the path's agent: another agent's `a2a:message` trigger
creates nothing, while delivery through links reaches any task holding one,
whatever its agent. `a2aservice` registers no outcome hook.

- **`SendMessage`, no `taskId`:** a new a2atask. If the message has no
  `contextId`, `a2aservice` generates a UUID. A client-supplied `contextId` is
  accepted if it matches `^[A-Za-z0-9._-]{1,128}$` and returns `-32602`
  (invalid params) otherwise. That is what lets a client address a context a
  gritz task joined with `create_link`. `a2aservice` routes a `message` event
  and inserts the a2atask (`working`, the path's agent).
  - A link to the URN whose kind lists `message` delivers it to the task
    holding the link, and wakes it when the entry has `wake`.
  - The path agent's first trigger that matches creates a gritz task of the
    agent with a link of the trigger's kind, unless it yields to a task
    holding the claim on the URN. This is `eventrouter.Router.create`,
    unchanged.
  - The a2atask's responsible task is set from the outcome (see
    [Responsible task](#responsible-task)).
  - If the event reaches no task (the trigger's conditions didn't hold, or it
    yielded to a task whose link kind doesn't deliver `message`), the a2atask
    is inserted as `failed` with the status message
    `no gritz task accepted the message`, and the response carries it.

  The result is `{"task": <Task>}`, A2A's `SendMessageResponse`.
- **`SendMessage`, `taskId`:** a message to an existing a2atask. An unknown ID
  returns `-32001` (TaskNotFoundError), a terminal a2atask returns `-32004`
  (UnsupportedOperationError), and a `contextId` other than the a2atask's
  returns `-32602`. `a2aservice` routes a `message` event to the a2atask's
  context in the same way. If it reaches no task, the request returns
  `-32603` and nothing is written. Otherwise an `input-required` a2atask moves
  back to `working`, and for any a2atask the status message, the wait mark
  and the stop-check count are cleared and the responsible task is set from
  the outcome. The agent's question or reason has been answered by a message
  it hasn't yet read.
- **`GetTask`:** returns the a2atask. It is a plain read.
- **`CancelTask`:** moves the a2atask to `canceled` and routes a `cancel` event
  to its context. The gritz task and its current run carry on, and the agent
  reads the event when its next run starts. In the documented setup the entry
  has no `wake`, so the cancel doesn't start one. A
  cancel that reaches no task still cancels the a2atask. A terminal a2atask
  returns `-32002` (TaskNotCancelableError).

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

A new workspace capability, `a2a`, gates both additions, as `github_token`
gates `get_github_token`. Like `github_token`, it is listed in the workspace's
`capabilities:`; features don't carry capabilities.

- `agentauth.CapabilityA2A = "a2a"`, accepted by `ValidCapability`.
- `agentauth.Scopes` adds `a2a_task.update` with the capability, constrained to
  the task's ID and `task.archived:"false"` like the task scopes.
- `agentmcp.Server.AddTools` registers `update_a2a_task` only when the
  capability is set.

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
> `a2a_task_id` in the details of an `a2a` event. `message` is shown to the
> client and is required. Before you stop, report one of these for every
> a2atask you are serving:
>
> - `completed`: the work is done. The message is the result.
> - `failed`: you tried and could not finish. This is a normal, honest outcome,
>   and far better than claiming success or stopping silently. Say what you
>   tried and what stopped you.
> - `rejected`: you won't do this work. Say why.
> - `input-required`: you need something from the client. The message is your
>   question; the client's answer arrives as a new `a2a` event.
> - `waiting`: you are not done, and you are stopping until something else
>   happens, such as a PR merging. Say what you are waiting for. This counts
>   for the current run only: every time you run, declare it again before you
>   stop.

The agent learns about a2atasks only from the events it receives: the
`message`, `cancel` and `unreported` events render like any external event,
with the details as the JSON block `agentprompt` already prints. The trigger's `prompt` is where
an operator tells the coding agent it is serving an A2A client.

The tool calls the new RPC through the task's `gritzclient`, like
`create_link`. `apiserver` implements it by checking the scope and handing off
to `a2aservice`:

```proto
service GritzService {
  // ...

  // UpdateA2ATask moves an A2A task to a state the agent sets, or marks it
  // as waiting. The calling task must have run at least once, be unarchived
  // and not failed, and be the A2A task's responsible task or hold an enabled
  // link to its context. It becomes the A2A task's responsible task.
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
  string a2a_task_id = 2;    // The A2A task's ID, from an a2a event's details.
  A2ATaskState state = 3;
  string message = 4;        // Shown to the A2A client as the status message. Required.
}

message UpdateA2ATaskResponse {}
```

Errors: `PermissionDenied` without `a2a_task.update` on `task_id`, which
includes an archived task's own token, since the scope constrains
`task.archived:"false"`; `NotFound`
for an a2atask outside the caller's org, or one `task_id` is neither
responsible for nor holds an enabled context link to; `FailedPrecondition` for
a terminal a2atask, or when the calling task has never run (a draft, at
version 0, which no run's wait could count for), is archived (seen by a caller
whose scopes aren't tied to the task, or by a token whose task was archived
after the scope check) or is `FAILED`;
`InvalidArgument` for an unspecified state or an empty message.

The call locks the calling task's row, then the a2atask's. Under the task's
lock it checks that the task has run and is neither archived nor `FAILED`, and reads its
version for `waiting_run`. Every accepted call resets the a2atask's stop-check
count and makes the caller its responsible task.

### Responsible task

`a2a_tasks.task_id` names the one gritz task the server holds to account for an
open a2atask. The stop check finds a task's a2atasks by this column, and so
does the failure of a task's a2atasks when it fails or is archived.

It is set in two places:

- **When a message is routed** (`SendMessage`, with or without a `taskId`),
  from the outcome: the task the trigger created; otherwise the a2atask's
  current responsible task, if the event was delivered to it; otherwise the
  task with the lowest ID among those it was delivered to. A task archived
  between the route's plan and its delivery isn't a candidate: the route
  holds the row locks of the tasks it delivered to, so `a2aservice` reads them
  in the same transaction and skips an archived one.
- **When a task updates the a2atask**, to that task. A task that reports on an
  a2atask has shown it is the one handling it.

An a2atask has none only when its message reached no task, and it is `failed`
from the start. The task an open a2atask names is never archived: both places
set it while holding that task's row lock and having seen it unarchived, and
archiving, under the same lock, closes the a2atasks the task has.

So when two gritz tasks hold a link to one context, both receive its events and
either may update its a2atasks, but each a2atask is checked against one of
them: the oldest holder until the other reports on it. A task that joined a
context to watch it isn't restarted for a2atasks it never touched, and its
stopping can't fail them.

Responsibility doesn't follow the link. A task that disables its context link,
or whose link kind its agent has since dropped, stays responsible for the
a2atasks it had and can still update them; `UpdateA2ATask` allows the
responsible task as well as any task with an enabled link to the context.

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

**The restart events** are one external event per a2atask, where a routed
event would be one per message. Each has source `a2a`, type `unreported`, the
context's URN as its URL, and `a2a_task_id` and `context_id` in its details,
as the `message` and `cancel` events do:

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

The events are written straight to the task, not routed: the task is the one
that has to report, and no trigger or link kind should act on them, which is
also why `unreported` isn't in the schema registry. Being external events
from source `a2a`, they render like the `message` and `cancel` events the agent
already reads, with the a2atask's ID in the details block.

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
  (`Tx.AutoArchive`). Archiving revokes the task's token and delivery skips
  archived tasks, so it could never report on them again. The status message
  is `the gritz task working on this was archived`. The archiver doesn't skip
  a task with open a2atasks, and there is no new task status: an agent that
  declares waits needs an auto-archive delay longer than its waits, which
  the integration page says. Unarchiving the task doesn't reopen them.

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

1. the context URN's advisory lock (`store.LockResource`, in `Router.Route`);
2. `tasks` rows, in ascending ID (`Router.apply`'s deliveries);
3. `agents` rows (`Tx.Create`'s `LockLiveAgent`);
4. `a2a_tasks` rows, in ascending ID.

| Transaction | Locks |
| --- | --- |
| `SendMessage`, `CancelTask` | 1–3 inside `RouteTx`, then the a2atask's row (4) |
| `UpdateA2ATask` | the calling task's row (2), then the a2atask's row (4); it reads the task's links without locking |
| `ApplyRunnerEvent`, `Archive`, `AutoArchive` with the hook | the task's row (2), then its a2atasks (4) |
| `GetTask` | none |

`SendMessage` with a `taskId` and `CancelTask` first read the a2atask without
a lock, for its context, then route, then lock the row and check it again. If
it turned terminal in between, the request fails with its usual error and the
routing rolls back with it.

`UpdateA2ATask` locks the calling task before the a2atask because it can move
an a2atask from another task to the caller. The hook finds a failed or archived task's a2atasks by
`task_id`, so without the task's lock it could run for the caller, find
nothing, and commit before the takeover did, leaving an open a2atask on a
failed or archived task for good. With it, the two are serialized on the
caller's row: either the takeover commits first and the hook fails the
a2atask with the rest, or the task is already archived or `FAILED` and the
call is rejected. The task losing the a2atask needs no lock. Its own
failure or archive either locks the row first and fails it, so the call finds it
terminal, or waits for the takeover and then no longer matches it.

The hook runs in the transaction that changes the task, so the restart, the
counts and the failures commit with the task's status or not at all.

### Schema

```sql
-- migrate:up

-- A2A tasks. See proposals/draft/a2a-external-events.md.
CREATE TABLE a2a_tasks (
    id                uuid PRIMARY KEY,
    org_id            bigint NOT NULL REFERENCES orgs(id) ON DELETE CASCADE,
    agent_id          bigint NOT NULL REFERENCES agents(id), -- the {agent_id} path segment
    context_id        text NOT NULL,
    task_id           bigint REFERENCES tasks(id), -- the responsible gritz task; NULL when the message reached none
    state             text NOT NULL,           -- working, input-required, completed, ...
    status_message    text NOT NULL DEFAULT '',
    status_message_id uuid,                    -- the A2A messageId of status_message; NULL while it is empty
    waiting_run       bigint,                  -- the version of task_id whose run declared a wait; NULL for none
    stop_checks       smallint NOT NULL DEFAULT 0, -- runs in a row that completed with this unreported
    created_at        timestamptz NOT NULL DEFAULT now(),
    updated_at        timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX idx_a2a_tasks_context ON a2a_tasks(org_id, context_id);
-- The stop check's lookup: a task's open a2atasks.
CREATE INDEX idx_a2a_tasks_open ON a2a_tasks(task_id)
    WHERE state IN ('working', 'input-required');

-- migrate:down

DROP TABLE IF EXISTS a2a_tasks;
```

Agents are soft-deleted (`deleted_at`), so the foreign key to `agents` holds
for the a2atasks of a deleted agent, which the endpoint no longer serves. The
runner's SQLite state doesn't change.

### API

```go
package model // github.com/gritzapp/gritz/internal/model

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
	// TaskID is the responsible gritz task; 0 when the message reached none.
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

// ContextURL returns the context's URN, the URL of its events and links.
func (t *A2ATask) ContextURL() string // new

// SetState moves the a2atask to state with a status message, as the agent or the server reporting an outcome, and clears its wait. It panics on a terminal a2atask.
func (t *A2ATask) SetState(state A2ATaskState, message string) // new

// Wait marks the a2atask as waiting for run, with reason as its status message, and moves it to working.
func (t *A2ATask) Wait(run int64, reason string) // new

// Resume applies a client's message: it moves the a2atask to working and clears its status message, wait and stop-check count.
func (t *A2ATask) Resume() // new

// SetTask makes taskID the responsible task, clearing the wait when it changes.
func (t *A2ATask) SetTask(taskID int64) // new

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

// UpdateA2ATask writes t's state, status message, responsible task, wait and stop-check count.
func (s *Store) UpdateA2ATask(ctx context.Context, tx pgx.Tx, t *model.A2ATask) error // new

// ListOpenA2ATasksForUpdate returns the non-terminal a2atasks taskID is responsible for, by ID, locking their rows.
func (s *Store) ListOpenA2ATasksForUpdate(ctx context.Context, tx pgx.Tx, taskID int64) ([]*model.A2ATask, error) // new

// TaskHasEnabledLink reports whether the task holds an enabled link on url.
func (s *Store) TaskHasEnabledLink(ctx context.Context, tx pgx.Tx, taskID int64, url string) (bool, error) // new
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
```

```go
package a2aservice // github.com/gritzapp/gritz/internal/server/a2aservice

// Source is the event source of A2A messages and cancels.
const Source = "a2a"

// LinkTypeContext is the link type of an A2A context's URN.
const LinkTypeContext = "a2a.context"

// Event types set on model.InputEvent.Type.
const (
	EventTypeMessage = "message"
	EventTypeCancel  = "cancel"
)

// EventTypeUnreported is the type of the stop check's events, written straight to the task it restarts; not registered.
const EventTypeUnreported = "unreported"

var (
	ErrNotFound         error // the agent, or the task, has no such a2atask
	ErrTerminal         error // the a2atask is in a terminal state
	ErrInvalidContextID error // a context ID that isn't ^[A-Za-z0-9._-]{1,128}$
	ErrContextMismatch  error // a message whose context isn't its a2atask's
	ErrNoTask           error // a message to an a2atask that no task accepted; nothing is written
	ErrCallerInactive   error // an update from a task that has never run, or is archived or failed
)

// Module provides the Service, and registers it as a hook with taskservice.Service.AddHook.
var Module fx.Option

// Params are the dependencies of a Service.
type Params struct {
	fx.In

	Store   *store.Store
	Tasks   *taskservice.Service
	Routing *jobqueue.Routing
}

// Service makes every change to an a2atask, and owns the a2a_tasks table.
type Service struct{ ... }

// New returns a new Service.
func New(params Params) *Service

// RegisterSchemas records the a2a.context link type and the a2a:message and a2a:cancel event types on reg.
func RegisterSchemas(reg *eventrouter.SchemaRegistry)

// Message is a client's message to an agent.
type Message struct {
	TaskID    uuid.UUID // the a2atask it continues; uuid.Nil for a new one
	ContextID string
	Text      string
}

// Get returns the agent's a2atask, read without a lock.
func (s *Service) Get(ctx context.Context, agent *model.Agent, id uuid.UUID) (*model.A2ATask, error)

// Send routes m to a new a2atask in its context, or to the a2atask it names, which it resumes.
func (s *Service) Send(ctx context.Context, agent *model.Agent, m Message) (*model.A2ATask, error)

// Cancel cancels the agent's a2atask and routes a cancel event to its context.
func (s *Service) Cancel(ctx context.Context, agent *model.Agent, id uuid.UUID) (*model.A2ATask, error)

// Update applies the agent's state change to an a2atask the task is responsible for or holds the context link of.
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

// CapabilityA2A allows updating A2A tasks via the UpdateA2ATask RPC.
const CapabilityA2A = "a2a" // new
```

```go
package authscope // github.com/gritzapp/gritz/internal/auth/authscope

// OpA2ATaskUpdate is the right to move an A2A task as a task.
var OpA2ATaskUpdate = []string{"a2a_task", "update"} // new
```

```go
package agentmcp // github.com/gritzapp/gritz/internal/runner/agentmcp

// AddTools registers update_a2a_task when the workspace has the a2a capability.
func (s *Server) AddTools(server *mcp.Server) // changed
```

**How it fits:** the work is split between two packages, as `agentservice`
and `taskservice` make every change to their entities and the transports call
them.

- **`a2aservice` makes every change to an a2atask** and owns `a2a_tasks`. It
  takes and returns `model` types and has its own errors, and doesn't import
  the A2A SDK or `net/http`. `Send` and `Cancel` route the event with
  `Routing.RouteTx` and write `a2a_tasks` through the store with `tx.SQL()`, in
  one `Tasks.InTx`, check the a2atask again under its row lock, and pick the
  responsible task. `Update` and `Wait` lock the task and then the a2atask,
  check the task has run and is neither archived nor failed and is responsible or linked,
  and write the a2atask, in one transaction. It is also `taskservice`'s
  hook: `Module` registers it with `Tasks.AddHook`, and its `TaskChanged` reads
  and writes only `a2a_tasks`, in the task's transaction. Its `init` calls
  `RegisterSchemas` on the default registry, so the agent editor lists the new
  types and `ValidateAgent`, `CreateLink` and the autolink check resolve them.
- **`a2aserver` is the protocol only.** Both its handlers load the path agent
  with `store.GetAgent` and check it has an `a2a:message` trigger. The
  JSON-RPC handler checks the path org against `apiauth.MustCaller` and the
  method's scope, then hands the request to its `a2asrv.RequestHandler`, which
  validates the A2A message, gets its text, calls the service, and maps its
  results and errors to A2A's. It opens no transaction and routes nothing.

`servercli.App` lists `a2aservice.Module` and `a2aserver.Module`, and supplies
the server's `Config`. `a2aservice.Module` provides the `Service` and, with an
`fx.Invoke`, registers it as a hook on the `taskservice.Service`, as
`githubserver.Module` adds its outcome hook to `jobqueue.Routing`, so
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

## Trade-offs

- **External events vs a first-class entity in the main API**
  ([#2260](https://github.com/gritzapp/gritz/pull/2260)). That design added RPCs
  for every A2A operation, lifecycle hooks in `CancelTask` and
  `SubmitRunnerEvents`, and an `a2a_tasks` list on the task. Routing A2A
  messages as events reuses agent triggers, link kinds, claims and the existing
  prompt rendering, and keeps the main API to one RPC.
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
  report take its own task's row lock, which a runner report or a delivery to
  the same task can briefly hold. Without it a takeover can slip past the
  task's archive or failure and leave an a2atask nothing will ever close.
- **Not verifying a wait.** The server could require a waiting task to hold
  an enabled link that wakes it. It can't tell which link the agent means, an
  agent may be waiting on a person, a schedule or another context message, and
  a wrong guess would reject an honest declaration. The agent's word is taken;
  the client can cancel.
- **A count per a2atask vs per gritz task.** A task-level count needs a column
  on `tasks`, and a new a2atask arriving during a chase would inherit a count
  it didn't earn or reset one that was earned. Per a2atask, the bound is local
  and the main table is untouched.
- **A responsible task vs every holder of the context link.** Deriving
  responsibility from links needs no column, but with two holders it restarts
  both for the same a2atask and lets the one that isn't working on it run the
  count out. One column gives each a2atask one owner, and says whose failure
  or archive closes it.
- **External events vs a message for the restart.** One message listing the
  a2atasks reads in one piece, but it needs an actor: the `runner` actor has
  no label, and a new kind (`server`, or `a2a`) is one every reader of
  `Actor` has to learn. An `a2a:unreported` event per a2atask is what A2A
  messages and cancels already are, renders with the a2atask's ID in its
  details, and carries its own reminder.
- **Inline routing vs the event queue.** Enqueueing with `EnqueueTx` and
  settling the a2atask in an outcome hook would give A2A messages the queue's
  retries. But the answer to `SendMessage` would no longer say whether a task
  took the message, a follow-up message nothing accepted would have to fail
  the a2atask after the client was told it was fine, and outcome hooks don't
  run for an event that reached nothing, which is the case that matters here.
  An A2A client is a synchronous caller that can retry, unlike a webhook
  sender. The cost is that a retried `SendMessage` whose first attempt did
  commit creates a second a2atask.
- **Restricting triggers with `InputEvent.AgentID` vs filtering a plan.**
  Earlier revisions called `Router.Plan`, dropped other agents' trigger
  matches and called `Apply`. `Route` no longer splits that way, and
  `AgentID`, added for schedules, already means "this agent's triggers only".
  A cancel's trigger matches are no longer dropped: a trigger on `a2a:cancel`
  is a misconfiguration the docs warn about.
- **Publishing an agent by its `a2a:message` trigger vs a separate setting.**
  The trigger already carries everything A2A needs from the operator: whether
  the agent takes new contexts, the link kind, the claim and the prompt. A
  separate "published" flag would duplicate it, and an agent with the flag but
  no trigger could never start a context.
- **Agent ID vs name in the path.** Agent names are free text and not unique
  in an org, so they can't address one. The ID is stable across renames, at
  the cost of a URL that doesn't say what it serves; the card does. The public
  card reveals the name of a published agent to anyone who guesses its org and
  ID, which is no more than publishing it means.
- **Documenting the agent setup vs validating it.** A trigger that doesn't
  yield to its own link kind's claim splits a context across tasks. Rules in
  `ValidateAgent` would catch that, but this is an experiment: a misconfigured
  agent just doesn't work, and the integration page says how to set one up.
  `public` is the exception, and only because the registry's `Public` flag
  enforces it for free.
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
- **Claim names are left to the operator.** Claims are org-wide names. If
  agent B's task joins a context with `create_link` and a client then
  messages agent A in that context, B's task gets the message, and A's
  trigger creates a second task unless it also yields to B's kind's claim.
  The docs suggest every `a2a.context` kind use the claim `a2a`. A fixed
  claim for the link type would be the first claim the server assigns.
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
  by an `AgentExecutor`, which don't fit routing through events. Its types and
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
([Stop check](#stop-check)); and waiting in metadata, non-text parts and
claim names are under [Trade-offs](#trade-offs).
