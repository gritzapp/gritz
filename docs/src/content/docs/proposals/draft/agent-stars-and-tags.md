---
title: Agent stars and tags
description: As an org's agents grow in number, the Agents page and agent pickers become hard to scan for the agents a person actually works with.
---

Issue: https://github.com/gritzapp/gritz/issues/2539

## Problem

The Agents page (`webui/src/routes/agents.index.tsx`) lists every agent in the
org, ordered by name (`ListAgents` → `ORDER BY name, id`). The agent picker in
the task form (`webui/src/components/agent-select.tsx`) shows the same flat
list. Neither offers a way to narrow it. Once an org has a few dozen agents,
finding "my" agents, or the agents that belong to one team or repository,
means scrolling or remembering names.

The issue asks for two things, which answer different questions:

- **Stars** ("bookmark"): *which agents do I care about?* This is personal.
  Two members of the same org star different agents.
- **Tags** ("group"): *what is this agent about?* This is shared. A tag like
  `docs` or `pagerduty` describes the agent for everyone in the org.

This proposal covers both, as independent features that share one filter bar.
Stars are the smaller and more directly requested half, so they land first.

## Design

### Stars

A star is a row tying a user to an agent. It is per user, not per org member
role, and it is not visible to other users.

#### Schema

```sql
-- migrate:up

-- A user's starred agents. Personal: only the user sees their stars.
CREATE TABLE agent_stars (
    user_id    text   NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    agent_id   bigint NOT NULL REFERENCES agents(id) ON DELETE CASCADE,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, agent_id)
);

-- migrate:down

DROP TABLE IF EXISTS agent_stars;
```

Agents are soft-deleted (`deleted_at`), so the cascade only fires on a hard
delete. A soft-deleted agent's stars stay in the table but are never read: every
query joins on `agents.deleted_at IS NULL`. No org_id column is needed — the
agent carries it, and every query scopes by `agents.org_id = $org`.

#### Queries

`ListAgents` and `GetAgent` gain the caller's user id and return whether the
caller starred the agent:

```sql
-- name: ListAgents :many
SELECT a.id, ..., a.monogram_text,
       EXISTS (
           SELECT 1 FROM agent_stars s
           WHERE s.agent_id = a.id AND s.user_id = sqlc.arg(user_id)
       ) AS starred
FROM agents a
WHERE a.org_id = sqlc.arg(org_id) AND a.deleted_at IS NULL
ORDER BY a.name, a.id;

-- name: StarAgent :exec
INSERT INTO agent_stars (user_id, agent_id)
SELECT sqlc.arg(user_id), a.id FROM agents a
WHERE a.org_id = sqlc.arg(org_id) AND a.id = sqlc.arg(agent_id) AND a.deleted_at IS NULL
ON CONFLICT DO NOTHING;

-- name: UnstarAgent :exec
DELETE FROM agent_stars
WHERE user_id = sqlc.arg(user_id) AND agent_id = sqlc.arg(agent_id);
```

`ListAgentsForEvent` (routing) is unchanged; stars have no effect on routing.

#### Proto

```protobuf
service GritzService {
  // StarAgent stars the agent for the calling user. Starring a starred agent
  // is a no-op. It fails with `not_found` if the agent doesn't exist in the
  // caller's org, and with `failed_precondition` for an API key caller, which
  // has no user to star for.
  rpc StarAgent(StarAgentRequest) returns (StarAgentResponse);
  // UnstarAgent removes the calling user's star from the agent. Unstarring an
  // agent that isn't starred is a no-op.
  rpc UnstarAgent(UnstarAgentRequest) returns (UnstarAgentResponse);
}

message Agent {
  // ...
  // Output only: whether the calling user starred the agent. Always false for
  // an API key. CreateAgent and UpdateAgent ignore it.
  bool starred = 14;
}

message StarAgentRequest { int64 id = 1; }
message StarAgentResponse {}
message UnstarAgentRequest { int64 id = 1; }
message UnstarAgentResponse {}
```

Two RPCs rather than `SetAgentStarred(id, bool)` match how the UI calls it (a
toggle that knows its current state) and keep each one trivially idempotent.

Starring needs `authscope.OpOrgRead`, not `OpOrgWrite`: it changes nothing
another member sees, and a read-only member should be able to keep a
bookmark list.

The caller's user is `apiauth.UserInfo.ID` for cookie and app (OAuth) callers.
API keys (`keys` table) aren't tied to a user, so for `AuthTypeKey` callers
`ListAgents` passes an empty user id (`starred` is always false) and
`StarAgent`/`UnstarAgent` fail with `failed_precondition`.

