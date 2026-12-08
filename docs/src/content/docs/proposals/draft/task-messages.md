---
title: Unify instructions and reports as messages
description: A task's conversation is split into instruction events, which carry no author, and report events, which arrive through a log-shaped RPC, so one concept has two payloads, two vocabularies and two code paths.
---

Issue: https://github.com/gritzapp/gritz/issues/2652

## Problem

Text written to a task travels in one of two directions, and each direction has
its own event type:

- **Instructions** (`InstructionPayload{text, url}`, the `instruction` arm of
  `Event.payload`) are written *to* the task's coding agent: by a user from the
  task page, `gritz task update -i` or `gritz mcp`'s `update_task`; by a
  `CreateTask` caller (`instructions`); by the event router, which turns the
  agent's and the trigger's `prompt` into the first instructions of a task it
  creates (`eventrouter.Router.create`), including the tasks a schedule's
  `schedule.fired` event creates. Instructions enter the agent's brief
  (`get_my_task`, `agent.Driver.promptEvents`, gritzrpc `run/start`) and can
  wake the task. Their actor was removed in #957, so nothing records who wrote
  one: a user's follow-up and a trigger's prompt are indistinguishable on the
  timeline and in the brief.
- **Reports** (`ReportPayload{content}`, the `report` arm) are written *by* the
  coding agent with its `report` MCP tool
  ([`agentmcp/xmcp.go`](https://github.com/gritzapp/gritz/blob/master/internal/runner/agentmcp/xmcp.go)).
  They reach the server through `UploadLogs` as a `LogEntry` of type `llm`, the
  last surviving use of that log-shaped RPC, which
  [`apiserver/log.go`](https://github.com/gritzapp/gritz/blob/master/internal/server/apiserver/log.go)
  re-points onto the stream. Reports never enter the brief and never wake.

Both are the same thing: a piece of text, optionally about a URL, that someone
wrote to the task. The split costs:

- Two payloads with differently named fields (`text` vs `content`), two
  `events.type` values, two `event_types` filter values, two timeline rows, two
  prompt renderers, two n8n projections.
- No author on inbound text. `model.Actor` (`user`, `runner`, `router`) exists,
  but only lifecycle events carry it.
- Uneven vocabulary: "instruction" on `CreateTask`/`UpdateTask`, the CLI, the
  `gritz mcp` tools, the web UI composer and the docs; "report" for the agent's
  tool, which reads as a log line rather than an answer to whoever wrote.
- The server can't tell that a call comes from the task's own agent: a task
  token is an app token with task-bound scopes and no identity, so a task's
  `update_my_task` records its lifecycle `UPDATED` event as a user with an empty
  name.

## Design

One event type, `message`, replaces both `instruction` and `report`. A message
is text, an optional URL and the **actor** that wrote it. The actor is never
supplied by a client: the server stamps it from the authenticated caller or the
internal component doing the write. The actor alone decides how the message
behaves:

| Actor kind | Who | Direction | In the brief | Wakes |
| --- | --- | --- | --- | --- |
| `user` | A member from the web UI, the CLI, `gritz mcp`, n8n or any API key / app token caller of `CreateTask` and `UpdateTask` | inbound | yes | as instructions do today |
| `router` | The event router, writing the agent's and the trigger's `prompt` into a task it creates, whether the event came from a webhook, a custom event or a schedule | inbound | yes | yes |
| `task` | The task's own coding agent, with its `reply` tool | outbound | never | never |

"Inbound" behaves exactly as an instruction does today; "outbound" exactly as a
report does. There is no direction field: direction is a function of the actor
(`model.MessagePayload.Inbound`), the same way the unified stream derives
direction from type instead of storing it
([Restructure tasks as a unified event stream](/proposals/implemented/unified-task-event-stream/#event-types-wake-and-the-derived-direction)).

### Actor kinds

`model.Actor` keeps its shape (`kind`, `name`) and gains one kind:

- **`user`** (existing). `Name` is `apiauth.UserInfo.AuditName()`, so an API key
  caller reads `alice (API key)`. This covers every `CreateTask` caller: the
  web UI, the CLI, `gritz mcp`, n8n and direct API use all authenticate as a
  user or a user's key.
- **`router`** (existing). The router creates tasks for triggers, and schedules
  create tasks only through triggers (`schedule.fired` →
  [agent triggers](/concepts/schedules/)), as does `FireSchedule`. The task's
  first event is the triggering `external` event (for a schedule, the
  `schedule.fired` event naming the schedule), so the message needs no
  schedule-specific actor to be traceable. `Name` stays empty.
- **`runner`** (existing). Unchanged; used by lifecycle events from the runner
  and the archiver. It never writes messages.
- **`task`** (new). The task's own coding agent. `Name` is empty: a message only
  ever lives on its own task, so "the task" is unambiguous. The kind is `task`,
  not `agent`, because "agent" in gritz already names the org-level
  `model.Agent` whose triggers create tasks; a `router` message is literally
  that agent's prompt, and calling the coding agent `agent` would make the two
  read alike on the timeline.

`task` actors also fix lifecycle events written with a task token: a
`update_my_task` rename records `Updated name by task` instead of a nameless
user.

#### Identifying the task caller

Task tokens today are `AppClaims{OrgID, Scopes}` with no subject
([`apiauth/jwt.go`](https://github.com/gritzapp/gritz/blob/master/internal/auth/apiauth/jwt.go)).
`NewTaskTokenClaims` gains the task id, which `apiauth` carries onto the caller:

- `AppClaims.TaskID int64` (`json:"task_id,omitempty"`), set only on task
  tokens.
- `apiauth.AuthTypeTask = "task"` and `UserInfo.TaskID`: a verified app token
  with a `TaskID` is a task caller. `AuditName` is not used for it.
- `taskservice.User(u)` is renamed `taskservice.Caller(u)` and returns
  `TaskActor` for a task caller, a `user` actor otherwise.

Tokens minted before the deploy carry no `task_id` and are re-minted on the
task's next run (`GetRunSpecInputs`); until then a task running across the
deploy can't `reply` (it gets `permission_denied`). Server, runner and driver
ship together, so this window is one run.

### Proto

```protobuf
service GritzService {
  // removed: rpc UploadLogs(UploadLogsRequest) returns (UploadLogsResponse);

  // Called by the `reply` tool of the agent in a task's sandbox. Adds a message
  // from the task to its own timeline. Only the task's own token may call it.
  rpc Reply(ReplyRequest) returns (ReplyResponse);
}

// removed: message LogEntry, UploadLogsRequest, UploadLogsResponse.

// MessageInput is the text of a message to add to a task. Its actor is the
// caller.
message MessageInput {   // was: Instruction
  string text = 1;
  string url = 2;        // A URL the message is about, such as an issue.
}

message CreateTaskRequest {
  ...
  // The task's first messages, from the caller.
  repeated MessageInput messages = 4;   // was: instructions
  // Create the task as a DRAFT: no runner picks it up until an UpdateTask with
  // start set, such as the first message sent from the task page, starts it.
  bool draft = 8;
}

message UpdateTaskRequest {
  ...
  // Messages to add, from the caller. Rejected for a task's own token, which
  // writes messages with Reply.
  repeated MessageInput add_messages = 4;  // was: add_instructions
  bool start = 5;
}

message ReplyRequest {
  int64 task_id = 1;
  string text = 2;
  string url = 3;  // Optional, such as the pull request the reply is about.
}

message ReplyResponse {}

message Event {
  ...
  oneof payload {
    ExternalPayload external = 6;
    LifecyclePayload lifecycle = 8;
    LinkPayload link = 9;
    CommandPayload command = 10;
    MessagePayload message = 11;   // new
  }
  reserved 5, 7;                   // Previously: instruction, report (now message)
  reserved "instruction", "report";
}

// removed: InstructionPayload, ReportPayload.

// MessagePayload is text written to the task. Its actor decides its direction:
// a message from the task itself (actor kind "task") is the agent's reply and
// never enters the agent's brief or wakes the task; every other message is
// written to the agent.
message MessagePayload {
  string text = 1;
  string url = 2;
  Actor actor = 3;
}

// Actor identifies who wrote a message or caused a lifecycle event.
message Actor {
  string kind = 1;  // One of "user", "router", "runner" or "task".
  string name = 2;  // The user's name for a user actor; empty otherwise.
}

message ListEventsByTaskRequest {
  ...
  // The event types to return, named after Event's payload fields (such as
  // "message" or "external"); empty returns every type.
  repeated string types = 4;
}

message Agent {
  ...
  string prompt = 5;  // The first message of the tasks its triggers create.
}

message AgentTrigger {
  ...
  // Static text the created task gets as a message after the agent's prompt.
  // Empty adds none.
  string prompt = 7;
}
```

The arm gets a fresh field number (11) rather than reusing 5: the runner's
replica stores protobuf-encoded events, and reusing 5 would decode old
instruction blobs as actor-less messages. Field 4 of the two request messages
keeps its number; only its name and element type change, and there is nothing
to stay compatible with.

### Database

One Postgres migration rewrites the stream in place. The `events` columns don't
change; only `type` and `payload` of the converted rows do.

```sql
-- migrate:up

-- An instruction's actor is the actor of the lifecycle event its transaction
-- wrote: CREATED (CreateTask, the router) or UPDATED (UpdateTask). Rows from
-- before events.xid share the xid migration's xid, so the match also requires
-- the two rows to be adjacent in time. Instructions with no match (converted
-- from the old tasks.instructions column) were written by a user.
UPDATE events e
SET type = 'message',
    payload = jsonb_strip_nulls(jsonb_build_object(
        'text', e.payload->>'text',
        'url', NULLIF(e.payload->>'url', ''),
        'actor', COALESCE((
            SELECT l.payload->'actor'
            FROM events l
            WHERE l.task_id = e.task_id
              AND l.xid = e.xid
              AND l.type = 'lifecycle'
              AND (l.payload->>'kind')::int IN (1, 2)  -- CREATED, UPDATED
              AND abs(extract(epoch FROM l.created_at - e.created_at)) < 1
            ORDER BY abs(l.id - e.id)
            LIMIT 1
        ), '{"kind": "user"}'::jsonb)
    ))
WHERE e.type = 'instruction';

UPDATE events
SET type = 'message',
    payload = jsonb_build_object('text', payload->>'content', 'actor', '{"kind": "task"}'::jsonb)
WHERE type = 'report';

-- UPDATED lifecycle events list the changed fields; "instructions" is now
-- "messages".
UPDATE events
SET payload = jsonb_set(payload, '{fields}', (
    SELECT jsonb_agg(CASE WHEN f = 'instructions' THEN 'messages' ELSE f END)
    FROM jsonb_array_elements_text(payload->'fields') AS f
))
WHERE type = 'lifecycle' AND payload->'fields' ? 'instructions';

-- migrate:down

UPDATE events
SET payload = jsonb_set(payload, '{fields}', (
    SELECT jsonb_agg(CASE WHEN f = 'messages' THEN 'instructions' ELSE f END)
    FROM jsonb_array_elements_text(payload->'fields') AS f
))
WHERE type = 'lifecycle' AND payload->'fields' ? 'messages';

UPDATE events
SET type = 'report', payload = jsonb_build_object('content', payload->>'text')
WHERE type = 'message' AND payload->'actor'->>'kind' = 'task';

UPDATE events
SET type = 'instruction',
    payload = jsonb_strip_nulls(jsonb_build_object('text', payload->>'text', 'url', payload->>'url'))
WHERE type = 'message';
```

`wake` is untouched: converted instructions keep theirs, reports were never
`true`. No index changes: the brief still filters by `type` through
`idx_events_task_id_id`.

#### The runner's and the driver's copies

The stream has two copies outside Postgres, both local state that this change
drops rather than upgrades:

- **The runner's replica** (`runnerstore`, SQLite) stores protobuf-encoded
  `gritz.v1.Event` blobs. Old instruction and report blobs decode with no arm
  set, so a replica that keeps them would forward instructions without text.
  A runner migration empties `events`, `tasks` and `replication`, so the runner
  replays the converted stream from the server on boot. `tasks` is a fold of
  command and archive events, so the replay rebuilds it; `sandboxes` and
  `runner_events` stay.
- **The driver's event file** (`eventfile.Path`, `/gritz/events.jsonl`) holds
  protojson lines, which fail to decode once the `instruction` arm is gone. A
  suspended sandbox booted by the new driver would fail to open it. `Path`
  becomes `/gritz/task-events.jsonl`; the driver never reads the old file. The
  driver's `Hello` reports no last event, so the runner forwards the task's
  whole stream into the new file. `PromptedEventID` stays valid: it names an
  event id, and the replayed file has the same events in the same `(xid, id)`
  order.

### Behaviour

- **Brief and wake.** Everything that builds the brief keeps fetching
  `types = [message, external]` and drops outbound messages with
  `model.ToAgent`: `agentmcp.getMyTask`, `agent.Driver.promptEvents` (which
  also feeds gritzrpc's `run/start` `events`). `wake` stays per event and is
  set where it is today: on inbound messages by `taskservice.Create` (always)
  and `taskservice.Update` (`p.Start && task.CanStart()`); `taskservice.Reply`
  never sets it.
- **Reply.** `apiserver.Reply` requires a task caller whose `TaskID` is
  `req.task_id` (`permission_denied` otherwise; any other caller writes
  messages with `UpdateTask`), then calls `taskservice.Tx.Reply`, which appends
  the message and publishes `appended task_events`. It writes no lifecycle
  event, as `UploadLogs` doesn't today.
- **UpdateTask.** `add_messages` from a task caller is `permission_denied`,
  so inbound messages can't carry a `task` actor. The `UPDATED` lifecycle
  event lists `messages` among its changed fields, and the channel message
  reads `Task N queued: messages, status.`
- **Prompt rendering.** `agentprompt.renderEvent` renders a message as
  `### Message from alice — 2026-12-08 15:29 UTC` (`user`) or
  `### Message from trigger — …` (`router`), using `model.Actor.Label`, with the
  URL as `Source:` as today. Outbound messages are rendered only by views that
  show history (`### Reply — …`).

### User-facing names

"Message" replaces "instruction" everywhere a person reads or types it; the
agent's tool becomes `reply`, and its messages are "replies" where a view needs
to tell the two directions apart. "Prompt" (an agent's and a trigger's) keeps
its name: it is configuration, and becomes a message on each task it starts.
The MCP protocol's own `instructions` field (`mcpserver.Instructions`,
`mcpbridge.OrgsInstructions`, `mcpswap`) is unrelated and keeps its name.

Every place the terms appear, and what each becomes:

| Where | Today | Becomes |
| --- | --- | --- |
| `proto/gritz/v1/gritz.proto` | `Instruction`, `CreateTaskRequest.instructions`, `UpdateTaskRequest.add_instructions`, `InstructionPayload`, `ReportPayload`, `Event.instruction`/`report`, `UploadLogs` + `LogEntry`, `UploadLogs` doc comment, `Actor` comment, `ListEventsByTaskRequest.types` comment, `Agent.prompt` and `AgentTrigger.prompt` comments | `MessageInput`, `messages`, `add_messages`, `MessagePayload`, `Event.message`, `Reply` + `ReplyRequest`, comments as above (see [Proto](#proto)) |
| `internal/model/event.go` | `EventTypeInstruction`, `EventTypeReport`, `InstructionPayload`, `ReportPayload`, actor kinds `user`/`runner`/`router` | `EventTypeMessage`, `MessagePayload` with `Inbound`, `ToAgent`, `ActorKindTask`, `TaskActor`, `Actor.Label` |
| `internal/model/task.go`, `agent.go` | Comments: "instruction events", trigger `Prompt` "as an instruction" | "message events", "as a message" |
| `internal/protoconv/event.go` | `instruction`/`report` arms both ways | `message` arm both ways |
| `internal/store/event.go`, `sql/queries/event.sql` | `toEventPayload` instruction/report cases; brief comments "instruction + external" | `message` case; "message + external" |
| `internal/store/sql/migrations` | — | The migration above |
| `internal/runner/runnerstore/sql/migrations` | — | Empty the replica (see above) |
| `internal/auth/apiauth` | Task tokens without identity | `AppClaims.TaskID`, `AuthTypeTask`, `UserInfo.TaskID` |
| `internal/server/apiserver/task.go` | `req.Instructions`, `req.AddInstructions` → `InstructionPayload` | `req.Messages`, `req.AddMessages` → `taskservice.Message`; task caller rejected on `add_messages` |
| `internal/server/apiserver/log.go` | `UploadLogs`, `reportLogType = "llm"` | Removed; `Reply` in `apiserver/message.go` |
| `internal/server/taskservice` | `CreateParams.Instructions`, `UpdateParams.AddInstructions`, field `"instructions"`, log attr `instructions_added`, `User` | `CreateParams.Messages`, `UpdateParams.AddMessages`, `"messages"`, `messages_added`, `Caller`, `TaskActor`, `Tx.Reply` |
| `internal/server/eventrouter/eventrouter.go` | `create` builds `[]model.InstructionPayload` from the prompts | `[]taskservice.Message` (actor `router` from `RouterActor`) |
| `internal/runner/agentmcp/xmcp.go` | `report` tool ("Report a problem or log message…", `UploadLogs` with `llm`, "Report submitted"); `get_my_task` "Get the current task instructions, links, and events", types `instruction`+`external` | `reply` tool ("Reply to whoever wrote to the task: what you did, found or need. Shown on the task's timeline.", `text` and optional `url`, calls `Reply`, "Reply sent"); `get_my_task` "Get the current task's messages, events and links", types `message`+`external` filtered by `model.ToAgent` |
| `internal/runner/agent/driver.go` | `promptEvents` keeps `GetInstruction() != nil \|\| GetExternal() != nil`; comments | Keeps `model.ToAgent` events; comments |
| `internal/runner/agent/agentprompt` | `renderEvent` "### Instruction", "### Report"; `PROMPT.md` "most recent instruction or event url", "Use gritz:report to log important observations" | "### Message from …", "### Reply"; "the most recent message or event url", "Use gritz:reply to tell the user what you did or found" |
| `internal/runner/eventfile` | `Path = /gritz/events.jsonl` | `/gritz/task-events.jsonl` |
| `internal/server/mcpserver/task.go` (`gritz mcp`) | `create_task.instruction`, `update_task.instruction` + `url` ("url needs an instruction"), descriptions, `get_task.event_types` values `instruction`, `report`, `reset_sandbox` description "instructions" | `create_task.message`, `update_task.message` + `url` ("url needs a message"), `event_types` values `message`, `external`, `lifecycle`, `link`; descriptions say "message" |
| `internal/server/mcpserver/agent.go` | `prompt` described as "the first instruction", "a second instruction" | "the first message", "a second message" |
| `internal/command/task_create.go`, `task_update.go` | `--instruction, -i`; `--add-instruction, -i` | `--message, -m` on both |
| `internal/gritzclient` | `UploadLogs` in the client and its moq | `Reply` |
| `webui/src/lib/timeline.ts` | `TimelineItem` kinds `instruction`, `report` | one `message` kind with `actor` and `inbound`; lifecycle `Updated instructions` renders `Updated messages` from the migrated fields |
| `webui/src/components/task-timeline.tsx` | `InstructionRow` ("Instruction"), `ReportRow` (agent name) | `MessageRow`: inbound tinted, labelled with the actor (user name, "Trigger"); outbound labelled with the agent name, as reports are now |
| `webui/src/components/task-composer.tsx` | "Send an instruction…", "Send instruction", `initialInstruction` | "Send a message…", "Send message", `initialMessage` |
| `webui/src/routes/tasks.$id.tsx`, `tasks.new.tsx` | `addInstructions`, `instructions`, comments | `addMessages`, `messages` |
| `webui/src/components/agent-form.tsx`, `agent-overview.tsx`, `lib/agents.ts` | Prompt hints "The first instruction …", "An instruction the created task gets …" | "The first message …", "A message the created task gets …" |
| `webui/src/hooks/use-org-sse.ts` | Comment "Reports and lifecycle transitions" | "Replies and lifecycle transitions" |
| `n8n-node/nodes/Gritz` | "Instruction" parameters `instruction`, `updateInstruction`; `instructions`/`addInstructions`; activity rows of type `report` | "Message" parameters `message`, `updateMessage`; `messages`/`addMessages`; activity rows of type `reply` from outbound messages |
| `diagrams/src/scenes/create-task.tsx` | "instruction" labels | "message" |
| Tests | e2e (`internal/e2e/api`, `scenario`), `agentmcp`, `agentprompt`, `driver`, `taskevents`, `runnerstore`, `mcpserver`, `eventrouter`, `model`, `testx/protovariants` | Renamed alongside each layer |
| Docs (user) | `getting-started`, `index`, `concepts/tasks` ("Instructions and runs"), `concepts/agents`, `concepts/schedules`, `concepts/events-and-links`, `concepts/orgs-members-keys`, `concepts/workspaces`, `using/web-ui`, `using/cli`, `using/agent-tools` (`report`), `integrations/mcp`, `reference/cli`, `reference/gritzrpc` (`"instruction"` events, `report` tool) | "message"; `concepts/tasks#messages-and-runs`; `reply`; gritzrpc events carry `"message"` with `text`, `url`, `actor` |

### gritzrpc

The gritzrpc `run/start` `events` carry `Event` in its protojson form, so a
custom agent sees `"message": {"text": …, "actor": {"kind": "user", …}}`
instead of `"instruction": {"text": …}`. Only inbound messages appear there.
`protocolVersion` goes to `2`, so an agent written against version 1 fails with
`-32000` instead of silently ignoring its instructions.

### API

```go
package model // github.com/gritzapp/gritz/internal/model

const EventTypeMessage = "message" // new
// removed: EventTypeInstruction, EventTypeReport

// MessagePayload is the body of a message event: text written to the task.
type MessagePayload struct { // new; replaces InstructionPayload and ReportPayload
	Text  string `json:"text"`
	URL   string `json:"url,omitempty"`
	Actor Actor  `json:"actor"`
}

// Inbound reports whether the message is written to the task's agent rather
// than by it.
func (p *MessagePayload) Inbound() bool

// ToAgent reports whether an event belongs in the agent's brief: an external
// event or an inbound message.
func ToAgent(p EventPayload) bool // new

// ActorKindTask is the task's own coding agent.
const ActorKindTask = "task" // new

// TaskActor is the actor of the task's own coding agent.
var TaskActor = Actor{Kind: ActorKindTask} // new

// Label names the actor for a timeline or prompt line, such as a user's name
// or "trigger".
func (a Actor) Label() string // new
```

```go
package apiauth // github.com/gritzapp/gritz/internal/auth/apiauth

// AuthTypeTask is a task token: the caller is the task's own sandbox.
const AuthTypeTask = "task" // new

type UserInfo struct {
	...
	TaskID int64 // new: the task a task token is for; 0 otherwise
}

type AppClaims struct {
	...
	TaskID int64 `json:"task_id,omitempty"` // new
}

// NewTaskTokenClaims returns the claims of a token for the task.
func NewTaskTokenClaims(orgID, taskID int64, scopes authscope.Scopes) *AppClaims // changed: taskID
```

```go
package taskservice // github.com/gritzapp/gritz/internal/server/taskservice

// Message is the text of a message to add; its actor is the Actor making the
// change.
type Message struct { // new
	Text string
	URL  string
}

type CreateParams struct {
	...
	Messages []Message // was: Instructions []model.InstructionPayload
}

type UpdateParams struct {
	...
	AddMessages []Message // was: AddInstructions []model.InstructionPayload
}

// Caller returns the Actor for an authenticated caller: the task for a task
// token, a user otherwise.
func Caller(u *apiauth.UserInfo) Actor // was: User

// TaskActor is the task's own coding agent.
var TaskActor Actor // new

// Reply appends a message from the task to its own stream. a must be
// TaskActor.
func (tx *Tx) Reply(ctx context.Context, a Actor, ref Ref, m Message) error // new
```

```go
package gritzclient // github.com/gritzapp/gritz/internal/gritzclient

type Client interface {
	...
	Reply(context.Context, *gritzv1.ReplyRequest) (*gritzv1.ReplyResponse, error) // new
	// removed: UploadLogs
}
```

**How it fits:** `apiserver.CreateTask` and `UpdateTask` build
`taskservice.Caller(caller)` and pass `[]taskservice.Message`; `taskservice`
stamps `a.Actor` on each `model.MessagePayload` it appends, and `Update` panics
if `a` is `TaskActor` with `AddMessages` set (the handler has already rejected
it). The router passes `RouterActor`. `apiserver.Reply` checks the caller is the
task and calls `Tx.Reply`. The agent's `reply` tool calls `Reply`. Readers of
the brief (`agentmcp`, `agent.Driver`) filter with `model.ToAgent`; history views
render every message by its actor.

## Implementation Plan

Server, runner and driver ship together, and the proto change removes arms the
other layers use, so the rename lands as one deployable change in the middle of
the stack; the layers around it are small and safe on their own.

1. **Task caller identity** — Delivers: `AppClaims.TaskID`, `AuthTypeTask`,
   `UserInfo.TaskID`, `NewTaskTokenClaims(orgID, taskID, …)`,
   `taskservice.Caller` replacing `User`, `model.ActorKindTask`/`TaskActor`,
   `Actor.Label`, and the web UI's lifecycle `by task` rendering. Depends on:
   nothing. Verifiable by: an e2e test where a task renames itself with
   `update_my_task` and its `UPDATED` lifecycle event has a `task` actor.
2. **Message event type and migration** — Delivers: the proto (`MessagePayload`,
   `MessageInput`, `messages`/`add_messages`, `Reply`; `InstructionPayload`,
   `ReportPayload` and `UploadLogs` removed), `model.MessagePayload`,
   `ToAgent`, protoconv, store, the Postgres migration, the runner replica
   migration, the event file's new path, `taskservice.Message`/`Tx.Reply`,
   `apiserver.Reply` and `UpdateTask`'s task-caller rejection, the router, the
   brief filters, prompt rendering, `agentmcp`'s `reply` tool and `PROMPT.md`,
   and the minimal web UI, CLI, `gritz mcp` and n8n edits needed to compile
   against the new proto (field renames only; user-visible wording follows in
   later layers). Depends on: (1). Verifiable by: the migration up and down on
   a copy of the stream (every instruction gets an actor; reports become
   `task` messages); e2e tests for the brief excluding replies, a reply not
   waking a task, a trigger's prompt arriving as a `router` message; driver
   tests reading a replayed event file.
3. **CLI and `gritz mcp` names** — Delivers: `--message, -m` on `task create`
   and `task update`; `create_task.message`, `update_task.message`,
   `event_types` values and descriptions in `mcpserver`. Depends on: (2).
   Verifiable by: `gritz task create -m …` against `mise run dev`; mcpserver
   tests.
4. **Web UI** — Delivers: the `message` timeline item and `MessageRow`, the
   composer's "Send a message…", agent-form hints. Depends on: (2). Verifiable
   by: a task page showing a user message, a trigger message and a reply,
   `pnpm lint`.
5. **n8n node** — Delivers: "Message" parameters and `reply` activity rows.
   Depends on: (2). Verifiable by: the node's build and tests.
6. **gritzrpc protocol version** — Delivers: `protocolVersion: 2` and its
   reference page. Depends on: (2). Verifiable by: the gritzrpc agent tests.

The user docs follow through the docs task that reviews each push to `master`,
using the inventory above.

## Trade-offs

- **One arm with an actor vs. two arms renamed.** Keeping two types (say
  `message_in` and `reply`) would avoid deriving direction, but it keeps two
  payloads and two code paths for one shape, and still leaves inbound text
  without an author. Deriving direction from the actor matches how the stream
  already derives direction from type, and the one predicate (`ToAgent`) is
  shared by every brief reader.
- **Server-stamped actor vs. a client-supplied one.** A settable actor would let
  any caller with task write scope post as the task, or as another user. The
  cost of stamping is the task-token identity in layer 1, which the lifecycle
  events wanted anyway.
- **A `Reply` RPC vs. `UpdateTask.add_messages` from a task token.** Routing
  replies through `UpdateTask` would reuse one input, but `UpdateTask` is a
  `change`: it writes an `UPDATED` lifecycle event and may start the task. A
  reply does neither, so it gets its own narrow RPC, and `UpdateTask` refuses
  messages from the task so the two paths can't overlap.
- **`task` vs. `agent` for the coding agent's actor kind.** `agent` is the
  natural word, but the org-level `model.Agent` is what writes `router`
  messages (its prompt) and what the timeline already labels with the agent's
  name. `task` names the thing that actually speaks, and needs no `name`.
- **No `schedule` actor.** Schedules create tasks only through triggers, so
  their messages are the router's, and the `schedule.fired` event before them
  already names the schedule. A `schedule` kind would be a second name for the
  same writer.
- **Inferring old instructions' actors.** Pairing each instruction with its
  transaction's `CREATED`/`UPDATED` lifecycle event recovers the actor for
  everything written since lifecycle events existed. Older instructions,
  converted from `tasks.instructions`, fall back to an unnamed `user`; leaving
  them actor-less would mean a nullable actor and an "unknown" direction in
  every reader, for history only.
- **Dropping local copies vs. converting them.** Rewriting the runner's blobs and
  each sandbox's event file would need a Go migration and a driver-side
  converter for state that the server can resend. Re-replicating costs one full
  sync per runner and one full forward per task on its next run.

## Open Questions

- Should `Actor.kind` become an enum now that a payload other than lifecycle
  depends on it, or stay a string as it is today?
- Should the `reply` tool take `url`? It makes replies symmetrical with inbound
  messages and lets the timeline link the PR a reply is about, but agents
  already record resources with `create_link`.
- Is "reply" the right timeline label for outbound messages, or should the
  timeline keep showing the agent's name only, as reports do today?
- Is clearing the runner replica on upgrade acceptable on the production
  runner, or should the replay be measured first on a copy of its database?
