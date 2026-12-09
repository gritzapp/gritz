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
  `schedule.fired` event creates. Instructions enter the agent's prompt
  (`agent.Driver.promptEvents`, which also feeds gritzrpc `run/start`) and can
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

Both are the same thing: a piece of text that someone wrote to the task. The
split costs:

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
is text and the **actor** that wrote it. It has no URL: a resource a message is
about belongs in the text, or in a link. The actor is never supplied by a
client: the server stamps it from the authenticated caller or the internal
component doing the write. The actor alone decides how the message behaves:

| Actor kind | Who | Direction | In the brief | Wakes |
| --- | --- | --- | --- | --- |
| `user` | A member from the web UI, the CLI, `gritz mcp`, n8n or any API key / app token caller of `CreateTask` and `UpdateTask` | inbound | yes | as instructions do today |
| `router` | The event router, writing the agent's and the trigger's `prompt` into a task it creates, whether the event came from a webhook, a custom event or a schedule | inbound | yes | yes |
| unspecified | Instructions written before the switch, whose author was never recorded | inbound | yes | as stored |
| `task` | The task's own coding agent, with its `reply` tool | outbound | never | never |

"Inbound" behaves exactly as an instruction does today; "outbound" exactly as a
report does. There is no direction field: only a `task` actor makes a message
outbound, and every other actor, the unspecified one included, makes it
inbound (`model.MessagePayload.Inbound`). This is the same way the unified
stream derives direction from type instead of storing it
([Restructure tasks as a unified event stream](/proposals/implemented/unified-task-event-stream/#event-types-wake-and-the-derived-direction)).

### Actor kinds

`model.Actor` keeps its shape (`kind`, `name`) and gains one kind. In the proto,
`Actor.kind` becomes the `ActorKind` enum; in Postgres JSON and `model`, kinds
stay strings, and the empty string is the unspecified kind.

- **Unspecified** (`ACTOR_KIND_UNSPECIFIED`, `""` in `model`). The actor of every
  instruction written before the switch: nothing recorded who wrote one, and
  the migration doesn't guess. Readers render such a message with no author.
  Nothing writes it after the switch.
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

The final state, after the last layer:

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
message MessageInput {   // was: Instruction, which also had a url
  string text = 1;
  reserved 2;
  reserved "url";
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
}

message ReplyResponse {}

message Event {
  ...
  oneof payload {
    // Deprecated: never written. Still decoded from the runner's replica and
    // sandboxes' event files, where it is read as an inbound message with an
    // unspecified actor.
    InstructionPayload instruction = 5 [deprecated = true];
    ExternalPayload external = 6;
    // Deprecated: never written. Still decoded from the runner's replica and
    // sandboxes' event files, where it is read as a message from the task.
    ReportPayload report = 7 [deprecated = true];
    LifecyclePayload lifecycle = 8;
    LinkPayload link = 9;
    CommandPayload command = 10;
    MessagePayload message = 11;   // new
  }
}

// InstructionPayload and ReportPayload stay, deprecated, for the arms above.

// MessagePayload is text written to the task. Its actor decides its direction:
// a message from the task itself (ACTOR_KIND_TASK) is the agent's reply and
// never enters the agent's brief or wakes the task; every other message,
// including one with an unspecified actor, is written to the agent.
message MessagePayload {
  string text = 1;
  Actor actor = 2;
}

// ActorKind is the kind of whoever wrote a message or caused a lifecycle event.
enum ActorKind {
  // No recorded author: messages written as instructions before messages
  // carried an actor. Inbound.
  ACTOR_KIND_UNSPECIFIED = 0;
  ACTOR_KIND_USER = 1;
  ACTOR_KIND_RUNNER = 2;
  ACTOR_KIND_ROUTER = 3;
  // The task's own coding agent. The only kind whose messages are outbound.
  ACTOR_KIND_TASK = 4;
}

// Actor identifies who wrote a message or caused a lifecycle event.
message Actor {
  ActorKind kind = 3;  // was: string kind = 1
  string name = 2;     // The user's name for a user actor; empty otherwise.
  reserved 1;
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

The `message` arm gets a fresh field number (11), and `instruction` and
`report` keep theirs, so blobs and protojson lines written before the switch
still decode as what they are. Field 4 of the two request messages keeps its
number; only its name and element type change, and there is nothing to stay
compatible with.

`Actor.kind` moves to a new field number (3) because the runner's replica and
the event file hold lifecycle events whose actor has a string at 1. In a binary
blob, the old field 1 is an unknown field and is skipped. In an event file
line, the old `"kind": "user"` is an unknown enum name, which `eventfile` reads
with `protojson.UnmarshalOptions{DiscardUnknown: true}` so the line still
decodes. Neither the runner nor the driver reads lifecycle actors, so losing
them in the local copies changes nothing.

### Database

One Postgres migration, in the last layer, rewrites the stream in place. The
`events` columns don't change; only `type` and `payload` of the converted rows
do. Instructions get an unspecified actor and lose their URL; nothing tries to
recover who wrote them.

```sql
-- migrate:up

UPDATE events
SET type = 'message',
    payload = jsonb_build_object('text', payload->>'text', 'actor', '{"kind": ""}'::jsonb)
WHERE type = 'instruction';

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
SET type = 'instruction', payload = jsonb_build_object('text', payload->>'text')
WHERE type = 'message';
```

`wake` is untouched: converted instructions keep theirs, reports were never
`true`. No index changes: type filters still use `idx_events_task_id_id`.

#### The runner's and the driver's copies

The stream has two copies outside Postgres: the runner's replica
(`runnerstore`, SQLite, protobuf-encoded `gritz.v1.Event` blobs) and each
sandbox's event file (`eventfile.Path`, `/gritz/events.jsonl`, protojson lines).
Both keep what they hold, and the event file keeps its path. Events written
before the switch still decode, because `instruction` and `report` stay in the
proto as deprecated arms. Both read paths convert them on read with
`protoconv.UpgradeEvent`, so nothing downstream of the runner sees an old arm:

- an `instruction` becomes an inbound `message` with the same text and an
  unspecified actor; its URL is dropped;
- a `report` becomes a `message` from `ACTOR_KIND_TASK`.

The event's id, `xid` and `wake` are unchanged, so `PromptedEventID` and the
runner's replication cursor stay valid.

This is a deliberate exception to the "No backwards compatibility" rule in
CLAUDE.md. Dropping the copies instead would mean a runner migration that
empties the replica and a new event file path, so every runner resyncs and
every sandbox gets its whole stream forwarded again. Keeping two arms and a
converter is smaller and has no deploy-time cost. **A follow-up removes the
deprecated arms, `InstructionPayload`, `ReportPayload`,
`protoconv.UpgradeEvent` and `eventfile`'s `DiscardUnknown` once every task
from before the switch is archived**, at which point neither copy holds an old
event.

### Behaviour

- **Brief and wake.** The agent learns its messages only from its prompt:
  `agent.Driver.promptEvents`, which also feeds gritzrpc's `run/start`
  `events`, keeps the events `model.ToAgent` accepts (external events and
  inbound messages) in place of `GetInstruction() != nil || GetExternal() != nil`.
  Replies are already in the event file but never reach the prompt. `wake` stays per event and is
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
- **Prompt rendering.** `agentprompt.renderEvent` renders an inbound message as
  `### Message from alice — 2026-12-08 15:29 UTC` (`user`),
  `### Message from trigger — …` (`router`) or `### Message — …` (unspecified),
  using `model.Actor.Label`, followed by the text. There is no `Source:` line.
  Outbound messages are rendered only by views that show history
  (`### Reply — …`).
- **Timeline.** Inbound messages are tinted and labelled with their actor: the
  user's name, "Trigger", or no author for an unspecified actor. Outbound
  messages keep showing the agent's name, as reports do today; they are not
  labelled "Reply".

### User-facing names

"Message" replaces "instruction" everywhere a person reads or types it; the
agent's tool becomes `reply`, and its messages are "replies" where a view needs
to tell the two directions apart, except on the timeline, which shows the
agent's name. "Prompt" (an agent's and a trigger's) keeps its name: it is
configuration, and becomes a message on each task it starts. The MCP
protocol's own `instructions` field (`mcpserver.Instructions`,
`mcpbridge.OrgsInstructions`, `mcpswap`) is unrelated and keeps its name.

Every place the terms appear, and what each becomes:

| Where | Today | Becomes |
| --- | --- | --- |
| `proto/gritz/v1/gritz.proto` | `Instruction` (`text`, `url`), `CreateTaskRequest.instructions`, `UpdateTaskRequest.add_instructions`, `InstructionPayload`, `ReportPayload`, `Event.instruction`/`report`, `UploadLogs` + `LogEntry`, `Actor.kind` string, `UploadLogs` doc comment, `Actor` comment, `ListEventsByTaskRequest.types` comment, `Agent.prompt` and `AgentTrigger.prompt` comments | `MessageInput` (`text` only), `messages`, `add_messages`, `MessagePayload` (`text`, `actor`), `Event.message`; `instruction`/`report` deprecated, never written; `Reply` + `ReplyRequest` (no `url`); `ActorKind` enum; comments as above (see [Proto](#proto)) |
| `internal/model/event.go` | `EventTypeInstruction`, `EventTypeReport`, `InstructionPayload`, `ReportPayload`, actor kinds `user`/`runner`/`router` | `EventTypeMessage`, `MessagePayload` with `Inbound`, `ToAgent`, `ActorKindTask`, `TaskActor`, `Actor.Label`; the empty kind is unspecified |
| `internal/model/task.go`, `agent.go` | Comments: "instruction events", trigger `Prompt` "as an instruction" | "message events", "as a message" |
| `internal/protoconv/event.go` | `instruction`/`report` arms both ways; `Actor.kind` as a string | `message` arm both ways; `ActorKind` ↔ model kind strings; `UpgradeEvent` converting the deprecated arms |
| `internal/store/event.go`, `sql/queries/event.sql` | `toEventPayload` instruction/report cases; comments naming the agent's brief as an instruction + external filter, stale since `get_my_task` was removed | `message` case; the comments name the timeline's `event_types` filter only |
| `internal/store/sql/migrations` | — | The migration above |
| `internal/runner/runnerstore` | Decodes event blobs as-is | Calls `protoconv.UpgradeEvent` on read; no migration |
| `internal/runner/eventfile` | `protojson.Unmarshal` | Same path; `DiscardUnknown` and `protoconv.UpgradeEvent` on read |
| `internal/auth/apiauth` | Task tokens without identity | `AppClaims.TaskID`, `AuthTypeTask`, `UserInfo.TaskID` |
| `internal/server/apiserver/task.go` | `req.Instructions`, `req.AddInstructions` → `InstructionPayload` with `URL` | `req.Messages`, `req.AddMessages` → `taskservice.Message`; task caller rejected on `add_messages` |
| `internal/server/apiserver/log.go` | `UploadLogs`, `reportLogType = "llm"` | Removed; `Reply` in `apiserver/message.go` |
| `internal/server/taskservice` | `CreateParams.Instructions`, `UpdateParams.AddInstructions`, field `"instructions"`, log attr `instructions_added`, `User` | `CreateParams.Messages`, `UpdateParams.AddMessages`, `"messages"`, `messages_added`, `Caller`, `TaskActor`, `Tx.Reply` |
| `internal/server/eventrouter/eventrouter.go` | `create` builds `[]model.InstructionPayload` from the prompts | `[]taskservice.Message` (actor `router` from `RouterActor`) |
| `internal/runner/agentmcp/xmcp.go` | `report` tool ("Report a problem or log message…", `UploadLogs` with `llm`, "Report submitted") | `reply` tool ("Reply to whoever wrote to the task: what you did, found or need. Shown on the task's timeline.", `text` only, calls `Reply`, "Reply sent") |
| `internal/runner/agent/driver.go` | `promptEvents` keeps `GetInstruction() != nil \|\| GetExternal() != nil`; comments | Keeps `model.ToAgent` events; comments |
| `internal/runner/agent/agentprompt` | `renderEvent` "### Instruction" with `Source:`, "### Report"; `PROMPT.md` "most recent instruction or event url", "Use gritz:report to log important observations" | "### Message from …" without `Source:`, "### Reply"; "the most recent event url", "Use gritz:reply to tell the user what you did or found" |
| `internal/server/mcpserver/task.go` (`gritz mcp`) | `create_task.instruction`, `update_task.instruction` + `url` ("url needs an instruction"), descriptions, `get_task.event_types` values `instruction`, `report`, `reset_sandbox` description "instructions" | `create_task.message`, `update_task.message`, no `url` input; `event_types` values `message`, `external`, `lifecycle`, `link`; descriptions say "message" |
| `internal/server/mcpserver/agent.go` | `prompt` described as "the first instruction", "a second instruction" | "the first message", "a second message" |
| `internal/command/task_create.go`, `task_update.go` | `--instruction, -i`; `--add-instruction, -i` | `--message, -m` on both |
| `internal/gritzclient` | `UploadLogs` in the client and its moq | `Reply` |
| `webui/src/lib/timeline.ts` | `TimelineItem` kinds `instruction`, `report`; lifecycle actor kind as a string | one `message` kind with `actor` and `inbound`; `ActorKind`; lifecycle `Updated instructions` renders `Updated messages` from the migrated fields |
| `webui/src/components/task-timeline.tsx` | `InstructionRow` ("Instruction", URL link), `ReportRow` (agent name) | `MessageRow`: inbound tinted, labelled with the actor (user name, "Trigger", none when unspecified); outbound labelled with the agent name, as reports are now |
| `webui/src/components/task-composer.tsx` | "Send an instruction…", "Send instruction", `initialInstruction` | "Send a message…", "Send message", `initialMessage` |
| `webui/src/routes/tasks.$id.tsx`, `tasks.new.tsx` | `addInstructions`, `instructions`, comments | `addMessages`, `messages` |
| `webui/src/components/agent-form.tsx`, `agent-overview.tsx`, `lib/agents.ts` | Prompt hints "The first instruction …", "An instruction the created task gets …" | "The first message …", "A message the created task gets …" |
| `webui/src/hooks/use-org-sse.ts` | Comment "Reports and lifecycle transitions" | "Replies and lifecycle transitions" |
| `n8n-node/nodes/Gritz` | "Instruction" parameters `instruction`, `updateInstruction`; `instructions`/`addInstructions`; activity rows of type `report` | "Message" parameters `message`, `updateMessage`; `messages`/`addMessages`; activity rows of type `reply` from outbound messages |
| `diagrams/src/scenes/create-task.tsx` | "instruction" labels | "message" |
| Tests | e2e (`internal/e2e/api`, `scenario`), `agentmcp`, `agentprompt`, `driver`, `taskevents`, `runnerstore`, `eventfile`, `mcpserver`, `eventrouter`, `model`, `protoconv`, `testx/protovariants` | Renamed alongside each layer |
| Docs (user) | `getting-started`, `index`, `concepts/tasks` ("Instructions and runs"), `concepts/agents`, `concepts/schedules`, `concepts/events-and-links`, `concepts/orgs-members-keys`, `concepts/workspaces`, `using/web-ui`, `using/cli`, `using/agent-tools` (`report`), `integrations/mcp` (`update_task`'s `url`), `reference/cli`, `reference/gritzrpc` (`"instruction"` events, `report` tool) | "message"; `concepts/tasks#messages-and-runs`; `reply`; no message URL; gritzrpc events carry `"message"` with `text` and `actor` |

### gritzrpc

The gritzrpc `run/start` `events` carry `Event` in its protojson form, so a
custom agent sees
`"message": {"text": …, "actor": {"kind": "ACTOR_KIND_USER", "name": …}}`
instead of `"instruction": {"text": …}`. Only inbound messages appear there,
and once the last layer lands never an `instruction`, since the driver reads
its events through `UpgradeEvent`. `protocolVersion` goes to `2`, so an agent
written against version 1 fails with `-32000` instead of silently ignoring its
messages.

### API

```go
package model // github.com/gritzapp/gritz/internal/model

const EventTypeMessage = "message" // new
// removed in the last layer: EventTypeInstruction, EventTypeReport

// MessagePayload is the body of a message event: text written to the task.
type MessagePayload struct { // new; replaces InstructionPayload and ReportPayload
	Text  string `json:"text"`
	Actor Actor  `json:"actor"`
}

// Inbound reports whether the message is written to the task's agent rather
// than by it: every actor but the task's own.
func (p *MessagePayload) Inbound() bool

// ToAgent reports whether an event belongs in the agent's brief: an external
// event or an inbound message.
func ToAgent(p EventPayload) bool // new

// ActorKindTask is the task's own coding agent.
const ActorKindTask = "task" // new

// TaskActor is the actor of the task's own coding agent.
var TaskActor = Actor{Kind: ActorKindTask} // new

// Label names the actor for a timeline or prompt line, such as a user's name
// or "trigger"; empty for the unspecified actor.
func (a Actor) Label() string // new
```

```go
package protoconv // github.com/gritzapp/gritz/internal/protoconv

// UpgradeEvent rewrites a deprecated instruction or report arm in place as a
// message: an instruction as an inbound message with an unspecified actor, a
// report as a message from the task. Other events are left as they are. Used
// by the runner's replica and the driver's event file on read; removed with
// the deprecated arms.
func UpgradeEvent(ev *gritzv1.Event) // new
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
task and calls `Tx.Reply`. The agent's `reply` tool calls `Reply`. The runner's
replica and the driver's event file pass every event they read through
`protoconv.UpgradeEvent`. The prompt's reader (`agent.Driver`) filters with
`model.ToAgent`; history views render every message by its actor.

## Implementation Plan

The old event types stay until the end. The first layers add the `message` arm
next to `instruction` and `report` and teach every reader all three; then each
writer moves onto `message` in its own layer; the last layer converts the
stored stream and removes the old types from everything but the deprecated
proto arms. Every layer is deployable on its own, and while the move is in
progress the prompt filter, prompt rendering, the timeline and protoconv
handle all three types.

1. **Task caller identity and the actor enum** — Delivers:
   `AppClaims.TaskID`, `AuthTypeTask`, `UserInfo.TaskID`,
   `NewTaskTokenClaims(orgID, taskID, …)`, `taskservice.Caller` replacing
   `User`, `model.ActorKindTask`/`TaskActor`, `Actor.Label`; the `ActorKind`
   proto enum at `Actor` field 3, its protoconv mapping, `eventfile`'s
   `DiscardUnknown`, and the web UI's lifecycle rendering of the enum and of
   `by task`. Depends on: nothing. Verifiable by: an e2e test where a task
   renames itself with `update_my_task` and its `UPDATED` lifecycle event has a
   `task` actor; an `eventfile` test reading a line with a string actor kind.
2. **The `message` arm and its readers** — Delivers: `MessagePayload` at
   `Event` field 11, `model.EventTypeMessage`/`MessagePayload`/`Inbound`,
   `ToAgent` (accepting instructions too), protoconv both ways, the store's
   `message` case, `promptEvents` filtering with `ToAgent`, prompt rendering of
   messages by actor, the web UI's `message` timeline item and `MessageRow`,
   n8n's `reply` activity rows, `gritz mcp`'s `message` `event_types` value,
   and gritzrpc `protocolVersion: 2`. Nothing writes a message yet. Depends
   on: (1). Verifiable by: protoconv, store, `agentprompt` and driver tests
   with hand-built message events of every actor kind; a timeline showing a
   seeded message beside instructions and reports; `pnpm lint`.
3. **Replies** — Delivers: `Reply` and `ReplyRequest`, `taskservice.Tx.Reply`,
   `apiserver.Reply`, the `reply` agent tool and `PROMPT.md`'s "Use
   gritz:reply …"; `UploadLogs`, `LogEntry` and the `report` tool removed.
   Depends on: (2). Verifiable by: an e2e test where the agent replies and the
   message has a `task` actor, doesn't wake the task and isn't in the next
   brief; a reply from another task's token is `permission_denied`.
4. **The router's prompts** — Delivers: `taskservice.CreateParams.Messages`
   beside `Instructions`, and `eventrouter.Router.create` writing the agent's
   and the trigger's prompts as `router` messages. Depends on: (2).
   Verifiable by: eventrouter and e2e tests where a trigger's prompt, and a
   schedule's, arrive as `router` messages in the task's first brief.
5. **`CreateTask` and `UpdateTask` messages** — Delivers: `MessageInput`
   (`text` only), `messages`/`add_messages`, `UpdateParams.AddMessages`,
   `CreateParams.Instructions` and `UpdateParams.AddInstructions` removed,
   `UpdateTask`'s task-caller rejection, the `messages` changed field, and the
   callers: `--message, -m` on `task create` and `task update`;
   `create_task.message` and `update_task.message` without `url` in
   `gritz mcp`; the web UI composer's "Send a message…", agent-form hints and
   `addMessages`; n8n's "Message" parameters; `PROMPT.md`'s
   "most recent event url". Depends on: (3), (4). Verifiable by: e2e tests for
   a `user` message from `CreateTask` and `UpdateTask` with the caller's name,
   and `add_messages` from a task token being `permission_denied`;
   `gritz task create -m …` against `mise run dev`; mcpserver tests;
   `pnpm lint`; the n8n node's build and tests.
6. **Convert the stream and retire the old types** — Delivers: the Postgres
   migration; `instruction` and `report` marked deprecated in the proto;
   `protoconv.UpgradeEvent`, called by `runnerstore` and `eventfile` on read;
   `model.InstructionPayload`, `ReportPayload` and their event types removed,
   with their cases in protoconv's model mapping, the store, `ToAgent`,
   prompt rendering, the timeline and n8n. Depends on: (5). Verifiable by:
   the migration up and down on a copy of the stream (instructions become
   messages with an unspecified actor, reports become `task` messages, changed
   fields read `messages`); runnerstore and eventfile tests reading blobs and
   lines written with the old arms and getting messages back.

A follow-up, once every task from before layer 6 is archived, removes the
deprecated arms, `InstructionPayload`, `ReportPayload`, `UpgradeEvent` and
`eventfile`'s `DiscardUnknown` (see
[the runner's and the driver's copies](#the-runners-and-the-drivers-copies)).

The user docs follow through the docs task that reviews each push to `master`,
using the inventory above.

## Trade-offs

- **One arm with an actor vs. two arms renamed.** Keeping two types (say
  `message_in` and `reply`) would avoid deriving direction, but it keeps two
  payloads and two code paths for one shape, and still leaves inbound text
  without an author. Deriving direction from the actor matches how the stream
  already derives direction from type, and one predicate (`ToAgent`) decides
  what the prompt carries.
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
- **An unspecified actor for old instructions vs. inferring one.** Matching
  instructions to their transaction's lifecycle event by xid, timestamp and id
  distance would recover most authors, but it is a heuristic over history,
  and it still leaves the instructions converted from `tasks.instructions`
  without one. The enum's zero value gives those messages an honest "no
  author" that every reader already handles as inbound.
- **No URL on messages.** The instruction URL is set only by `gritz mcp`'s
  `update_task` `url` input and direct API callers, renders as one `Source:`
  line, and duplicates what links record. Dropping it leaves one field on every message and one way to
  attach a resource: the text, or `create_link`.
- **Thin layers with three readable types vs. one switch.** Moving one writer
  per layer means the readers carry instruction, report and message handling
  for a few layers. In exchange, each writer's move is small, reviewable and
  deployable alone, and the stored stream is converted only once nothing
  writes the old types.
- **Deprecated arms vs. dropping the local copies.** Emptying the runner's
  replica and moving the event file would keep the proto clean, but every
  runner would resync from scratch and every running sandbox would get its
  whole stream forwarded again. Two deprecated arms and one converter cost
  little and go away in a follow-up, as an explicit exception to CLAUDE.md's
  "No backwards compatibility".

## Open Questions

None.
