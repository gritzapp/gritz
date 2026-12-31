---
title: gritzrpc
description: The protocol between gritz and a gritzrpc agent, newline-delimited JSON-RPC 2.0 over the agent's stdio, with its two methods, their JSON, cancellation, event redelivery and protocol versions.
sidebar:
  order: 5
---

gritzrpc is the protocol gritz speaks to a workspace agent of
[`type: gritzrpc`](/operators/workspaces-yaml/#gritzrpc-agent): your own
program, run once per run of a task. gritz sends it one request carrying the
task, the typed events that started the run and the agent's MCP servers; the
program does its work, writes its log to stderr, and its response ends the
run.

The protocol only starts and ends runs. Everything the agent does to its task
(replying, creating and disabling links, renaming the task)
goes through the `gritz` MCP server, whose config arrives in `run/start`. See
[Agent tools](/using/agent-tools/).

## Transport

- gritz starts the workspace's `gritzrpc.command` with `gritzrpc.args`, in its
  own process group. The working directory is the agent `cwd`, and the
  environment is the same one the other agents get (see
  [Environment](/operators/workspaces-yaml/#environment)), secrets included.
- **stdin** carries messages from gritz to the agent.
- **stdout** carries messages from the agent to gritz, and nothing else.
- **stderr** is free-form. It goes to the task's log as written, with
  [secrets](/operators/secrets/) masked in the shipped copy.

Each message is one JSON-RPC 2.0 object, encoded on a single line and ended
with `\n`. There are no `Content-Length` headers, and no limit on a line's
length. JSON escapes newlines inside strings, so a message never spans lines.

A new process starts for every run, and it handles exactly one `run/start`.
Once the agent has responded, gritz closes its stdin, and the agent should
exit. If it is still running 5 seconds later, gritz sends SIGTERM to its
process group, and SIGKILL 5 seconds after that.

### stdout is strict

Every line the agent writes to stdout must be a JSON-RPC 2.0 message: a JSON
object whose `jsonrpc` is `"2.0"`. Any other line fails the run with

```
gritzrpc agent: invalid stdout line: <line>
```

with the line cut to its first 256 bytes, and gritz stops the agent as on
[cancel](#cancellation). A stray `console.log` from a dependency is enough, so
send diagnostics to stderr. Once the agent
has responded, an invalid line is only logged as a warning.

## Methods

| Direction | Method | Kind | Purpose |
| --- | --- | --- | --- |
| gritz → agent | [`run/start`](#runstart) | request | Start the run. The response ends it. |
| gritz → agent | [`run/cancel`](#runcancel) | notification | Ask the agent to stop gracefully. |

The agent sends nothing but its response to `run/start`.

### `run/start`

The first message on stdin, always with `id` `1`. Shown here over several lines
for reading; on the wire it is one line.

```json
{"jsonrpc":"2.0","id":1,"method":"run/start","params":{
  "protocolVersion": 2,
  "resume": false,
  "cwd": "/workspace",
  "task": {…},
  "events": […],
  "links": […],
  "mcpServers": {…}
}}
```

| Field | |
| --- | --- |
| `protocolVersion` | The protocol's version, `2`. An agent that doesn't support it responds with error code `-32000`. See [Protocol versions](#protocol-versions). |
| `resume` | `false` on the task's first run, and on the first run after a [sandbox reset](/concepts/tasks/#resetting-the-sandbox). It stays `false` until a run succeeds, and is `true` on every run after that, wakes and restarts alike. |
| `cwd` | The agent's working directory, the expanded agent `cwd`. |
| `task` | The [task](#task). |
| `events` | The [events](#events) this run is for, oldest first. Empty on a run with nothing new, such as a restart. |
| `links` | The task's active [links](#links), oldest first. Sent only while `resume` is `false`, empty when the task has none; absent when `resume` is `true`. |
| `mcpServers` | The agent's MCP servers by name: the workspace's [`mcp_servers`](/operators/workspaces-yaml/#mcp_servers) and the `gritz` server. Each has `type` and, as for the workspace config, `command`, `args` and `env`, or `url` and `headers`. |

Every field but `links` is always present, and `events`, `links` when sent,
`mcpServers` and the task's `variables` are never `null`. IDs are JSON numbers,
and timestamps RFC 3339 strings in UTC.

On the first run, `events` and `links` together are the task's brief: the
agent learns its whole task from them. On a wake, `events` holds the events
that woke the task, such as an `external` event for a review comment on a pull
request the task subscribed to. On a resumed run `links` is absent, so an
agent that needs its links later keeps them from the first run.

Ignore fields you don't know, and skip events whose `type` you don't know: new
fields and event types don't change `protocolVersion`.

#### Task

```json
{"id":2283,"name":"Ship the release","url":"https://gritz.dev/ui/tasks/2283?org=12","variables":{"BRANCH":"main"}}
```

| Field | |
| --- | --- |
| `id` | The task's ID. |
| `name` | The task's name, possibly empty. |
| `url` | The task's page in the web UI. |
| `variables` | The task's [variables](/operators/workspaces-yaml/#variables) by name, the same ones its sandbox has as `GRITZ_VAR_<name>`. `{}` when there are none. |

#### Events

```json
{"id":9101,"createdAt":"2026-11-02T19:50:00Z","type":"message","message":{…}}
```

| Field | |
| --- | --- |
| `id` | The event's ID, unique and increasing within the task. [Deduplicate](#events-are-delivered-at-least-once) by it. |
| `createdAt` | When gritz recorded the event. |
| `type` | `message` or `external`, and the key of the object holding the event's payload. Exactly one payload key is set, the one `type` names. |

##### `message`

Text written to the task: by a user, by the trigger that created it, or by the
caller of an [A2A](/integrations/a2a/) task. The task's own replies are never
sent to it.

```json
{"text":"Open a PR that bumps the version.","from":{"kind":"user","name":"Ada Lovelace"}}
```

| Field | |
| --- | --- |
| `text` | The message. |
| `from` | Who wrote it. Omitted when gritz didn't record an author. |
| `from.kind` | `user`, `router` for the prompts of the trigger that created the task, or `a2a` for an A2A caller. Skip a kind you don't know. |
| `from.name` | The user's name. Only for `user`. |
| `from.taskId`, `from.agentId` | The calling gritz task and its agent. Only for an `a2a` caller that is a gritz task. |
| `details` | Extra context from whoever wrote it, string to string. A message of an A2A task carries `a2a_task_id`, which the [`update_a2a_task`](/using/agent-tools/#update_a2a_task) tool takes, and `context_id`. Omitted when there is none. |

##### `external`

An event from an integration or a [custom source](/integrations/custom-events/),
delivered because it created the task or matched one of its links.

```json
{"source":"github","type":"pull_request_review_comment","description":"review comment",
 "url":"https://github.com/acme/app/pull/14#discussion_r1","details":{"path":"main.go","line":"12"}}
```

| Field | |
| --- | --- |
| `source` | Where the event came from, such as `github`, `jira` or a custom source. |
| `type` | The event's type within its source. See [Event types](/reference/event-types/). |
| `description` | A one-line summary. |
| `url` | The resource the event is about. |
| `details` | Extra context defined by the source, string to string. Omitted when there is none. |
| `data` | The event's content as the source sent it, as a string. Omitted when empty. |

#### Links

```json
{"id":881,"kind":"github.pr","url":"https://github.com/acme/app/pull/14","title":"Bump version","relevance":"The release PR"}
```

| Field | |
| --- | --- |
| `id` | The link's ID, the one [`disable_link`](/using/agent-tools/#disable_link) takes. |
| `kind` | The [link kind](/concepts/agents/#link-kinds) of the task's agent the link was created with. |
| `url` | The resource's canonical URL. |
| `title` | The display title, possibly empty. |
| `relevance` | Why the resource matters to the task, as given to `create_link`. |

A disabled link is left out.

#### Result

A successful response ends the run successfully:

```json
{"jsonrpc":"2.0","id":1,"result":{}}
```

The result has no fields; gritz ignores any it carries. Success means this
run's work is done, which includes a workflow that is now suspended until an
event arrives. The task is completed, and a subscribed link wakes it with a
new run when a matching event comes in.

#### Error

An error response fails the run:

```json
{"jsonrpc":"2.0","id":1,"error":{"code":-32001,"message":"step deploy failed","data":{"step":"deploy"}}}
```

The run's error, shown on the task's timeline, is
`gritzrpc agent: step deploy failed (code -32001)`. `data`, if present, is
written to the task's log. Apart from `-32000`, an unsupported
`protocolVersion`, the codes are yours to choose; gritz doesn't interpret them.

### `run/cancel`

```json
{"jsonrpc":"2.0","method":"run/cancel"}
```

No params. gritz sends it when the task is cancelled or restarted, when the
sandbox shuts down, and when the agent writes an invalid stdout line. The agent should wind
down, checkpointing a workflow for example, respond to `run/start` with a
result or an error, and exit. See [Cancellation](#cancellation).

### Anything else

- A request from the agent, any message with both `id` and `method`, gets a
  `-32601` method-not-found error: gritz offers no methods.
- A notification, a response with an `id` other than `1`, or a second
  response is logged as a warning and ignored.
- If the agent exits without responding to `run/start`, the run fails with
  `gritzrpc agent exited without responding: <exit status>`.
- If the agent responds and then exits with a non-zero status, the response
  stands, and the exit status is logged as a warning.

## Cancellation

When a run is cancelled, gritz:

1. Sends `run/cancel`.
2. Sends SIGTERM to the agent's process group if it is still running 10 seconds
   later.
3. Sends SIGKILL to the group 5 seconds after that.

A cancelled run never counts as successful, whatever the agent responded,
including a successful result sent before it exited. Its events are delivered
again on the next run.

An invalid stdout line stops the agent the same way, and the run fails with
that line's error.

## Events are delivered at least once

gritz records a run's events as handled only after the run succeeds. When a run
fails, is cancelled, or its sandbox dies, the next run receives the same events
again, followed by any new ones. Rarely, an event is delivered again even after
a successful response.

**Deduplicate by event `id`.** A workflow resumed twice with the same event has
to recognise the second time as already applied, for example by saving the ids
of the events it handled next to its own state.

## State between runs

The process is new on every run, so an agent that has to remember something
from one run to the next saves it itself: in the sandbox, or in an external
database. A task's sandbox and its files are kept between runs, until the
sandbox is [reset](/concepts/tasks/#resetting-the-sandbox) or
[gone](/concepts/tasks/#a-gone-sandbox).

## Protocol versions

gritz sends version 2, described on this page, unless the workspace sets
[`gritzrpc.protocol`](/operators/workspaces-yaml/#gritzrpc-agent). An agent
written for version 1 needs `protocol: 1` to keep receiving the version 1
`run/start`, which has a different task, event and link shape. Version 1 is
for those agents only; write a new agent against version 2.
