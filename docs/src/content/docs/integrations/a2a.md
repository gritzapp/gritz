---
title: A2A
description: Publish a gritz agent to outside A2A clients, so an agent or platform outside gritz can hand it work over the Agent2Agent protocol and poll the outcome; the agent setting, the endpoint and agent card, which task each message reaches, and what happens to an A2A task as its gritz task runs.
sidebar:
  order: 6
---

:::caution[Experimental]
A2A support is experimental. The endpoint, the agent setup and the tool the
coding agent uses may change in ways that break existing clients and agents.
:::

gritz can serve an [agent](/concepts/agents/) over
[A2A](https://a2a-protocol.org) (Agent2Agent) 1.0, so an agent or platform
outside gritz can hand it work and poll until it is done. A client's messages
go straight to the agent's tasks: the agent's triggers and link kinds play no
part.

This page is about those outside clients. Tasks of the organisation's own
agents hand each other work with the same A2A tasks, without publishing; see
[Calling other agents](/concepts/agents/#calling-other-agents).

An A2A task and a gritz task are different things:

| A2A | gritz |
| --- | --- |
| Agent | A gritz agent with **Publish over A2A** on. |
| Context (`contextId`) | A gritz task. Every gritz task has a context ID, which gritz gives it when the task is created and which never changes. |
| Task (`id`) | An **A2A task**: one unit of work in a context, with its own state. One gritz task works on it, and its coding agent reports on it. |
| Message | A message from the **A2A client** on the gritz task. |
| `CancelTask` | An `a2a` `cancel` event on the gritz task. |

A gritz task lives through many messages and runs, and finishes each time a run
ends. An A2A task ends once: when the coding agent says it is done, failed or
needs input, its state changes, and the client reads it with `GetTask`. A gritz
task can serve several A2A tasks of its context, one per message that starts
one, and one A2A task can span several runs, such as one that opens a pull
request and finishes when it merges.

## 1. Publish an agent

Open the agent on the **Agents** page, or add one with **+ Agent**, and turn on
**Publish over A2A** in its **A2A** section. Then:

- **Prompt**: the first message of every task A2A creates, before the client's
  message. Tell the coding agent it is serving an A2A client, such as "You are
  serving an A2A client. Each of its messages names an A2A task in its details.
  Before you stop, report every A2A task with update_a2a_task."
- **Auto-archive**: longer than the agent's tasks may wait for something, or
  never. See [Archiving](#failing-cancelling-and-archiving-the-gritz-task).

Save it, and the section shows the agent's **Agent card URL**, which you give to
clients. The agent's triggers, link kinds and schedules keep working as usual.
Its tasks report with the [`update_a2a_task`](/using/agent-tools/#update_a2a_task)
tool, which every task has.

With the [MCP tools](/integrations/mcp/#agents), `put_agent` takes the same
setting as `a2a`:

```json
{
  "name": "fixer",
  "runner": "default",
  "workspace": "fixer",
  "prompt": "You are serving an A2A client. Each of its messages names an A2A task in its details. Before you stop, report every A2A task with update_a2a_task.",
  "auto_archive": "0s",
  "a2a": true
}
```

Turning the setting off unpublishes the agent: its card and endpoint answer
`404`, so its clients can no longer poll or answer the A2A tasks still open.
Its tasks keep reporting on them. Other agents' tasks can call it whether it is
published or not.

## 2. Connect a client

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

The agent's page shows this URL as its **Agent card URL** once
**Publish over A2A** is saved on. Both return `404` for an agent that isn't
published: an unknown or deleted agent, one with **Publish over A2A** off, or
one in another organisation than the caller's.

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
      "contextId": "0b9d4c1e-5a7f-4c3e-9d2b-6f1e8a4c7b35",
      "status": {"state": "TASK_STATE_WORKING", "timestamp": "2026-12-29T22:34:38.979Z"}
    }
  }
}
```

- `messageId` and `role` `ROLE_USER` are required.
- `contextId` is optional. Without one, the message creates a gritz task, and
  the response carries that task's context ID. With one, it goes to the task
  with that context ID. Clients can't choose context IDs: gritz generates them.
- Only `text` parts are accepted. Several are joined with blank lines into the
  message's text.
- The message reaches its task, or creates one, before the response
  is sent. See [Which task a message reaches](#which-task-a-message-reaches).

`SendMessage` returns at once, in `TASK_STATE_WORKING`, whatever the client asks
for: poll `GetTask` for the outcome. A retried request whose first attempt
succeeded starts a second A2A task: `messageId` isn't checked for repeats.

A message with the `taskId` of an open A2A task continues it, such as to answer
the agent's question. It reaches the gritz task working on the A2A task, and the
A2A task goes back to `working` with its status message cleared. The
`contextId` can be left out; if given, it must be the A2A task's. A message to a
finished A2A task is refused with `-32004`, without changing anything.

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
    "contextId": "0b9d4c1e-5a7f-4c3e-9d2b-6f1e8a4c7b35",
    "status": {
      "state": "TASK_STATE_INPUT_REQUIRED",
      "message": {
        "messageId": "ce2f203b-b69a-4d7f-b76d-c684e32a9eb6",
        "contextId": "0b9d4c1e-5a7f-4c3e-9d2b-6f1e8a4c7b35",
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
A2A task is found only under the agent it was sent to, and only if a client
sent it: one that another agent's task sent answers `-32001`.

### `CancelTask`

```json
{"jsonrpc": "2.0", "id": 3, "method": "CancelTask", "params": {"id": "f14e1b8c-faf5-4cca-8ba5-f016db5a67f4"}}
```

moves the A2A task to `canceled` at once, and adds a `cancel` event to the
gritz task working on it. The gritz task isn't stopped or woken: a run in
progress carries on, and the coding agent reads the cancel when the task next
runs. Its `update_a2a_task` on a canceled A2A task fails. Cancelling a finished
A2A task is refused with `-32002`.

A member can cancel an open A2A task the same way with **Cancel** on its page in
the Web UI; see [Following A2A tasks](#following-a2a-tasks).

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
| `TASK_STATE_FAILED` | yes | The coding agent; gritz, when the agent [stopped without reporting](#when-the-agent-stops-without-reporting), or the gritz task [failed or was archived](#failing-cancelling-and-archiving-the-gritz-task). |
| `TASK_STATE_CANCELED` | yes | The client's `CancelTask`, or a member's **Cancel** in the Web UI. |

A finished A2A task never changes again. Sandboxes starting and stopping don't
move an A2A task, so none is ever `submitted`, and none is `auth-required`.

## Which task a message reaches

Every message from a client wakes the gritz task it reaches. A running task
picks it up when its current run ends; a finished or cancelled one starts
again.

- **A message that continues an A2A task**, with its `taskId`, goes to the
  gritz task working on that A2A task.
- **A message that starts an A2A task with a `contextId`** goes to the gritz
  task with that context ID. It has to be an unarchived task of the agent the
  message is sent to; any other `contextId` is refused with `-32602`, and
  nothing changes.
- **A message without a `contextId`** creates a task of the agent. The task
  starts with the agent's prompt, followed by the client's message.

A `contextId` reaches any unarchived task of the agent, however it was
created: by a client, by hand, by a trigger, from a schedule or by another
task's call. A client learns a task's context ID from the response to the
message that created it, or from someone who has it: the task's coding agent
finds it in its prompt and can pass it on, and the [API](/reference/api/)
returns it as the task's `context_id`. Knowing a context ID gives no hold on
A2A tasks somebody else started: `GetTask`, `CancelTask` and messages with a
`taskId` reach only A2A tasks that clients of the agent sent.

## What the coding agent sees

Each client message arrives on the gritz task as a message from the A2A client,
shown on its timeline and in the coding agent's prompt with the A2A task's
`a2a_task_id` in its details. A cancel arrives as an `a2a`
`cancel` event with the same details. The coding agent reports on each A2A task
with [`update_a2a_task`](/using/agent-tools/#update_a2a_task): `completed`,
`failed`, `rejected` or `input-required`, or `waiting`, each with a message for
the client. Each report shows on the task's timeline.

Each A2A task has one gritz task working on it, the one its first message
reached, and it never moves to another. Only that task can report on it, is
restarted for it, or fails it, as described below. A task serves only the A2A
tasks sent to it: one created by hand, by a trigger or from a schedule serves
none until a message names its context ID.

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

When a run of the gritz task ends normally and an A2A task it works on is still
`working` with no wait declared in that run, gritz starts the task again at
once. The new run gets an `a2a` `unreported` event for that A2A task:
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
- **The gritz task is cancelled**: they stay open. Restarting the task, or a
  client's next message to it, lets the coding agent carry on, and its next run
  is checked as usual.

Each A2A task gritz fails, here or after the
[stop check](#when-the-agent-stops-without-reporting)'s reminders, is recorded
on the gritz task as an `a2a` `failed` event. It doesn't wake the task: the
coding agent reads it if the task runs again.

## Following A2A tasks

The **A2A** page of the [Web UI](/using/web-ui/#a2a-tasks) lists the
organisation's A2A tasks, newest first, each titled by its client's first
message, with its state, agent and gritz task. An A2A task's page shows its
state and status message, its whole first message, its context ID and how many
reminders the agent has had. While the A2A task is open, **Cancel** cancels it
as the client's [`CancelTask`](#canceltask) does: the gritz task carries on.

The list also has the A2A tasks other agents' tasks sent, with the sending
task in its **From** column, where a client's say **A2A client**.

On a gritz task's page, the **A2A** section of the sidebar lists the A2A tasks
it works on, and the timeline shows the client's messages, the agent's reports
with the state they set, and the cancels, reminders and failures, each linked to
its A2A task.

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
| `-32602` | A message without parts or `messageId`, with a role other than `ROLE_USER`, or with a `contextId` that is no task's, is an archived task's or another agent's task's, or isn't its A2A task's. |
| `-32603` | An internal error. Nothing was changed. |
| `-32700`, `-32600`, `-32601` | The standard JSON-RPC errors: a body that isn't JSON, a request that isn't JSON-RPC 2.0, an unknown method. |
