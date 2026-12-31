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

gritzrpc v2 owns its JSON. A new package, `gritzrpcv2`, defines every type
of `run/start` as a plain Go struct with `json` tags, and doesn't import
`gritzv1` or `protojson`. Another, `gritzrpcconv`, maps the gritz.v1 messages
the driver holds to those types explicitly, field by field. A change to the
protos then changes the protocol only if someone changes the mapping. The
process code moves out of the `agent` package into `gritzrpc`, which knows
neither the protos nor a protocol version (see [Packages](#packages)).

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
- **`links` only on a fresh session.** `links` is sent while `resume` is
  `false` and absent when it is `true`.
- **Forward compatibility.** Agents ignore fields they don't know and skip
  events whose `type` they don't know. Neither is a version bump.

What changes:

- `protocolVersion` is `2`.
- `task`, `events` and `links` have the shapes below, which belong to
  gritzrpc.
- IDs are JSON numbers.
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
| `protocolVersion` | `2`. |
| `resume` | As in v1: `false` on the task's first run and on the first run after a sandbox reset, until a run succeeds; `true` after that. While it is `false`, `links` is sent. |
| `cwd` | The expanded agent `cwd`, also the process's working directory. |
| `task` | The [task](#task). |
| `events` | The [events](#events) this run is for, oldest first. Always present, empty on a run with nothing new. |
| `links` | The task's active [links](#links), oldest first. Present only while `resume` is `false`, empty when there are none; absent when `resume` is `true`. |
| `mcpServers` | As in v1: the agent's MCP servers by name, the `gritz` server included. |

Every field of `run/start` except `links` is always present, and `events`,
`links` (when sent), `mcpServers` and the task's `variables` are never
`null`, so an agent never has to tell a missing list from an empty one: on a
fresh session `links` is there, and on a resumed one `resume` says it isn't.
`gritzrpcconv` guarantees this (see [Mapping](#mapping)).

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
| `from` | Who wrote it (below). Omitted when gritz didn't record an author, as for messages written before it did. |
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

As in v1, `links` is sent only on a fresh session, while `resume` is
`false`: together with `events` it is the task's brief. On a resumed run it is
absent, and an agent that needs its links later keeps them from the fresh
session. A disabled link is left out: it receives no events and holds no
claim, so it is no longer part of the task's state.

### Packages

```
internal/runner/agent/gritzrpc/
  gritzrpc.go      envelope, errors, method names
  run.go           the process code
  gritzrpcv1/      v1 StartParams, Task, Event, Link, McpServer, LogParams, as v5.10.0 sent them
  gritzrpcv2/      v2 StartParams, Task, Event, Link, McpServer, ProtocolVersion
  gritzrpcconv/    gritz.v1 protos -> gritzrpcv1, gritzrpcv2
```

- **`gritzrpc`** runs one agent process: spawn it, send `run/start`, read
  stdout strictly, cancel, return the outcome. It knows neither the protos nor
  a protocol version. It takes the `run/start` params as already-encoded JSON,
  and an optional handler for notifications from the agent. v2 passes no
  handler, so every notification is unknown: logged as a warning and ignored.
- **`gritzrpcv2`** is the v2 wire format and nothing else: types with `json`
  tags and `ProtocolVersion`. It imports only the standard library. Agent
  authors read it, and the test agent decodes `run/start` with it.
- **`gritzrpcconv`** maps the gritz.v1 messages to `gritzrpcv2`, and is the
  only package that imports both, and to `gritzrpcv1` (see
  [v1 compatibility](#v1-compatibility)). Dropping disabled links happens
  here.
- **`GritzRPCAgent`** in `agent` becomes glue: it converts its
  `agent.McpServer`s, calls `gritzrpcconv` for the version the workspace
  selects, encodes the params and calls `gritzrpc.Run`. `agent` imports the three packages, so none of them can
  import `agent`; `gritzrpc.Run` takes a `*slog.Logger` and a stderr writer
  rather than the `DriverLog`.

Splitting the process code from the wire types is what keeps the version out
of the process code: a second version is another `gritzrpcvN` package and
another set of `gritzrpcconv` functions, and the process code doesn't change.

### Mapping

`gritzrpcconv` sets every field by name; nothing is copied by reflection or
re-encoding.

| gritzrpcv2 | from |
| --- | --- |
| `Task.ID`, `Name`, `URL`, `Variables` | `gritzv1.Task.Id`, `Name`, `Url`, `Variables` |
| `Event.ID`, `CreatedAt` | `gritzv1.Event.Id`, `CreatedAt` |
| `Event.Type`, `Message` | `gritzv1.Event.GetMessage()` |
| `Message.Text`, `Details` | `MessagePayload.Text`, `Details` |
| `Message.From` | `MessagePayload.Actor`; nil when its `Kind` is empty |
| `From.Kind`, `Name`, `TaskID`, `AgentID` | `Actor.Kind`, `Name`, `TaskId`, `AgentId` |
| `Event.Type`, `External` | `gritzv1.Event.GetExternal()` |
| `External.*` | `ExternalPayload.Source`, `Type`, `Description`, `Url`, `Details`, `Data` |
| `Link.*` | `gritzv1.TaskLink.Id`, `Kind`, `Url`, `Title`, `Relevance`; links with a `DisabledAt` are dropped |
| `StartParams.Links` | nil when `resume` is true, so `omitzero` leaves it out |

**Never `null`.** `encoding/json` encodes a nil slice or map as `null`, and
the protos hand out nil for empty lists and maps. `gritzrpcconv.StartParams`
is the only way the driver builds `gritzrpcv2.StartParams`, and it builds
`Events`, `McpServers` and `Task.Variables` non-nil
(`[]gritzrpcv2.Event{}`, `map[string]string{}`) whatever it was given, and
`Links` non-nil when `resume` is false. When `resume` is true it leaves
`Links` nil, which the `omitzero` tag drops from the wire; `omitzero`, unlike
`omitempty`, keeps an empty non-nil slice as `[]`. This is what replaces v1's `MarshalJSON`, which forced `events` to `[]`. The
`gritzrpcv2` types stay plain, without custom marshalling, so an agent author
reads the wire format straight off the struct tags. `gritzrpcconv`'s test
encodes the params of a fresh session of a task with no events, links,
variables or MCP servers and checks for `[]` and `{}`, and those of a resumed
run and checks that `links` is absent.

The events the driver hands an agent are exactly those `model.ToAgent`
accepts: inbound messages and external events. Any other payload reaching the
mapping is a broken invariant, so `gritzrpcconv.Event` panics on it rather
than skipping it, as it does on an outbound message (one whose actor is the
task itself). When gritz.v1 gains a new payload that should reach agents,
the panic is what makes the change add a `gritzrpcv2` type, and that is the
moment to decide whether it bumps the protocol.

### Compat numbers

gritzrpc is neither a gritz.v1 RPC nor the driver.v1 `Run` stream, so v2
bumps no [compat number](https://github.com/gritzapp/gritz/tree/master/internal/compat).
The party that lags is the user's agent, and `protocolVersion` is what tells
it: an agent built for v1 should answer `-32000`. One that ignores the field
reads a v2 `run/start` as best it can, which is why a workspace can keep
sending v1 (see [v1 compatibility](#v1-compatibility)).

### API

```go
// Package gritzrpc runs a gritzrpc agent: one process, newline-delimited
// JSON-RPC 2.0 over its stdio. It knows neither the gritz.v1 protos nor any
// protocol version; the run/start params arrive encoded.
package gritzrpc // github.com/gritzapp/gritz/internal/runner/agent/gritzrpc

// Message, Error, MethodRunStart, MethodRunCancel, CodeUnsupportedVersion,
// CodeMethodNotFound: unchanged.

// ProtocolVersion, StartParams, McpServer, LogParams, MethodLog // removed

// Options configure one run of an agent process. // new
type Options struct {
	Command string
	Args    []string
	Dir     string
	Env     []string
	// Params are the encoded params of run/start.
	Params json.RawMessage
	// Log receives gritz's own lines about the run: warnings and errors.
	Log *slog.Logger
	// Stderr receives the agent's stderr as written.
	Stderr io.Writer
	// Notify handles a notification from the agent; nil treats every one as unknown.
	Notify NotificationHandler
}

// NotificationHandler handles one notification and reports whether it knew the method. // new
type NotificationHandler func(ctx context.Context, method string, params json.RawMessage) bool

// Run spawns the agent, sends run/start and returns once the process has exited. // new
func Run(ctx context.Context, opts Options) error
```

```go
// Package gritzrpcv2 is the wire format of version 2 of gritzrpc's run/start.
package gritzrpcv2 // github.com/gritzapp/gritz/internal/runner/agent/gritzrpc/gritzrpcv2

// ProtocolVersion is the version this package encodes.
const ProtocolVersion = 2

// Event types.
const (
	// EventTypeMessage is an event whose payload is a Message.
	EventTypeMessage = "message"
	// EventTypeExternal is an event whose payload is an External.
	EventTypeExternal = "external"
)

// StartParams are the params of run/start.
type StartParams struct {
	ProtocolVersion int                  `json:"protocolVersion"`
	Resume          bool                 `json:"resume"`
	Cwd             string               `json:"cwd"`
	Task            Task                 `json:"task"`
	Events          []Event              `json:"events"`
	Links           []Link               `json:"links,omitzero"` // nil when Resume
	McpServers      map[string]McpServer `json:"mcpServers"`
}

// Task is the task the run belongs to.
type Task struct {
	ID        int64             `json:"id"`
	Name      string            `json:"name"`
	URL       string            `json:"url"`
	Variables map[string]string `json:"variables"`
}

// Event is one event of the run; Type names its one set payload.
type Event struct {
	ID        int64     `json:"id"`
	CreatedAt time.Time `json:"createdAt"`
	Type      string    `json:"type"`
	Message   *Message  `json:"message,omitempty"`
	External  *External `json:"external,omitempty"`
}

// Message is text written to the task.
type Message struct {
	Text    string            `json:"text"`
	From    *From             `json:"from,omitempty"`
	Details map[string]string `json:"details,omitempty"`
}

// From is who wrote a message.
type From struct {
	Kind    string `json:"kind"`
	Name    string `json:"name,omitempty"`
	TaskID  int64  `json:"taskId,omitempty"`
	AgentID int64  `json:"agentId,omitempty"`
}

// External is an event from an integration or a custom source.
type External struct {
	Source      string            `json:"source"`
	Type        string            `json:"type"`
	Description string            `json:"description"`
	URL         string            `json:"url"`
	Details     map[string]string `json:"details,omitempty"`
	Data        string            `json:"data,omitempty"`
}

// Link is one of the task's active links.
type Link struct {
	ID        int64  `json:"id"`
	Kind      string `json:"kind"`
	URL       string `json:"url"`
	Title     string `json:"title"`
	Relevance string `json:"relevance"`
}

// McpServer is an MCP server config.
type McpServer struct {
	Type    string            `json:"type"`
	URL     string            `json:"url,omitempty"`
	Headers map[string]string `json:"headers,omitempty"`
	Command string            `json:"command,omitempty"`
	Args    []string          `json:"args,omitempty"`
	Env     map[string]string `json:"env,omitempty"`
}
```

```go
// Package gritzrpcconv maps gritz.v1 messages to gritzrpc wire types.
package gritzrpcconv // github.com/gritzapp/gritz/internal/runner/agent/gritzrpc/gritzrpcconv

// StartParams builds v2 run/start params, with every slice and map non-nil,
// except Links, which is nil when resume is true.
func StartParams(resume bool, cwd string, task *gritzv1.Task, events []*gritzv1.Event,
	links []*gritzv1.TaskLink, servers map[string]gritzrpcv2.McpServer) gritzrpcv2.StartParams

// Task maps a task.
func Task(t *gritzv1.Task) gritzrpcv2.Task

// Event maps an inbound message or an external event, and panics on any other payload.
func Event(e *gritzv1.Event) gritzrpcv2.Event

// Links maps the enabled links and drops the disabled ones. The result is never nil.
func Links(links []*gritzv1.TaskLink) []gritzrpcv2.Link

// StartParamsV1, TaskV1, EventV1 and LinksV1 do the same for gritzrpcv1
// (see v1 compatibility).
func StartParamsV1(resume bool, cwd string, task *gritzv1.Task, events []*gritzv1.Event,
	links []*gritzv1.TaskLink, servers map[string]gritzrpcv1.McpServer) gritzrpcv1.StartParams
```

```go
package agent // github.com/gritzapp/gritz/internal/runner/agent

// Turn: unchanged; Links stays nil unless this is the task's first run.
// GritzRPCAgent: unchanged API; Prompt becomes glue over gritzrpcconv and gritzrpc.Run.

type GritzRPCOptions struct {
	Command string   `json:"command"`
	Args    []string `json:"args,omitempty"`
	// Protocol is the gritzrpc version sent: 1, or 2 when zero. // new
	Protocol int `json:"protocol,omitempty"`
}
```

```go
package workspace // github.com/gritzapp/gritz/internal/runner/workspace

type GritzRPCConfig struct {
	Command string   `yaml:"command"`
	Args    []string `yaml:"args"`
	// Protocol is the gritzrpc version the agent speaks, 1 or 2. Unset means 2. // new
	Protocol int `yaml:"protocol"`
}
```

`Agent.Validate` rejects any other `protocol`, and `AgentConfig` copies it
into `GritzRPCOptions`.

**How it fits:** `Driver.runAgent` reads the run's events, lists the task's
links only on the first run, as now, renders the prompt and calls
`Agent.Prompt` with a `Turn`. `GritzRPCAgent.Prompt` logs the start of the
run, converts its MCP servers to `gritzrpcv2.McpServer`, builds the params
with `gritzrpcconv.StartParams`, encodes them with `encoding/json` and calls
`gritzrpc.Run` with `DriverLog`'s logger and `Stderr()` and no `Notify`; on
`protocol: 1` it builds them with `gritzrpcconv.StartParamsV1` and handles
`log` through `Notify`. The process tests move with the process code into
`gritzrpc`, whose test binary is the test agent; the tests in `agent` keep
their own test agent, which writes the `run/start` params it receives to a
file for the test to decode with `gritzrpcv2` or `gritzrpcv1`.

## Implementation Plan

Step 1 (sending links on every run) was dropped; the remaining steps keep
their numbers.

2. **Move the process code into `gritzrpc`.** Delivers: `gritzrpc.Run`,
   `Options` and `NotificationHandler`, with the spawn, framing, strict
   stdout, cancel escalation and exit handling moved out of
   `agent/gritzrpc.go`, and the `Prompt` tests for the failure modes (`error`,
   `exit`, `noise`, `cancel-ok`, `cancel-ignore`) moved with them.
   `GritzRPCAgent` encodes the v1 `StartParams` as now and handles `log`
   through `Notify`. The v1 wire types stay in `gritzrpc` for now. No
   behaviour change. Depends on: nothing. Verifiable by: the moved tests and
   the driver test pass unchanged in what they assert.
3. **`gritzrpcv2` and `gritzrpcconv`.** Delivers: the v2 types and the
   mapping, not yet used by the driver. Depends on: nothing. Verifiable by:
   `gritzrpcconv` tests: a message from a user, one from a gritz A2A caller
   with `details`, one with no recorded author (no `from`), an external event,
   a disabled link dropped, and the never-`null` case; `go list -deps` of `gritzrpcv2` includes no gritz
   package.

**3b. Restore v1 as `gritzrpcv1`.** Delivers: the frozen v1 types in
`gritzrpcv1` and their mapping in `gritzrpcconv`, and `GritzRPCAgent` sending
them, as described under [v1 compatibility](#v1-compatibility); the
proto-based v1 types, `LogParams` and the protojson marshalling leave `gritzrpc`.
Fixes the v1 regression on `master` before 6.0.0. Depends on: (2), (3).
Verifiable by: `gritzrpcconv` tests that compare the v1 task, external event
and link with protojson's encoding of the same messages, and a message sent as
an `instruction`; the driver test, which checks the v1 `run/start` it
recorded, with a disabled link left out; `go list -deps` of `gritzrpcv1`
includes no gritz package.

4. **Switch to v2.** Delivers: an optional `protocol` in the workspace's
   `gritzrpc` config, `1` or `2`, defaulting to `2`. `GritzRPCAgent` sends v2
   params, with active links only while `resume` is false and no `Notify`, or
   on `protocol: 1` the v1 params of step 3b with `log` handled through
   `Notify`. Workspace validation rejects a `protocol` other than `1` or `2`.
   The driver test checks the v2 `run/start` it recorded: numeric ids, a
   `message` event with `type` and `from`, links on a fresh session with a
   disabled link left out, and a `log` notification logged as unknown. A test
   that calls `GritzRPCAgent.Prompt` directly with `protocol: 1` checks that
   the agent receives v1 params and that its `log` line reaches the driver
   log. There is no driver test for a resumed run; `links` being absent then
   is covered by `gritzrpcconv`'s test from step 3. Depends on: (3b).
   Verifiable by: the driver test, the `Prompt` test and the workspace
   validation test.
5. **Docs.** Delivers: [the gritzrpc reference](/reference/gritzrpc/)
   rewritten for v2: the `log` method and the protojson section gone, the
   task, event and link shapes in their place, `links` only while `resume` is
   `false`, and the `protocol` setting in the workspace's `gritzrpc` config.
   Depends on: (4) on `master`. Verifiable by: `cd docs && pnpm build`.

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
- **Non-nil in `gritzrpcconv` vs `MarshalJSON` on the wire types.** A
  `MarshalJSON` on `StartParams` and `Task` would hold for any caller, but
  would hide part of the wire format in code beside the struct tags. The
  driver has one way to build the params, so guaranteeing it there is enough.
- **`type` plus a nested object vs a flat event.** A flat event (`type`,
  `text`, `from` at the top level) would be shorter, but its fields would
  depend on `type`, and the external event's own `type` would collide with it.
  A nested object per type keeps each payload's fields together and lets a
  new type add fields without touching the others.
- **Links on a fresh session only vs on every run.** Sending them on every
  run would let an agent resuming a workflow learn which resources it still
  watches without keeping its own copy, which can drift from gritz's. But it
  costs a `ListLinks` call on every run of every agent type and changes when
  the driver reads links. Keeping v1's rule leaves the driver as it is; an
  agent that needs its links later keeps them from the fresh session.
- **No `log` method.** Structured logs with levels were the only thing `log`
  added over stderr, and the driver log is read by people, in the web UI or
  with `gritz logs`, not queried by level. Dropping it leaves one way to log
  and one less thing for an SDK to wrap.

## v1 compatibility

One existing user runs an agent written against gritzrpc v1 as released in
v5.10.0, with `instruction` events. It has to keep working, so gritz keeps
sending v1 next to v2:

- **Frozen v1 types.** `gritzrpcv1` defines v1's `run/start` as plain Go
  structs that reproduce the JSON v5.10.0 sent, and imports only the standard
  library: the task, event and link fields of v5.10.0's gritz.v1 messages in
  proto field order, ids as JSON strings, timestamps as RFC 3339 strings,
  durations as `"3600s"`, enums as their value's name, zero values left out.
  It holds `LogParams` and `MethodLog` too.
- **Mapped from the protos.** `gritzrpcconv` maps the gritz.v1 messages to
  `gritzrpcv1` directly, not from `gritzrpcv2`, which lacks fields v1 sends
  (`taskId`, `wake`, the task's `status`, `version` and the rest).
- **Messages are instructions.** An inbound message is sent as an
  `instruction` event with its text. The instruction's `url` is left out,
  because gritz no longer records it. The author and `details` are dropped.
- **Links.** Disabled links are left out, since a v1 agent doesn't know about
  `disabledAt`. Links are still sent only while `resume` is `false`.
- **`log`** keeps working as in v5.10.0, handled through `Notify`.
- **Choosing the version.** Step 4 adds an optional `protocol`, `1` or `2`, to
  the workspace's `gritzrpc` config. v2 is the default; a workspace whose
  agent speaks v1 sets `protocol: 1`.

Between steps 3b and 4, `GritzRPCAgent` sent only v1.

## Open Questions

None.
