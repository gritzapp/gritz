---
title: A2A
description: Publish a gritz agent to A2A clients, so another agent or platform can hand it work over the Agent2Agent protocol and poll the outcome; the agent setup, the endpoint and agent card, and what happens to an A2A task as its gritz task runs.
sidebar:
  order: 6
---

:::caution[Experimental]
A2A support is experimental. The endpoint, the agent setup and the tool the
coding agent uses may change in ways that break existing clients and agents.
:::

gritz can serve an [agent](/concepts/agents/) over
[A2A](https://a2a-protocol.org) (Agent2Agent) 1.0, so another agent or platform
can hand it work and poll until it is done. Each A2A message reaches gritz as an
event, and the agent's triggers and link kinds decide which task gets it, as
they do for GitHub or Jira events.

An A2A task and a gritz task are different things:

| A2A | gritz |
| --- | --- |
| Agent | A gritz agent with a trigger on **A2A: Message**. |
| Context (`contextId`) | A gritz task with a link to the context, `urn:gritz:a2a:context:<contextId>`. Every message in the context reaches that task. |
| Task (`id`) | An **A2A task**: one unit of work in a context, with its own state. The gritz task's coding agent reports on it. |
| Message | An `a2a` `message` event on the gritz task. |
| `CancelTask` | An `a2a` `cancel` event on the gritz task. |

A gritz task lives through many messages and runs, and finishes each time a run
ends. An A2A task ends once: when the coding agent says it is done, failed or
needs input, its state changes, and the client reads it with `GetTask`. A gritz
task can serve several A2A tasks of its context, one per message, and one A2A
task can span several runs, such as one that opens a pull request and finishes
when it merges.

## 1. Publish an agent

An agent is published over A2A when it has a trigger on **A2A: Message**. Set it
up so that the first message of a context creates a task, and every later
message of the context reaches the same task.

Open **Agents** and add an agent with **+ Agent**, with a runner and a workspace
that has the [`a2a` capability](#2-give-the-workspace-the-a2a-capability). Then:

- **Link kinds**: add one with the link type **A2A: Context**, the kind `a2a`
  and the claim `a2a`. Check `A2A: Message` with **Wake** on, and
  `A2A: Cancel` with **Wake** off. **Public** is on for both and can't be turned
  off.
- **Triggers**: add one with:
  - **Event type**: `A2A: Message`.
  - **Link**: `a2a`, the link kind above.
  - **Yield to claims**: `a2a`.
  - **Public**: on, and can't be turned off.
  - **Prompt**: tell the coding agent it is serving an A2A client, such as
    "You are serving an A2A client. Each a2a event names an A2A task in its
    details. Before you stop, report every A2A task with update_a2a_task."
- **Auto-archive**: longer than the agent's tasks may wait for something, or
  never. See [Archiving](#failing-cancelling-and-archiving-the-gritz-task).

With the [MCP tools](/integrations/mcp/#agents), the same agent's triggers and
link kinds are:

```json
{
  "triggers": [
    {
      "source": "a2a",
      "type": "message",
      "public": true,
      "link": "a2a",
      "yield_to": ["a2a"],
      "prompt": "You are serving an A2A client. Each a2a event names an A2A task in its details. Before you stop, report every A2A task with update_a2a_task."
    }
  ],
  "links": [
    {
      "type": "a2a.context",
      "kind": "a2a",
      "claim": "a2a",
      "description": "The A2A context this task serves.",
      "events": [
        {"type": "message", "public": true, "wake": true},
        {"type": "cancel", "public": true}
      ]
    }
  ]
}
```

gritz only checks that the A2A types are public. An agent set up otherwise is
saved, and works differently:

- **The trigger's link and yield.** Without them, every message creates a new
  gritz task, and the context's earlier task never hears of it.
- **Wake on `message`.** Without it, a follow-up message is added to the task
  but waits until something else wakes the task.
- **No wake on `cancel`.** A cancel needs no run: the coding agent reads it the
  next time the task runs for another reason.
- **No trigger on A2A: Cancel.** A cancel is routed like a message, so a trigger
  on it would create a task for a cancel when no task holds the context.
- **The same claim on every A2A: Context kind** in the organisation, such as
  `a2a`, so every published agent's trigger yields to whichever task already
  serves the context.

Messages to an agent are matched only against that agent's triggers: another
agent's A2A: Message trigger never creates a task for them. They are delivered
to every task with a link to the context, whatever its agent.

## 2. Give the workspace the `a2a` capability

The coding agent reports on A2A tasks with the
[`update_a2a_task`](/using/agent-tools/#update_a2a_task) tool, which tasks get
only when their workspace lists the `a2a`
[capability](/operators/workspaces-yaml/#capabilities):

```yaml
workspaces:
  fixer:
    capabilities:
      - a2a
```

Without it, the agent can't report, and every A2A task it is given fails after
the [stop check](#when-the-agent-stops-without-reporting)'s reminders.

## 3. Connect a client

Give the client the agent card's URL:

```
https://gritz.dev/a2a/<org-id>/<agent-id>/.well-known/agent-card.json
```

The IDs are in the agent page's URL in the Web UI,
`https://gritz.dev/ui/agents/<agent-id>?org=<org-id>`. The card is public, and
its `supportedInterfaces` gives the JSON-RPC endpoint the client calls:

```
POST https://gritz.dev/a2a/<org-id>/<agent-id>
```

Both return `404` for an agent that isn't published: an unknown or deleted
agent, one without an A2A: Message trigger, or one in another organisation than
the caller's.

The card carries the agent's name, and offers two ways to authenticate:

- **An API key** of the organisation, created on the **Keys** page, as a bearer
  token: `Authorization: Bearer xat_…`. Use one for a client that runs
  unattended.
- **OAuth**, the authorization code flow with PKCE that
  [MCP clients](/integrations/mcp/) use. A request without a token gets a `401`
  whose `WWW-Authenticate` header points the client at it.

The card says the agent streams nothing and sends no push notifications, and
takes and returns `text/plain`.

## Requests

Every request needs the header `A2A-Version: 1.0`. A request without it is read
as A2A 0.3 and refused with `-32009`.

### `SendMessage`

A message without a `taskId` starts a new A2A task:

```bash
curl https://gritz.dev/a2a/12/34 \
  -H "Authorization: Bearer $GRITZ_API_KEY" \
  -H "Content-Type: application/json" \
  -H "A2A-Version: 1.0" \
  -d '{
    "jsonrpc": "2.0",
    "id": 1,
    "method": "SendMessage",
    "params": {
      "message": {
        "messageId": "m-1",
        "contextId": "fix-login",
        "role": "ROLE_USER",
        "parts": [{"text": "Fix the login redirect bug in example/app."}]
      }
    }
  }'
```

```json
{
  "jsonrpc": "2.0",
  "id": 1,
  "result": {
    "task": {
      "id": "f14e1b8c-faf5-4cca-8ba5-f016db5a67f4",
      "contextId": "fix-login",
      "status": {"state": "TASK_STATE_WORKING", "timestamp": "2026-12-29T22:34:38.979Z"}
    }
  }
}
```

- `messageId` and `role` `ROLE_USER` are required.
- `contextId` is optional. Without one, gritz makes one up and returns it. One
  you give must be 1 to 128 letters, digits, `.`, `_` or `-`.
- Only `text` parts are accepted. Several are joined with blank lines into the
  event's text.
- The message reaches the context's task, or creates one through the agent's
  trigger, before the response is sent. When it reaches no task, for example
  because the trigger's conditions don't hold, the new A2A task is `failed`
  at once, with the status message `no gritz task accepted the message`.

`SendMessage` returns at once, in `TASK_STATE_WORKING`, whatever the client asks
for: poll `GetTask` for the outcome. A retried request whose first attempt
succeeded starts a second A2A task: `messageId` isn't checked for repeats.

A message with the `taskId` of an open A2A task continues it, such as to answer
the agent's question. It reaches the context's task the same way, and the A2A
task goes back to `working` with its status message cleared. The `contextId` can
be left out; if given, it must be the A2A task's. A message to a finished A2A
task is refused with `-32004`, and one that reaches no task with `-32603`,
without changing anything.

### `GetTask`

```json
{"jsonrpc": "2.0", "id": 2, "method": "GetTask", "params": {"id": "f14e1b8c-faf5-4cca-8ba5-f016db5a67f4"}}
```

returns the A2A task. Its status message is what the coding agent last said
about it: the result, the reason it failed, its question or what it is waiting
for. It is left out while there is none.

```json
{
  "jsonrpc": "2.0",
  "id": 2,
  "result": {
    "id": "f14e1b8c-faf5-4cca-8ba5-f016db5a67f4",
    "contextId": "fix-login",
    "status": {
      "state": "TASK_STATE_INPUT_REQUIRED",
      "message": {
        "messageId": "ce2f203b-b69a-4d7f-b76d-c684e32a9eb6",
        "contextId": "fix-login",
        "taskId": "f14e1b8c-faf5-4cca-8ba5-f016db5a67f4",
        "role": "ROLE_AGENT",
        "parts": [{"text": "Which branch should the fix go on?"}]
      },
      "timestamp": "2026-12-29T22:34:46.927Z"
    }
  }
}
```

`history` and `artifacts` are always empty, and `historyLength` is ignored. An
A2A task is found only under the agent it was sent to.

### `CancelTask`

```json
{"jsonrpc": "2.0", "id": 3, "method": "CancelTask", "params": {"id": "f14e1b8c-faf5-4cca-8ba5-f016db5a67f4"}}
```

moves the A2A task to `canceled` at once, and sends a `cancel` event to the
context's task. The gritz task isn't stopped: a run in progress carries on, and
the coding agent reads the cancel when the task next runs. Its
`update_a2a_task` on a canceled A2A task fails. A cancel that reaches no task
still cancels the A2A task. Cancelling a finished A2A task is refused with
`-32002`.

### Permissions

`SendMessage` and `CancelTask` need a key or token that can create events,
`GetTask` one that can read them. Without that permission the endpoint answers
HTTP `403`. An organisation's API keys and its members' OAuth tokens have both.

## States

| State | Finished | Set by |
| --- | --- | --- |
| `TASK_STATE_WORKING` | no | Starting the A2A task; a message to an `input-required` one; the coding agent saying it is [waiting](#waiting). |
| `TASK_STATE_INPUT_REQUIRED` | no | The coding agent, asking the client something. Its status message is the question. |
| `TASK_STATE_COMPLETED` | yes | The coding agent. Its status message is the result. |
| `TASK_STATE_REJECTED` | yes | The coding agent, declining the work. |
| `TASK_STATE_FAILED` | yes | The coding agent; gritz, when the message reached no task, the agent [stopped without reporting](#when-the-agent-stops-without-reporting), or the gritz task [failed or was archived](#failing-cancelling-and-archiving-the-gritz-task). |
| `TASK_STATE_CANCELED` | yes | The client's `CancelTask`, and nothing else. |

A finished A2A task never changes again. Sandboxes starting and stopping don't
move an A2A task, so none is ever `submitted`, and none is `auth-required`.

## What the coding agent sees

Each message and cancel arrives on the gritz task as an `a2a` event, shown on
its timeline and in the coding agent's prompt like any other event, with the
A2A task's `a2a_task_id` and the `context_id` in its details. The coding agent
reports on each A2A task with
[`update_a2a_task`](/using/agent-tools/#update_a2a_task): `completed`, `failed`,
`rejected` or `input-required`, or `waiting`, each with a message for the
client.

Each open A2A task has one gritz task responsible for it: the task the message
created, or else the one it was delivered to, the oldest when several tasks
hold a link to the context. A task may report on an A2A task when it is
responsible for it or holds an enabled link to its context, and reporting makes
it the responsible task. Only the responsible task is restarted for an A2A task,
or fails it, as described below. A task that
[disables](/using/agent-tools/#disable_link) its context link stops receiving
the context's messages and releases its claim, so the next message creates a new
task, but it stays responsible for the A2A tasks it had: it should report on
them first.

A task created another way, such as by hand or from a schedule, can join a
context with [`create_link`](/using/agent-tools/#create_link) and an A2A: Context
kind of its agent, given the URL `urn:gritz:a2a:context:<contextId>`. A client
can then send messages to that context. An A2A: Context kind's
[autolinks](/concepts/agents/#autolinks) link every task of the agent to the
contexts they list.

### Waiting

An A2A task can take longer than a run, such as one that opens a pull request
and is done when it merges. Before it stops, the coding agent reports it as
`waiting`, with what it is waiting for. The A2A task stays
`TASK_STATE_WORKING`, and the client sees the reason as its status message.

A wait counts only for the run that declared it. Every run, the coding agent
has to report each A2A task again before it stops, `waiting` included. gritz
doesn't check that anything will wake the task: give it a link that wakes it,
such as a pull request link from [`create_link`](/using/agent-tools/#create_link).

### When the agent stops without reporting

When a run of the gritz task ends normally and an A2A task it is responsible
for is still `working` with no wait declared in that run, gritz starts the task
again at once. The new run gets an `a2a` `unreported` event for that A2A task:
"Your run ended without reporting on this A2A task (reminder 1 of 2)". The
restarted run also gets an event for each A2A task the ended run declared a wait
on, saying its wait lapsed and must be declared again.

Each A2A task gets two reminders. When a third run in a row ends without a
report on it, it fails with the status message `agent stopped without
finishing`, and the gritz task completes unless another A2A task restarts it.
Any report on the A2A task, or a client message to it, starts its count
again.

An A2A task in `input-required` isn't checked: it waits for the client.

A [shell](/using/cli/#gritz-shell) opened in the task's sandbox is a run too.
Closing it on a task with `working` A2A tasks, waiting or not, restarts the
coding agent once, to report on them again.

## Failing, cancelling and archiving the gritz task

What happens to the gritz task decides what happens to its open A2A tasks,
`working` or `input-required`:

- **The gritz task fails**: they fail, with the status message `the gritz task
  working on this failed`. Restarting the task doesn't reopen them; the client
  sends the work again.
- **The gritz task is archived**, by hand or by
  [auto-archive](/concepts/tasks/#auto-archive): they fail, with the status
  message `the gritz task working on this was archived`. Unarchiving doesn't
  reopen them. Auto-archive counts from the task's last change, so a task
  waiting for something longer than its delay fails its A2A tasks: set the
  agent's delay longer than its tasks wait, or leave it at never.
- **The gritz task is cancelled**: they stay open. Restarting the task lets the
  coding agent carry on, and its next run is checked as usual.

## Not supported

- Streaming (`SendStreamingMessage`, `SubscribeToTask`) and `ListTasks` return
  `-32004`.
- Push notifications return `-32003`.
- `GetExtendedAgentCard` returns `-32007`.
- File (`raw`, `url`) and `data` parts return `-32005`.
- `SendMessage` never waits for a result, and `history` is always empty.
- Message `metadata`, `referenceTaskIds`, `configuration` and `tenant` are
  ignored.
- Only the JSON-RPC binding of A2A 1.0 is served.

## Errors

Errors carry a `google.rpc.ErrorInfo` in `error.data`, with the A2A reason, such
as `TASK_NOT_FOUND`, and the domain `a2a-protocol.org`.

| Code or status | Cause |
| --- | --- |
| HTTP `401` | No token, or an invalid or expired one. |
| HTTP `403` | The token can't create events (`SendMessage`, `CancelTask`) or read them (`GetTask`). |
| HTTP `404` | The agent isn't published, or the path's organisation isn't the token's. |
| `-32001` | No such A2A task for this agent. |
| `-32002` | `CancelTask` on a finished A2A task. |
| `-32003` | A push notification method. |
| `-32004` | `SendMessage` to a finished A2A task, or a method gritz doesn't support. |
| `-32005` | A part that isn't text. |
| `-32009` | No `A2A-Version: 1.0` header. |
| `-32602` | A message without parts or `messageId`, with a role other than `ROLE_USER`, a malformed `contextId`, or a `contextId` that isn't its A2A task's. |
| `-32603` | A follow-up message that reached no task, or an internal error. Nothing was changed. |
| `-32700`, `-32600`, `-32601` | The standard JSON-RPC errors: a body that isn't JSON, a request that isn't JSON-RPC 2.0, an unknown method. |
