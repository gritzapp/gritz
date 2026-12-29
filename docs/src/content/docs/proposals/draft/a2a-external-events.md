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
kinds. Outside the new `a2aserver` package the additions are one RPC, one agent
tool, the workspace capability that gates them, and one hook in the task
service's handling of runner reports.

This proposal is the server half only. gritz acting as an A2A client is a
separate, later proposal (see [Follow-up](#follow-up)).

## Design

### Model

| A2A | gritz |
| --- | --- |
| agent | a gritz [agent](/concepts/agents/) with an `a2a:message` trigger, addressed by ID in the endpoint path |
| context (`contextId`) | a gritz task holding a link to `urn:gritz:a2a:context:{contextId}`, of a kind whose type is `a2a.context` |
| task (`id`) | an **a2atask**: a row in `a2a_tasks`, owned by `a2aserver` |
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

An a2atask uses A2A's `TaskState` names, plus one of gritz's own:

| State | Terminal | On the wire | Entered by |
| --- | --- | --- | --- |
| `working` | no | `TASK_STATE_WORKING` | creation; a client message to an `input-required` or `waiting` a2atask; the next run starting, for a `waiting` a2atask |
| `waiting` | no | `TASK_STATE_WORKING` | the agent |
| `input-required` | no | `TASK_STATE_INPUT_REQUIRED` | the agent |
| `completed` | yes | `TASK_STATE_COMPLETED` | the agent |
| `rejected` | yes | `TASK_STATE_REJECTED` | the agent |
| `failed` | yes | `TASK_STATE_FAILED` | the agent; the [stop check](#stop-check) giving up; `GetTask` finding the responsible gritz task failed; the message not reaching any task |
| `canceled` | yes | `TASK_STATE_CANCELED` | the client's `CancelTask` |

- **`waiting`** means the agent knows the a2atask isn't done and has stopped on
  purpose, with a reason: "PR #42 is open, waiting for it to merge". A2A has no
  such state, so a client sees `working` with the reason as the status message.
  The server takes it at face value: it doesn't check that anything exists to
  wake the task.
- **`waiting` lasts for one run.** When the responsible task's next run starts,
  its `waiting` a2atasks go back to `working` and their status message is
  cleared, so the agent has to declare the wait again before it stops.
  Otherwise an agent woken by the merge that then forgets to report would pass
  the stop check on a declaration it made a run ago.
- **`working` is the only state the stop check acts on.** `input-required` and
  `waiting` both say the agent stopped knowingly.
- `canceled` only ever means the client called `CancelTask`. An a2atask is
  created in `working`: sandbox starts and exits don't move it, so `submitted`
  would be a state nothing ever leaves. `auth-required` is never used.

Once an a2atask is terminal, nothing moves it again. A server-side move back to
`working` clears the status message: the question or the reason it carried no
longer describes the a2atask.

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

`a2aserver` registers on `eventrouter.DefaultSchemaRegistry` from its `init`, as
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
entry doesn't wake: a running agent gets the cancel mid-run, and a stopped one
sees it in its next run's prompt.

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

Every event `a2aserver` routes is a `model.InputEvent` with:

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
(`jobqueue.Client.EnqueueTx`) and a River job routes them later. `a2aserver`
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
whatever its agent. `a2aserver` registers no outcome hook.

- **`SendMessage`, no `taskId`:** a new a2atask. If the message has no
  `contextId`, `a2aserver` generates a UUID. A client-supplied `contextId` is
  accepted if it matches `^[A-Za-z0-9._-]{1,128}$` and returns `-32602`
  (invalid params) otherwise. That is what lets a client address a context a
  gritz task joined with `create_link`. `a2aserver` routes a `message` event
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
  returns `-32602`. `a2aserver` routes a `message` event to the a2atask's
  context in the same way. If it reaches no task, the request returns
  `-32603` and nothing is written. Otherwise an `input-required` or `waiting`
  a2atask moves back to `working`, its stop-check count is reset, and its
  responsible task is set from the outcome.
- **`GetTask`:** returns the a2atask (see [Failure](#failure)).
- **`CancelTask`:** moves the a2atask to `canceled` and routes a `cancel` event
  to its context. The gritz task and its current run carry on; whether a
  stopped gritz task wakes for the cancel is the link-kind entry's `wake`. A
  cancel that reaches no task still cancels the a2atask. A terminal a2atask
  returns `-32002` (TaskNotCancelableError).

An a2atask in another org or of another agent than the path's returns `-32001`.

A message to a `waiting` a2atask needs nothing more than that: the delivery
wakes the gritz task, and the run it starts would have moved the a2atask to
`working` anyway. Moving it in the request means a poll between the two sees
the right state.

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

`status.message` is left out while the a2atask has none. A `waiting` a2atask
is `TASK_STATE_WORKING` with the agent's reason as the message.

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
one the client cancelled, returns a tool error naming its state.

The tool's description is where the agent learns what each state is for:

> Report the state of an A2A task (a2atask) you are serving. The ID is the
> `a2a_task_id` in the details of an `a2a` event. `message` is shown to the
> client and is required. Before you stop, every a2atask you are serving must
> be in one of these states:
>
> - `completed`: the work is done. The message is the result.
> - `failed`: you tried and could not finish. This is a normal, honest outcome,
>   and far better than claiming success or stopping silently. Say what you
>   tried and what stopped you.
> - `rejected`: you won't do this work. Say why.
> - `input-required`: you need something from the client. The message is your
>   question; the client's answer arrives as a new `a2a` event.
> - `waiting`: you are not done, and you are stopping until something else
>   happens, such as a PR merging. Say what you are waiting for. This lasts
>   only until your next run starts: declare it again before you stop again.

The agent learns about a2atasks only from the events it receives: the
`message` and `cancel` events render like any external event, with the details
as the JSON block `agentprompt` already prints. The trigger's `prompt` is where
an operator tells the coding agent it is serving an A2A client.

The tool calls the new RPC through the task's `gritzclient`, like
`create_link`. `apiserver` implements it by checking the scope and handing off
to `a2aserver`:

```proto
service GritzService {
  // ...

  // UpdateA2ATask moves an A2A task to a state the agent sets. The calling
  // task must be the A2A task's responsible task or hold an enabled link to
  // its context, and becomes its responsible task.
  rpc UpdateA2ATask(UpdateA2ATaskRequest) returns (UpdateA2ATaskResponse);
}

// A2ATaskState is a state an agent can move an A2A task to.
enum A2ATaskState {
  A2A_TASK_STATE_UNSPECIFIED = 0;
  A2A_TASK_STATE_COMPLETED = 1;
  A2A_TASK_STATE_FAILED = 2;
  A2A_TASK_STATE_INPUT_REQUIRED = 3;
  A2A_TASK_STATE_REJECTED = 4;
  // The agent is stopping on purpose until something else happens. A2A
  // clients see it as working. It lasts until the task's next run starts.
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

Errors: `PermissionDenied` without `a2a_task.update` on `task_id`; `NotFound`
for an a2atask outside the caller's org, or one `task_id` is neither
responsible for nor holds an enabled context link to; `FailedPrecondition` for
a terminal a2atask; `InvalidArgument` for an unspecified state or an empty
message.

Every accepted call resets the a2atask's stop-check count and makes the caller
its responsible task.

### Responsible task

`a2a_tasks.task_id` names the one gritz task the server holds to account for an
open a2atask. The stop check and the `waiting` reset act on a task's a2atasks
by this column, and `GetTask` reads the status of the task it names.

It is set in three places:

- **When a message is routed** (`SendMessage`, with or without a `taskId`),
  from the outcome: the task the trigger created; otherwise the a2atask's
  current responsible task, if the event was delivered to it; otherwise the
  task with the lowest ID among those it was delivered to.
- **When a task updates the a2atask**, to that task. A task that reports on an
  a2atask has shown it is the one handling it.
- **When the task's row is deleted**, to `NULL` by the foreign key.

So when two gritz tasks hold a link to one context, both receive its events and
either may update its a2atasks, but each a2atask is checked against one of
them: the oldest holder until the other reports on it. A task that joined a
context to watch it isn't restarted for a2atasks it never touched, and its
stopping can't fail them.

Responsibility doesn't follow the link. A task that disables its context link,
or whose link kind its agent has since dropped, stays responsible for the
a2atasks it had and can still update them; `UpdateA2ATask` allows the
responsible task as well as any task with an enabled link to the context.

### Stop check

When a run of a gritz task stops and an a2atask it is responsible for is still
in plain `working`, the agent stopped without saying anything about it. The
server starts the task again with a message listing those a2atasks.

**Where.** `taskservice.Tx.ApplyRunnerEvent` is where the server folds a
runner's report into the task, and is the only place a run starts or stops.
`taskservice` gains one interface, `RunHook`, with two methods it calls inside
that transaction, after the fold and before the task's row is written:

- `RunStarted`, when the report moved the task to `Running`.
- `RunCompleted`, when the report moved the task from `Running` to
  `Completed`: the run exited on its own, with no command queued. It returns
  the messages to restart the task with, or none.

`a2aserver.StopCheck` implements it. Nothing in the driver, the runner or the
wire between them changes: the hook reacts to the `started` and `stopped`
reports they already send.

**`RunStarted`** moves the task's `waiting` a2atasks to `working` and clears
their status messages.

**`RunCompleted`** locks the open a2atasks the task is responsible for and
looks at those in `working`:

1. With none, it returns nothing, and the task completes as it does today. A
   task with no a2atasks, or whose a2atasks are all `input-required`,
   `waiting` or terminal, is unaffected.
2. An a2atask whose `stop_checks` is already 2 moves to `failed` with the
   status message `agent stopped without finishing`.
3. Every other one has its `stop_checks` incremented. If there are any, the
   hook returns one message, the restart prompt below.

When the hook returns messages, `ApplyRunnerEvent` writes each as a `message`
event with `wake` set and the `runner` actor, and calls `Task.Start`. The task
goes `Running` → `Completed` → `Pending` at the next version inside one fold,
which is what the stream already shows when a start was queued behind the run:
the `sandbox_exited` lifecycle event records `RUNNING` → `PENDING`, the command
event carries the new version, and no "completed" notification is published.

**The restart prompt** reads as a message with no named author, since the
`runner` actor has no label:

```
Your run ended, but these A2A tasks are still open and the client is still
waiting on them:

- 6f1c0a52-… (context c-123, opened 2026-12-29 13:52 UTC)
- 9d2e77b1-… (context c-123, opened 2026-12-29 14:10 UTC, was waiting: "PR #42 is open, waiting for it to merge")

Before you stop again, call update_a2a_task for each one:

- completed, failed or rejected, if it is finished. failed is the honest
  answer when you tried and could not finish: say what you tried and what
  stopped you.
- input-required, if you need something from the client.
- waiting, if you are stopping until something else happens. Say what.

This is reminder 1 of 2. After the second, an a2atask you leave unreported
is marked failed.
```

It lists every a2atask the run will have to report: those that caused the
check, and the task's `waiting` ones, which `RunStarted` is about to move back
to `working`. Leaving those out would have the restarted run pass over them
and be restarted once more. The count in the last paragraph is the highest
`stop_checks` among the listed a2atasks.

**The count.** `a2a_tasks.stop_checks` is the number of runs in a row that
completed with the a2atask still in `working`. It is per a2atask, not per
task: one that arrives while another is being chased starts at zero. It is
reset by the agent's `update_a2a_task` on it and by a client message to it,
and by nothing else. Leaving `working` is the only way to reset it without the
client's help, and a2atasks outside `working` cause no restart, so each
a2atask causes at most two restarts between two things actually happening to
it, and the task can't loop. On the third completed run, the client gets its
answer: `failed`.

**What doesn't trigger it:**

- **A start already queued.** A `stopped` report on a task with a start
  command goes `Running` → `Pending`, not `Completed`. The task runs again as
  it does today, for whatever queued the start, and `RunCompleted` isn't
  called. That run's own exit is checked.
- **A user's cancel.** The run ends `Cancelled`. Someone stopped the task on
  purpose, and restarting it would undo that. The a2atasks stay as they are
  and their counts don't change; a poll then finds the task cancelled (see
  [Failure](#failure)).
- **A failed run.** The run ends `Failed`: the sandbox or the agent CLI broke,
  and a restart from the server would likely break the same way. The poll
  handles it, as before.
- **A debug shell.** `OpenShell` starts a run that serves a shell instead of
  the agent. Both methods return at once for a task with a `ShellSession`.
  The session is cleared when the shell's connection closes, which can be
  before the runner reports the exit; the exit is then checked like an agent
  run's. That only matters for a task that still has a `working` a2atask,
  which a completed one normally doesn't, and it costs one restart.

**Transactions and lock order.** Every transaction that touches a2atasks takes
its locks in this order, and stops where it needs no more:

1. the context URN's advisory lock (`store.LockResource`, in `Router.Route`);
2. `tasks` rows, in ascending ID (`Router.apply`'s deliveries);
3. `agents` rows (`Tx.Create`'s `LockLiveAgent`);
4. `a2a_tasks` rows, in ascending ID.

| Transaction | Locks |
| --- | --- |
| `SendMessage`, `CancelTask` | 1–3 inside `RouteTx`, then the a2atask's row (4) |
| `UpdateA2ATask` | 4 only; it reads the task and its links without locking |
| `ApplyRunnerEvent` with the hook | the task's row (2), then its a2atasks (4) |
| `GetTask` finding a failure | 4 only; it reads the task's status without locking |

`SendMessage` with a `taskId` and `CancelTask` first read the a2atask without
a lock, for its context, then route, then lock the row and check it again. If
it turned terminal in between, the request fails with its usual error and the
routing rolls back with it.

The hook runs in the transaction that folds the runner's report, so the
restart and the counts commit with the task's status or not at all. A report
is applied once: one the task's state rejects (a stale version, a duplicate)
doesn't reach the hook.

### Failure

Nothing closes an a2atask when its gritz task fails. Instead, `GetTask` checks
an open a2atask's responsible task. If it is `FAILED` or `CANCELLED`, or the
a2atask has none because the task was deleted, the a2atask moves to `failed`
with the status message `the gritz task working on this failed`, and that is
persisted. This covers `waiting` and `input-required` a2atasks too.

A gritz task that fails and is restarted before any poll keeps its a2atasks
open: the check sees its current status, not its history. An archived
responsible task doesn't fail its a2atasks by this rule (see
[Open Questions](#open-questions)).

### Schema

```sql
-- migrate:up

-- A2A tasks. See proposals/draft/a2a-external-events.md.
CREATE TABLE a2a_tasks (
    id                uuid PRIMARY KEY,
    org_id            bigint NOT NULL REFERENCES orgs(id) ON DELETE CASCADE,
    agent_id          bigint NOT NULL REFERENCES agents(id), -- the {agent_id} path segment
    context_id        text NOT NULL,
    task_id           bigint REFERENCES tasks(id) ON DELETE SET NULL, -- the responsible gritz task
    state             text NOT NULL,           -- working, waiting, input-required, completed, ...
    status_message    text NOT NULL DEFAULT '',
    status_message_id uuid,                    -- the A2A messageId of status_message; NULL while it is empty
    stop_checks       smallint NOT NULL DEFAULT 0, -- runs in a row that completed with this still working
    created_at        timestamptz NOT NULL DEFAULT now(),
    updated_at        timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX idx_a2a_tasks_context ON a2a_tasks(org_id, context_id);
-- The stop check's lookup: a task's open a2atasks.
CREATE INDEX idx_a2a_tasks_open ON a2a_tasks(task_id)
    WHERE state IN ('working', 'waiting', 'input-required');

-- migrate:down

DROP TABLE IF EXISTS a2a_tasks;
```

Agents are soft-deleted (`deleted_at`), so the foreign key to `agents` holds
for the a2atasks of a deleted agent, which the endpoint no longer serves. The
runner's SQLite state doesn't change.

### API

```go
package model // github.com/gritzapp/gritz/internal/model

// A2ATaskState is an A2A task's state: A2A's TaskState names, plus waiting.
type A2ATaskState string // new

const ( // new
	A2ATaskStateWorking       A2ATaskState = "working"
	A2ATaskStateWaiting       A2ATaskState = "waiting"
	A2ATaskStateInputRequired A2ATaskState = "input-required"
	A2ATaskStateCompleted     A2ATaskState = "completed"
	A2ATaskStateFailed        A2ATaskState = "failed"
	A2ATaskStateCanceled      A2ATaskState = "canceled"
	A2ATaskStateRejected      A2ATaskState = "rejected"
)

// IsTerminal reports whether no further change can move the state.
func (s A2ATaskState) IsTerminal() bool // new

// Wire returns the A2A TaskState an A2A client sees: working for waiting.
func (s A2ATaskState) Wire() string // new

// A2ATask is a unit of work an A2A client handed to an agent in a context.
type A2ATask struct { // new
	ID        uuid.UUID
	OrgID     int64
	AgentID   int64
	ContextID string
	// TaskID is the responsible gritz task; 0 when it was deleted.
	TaskID          int64
	State           A2ATaskState
	StatusMessage   string
	StatusMessageID uuid.UUID
	// StopChecks counts the runs in a row that completed with the a2atask
	// still working.
	StopChecks int
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

// ContextURL returns the context's URN, the URL of its events and links.
func (t *A2ATask) ContextURL() string // new

// SetState moves the a2atask to state with a status message, as the agent or the server reporting an outcome. It panics on a terminal a2atask.
func (t *A2ATask) SetState(state A2ATaskState, message string) // new

// Resume moves an input-required or waiting a2atask back to working and clears its status message.
func (t *A2ATask) Resume() // new
```

```go
package store // github.com/gritzapp/gritz/internal/store

// CreateA2ATask inserts t.
func (s *Store) CreateA2ATask(ctx context.Context, tx pgx.Tx, t *model.A2ATask) error // new

// GetA2ATask returns the org's a2atask by ID.
func (s *Store) GetA2ATask(ctx context.Context, tx pgx.Tx, id uuid.UUID, orgID int64) (*model.A2ATask, error) // new

// GetA2ATaskForUpdate returns the org's a2atask by ID, locking its row.
func (s *Store) GetA2ATaskForUpdate(ctx context.Context, tx pgx.Tx, id uuid.UUID, orgID int64) (*model.A2ATask, error) // new

// UpdateA2ATask writes t's state, status message, responsible task and stop-check count.
func (s *Store) UpdateA2ATask(ctx context.Context, tx pgx.Tx, t *model.A2ATask) error // new

// ListOpenA2ATasksForUpdate returns the non-terminal a2atasks taskID is responsible for, by ID, locking their rows.
func (s *Store) ListOpenA2ATasksForUpdate(ctx context.Context, tx pgx.Tx, taskID int64) ([]*model.A2ATask, error) // new

// TaskHasEnabledLink reports whether the task holds an enabled link on url.
func (s *Store) TaskHasEnabledLink(ctx context.Context, tx pgx.Tx, taskID int64, url string) (bool, error) // new
```

```go
package taskservice // github.com/gritzapp/gritz/internal/server/taskservice

// RunHook is told of a task's run boundaries, in the transaction that folds the runner's report.
type RunHook interface { // new
	// RunStarted is called when a runner's report moved task to Running.
	RunStarted(ctx context.Context, tx *Tx, task *model.Task) error
	// RunCompleted is called when a run of task exited with no command queued. With messages, the task gets them and starts again instead of completing.
	RunCompleted(ctx context.Context, tx *Tx, task *model.Task) ([]Message, error)
}

type Params struct {
	// ...
	Runs RunHook // new
}

// ApplyRunnerEvent additionally calls the RunHook at a run's start and at its completion, and restarts the task with the messages RunCompleted returns. // changed
func (tx *Tx) ApplyRunnerEvent(ctx context.Context, a Actor, ref Ref, ev *model.RunnerEvent) error
```

```go
package a2aserver // github.com/gritzapp/gritz/internal/server/a2aserver

// Source is the event source of A2A messages and cancels.
const Source = "a2a"

// LinkTypeContext is the link type of an A2A context's URN.
const LinkTypeContext = "a2a.context"

// Route is the mux pattern of the JSON-RPC endpoint.
const Route = "POST /a2a/{org}/{agent}"

// CardRoute is the mux pattern of the agent card.
const CardRoute = "GET /a2a/{org}/{agent}/.well-known/agent-card.json"

// Module provides the Server, and the StopCheck as the task service's RunHook.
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

	Config  Config
	Log     *slog.Logger `optional:"true"`
	Store   *store.Store
	Tasks   *taskservice.Service
	Routing *jobqueue.Routing
}

// Server serves the A2A endpoint and owns the a2a_tasks table.
type Server struct{ ... }

// New returns a new Server.
func New(params Params) *Server

// RegisterSchemas records the a2a.context link type and the a2a:message and a2a:cancel event types on reg.
func RegisterSchemas(reg *eventrouter.SchemaRegistry)

// Handler serves the JSON-RPC endpoint. It must be mounted behind apiauth's RequireResourceAuth.
func (s *Server) Handler() http.Handler

// CardHandler serves the agent card.
func (s *Server) CardHandler() http.Handler

// UpdateTask applies the agent's state change to an a2atask the task is responsible for or holds the context link of.
func (s *Server) UpdateTask(ctx context.Context, orgID, taskID int64, id uuid.UUID, state model.A2ATaskState, message string) error

// StopCheck is the RunHook that resets waiting a2atasks when a run starts and restarts a task that stops with working ones.
type StopCheck struct{ ... }

// NewStopCheck returns a StopCheck on st.
func NewStopCheck(st *store.Store) *StopCheck

// RunStarted moves the task's waiting a2atasks back to working.
func (c *StopCheck) RunStarted(ctx context.Context, tx *taskservice.Tx, task *model.Task) error

// RunCompleted fails the task's working a2atasks that are out of checks and returns the restart prompt for the rest.
func (c *StopCheck) RunCompleted(ctx context.Context, tx *taskservice.Tx, task *model.Task) ([]taskservice.Message, error)
```

```go
package apiserver // github.com/gritzapp/gritz/internal/server/apiserver

// A2ATasks applies agent state changes to A2A tasks.
type A2ATasks interface { // new
	// UpdateTask applies the agent's state change to an a2atask the task is responsible for or holds the context link of.
	UpdateTask(ctx context.Context, orgID, taskID int64, id uuid.UUID, state model.A2ATaskState, message string) error
}

type Options struct {
	// ...
	A2A A2ATasks // new
}

// UpdateA2ATask checks a2a_task.update on the task and hands the change to Options.A2A.
func (s *Server) UpdateA2ATask(ctx context.Context, req *gritzv1.UpdateA2ATaskRequest) (*gritzv1.UpdateA2ATaskResponse, error) // new
```

```go
package server // github.com/gritzapp/gritz/internal/server

type Params struct {
	// ...
	A2A *a2aserver.Server // new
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

**How it fits:** `servercli.App` lists `a2aserver.Module` and supplies its
`Config`. The module provides the `Server` and, from `NewStopCheck`, the
`taskservice.RunHook`. The hook is a type of its own, built from the store
alone, because the `Server` needs the `taskservice.Service` that needs the
hook. `server.New` takes the `Server` as `Params.A2A`, hands it to
`apiserver.New` as `Options.A2A`, and `server.Handler` mounts `CardHandler`
publicly and `Handler` behind `RequireResourceAuth`. Both handlers load the
path agent with `store.GetAgent` and check it has an `a2a:message` trigger.
The JSON-RPC handler checks the path org against `apiauth.MustCaller`, decodes
the request, and in one `Tasks.InTx` routes the event with `Routing.RouteTx`
and writes `a2a_tasks` through the store with `tx.SQL()`. `a2aserver`'s `init`
calls `RegisterSchemas` on the default registry, so the agent editor lists the
new types and `ValidateAgent`, `CreateLink` and the autolink check resolve
them. In the sandbox, `update_a2a_task` calls `UpdateA2ATask` with the task
token; `apiserver` loads the task for its scope attributes, checks
`OpA2ATaskUpdate`, and calls `a2aserver.UpdateTask`, which checks the
responsible task or the link and moves the a2atask in one transaction.
`SubmitRunnerEvents` is unchanged: it calls `Tx.ApplyRunnerEvent`, which calls
the hook.

### Wire types

`a2aserver` hand-writes JSON structs for the subset it uses (`Message`, `Part`,
`Task`, `TaskStatus`, the three requests, `SendMessageResponse`, `AgentCard`
and its parts, `ErrorInfo`) and the JSON-RPC envelope. A2A 1.0's wire format is
the ProtoJSON form of its `a2a.proto`, so the structs follow its camelCase
field names and enum strings.

### Follow-up

gritz as an A2A client is a separate proposal. The direction is that the runner
acts as a standard A2A client and treats this endpoint like any other A2A
server, with the agents a task may call picked in the agent editor. Nothing
here is shaped for it: the endpoint authenticates with an org API key or OAuth
and speaks plain A2A 1.0, and `waiting` never appears on the wire.

## Implementation Plan

1. **Schema and store.** Delivers: the `a2a_tasks` migration, `model.A2ATask`
   and its states, and the store methods. Depends on: nothing. Verifiable by:
   model tests for `SetState`, `Resume` and `Wire`; store tests against
   Postgres, including `ListOpenA2ATasksForUpdate` and the `task_id` of a
   deleted task.
2. **Event and link types.** Delivers: the `a2aserver` package with
   `RegisterSchemas` (the `a2a.context` link type and its canonical form, the
   two `Public` event types). Depends on: nothing. Verifiable by:
   `ValidateAgent` accepting the example agent and rejecting it without
   `public`; `CreateLink` accepting a context URN for an `a2a.context` kind
   and rejecting a malformed one; the types show in the agent editor.
3. **A2A endpoint.** Delivers: the card, `SendMessage`, `GetTask` and
   `CancelTask` with inline routing and the responsible task, `a2aserver.Module`
   and the mounts in `server.Handler`. Depends on: (1), (2). Verifiable by:
   handler tests for each method and error code, and for the 404 on an agent
   without an `a2a:message` trigger; an e2e test where the agent's trigger
   creates a gritz task for a new context, a second message wakes the same
   task through the link, another agent's `a2a:message` trigger in the org
   creates nothing, and a message no task accepts returns a `failed` a2atask.
4. **Agent side.** Delivers: the `a2a` capability and scope, the
   `UpdateA2ATask` RPC with all five states, and `update_a2a_task` with its
   description. Depends on: (3). Verifiable by: apiserver tests (no
   capability, neither responsible nor linked, terminal a2atask, takeover by a
   second holder); agentmcp tests that the tool is registered only with the
   capability; an e2e test in which a fake agent completes an a2atask and
   `GetTask` returns `completed`, and one where `waiting` reads as
   `TASK_STATE_WORKING` with the reason.
5. **Failure on poll.** Delivers: the `GetTask` check that fails an open
   a2atask whose responsible task failed. Depends on: (3). Verifiable by:
   handler tests for a `FAILED` task, a `CANCELLED` task, a task restarted
   before the poll, and a deleted task.
6. **Run hook.** Delivers: `taskservice.RunHook`, called from
   `ApplyRunnerEvent`, with `StopCheck.RunStarted` resetting `waiting`
   a2atasks and `RunCompleted` returning nothing. Depends on: (4). Verifiable
   by: taskservice tests that the hook is called for a start and for a
   completion, and not for a queued start, a cancel, a failure, a rejected
   report or a shell run, and that returned messages restart the task in the
   same fold; an e2e test where a `waiting` a2atask is `working` after the
   next run starts.
7. **Stop check.** Delivers: `StopCheck.RunCompleted` with the count, the
   restart prompt and the failure after two ignored restarts. Depends on: (6).
   Verifiable by: an e2e test with a fake agent that stops silently three
   times and ends with a `failed` a2atask and a `COMPLETED` gritz task; one
   that answers the first restart with `waiting`; and unit tests that
   `input-required` and `waiting` a2atasks, another task's a2atasks and a
   client message's reset behave as specified.
8. **Docs.** Delivers: an `integrations/a2a` page (endpoint, card, auth, the
   agent setup, states including `waiting`, the stop check, what's
   unsupported); the `a2a` capability in `operators/workspaces-yaml`;
   `update_a2a_task` in `using/agent-tools`; the two event types and the link
   type in `reference/event-types`. Depends on: (7). Verifiable by:
   `pnpm build`; pointing a real A2A client at the dev stack by following the
   page.

## Trade-offs

- **External events vs a first-class entity in the main API**
  ([#2260](https://github.com/gritzapp/gritz/pull/2260)). That design added RPCs
  for every A2A operation, lifecycle hooks in `CancelTask` and
  `SubmitRunnerEvents`, and an `a2a_tasks` list on the task. Routing A2A
  messages as events reuses agent triggers, link kinds, claims and the existing
  prompt rendering, and keeps the main API to one RPC.
- **The stop check costs some of that isolation.** Earlier revisions of this
  proposal kept every line of A2A code out of the task's own transactions.
  Catching an agent that stops silently can't be done from outside them: it
  has to happen where the run's exit is folded, or a poller has to rediscover
  it later. So `taskservice` now has a hook in `ApplyRunnerEvent`, and an A2A
  failure there fails the runner's report. The hook is kept narrow: one
  interface with two methods, called at two transitions, that knows nothing of
  A2A; the implementation reads and writes only `a2a_tasks`; and the restart
  itself is `taskservice`'s own start, not something the hook does to the
  task. A task with no a2atasks pays one indexed lookup per run boundary.
- **A hook in `taskservice` vs a call in `apiserver.SubmitRunnerEvents`.** The
  handler could call `a2aserver` after `ApplyRunnerEvent`, in the same `InTx`,
  and leave `taskservice` alone. It would need `ApplyRunnerEvent` to return
  what the fold did, and the restart would be a second change to a task that
  was just written as `Completed`, with its notification already queued.
  Inside the fold it is one transition.
- **Checking on the server vs in the driver.** The driver sees the agent CLI
  exit and could refuse to end the run while a2atasks are open, as a stop hook
  would. But the a2atask's state lives on the server, the count has to survive
  the sandbox, and each coding agent integration would need its own version.
  The server already hears about every run that stops.
- **`waiting` as a state vs a flag or a separate tool.** A flag beside
  `working` would need the same rules and one more column, and a second tool
  would take the same arguments as `update_a2a_task`. As a state it is one more
  value everywhere states are already handled, and the wire mapping is one
  function.
- **`waiting` for one run vs until the agent changes it.** A standing
  `waiting` is less work for the agent, which would otherwise repeat itself on
  every wake that isn't the one it wants. But it makes the check useless on
  exactly the run that matters: the one after the merge. Repeating the
  declaration is one tool call, and forgetting it costs one restart.
- **Not verifying a wait.** The server could require a `waiting` task to hold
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
  count out. One column gives each a2atask one owner, and replaces the earlier
  rule that failed a context's a2atasks only when every holder had failed.
- **The `runner` actor for the restart prompt.** The message is written by the
  server while folding a runner's report, and the archiver already records
  itself as the runner for the same reason. A new actor kind (`server`, or
  `a2a`) would label the message, at the cost of a kind every reader of
  `Actor` has to learn. The `router` actor would render as "Message from
  trigger", which is wrong.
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
- **Lazy failure on `GetTask` vs closing a2atasks when the gritz task
  fails.** The run hook could do it eagerly now. Lazy failure stays because it
  leaves a failed task that is restarted before anyone polls able to finish
  its work, and a cancelled one too.
- **Returning at once from `SendMessage`.** A2A 1.0 makes `SendMessage` block
  until a terminal or interrupted state unless the client sets
  `returnImmediately`. A gritz a2atask can take days, longer than any HTTP
  request, so the server always returns `working` at once and the client polls.
  This deviates from the spec for clients that don't set `returnImmediately`.
- **Empty `history`.** Returning the a2atask's messages would mean querying
  events by a detail value. The status message carries what a polling client
  needs.
- **Hand-written wire types vs a2a-go or generated types.** The server uses
  three methods. a2a-go's request handler assumes an in-process task store and
  event queue, which don't fit routing through events. Generating from
  `a2a.proto` with `buf` would add googleapis dependencies to the proto module
  for about ten messages.
- **One tool with a `state` enum vs one tool per state.** The five tools would
  take the same parameters.
- **Mapping an A2A task to a run**, **to a message event**, or **renaming
  the gritz task** were ruled out in the issue.

## Open Questions

- **An archived responsible task.** Archiving revokes the task's token, so an
  archived task can never report on its a2atasks, and delivery skips it. A
  task that declares `waiting` and is then auto-archived leaves the a2atask
  open for good: the client sees `working`. A later message to the context
  creates a fresh gritz task through the trigger, with none of the old one's
  history, and only an a2atask the client messages again moves to it.
  *Recommendation:* have `GetTask` treat an archived responsible task like a
  failed one (`the gritz task working on this was archived`), and document
  that an A2A agent's auto-archive delay must outlast its waits. The
  alternatives are to keep such a2atasks open, or to refuse to archive a task
  with open a2atasks, which puts A2A into `Tx.Archive`.
- **Telling the agent what is open at every start.** A run that starts for an
  unrelated event isn't told that its `waiting` a2atasks are `working` again;
  the agent has to remember from its session and the tool's description. The
  stop check is the backstop, at the cost of one extra run. `RunStarted` could
  instead write the list as a message on every start of a task with open
  a2atasks. *Recommendation:* not at first. It adds a message to every run,
  and the check already makes the outcome correct. Add it if check restarts
  turn out to be common.
- **Showing `waiting` to clients.** A client can't tell `waiting` from
  `working` except by reading the message. `Task.metadata` could carry it
  (`{"gritz.dev/state": "waiting"}`) without leaving the spec.
  *Recommendation:* leave it out until a client asks; adding it later breaks
  nothing.
- **The limit.** Two ignored restarts is fixed. *Recommendation:* keep it a
  constant; a per-agent setting can follow if two proves wrong.
- **Non-text parts.** Jira's remote-agent messages carry a `data` part
  (`invocationType`, among others). This proposal rejects them with `-32005`.
  Passing them through as JSON in `details` would let Jira work as a client.
  *Recommendation:* reject for now, and decide with a real Jira client in
  hand.
- **Contexts shared across agents.** Claims are org-wide names. If agent B's
  task joins a context with `create_link` and a client then messages agent A
  in that context, B's task gets the message, and A's trigger creates a second
  task unless it also yields to B's kind's claim. This proposal leaves claim
  names to the operator, and the docs suggest every `a2a.context` kind use the
  claim `a2a`. *Recommendation:* leave it to the docs. A fixed claim for
  `a2a.context` kinds would be the first claim the server assigns.
