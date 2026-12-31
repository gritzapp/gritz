---
title: 'gritzrpc protocol v2'
description: gritzrpc v1 sends gritz.v1 protobuf messages as protojson, so every change to those protos changes the protocol a custom agent parses without its version changing.
---

Issue: https://github.com/gritzapp/gritz/issues/2821

## Problem

[gritzrpc](/proposals/implemented/gritzrpc/) is the protocol the driver
speaks to a workspace agent of `type: gritzrpc`, documented for agent authors
in [the gritzrpc reference](/reference/gritzrpc/). Its `run/start` carries the
task, the run's events and the task's links as the gritz.v1 `Task`, `Event`
and `TaskLink` messages, encoded with protojson
([`gritzrpc.StartParams.MarshalJSON`](https://github.com/gritzapp/gritz/blob/master/internal/runner/agent/gritzrpc/gritzrpc.go)).

So the wire format is whatever `proto/gritz/v1/gritz.proto` says today. Any
change to those three messages changes what a user's agent receives, and
nothing in gritzrpc changes with it: not the package, not `ProtocolVersion`.
That has already happened. v5.10.0 sent the brief as `instruction` events;
master sends `message` events with an `actor` (#2680 to #2690), and both say
`protocolVersion: 1`. An agent written against v5.10.0 skips every message
as an unknown event kind, and so never learns its task.

protojson also puts proto conventions and server internals into a protocol
meant for hand-written agents: 64-bit ids as JSON strings, enum value names
such as `TASK_STATUS_RUNNING`, zero values left out, and fields no agent needs
(`version`, `runner`, `status`, `wake`, `claim`, `badgeUrl`).

## Design

gritzrpc v2 owns its JSON. `internal/runner/agent/gritzrpc` defines every type
that goes on the wire as a plain Go struct with `json` tags, and no longer
imports `gritzv1` or `protojson`. The driver maps the gritz.v1 messages it
holds to those types explicitly, field by field. A change to the protos then
changes the protocol only if someone changes the mapping, and the mapping lives
next to `ProtocolVersion`.

What stays as in v1:

- **Transport.** One process per run, newline-delimited JSON-RPC 2.0 over
  stdio, exactly as described under
  [Transport](/reference/gritzrpc/#transport). gritz sends `run/start` and
  `run/cancel`; the agent sends only its response to `run/start`, which ends
  the run.
- **Strict stdout.** Any stdout line that isn't a JSON-RPC 2.0 message fails
  the run, as in [v1](/reference/gritzrpc/#stdout-is-strict).
- **Result and errors.** An empty result ends the run successfully; an error
  fails it. `-32000` means the agent doesn't support `protocolVersion`; other
  codes are the agent's own.
- **Cancellation.** `run/cancel`, SIGTERM to the process group 10 seconds
  later, SIGKILL 5 seconds after that, and a cancelled run never succeeds. On
  a response, stdin is closed and the agent has 5 seconds to exit.
- **Delivery.** Events are delivered at least once; agents deduplicate by
  event `id`.
- **`mcpServers`**, unchanged.
- **Forward compatibility.** Agents ignore fields they don't know and skip
  events whose `type` they don't know. Neither is a version bump.

What changes:

- `protocolVersion` is `2`.
- `task`, `events` and `links` have the shapes below, which belong to
  gritzrpc.
- IDs are JSON numbers.
- `links` carries the task's active links on every run.
- There is no `log` method. stderr is the agent's log.

### No `log` method

v1's `log` notification wrote a structured line, with a level and attributes,
to the driver log. v2 drops it: stderr already reaches the task's log as
written, with secrets masked in the shipped copy, and is what every language
and logging library writes to without help. A `log` notification sent to a v2
gritz is an unknown notification: logged as a warning and ignored, like any
other.

Log lines carry no levels. An agent that wants them writes them into the line
itself, in whatever format it likes.

### `run/start`

```json
{"jsonrpc":"2.0","id":1,"method":"run/start","params":{
  "protocolVersion": 2,
  "resume": true,
  "cwd": "/workspace",
  "task": {…},
  "events": […],
  "links": […],
  "mcpServers": {…}
}}
```

| Field | |
| --- | --- |
| `protocolVersion` | `2`. |
| `resume` | As in v1: `false` on the task's first run and on the first run after a sandbox reset, until a run succeeds; `true` after that. It no longer affects `links`. |
| `cwd` | The expanded agent `cwd`, also the process's working directory. |
| `task` | The [task](#task). |
| `events` | The [events](#events) this run is for, oldest first. Always present, empty on a run with nothing new. |
| `links` | The task's active [links](#links), oldest first. Always present, empty when there are none. |
| `mcpServers` | As in v1: the agent's MCP servers by name, the `gritz` server included. |

Every field of `run/start` is always present, so an agent never has to tell a
missing list from an empty one.

### Task

```json
{"id": 2283, "name": "Ship the release", "url": "https://gritz.dev/ui/tasks/2283?org=12", "variables": {"repo": "acme/app"}}
```

| Field | |
| --- | --- |
| `id` | The task's ID. |
| `name` | The task's name, possibly empty. |
| `url` | The task's page in the web UI. |
| `variables` | The task's variables by name, the same ones its sandbox has as `GRITZ_VAR_<name>`. Always present, `{}` when there are none. |

### Events

Every event has the same three fields, and the object named by its `type`:

```json
{"id": 9101, "type": "message", "createdAt": "2026-11-02T19:50:00Z", "message": {"text": "Open a PR", "from": {"kind": "user", "name": "Ada"}}}
```

| Field | |
| --- | --- |
| `id` | The event's ID, unique and increasing within the task. Deduplicate by it. |
| `createdAt` | When gritz recorded the event, RFC 3339 in UTC. |
| `type` | `message` or `external`, and the key of the object that holds the event's payload. A later version may add types; skip an event whose `type` you don't know. |

Exactly one payload key is set, the one `type` names. `type` is there so an
agent can switch on one field rather than probe for keys.

#### `message`

Text written to the task: by a user, by the trigger that created it, or by
the other side of an [A2A](/proposals/draft/a2a-agents-calling-agents/) task.
The task's own replies are never sent to it.

| Field | |
| --- | --- |
| `text` | The message. |
| `from` | Who wrote it (below). |
| `details` | Extra context from whoever wrote it, string to string. Omitted when there is none. |

| `from` field | |
| --- | --- |
| `kind` | `user`, `router` (the prompts of the trigger that created the task), or `a2a` (the other side of an A2A task). A later version may add kinds. |
| `name` | The user's name. Only for `user`. |
| `taskId`, `agentId` | The calling gritz task and its agent. Only for an `a2a` caller that is a gritz task; omitted for an outside A2A client. |

A message of an A2A task carries the A2A task's ID in `details.a2a_task_id`,
with `context_id` beside it. The agent needs that ID to report on the A2A task
with the `update_a2a_task` tool of the `gritz` MCP server:

```json
{"text": "Summarise PR 14", "from": {"kind": "a2a", "taskId": 2290, "agentId": 7}, "details": {"a2a_task_id": "f3a…", "context_id": "c1"}}
```

#### `external`

An event from an integration (GitHub, Jira, PagerDuty) or a custom event,
delivered because it triggered the task or matched one of its links.

```json
{"source": "github", "type": "pull_request_review_comment", "description": "review comment", "url": "https://github.com/acme/app/pull/14#discussion_r1", "details": {"path": "main.go", "line": "12"}, "data": "…"}
```

| Field | |
| --- | --- |
| `source` | Where the event came from, such as `github`, `jira` or a custom source. |
| `type` | The event's type within its source, such as `pull_request_review_comment`. See [Event types](/reference/event-types/). |
| `description` | A one-line summary. |
| `url` | The resource the event is about. |
| `details` | Extra context defined by the source, string to string. Omitted when there is none. |
| `data` | The event's content as the source sent it, as a string. Omitted when empty. |

### Links

```json
{"id": 881, "kind": "github.pr", "url": "https://github.com/acme/app/pull/14", "title": "Bump version", "relevance": "The release PR"}
```

| Field | |
| --- | --- |
| `id` | The link's ID, the one `disable_link` takes. |
| `kind` | The link kind of the task's agent the link was created with. |
| `url` | The resource's canonical URL. |
| `title` | The display title, possibly empty. |
| `relevance` | Why the resource matters to the task, as given to `create_link`. |

`links` holds every active link on every run, wakes and restarts included, so
an agent resuming a workflow knows which resources it still watches without
keeping its own copy. A disabled link is left out: it receives no events and
holds no claim, so it is no longer part of the task's state.

### Mapping

The driver maps each value in `internal/runner/agent/gritzrpc.go`, the file
of `GritzRPCAgent`. Every field is set by name; nothing is copied by
reflection or re-encoding.

| gritzrpc | from |
| --- | --- |
| `Task.ID`, `Name`, `URL`, `Variables` | `gritzv1.Task.Id`, `Name`, `Url`, `Variables` |
| `Event.ID`, `CreatedAt` | `gritzv1.Event.Id`, `CreatedAt` |
| `Event.Type`, `Message` | `gritzv1.Event.GetMessage()` |
| `Message.Text`, `Details` | `MessagePayload.Text`, `Details` |
| `From.Kind`, `Name`, `TaskID`, `AgentID` | `MessagePayload.Actor.Kind`, `Name`, `TaskId`, `AgentId` |
| `Event.Type`, `External` | `gritzv1.Event.GetExternal()` |
| `External.*` | `ExternalPayload.Source`, `Type`, `Description`, `Url`, `Details`, `Data` |
| `Link.*` | `gritzv1.TaskLink.Id`, `Kind`, `Url`, `Title`, `Relevance` |

The events the driver hands an agent are exactly those `model.ToAgent`
accepts: inbound messages and external events. Any other payload reaching the
mapping is a broken invariant, so `gritzrpcEvent` panics on it rather than
skipping it. When gritz.v1 gains a new payload that should reach agents, the
panic is what makes the change add a gritzrpc type, and that is the moment to
decide whether it bumps the protocol.

### Links on every run

Today `Driver.runAgent` calls `ListLinks` only on the first run, because only
the first-run prompt renders links. v2 needs them on every run, so the driver
calls `ListLinks` on every run and puts the links in `Turn.Links`. The other
agents are unaffected: `agentprompt.Render` renders links only in its first-run
branch, and keeps receiving them there. `GritzRPCAgent` drops the links with a
`DisabledAt` and maps the rest.

This adds one `ListLinks` call per run for every agent type. It is one indexed
query per run, against a run that starts a process and usually an LLM
session; a type check in the driver to skip it for other agents would be a
second code path for no measurable saving.

### Compat numbers

gritzrpc is neither a gritz.v1 RPC nor the driver.v1 `Run` stream, so v2
bumps no [compat number](https://github.com/gritzapp/gritz/tree/master/internal/compat).
The party that lags is the user's agent, and `protocolVersion` is what tells
it: an agent built for v1 should answer `-32000`. One that ignores the field
reads a v2 `run/start` as best it can, which is the open question below.

### API

```go
// Package gritzrpc defines the wire types of gritzrpc, the newline-delimited
// JSON-RPC 2.0 protocol the driver speaks to a custom agent over its stdio.
// The types are the protocol: they don't depend on the gritz API's protos.
package gritzrpc // github.com/gritzapp/gritz/internal/runner/agent/gritzrpc

// ProtocolVersion is the version sent in every run/start. // changed: was 1
const ProtocolVersion = 2

// MethodLog // removed

// Event types. // new
const (
	// EventTypeMessage is an event whose payload is a Message.
	EventTypeMessage = "message"
	// EventTypeExternal is an event whose payload is an External.
	EventTypeExternal = "external"
)

// StartParams are the params of run/start. // changed: plain JSON, no protojson
type StartParams struct {
	ProtocolVersion int                  `json:"protocolVersion"`
	Resume          bool                 `json:"resume"`
	Cwd             string               `json:"cwd"`
	Task            Task                 `json:"task"`
	Events          []Event              `json:"events"`
	Links           []Link               `json:"links"`
	McpServers      map[string]McpServer `json:"mcpServers"`
}

// StartParams.MarshalJSON, StartParams.UnmarshalJSON // removed

// Task is the task the run belongs to. // new
type Task struct {
	ID        int64             `json:"id"`
	Name      string            `json:"name"`
	URL       string            `json:"url"`
	Variables map[string]string `json:"variables"`
}

// Event is one event of the run; Type names its one set payload. // new
type Event struct {
	ID        int64     `json:"id"`
	CreatedAt time.Time `json:"createdAt"`
	Type      string    `json:"type"`
	Message   *Message  `json:"message,omitempty"`
	External  *External `json:"external,omitempty"`
}

// Message is text written to the task. // new
type Message struct {
	Text    string            `json:"text"`
	From    From              `json:"from"`
	Details map[string]string `json:"details,omitempty"`
}

// From is who wrote a message. // new
type From struct {
	Kind    string `json:"kind"`
	Name    string `json:"name,omitempty"`
	TaskID  int64  `json:"taskId,omitempty"`
	AgentID int64  `json:"agentId,omitempty"`
}

// External is an event from an integration or a custom source. // new
type External struct {
	Source      string            `json:"source"`
	Type        string            `json:"type"`
	Description string            `json:"description"`
	URL         string            `json:"url"`
	Details     map[string]string `json:"details,omitempty"`
	Data        string            `json:"data,omitempty"`
}

// Link is one of the task's active links. // new
type Link struct {
	ID        int64  `json:"id"`
	Kind      string `json:"kind"`
	URL       string `json:"url"`
	Title     string `json:"title"`
	Relevance string `json:"relevance"`
}

// LogParams // removed
```

`Message`, `Error`, `McpServer`, the method and error-code constants are
unchanged. The JSON-RPC envelope keeps the name `Message`; the payload type
above is named after the event type it carries, so the package has two
`Message`-like names. If that reads badly in review, the envelope becomes
`Frame` in the same PR.

```go
package agent // github.com/gritzapp/gritz/internal/runner/agent

type Turn struct {
	// ...
	// Links are the task's links, disabled ones included. // changed: was nil unless first run
	Links []*gritzv1.TaskLink
}
```

The mapping functions in `agent/gritzrpc.go` are unexported:
`gritzrpcTask(*gritzv1.Task) gritzrpc.Task`,
`gritzrpcEvent(*gritzv1.Event) gritzrpc.Event` (panics on a payload other than
a message or an external event) and
`gritzrpcLinks([]*gritzv1.TaskLink) []gritzrpc.Link` (drops disabled links).

**How it fits:** `Driver.runAgent` reads the run's events, lists the task's
links on every run, renders the prompt (links only on the first run, as now)
and calls `Agent.Prompt` with a `Turn`. `GritzRPCAgent.Prompt` maps
`turn.Task`, `turn.Events` and `turn.Links` into a `gritzrpc.StartParams`,
encodes it with `encoding/json` and writes `run/start`. Its stdout handling
loses the `log` case, so a `log` notification falls through to the
unknown-notification warning. The test agent in `agent/gritzrpc_test.go`
decodes `StartParams` with the same types.

## Implementation Plan

1. **Links on every run.** Delivers: `Driver.runAgent` calls `ListLinks` on
   every run and passes the links in `Turn.Links`; `agentprompt.Render` still
   gets them (and the link kinds) only when `!cfg.Started`. `GritzRPCAgent`
   keeps v1 behaviour by sending `Links` only when `!turn.Resume`. No
   behaviour change for any agent. Depends on: nothing. Verifiable by: the
   existing driver and agent tests; the prompt golden tests don't change.
2. **gritzrpc v2.** Delivers: the wire types above, `ProtocolVersion = 2`,
   the removal of `MethodLog`, `LogParams`, the protojson marshalling and the
   `gritzv1` import from `internal/runner/agent/gritzrpc`; the mapping
   functions and active links on every run in `GritzRPCAgent`; the dropped
   `log` handling. The test agent's `ok` scenario stops sending `log`, and the
   driver test checks the v2 `run/start` it recorded: numeric ids, a
   `message` event with `type` and `from`, and links on a resumed run with a
   disabled link left out. Depends on: (1). Verifiable by: the gritzrpc
   package's round-trip test and the driver test; `go list -deps` of the
   `gritzrpc` package no longer includes `gritzv1`.
3. **Docs.** Delivers: [the gritzrpc reference](/reference/gritzrpc/)
   rewritten for v2: the `log` method and the protojson section gone, the
   task, event and link shapes in their place, `links` on every run. Depends
   on: (2) on `master`. Verifiable by: `cd docs && pnpm build`.

## Trade-offs

- **Own types vs a pinned proto.** A separate, frozen `gritzrpc.v1` proto
  package would keep protojson and generated types, and break only when
  edited. But it keeps protojson's conventions (string ids, omitted zero
  values, enum names), and generating types for agent authors in other
  languages was never the plan. Hand-written Go structs with a table in the
  docs are what an agent author reads anyway.
- **Explicit mapping vs reflection or re-encoding.** Converting through
  protojson and filtering keys, or copying by field name with reflection,
  would be shorter but would let a renamed or new proto field reach the wire
  silently, which is the bug this proposal fixes.
- **`type` plus a nested object vs a flat event.** A flat event (`type`,
  `text`, `from` at the top level) would be shorter, but its fields would
  depend on `type`, and the external event's own `type` would collide with it.
  A nested object per type keeps each payload's fields together and lets a
  new type add fields without touching the others.
- **Links on every run vs first run only.** The first-run-only rule came from
  the prompt, where repeating the links on every wake would bloat it. A
  program has no such cost, and reading the current links from `run/start` is
  simpler than calling `ListLinks` through the MCP server or keeping state
  that can drift from gritz's.
- **No `log` method.** Structured logs with levels were the only thing `log`
  added over stderr, and the driver log is read by people, in the web UI or
  with `gritz logs`, not queried by level. Dropping it leaves one way to log
  and one less thing for an SDK to wrap.

## Open Questions

- **v1 compatibility.** One existing user runs an agent written against the
  original v1, with `instruction` events. It needs to keep working through or
  after the switch to v2: a per-workspace protocol version, a v1 encoder kept
  for a while, a coordinated upgrade of that agent, or something else. This
  proposal designs v2 in isolation and leaves that decision open.
- **Messages with no recorded author.** `Actor.kind` is empty for messages
  written before messages carried an actor. Such a message maps to
  `"from": {"kind": ""}`. Should the mapping drop `kind` when empty, or the
  next migration give those messages an actor?