`starred` is on `Agent` because every place that lists agents wants it next to
the agent. Since `UpdateAgent` replaces the agent wholesale from the request,
`AgentFromProto` ignores `starred`, as it ignores the schedules' output-only
fields.

### Tags

Tags are free-form labels on the agent, shared by the org, saved with the rest
of the agent by `CreateAgent`/`UpdateAgent`.

#### Schema

```sql
-- migrate:up

-- The agent's tags, for grouping and filtering in the UI. Shared by the org.
ALTER TABLE agents ADD COLUMN tags text[] NOT NULL DEFAULT '{}';

-- migrate:down

ALTER TABLE agents DROP COLUMN IF EXISTS tags;
```

A `text[]` column rather than a `tags`/`agent_tags` pair of tables: tags have no
attributes of their own (no colour, no description), there is no "rename a tag
across agents" operation, and the org's set of tags is the union over its
agents, computed on the client from `ListAgents`. If tags later grow attributes,
they move to a table then.

#### Proto

```protobuf
message Agent {
  // ...
  // Labels for grouping the agent in the UI, shared by the org. Each is
  // trimmed, lowercased, 1–32 characters of [a-z0-9-_./], and unique within
  // the agent; the server sorts them. They have no effect on routing.
  repeated string tags = 15;
}
```

`validateAgent` normalises (trim, lowercase, sort, dedupe) and rejects a tag
that is empty or outside the character set with `invalid_argument`. Restricting
the set keeps tags usable in a URL search param and makes `Docs` and `docs` the
same tag.

### Model and store

```go
package model // github.com/gritzapp/gritz/internal/model

type Agent struct {
	// ...
	// Tags group the agent in the UI; sorted and unique. // new
	Tags []string
	// Starred is whether the user the agent was loaded for starred it. Only
	// ListAgents and GetAgent set it. // new
	Starred bool
}
```

```go
package store // github.com/gritzapp/gritz/internal/store

// GetAgent returns the org's live agent with id, with Starred for userID; an
// empty userID leaves Starred false. // changed: userID
func (s *Store) GetAgent(ctx context.Context, tx *sql.Tx, orgID int64, userID string, id int64) (*model.Agent, error)

// ListAgents returns the org's live agents by name, then id, with Starred for
// userID; an empty userID leaves Starred false. // changed: userID
func (s *Store) ListAgents(ctx context.Context, tx *sql.Tx, orgID int64, userID string) ([]*model.Agent, error)

// StarAgent stars the org's live agent id for userID. It returns
// ErrNotFound if there is no such agent. // new
func (s *Store) StarAgent(ctx context.Context, tx *sql.Tx, orgID int64, userID string, id int64) error

// UnstarAgent removes userID's star from agent id. // new
func (s *Store) UnstarAgent(ctx context.Context, tx *sql.Tx, userID string, id int64) error
```

Callers of `GetAgent` that load an agent for something other than a user's
view (task creation, schedules, the runner-facing paths) pass `""`. `StarAgent`
detects a missing agent by the insert's row count being zero and the agent not
existing (a re-star is also zero rows), so it checks `GetAgent` first in the
same transaction.

```go
package apiserver // github.com/gritzapp/gritz/internal/server/apiserver

// StarAgent stars the agent for the calling user. // new
func (s *Server) StarAgent(ctx context.Context, req *gritzv1.StarAgentRequest) (*gritzv1.StarAgentResponse, error)

// UnstarAgent removes the calling user's star from the agent. // new
func (s *Server) UnstarAgent(ctx context.Context, req *gritzv1.UnstarAgentRequest) (*gritzv1.UnstarAgentResponse, error)
```

**How it fits:** `ListAgents`/`GetAgent` handlers pass `caller.ID` (or `""` for
`AuthTypeKey`) to the store. `StarAgent`/`UnstarAgent` call the store methods
and return. `validateAgent` normalises `Tags`. Neither feature touches
`eventrouter`.

Starring doesn't publish an SSE notification: it changes only the caller's
view, and the web UI updates its own query cache. Tag changes ride the existing
agent-updated path, since they are part of `UpdateAgent`.

### Web UI

**Agents page** (`agents.index.tsx`). A filter bar above the list, shared by
the List, Cards and Routing views:

