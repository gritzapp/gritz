---
title: disable_link agent tool
description: A task can't stop receiving events on one of its links, so a check-in woken by a schedule pings forever once its work is done.
---

Issue: https://github.com/gritzapp/gritz/issues/2656

## Problem

A link delivers events to its task until the task is archived, and nothing a
task can do ends that sooner.

The case that hurts is a check-in. A task links itself to a schedule
(`gritz://schedule/<id>`, link type `gritz.schedule`) through a link kind whose
`schedule.fired` entry has `wake`. Every 10 minutes the schedule wakes the
task, and the task pings someone on Slack: "you still haven't done X". Once X
is done, the task has no way to stop:

- [`FindSubscribedLinks`](https://github.com/gritzapp/gritz/blob/master/internal/store/link.go)
  returns every link with a kind on the URL whose task is unarchived. Archiving
  is the only way out.
- The agent tools in
  [`internal/runner/agentmcp/xmcp.go`](https://github.com/gritzapp/gritz/blob/master/internal/runner/agentmcp/xmcp.go)
  are `create_link`, `report`, `update_my_task` and `get_github_token`. None
  removes or disables a link, and none archives the task.
- Auto-archive never fires. The archiver archives a terminal task once its
  delay has passed, but each wake starts the task again. With a delay longer
  than the schedule interval the task never stays finished long enough; with
  a shorter one it is archived between every pair of check-ins, long before X
  is done.

The link's claim has the same lifetime. A trigger that `yield_to`s it keeps
yielding until the task is archived, even after the task is done with the
resource.

## Design

A task disables one of its links. A disabled link stays on the task, as
history, but receives no events and holds no claim. Disabling is one-way.

### Schema

A new migration, `internal/store/sql/migrations/<ts>_task_link_disabled.sql`:

```sql
-- migrate:up
ALTER TABLE task_links ADD COLUMN disabled_at timestamp;

DROP INDEX idx_task_links_subscribed;
CREATE INDEX idx_task_links_subscribed ON task_links (url)
  WHERE kind <> '' AND disabled_at IS NULL;

-- migrate:down
DROP INDEX idx_task_links_subscribed;
CREATE INDEX idx_task_links_subscribed ON task_links (url) WHERE kind <> '';

ALTER TABLE task_links DROP COLUMN disabled_at;
```

`NULL` is enabled. Existing rows are all enabled, so there is nothing to
backfill. The partial index that `FindSubscribedLinks` reads narrows to the
rows it can return.

### Delivery and claims

`FindSubscribedLinks` gains `AND l.disabled_at IS NULL`:

```sql
-- name: FindSubscribedLinks :many
SELECT l.id, l.task_id, l.relevance, l.url, l.title, l.created_at, l.kind, l.claim, t.org_id, t.agent_id
FROM task_links l
JOIN tasks t ON l.task_id = t.id
WHERE l.url = sqlc.arg(url) AND l.kind <> '' AND l.disabled_at IS NULL
  AND t.archived = FALSE
  AND t.org_id = ANY(sqlc.arg(org_ids)::BIGINT[])
ORDER BY t.org_id, l.task_id, l.id;
```

That one change covers both halves. `Router.plan`
([`internal/server/eventrouter/eventrouter.go`](https://github.com/gritzapp/gritz/blob/master/internal/server/eventrouter/eventrouter.go))
builds its deliveries from these rows and collects the same rows into `links`,
which `AgentTrigger.YieldedTo` scans for claims. No other query reads
`task_links.claim`. So **a disabled link gives up its claim**: a trigger that
`yield_to`s it no longer yields to it. The doc comments that say a task holds
its claim "while it is unarchived" (`model.Link.Claim`, `TaskLink.claim`,
`TriggerMatch.YieldedTo`, the `yield_to` description in
`internal/server/mcpserver/agent.go`) become "while the link is enabled and its
task unarchived".

`ListLinksByTask` keeps returning disabled links, with `disabled_at`, so the
task's link list is complete.

### API

`proto/gritz/v1/gritz.proto`:

```protobuf
service GritzService {
  // ...
  rpc DisableLink(DisableLinkRequest) returns (DisableLinkResponse);
}

message TaskLink {
  // ... fields 1–10 unchanged; claim's comment becomes:
  // The claim the link holds on its URL while it is enabled and its task is
  // unarchived, copied from its kind when it was created. Empty for none.
  string claim = 10;
  // When the link was disabled; unset while it is enabled. A disabled link
  // receives no events and holds no claim.
  google.protobuf.Timestamp disabled_at = 11;
}

// DisableLinkRequest stops a task's links on url from receiving events and
// holding their claims. url matches a link when it equals the link's URL or
// the link type of the link's kind canonicalizes it to the link's URL, so the
// URL the task passed to CreateLink works. Every enabled link of the task on
// url is disabled. Links that are already disabled are left as they are, so
// disabling twice does nothing. It fails with `not_found`, listing the task's
// enabled link URLs, when no link of the task matches url, and with
// `failed_precondition` on an archived task. There is no way to enable a link
// again: create a new one with CreateLink.
message DisableLinkRequest {
  int64 task_id = 1;
  string url = 2;
}

message DisableLinkResponse {
  // The task's links on url, including those that were already disabled.
  repeated TaskLink links = 1;
}

message LinkPayload {
  // ... fields 1–7 unchanged
  // Set on the link event DisableLink writes. The link's other fields repeat
  // the link it disabled.
  bool disabled = 8;
}
```

**Authorization.** `DisableLink` is gated like `CreateLink`: `OpTaskWrite`
checked coarsely, then against the loaded row's `Task.ScopeAttr()`. A task
token holds `task.write` on its own task id only
([`internal/auth/agentauth/scope.go`](https://github.com/gritzapp/gritz/blob/master/internal/auth/agentauth/scope.go)),
and the handler only touches links whose `task_id` is the request's
`task_id`, so a task can disable its own links and no others. Org keys and
users with `task.write` can disable any task's links in their org through the
same RPC; nothing calls it that way yet, and nothing needs to stop them.

**Archived tasks.** An archived task fails with `failed_precondition`, as in
`CreateLink`. Archiving already stops every link of the task, and keeping the
two RPCs alike means an archived task's links never change. A task token never
gets that far: its scope requires `task.archived:"false"`, so it is denied with
`permission_denied` first, exactly as with `CreateLink`.

**Handler** (`internal/server/apiserver/link.go`), in one transaction:

1. Load the task, check scopes and `Archived` as `CreateLink` does.
2. List the task's links (`ListLinksByTask`) and keep the ones `url` matches.
   None: `not_found` with the enabled links' URLs, the way `newLink` lists
   kinds, which is how a confused agent finds the right URL.
3. Take `store.LockResource(orgID, link.URL)` — the lock `Router.Route` takes
   before planning — so a route on the resource that's already running
   finishes first, and none that starts afterwards sees the link.
4. `store.DisableLinks` on the matched IDs. For each link it actually
   disabled, append a link event with `Disabled: true`.
5. Commit, then publish a `change` notification with
   `{Action: "updated", Type: "task_links", ID: taskID}` and
   `{Action: "updated", Type: "link", ID: linkID}` per disabled link.

Every enabled link on the URL is disabled, whatever its kind. A task with two
kinds on one URL that wants to keep one has no case today (see
[Open Questions](#open-questions)).

The link event keeps the timeline the source of truth: `task_links` stays a
projection of the link events, and a disable is visible where the creation
was. It reuses the `link` arm with a flag instead of adding an arm, since the
renderers that show a link already have every field it needs.

### Go API

```go
package model // github.com/gritzapp/gritz/internal/model

type Link struct {
	// ... unchanged
	// DisabledAt is when the link was disabled; nil while it is enabled. // new
	DisabledAt *time.Time `json:"disabled_at,omitempty"`
}

// DisableEventPayload builds the link event body that records disabling l. // new
func (l *Link) DisableEventPayload() *LinkPayload

type LinkPayload struct {
	// ... unchanged
	// Disabled marks the event that disabled the link. // new
	Disabled bool `json:"disabled,omitempty"`
}
```

```go
package store // github.com/gritzapp/gritz/internal/store

// DisableLinks disables the links in ids that are enabled, at at, and returns the IDs it disabled. // new
func (s *Store) DisableLinks(ctx context.Context, tx pgx.Tx, ids []int64, at time.Time) ([]int64, error)
```

```sql
-- name: DisableLinks :many
UPDATE task_links SET disabled_at = sqlc.arg(at)
WHERE id = ANY(sqlc.arg(ids)::BIGINT[]) AND disabled_at IS NULL
RETURNING id;
```

`DeleteLink` has no caller and goes in the same change.

```go
package apiserver // github.com/gritzapp/gritz/internal/server/apiserver

// DisableLink disables the task's links on a URL. // new
func (s *Server) DisableLink(ctx context.Context, req *gritzv1.DisableLinkRequest) (*gritzv1.DisableLinkResponse, error)
```

`gritzclient.Client` is the generated `gritzv1connect.GritzServiceClient`, so it
gains `DisableLink` from the proto; `ClientMock` is regenerated.

```go
package agentmcp // github.com/gritzapp/gritz/internal/runner/agentmcp

// disableLink is the disable_link tool: it calls DisableLink for the current task. // new
func (s *Server) disableLink(ctx context.Context, req *mcp.CallToolRequest, input disableLinkInput) (*mcp.CallToolResult, any, error)
```

`protoconv.LinkToProto`/`LinkFromProto` and the `LinkPayload` conversions carry
the new fields.

**How it fits:** the agent's `disable_link` calls `gritzclient.Client.DisableLink`
with the task token; the server's `DisableLink` handler calls
`store.LockResource`, `store.DisableLinks` and `store.CreateEvent` in one
transaction. The router reads the result through `FindSubscribedLinks`.

### The `disable_link` tool

```go
mcp.AddTool(server, &mcp.Tool{
	Name:        "disable_link",
	Description: "Stop receiving events on one of the current task's links, and give up its claim. Pass the URL you linked. Disabling can't be undone; create_link again to receive the events again.",
}, s.disableLink)

type disableLinkInput struct {
	URL string `json:"url" jsonschema:"URL of a resource the task linked, as passed to create_link"`
}
```

It returns `Link disabled: <url>`, or `Link already disabled: <url>` when
every matched link was. Errors come back as tool errors like `create_link`'s.

**By URL, not by id.** The agent knows the URL: it passed it to
`create_link`, and it is in the link block of its first-run brief and in the
link event of a later run. It doesn't know the id: `create_link` answers
`Link created: <url>`, the brief's `linkBlock` prints no id, and `get_my_task`,
which returned the full link rows, was removed in #2655. An id would need a
lookup tool first, or a change to every place a link is shown to the agent.
Matching through the kind's link type means the URL doesn't need to be
canonical, as with `create_link`. Since a task can link one URL more than once
(below), the URL disables all of them, which is what "stop receiving events
on this resource" means.

### Linking again

Disabling is one-way, and there is no `enable_link`. A task that wants the
events back calls `create_link` again.

`task_links` has no unique constraint on `(task_id, url)` and `CreateLink`
doesn't look for an existing link, so this inserts a second, enabled row on
the same URL, with a new id and the kind's current claim. The disabled row
stays as history. The router sees only the new one; were both enabled,
`Router.plan` delivers each event to a task once anyway, through its first
matching link. Nothing changes in `CreateLink`.

### Showing the disabled state

`get_my_task` no longer exists (#2655); what an agent knows about its links is
what its prompt tells it. So:

- **Agent prompt.** `agentprompt.linkBlock` takes the disabled state. A
  standing link in the first-run brief that's disabled renders
  `· (disabled: <kind>)` in place of `· (subscribed: <kind>)`; a link event
  with `disabled` renders as `### Link disabled: <title> — <time>`. A task
  relaunched after its sandbox was reset, or one that disabled and relinked,
  sees both rows and which one is live.
- **Web UI.** `task-links.tsx` greys out a disabled link and `LinkKindMark`
  reads "disabled" instead of the kind and claim, with the time in its
  tooltip. The timeline's `LinkRow` renders a disable event as a slim "Link
  disabled" line. There is no disable button: one-way and agent-driven is the
  scope here.
- **Server MCP.** `get_task`'s `taskLink` gains `disabled_at` (RFC 3339,
  omitted while enabled).

### After disabling

A check-in task's last run calls `disable_link` and finishes. No other link
wakes it, so it stays terminal, and the archiver archives it once its agent's
auto-archive delay has passed. A route on the schedule that was already in
flight when the task disabled its link may still add one `schedule.fired`
event; `LockResource` means it finishes before `DisableLink` commits, so at
most that one event lands after the disable starts, and none after it returns.

### Recommended setup for check-ins

Creating the task and waking it come from different events:

An agent (sketched in YAML; the fields are the agent's):

```yaml
name: checkin
prompt: |
  The event that created you names a person and a piece of work. Ping them
  on Slack until it's done. On your first run, create_link
  gritz://schedule/42 with kind checkin-tick. On every wake, check whether
  it's done: if not, ping again; if so, disable_link gritz://schedule/42.
triggers:
  - source: custom          # or a Jira or GitHub event; or none, and create_task
    type: checkin.requested
links:
  - type: gritz.schedule
    kind: checkin-tick
    events:
      - type: schedule.fired
        wake: true
schedules:
  - name: tick              # id 42
    cron_expr: "*/10 * * * *"
```

- Something other than the schedule creates the task: a custom event, a Jira
  or GitHub event, or a manual `create_task`.
- The schedule has no trigger that matches it, so firing it creates nothing.
  It only wakes the tasks linked to it.
- One schedule serves every check-in task. Each links to it on its first run,
  and each disables its own link when its X is done, without touching the
  others.
- The link kind has no claim, since nothing yields to it.

**Why not one schedule for both.** It is tempting to drop the separate
creating event: a trigger on `schedule.fired` with `yield_to: [checkin]`
creates the task, the task links the schedule with a kind whose claim is
`checkin`, and later fires wake it instead of creating more, because the
trigger yields to the claim. That breaks exactly when the check-in ends:
disabling the link drops the claim, so the schedule's next fire finds nobody
holding it and creates a new task, which starts pinging again. Leaving the
link enabled to keep the claim keeps the pings. And with the claim on the
schedule's one URL, the schedule can only ever run one check-in at a time.

### Docs

The docs task updates these after the implementation lands:

- `using/agent-tools`: a `disable_link` section, and a line in `create_link`'s
  that linking a disabled URL again creates a new link.
- `concepts/agents`: "Link kinds" says a disabled link receives nothing;
  "Claims" says a link holds its claim while it is enabled and its task is
  unarchived; the check-in setup above as an example, with why one schedule
  can't both create and wake.
- `reference/api`: embeds the proto, so the new RPC and fields appear with
  their comments; no prose change.

`concepts/schedules` may want a pointer to the check-in example, since a
schedule with no matching trigger is new there.

## Implementation Plan

1. **Migration and store** — Delivers: the `disabled_at` column, the
   re-created partial index, `model.Link.DisabledAt`, `FindSubscribedLinks`
   skipping disabled links, `ListLinksByTask` returning `disabled_at`,
   `store.DisableLinks`, and `DeleteLink` removed. Depends on: nothing.
   Verifiable by: store tests that a disabled link is neither found nor
   counted by `YieldedTo` through `Router.Plan`, and that disabling twice
   returns no IDs the second time.
2. **`DisableLink` RPC** — Delivers: the proto changes, `LinkPayload.Disabled`,
   the handler, `gritzclient`, and the doc comments on claims. Depends on: (1).
   Verifiable by: e2e API tests in `internal/e2e/api/link_test.go` — a task
   token disables its own link by a non-canonical URL, can't disable another
   task's, gets `not_found` for an unlinked URL, gets nothing new on a second
   disable; a disabled `gritz.schedule` link isn't woken by the schedule, and
   a trigger stops yielding to it.
3. **Agent tool and prompt** — Delivers: `disable_link` in `agentmcp`, the
   disabled rendering in `agentprompt` and its goldens. Depends on: (2).
   Verifiable by: `xmcp_test.go`, golden tests, and a check-in run on the dev
   stack.
4. **Server MCP and web UI** — Delivers: `disabled_at` in `get_task`, the
   disabled link and the timeline line. Depends on: (2). Verifiable by:
   `get_task` on a task with a disabled link; the task page on the dev stack.

## Trade-offs

- **Delete instead of disable.** Deleting the `task_links` row would need no
  migration, and `DeleteLink` already exists. But the link event would point at
  a row that's gone, the task's links would lose the history of what it was
  subscribed to, and the UI couldn't show why it stopped hearing about a
  resource.
- **Reversible (`enable_link`).** It would need a second tool and an answer to
  what re-enabling does to a claim someone else has since taken. `create_link`
  already brings the events back, with a fresh claim on the kind as it is now.
- **Let the task archive itself.** An `archive_my_task` tool also stops the
  pings, but it is coarser: it drops every link and claim the task holds, and
  revokes its token mid-run. A check-in task that also linked the PR it's
  chasing may want to keep that.
- **Disabled links keep their claim.** Keeping the claim would let the
  one-schedule setup work. But a claim exists so triggers don't create a
  second task for a resource someone is still on; a task that disabled the
  link has said it isn't. And it would leave a task that finished its work
  blocking triggers until auto-archive.
- **A new event arm.** A `link_disabled` arm in `Event` would be more
  explicit, but every renderer of the `link` arm would need a sibling for one
  field.

## Open Questions

- **Which schedule.** The agent's prompt has to name the schedule's URL,
  `gritz://schedule/<id>`, and the id is only known once the schedule is
  saved. Should the first-run brief list the agent's schedules with their
  URLs, as it lists link kinds?
- **Narrowing by kind.** Should `disable_link` take an optional `kind`, for a
  task linked to one URL through two kinds that wants to keep one? No agent
  does that today.
- **Disabling from the UI.** A human may want to stop a runaway check-in
  without archiving the task. The RPC already allows it with `task.write`;
  the question is only whether to add the button now.