- A **Starred** toggle. On, it shows only starred agents.
- A **tag** multi-select (a `Combobox` over the union of the agents' tags).
  Selected tags narrow to agents that carry *any* of them.
- The name **search** box the page would need anyway at this size: a
  case-insensitive substring match on the agent's name.

The filter lives in the route's search params (`?starred=1&tag=docs&tag=ci&q=…`)
so a filtered view can be linked and survives reload. The last-used *starred*
toggle is also remembered per org with `useOrgLocalStorage`, so a user who
works from their stars lands on them by default; an explicit search param
wins. The count beside the heading shows `shown / total` while a filter is on.
An empty result shows "No agents match" with a button to clear the filter.

**Star control.** A star button in each row of `AgentsList`, on each card in
`AgentsCards`, and in the header of the agent page (`agents.$id.tsx`). It sits
above the row's stretched link (`relative z-10`, as the row's other controls
do). Clicking it calls `StarAgent`/`UnstarAgent` and optimistically updates
the `listAgents` and `getAgent` query data; on error it rolls back and shows a
toast. Starred agents get a filled star; unstarred rows show an outlined star
on hover only, so the list doesn't fill with empty stars.

**Tags.** The agent form (`agent-form.tsx`) gets a **Tags** field: a chip input
that suggests the org's existing tags. Rows and cards show the agent's tags as
small badges after the name; clicking one adds it to the filter.

**Agent picker** (`agent-select.tsx`). Starred agents are listed first, under a
"Starred" group, followed by the rest. No filter UI there — the combobox
already searches by name.

### CLI and MCP

No CLI or MCP changes. Stars and tags are a browsing aid in the web UI; the
`gritz mcp` admin tools that list agents get the two new fields for free
through the proto, which is enough for an agent to filter by them if asked.

## Implementation Plan

1. **Stars schema** — Delivers: the `agent_stars` migration and sqlc queries.
   Depends on: nothing. Verifiable by: migration up and down; store tests for
   star, re-star, unstar, star of a deleted agent and of another org's agent.
2. **Stars API** — Delivers: `Agent.starred`, `StarAgent`/`UnstarAgent` RPCs,
   `ListAgents`/`GetAgent` passing the caller's user, the API-key rule.
   Depends on: (1). Verifiable by: apiserver tests — two users in one org see
   their own stars; an API key gets `failed_precondition`; read scope suffices.
3. **Stars UI** — Delivers: the star button on rows, cards and the agent page,
   the Starred toggle in a new filter bar with search params, starred-first
   ordering in `AgentSelect`. Depends on: (2). Verifiable by: starring in the
   dev stack and reloading with `?starred=1`.
4. **Name search** — Delivers: the search box in the filter bar. Depends on:
   (3). Verifiable by: typing in the dev stack.
5. **Tags schema and API** — Delivers: the `tags` column, `Agent.tags`,
   normalisation and validation in `validateAgent`. Depends on: nothing (can
   land in parallel with 1–4). Verifiable by: apiserver tests for
   normalisation and rejected tags; a round trip through `UpdateAgent`.
6. **Tags UI** — Delivers: the Tags field in the agent form, tag badges on rows
   and cards, the tag filter. Depends on: (3) and (5). Verifiable by: tagging
   agents in the dev stack and filtering by tag.

## Trade-offs

**Stars in `localStorage` only.** The Agents page already keeps its view in
`localStorage`, and stars could live there with no backend change. Rejected:
stars would not follow a user across browsers or machines, and the agent picker
on another device would lose them. The server-side table is small and the RPCs
are trivial.

**Only tags, with a personal "my agents" tag.** One mechanism instead of two.
Rejected: tags are shared, so a `mine` tag means nothing when two people use
it, and per-user tags turn a simple shared label into a permission question.
Stars and tags answer different questions; keeping them separate keeps each
simple.

**Only stars.** Covers the issue's "my agents" case with half the work, and is
what lands first. Tags are kept in the proposal because grouping by team or
integration is the other half of the issue's title, and the filter bar is
designed for both; slices 5–6 can be dropped without affecting 1–4.

**Tags as a table with ids.** Would allow renaming a tag in one place and
attaching a colour. Not needed yet; a `text[]` column is one migration and no
new RPCs. Renaming is editing the agents that carry it.

**Folders / a hierarchy.** An agent in exactly one folder is more rigid than
tags and needs its own management UI. Tags with an any-of filter cover the
same need.

**`SetAgentStarred(id, starred)`.** One RPC instead of two. Either is fine;
two mirror the button's two actions and read better in the audit of what the
UI calls.

## Open Questions

- Should starred agents also sort first on the Agents page itself (not just in
  the picker), or is the Starred toggle enough?
- Should the tag filter be any-of (proposed) or all-of? Any-of suits "show me
  docs and ci agents"; all-of suits narrowing within a team.
- Should stars apply anywhere else — e.g. a "Starred agents" section in the
  sidebar, or filtering the tasks list to tasks of starred agents? Filtering
  tasks by agent is a likely follow-up, and stars would make it one click.
- Is the tag character set too strict? It rules out spaces and capitals in
  exchange for URL-safe, case-insensitive tags.
