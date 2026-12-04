---
title: Link on create
description: A task can only be subscribed to a resource by the trigger that created it or by calling create_link itself, so an agent can't have every task listen to a fixed resource from the start.
---

Issue: https://github.com/gritzapp/gritz/issues/2537

Split out of the schedule-events proposal
([#2535](https://github.com/gritzapp/gritz/pull/2535)). Everything here except
[Schedule targets](#schedule-targets) works with the link types that exist
today; that section depends on schedule-events.

## Problem

A task receives the events of a resource only through a subscribed link to it,
and gets one in two ways:

- **A trigger's `link`.** `Router.create` links the task it creates to the
  resource of the event that fired the trigger. It can't link anything else,
  and a task that no trigger created gets nothing.
- **`create_link`.** The task calls it itself. It can only do so once it is
  running, after its first run has started, and only with a URL its prompt or
  an event gave it.

So there is no way to say "every task of this agent listens to X": a tracking
issue, a PagerDuty incident that every task of an on-call agent should hear
about, or, once schedules emit events
([#2535](https://github.com/gritzapp/gritz/pull/2535)), a
schedule. Events on X that arrive before the task links it are lost to it, and
a task created by a person or the API depends on its prompt telling it the
URL.

That is the gap behind [#2469](https://github.com/gritzapp/gritz/issues/2469):
a task that a schedule didn't create has no way to be woken by that schedule.
#2469 also asks for triggers that create drafts and for a waking delivery that
starts a draft; neither is part of this proposal.

### Today's code

- **Link kinds** (`model.AgentLink`, stored in the `agents.links` JSONB column)
  have a `Type`, a `Kind`, a `Claim`, a `Description` and the `Events` they
  deliver. `SchemaRegistry.ValidateAgent` checks them when the agent is saved.
- **Links** (`task_links`, `model.Link`) carry a canonical `URL`, the `Kind` they
  were created with and the kind's `Claim`. Each one is written with a link
  event (`link.EventPayload()`) in the same transaction.
- **Three paths create tasks**, each in its own transaction after
  `LockLiveAgent`:
  - [`apiserver.CreateTask`](https://github.com/gritzapp/gritz/blob/master/internal/server/apiserver/task.go):
    the Web UI's **Run**, `gritz task create`, `gritz mcp`'s `create_task`.
    It writes no links.
  - [`eventrouter.Router.create`](https://github.com/gritzapp/gritz/blob/master/internal/server/eventrouter/eventrouter.go):
    a trigger. It writes the trigger's link, if any.
  - [`scheduler.fire`](https://github.com/gritzapp/gritz/blob/master/internal/server/scheduler/scheduler.go):
    a schedule. It writes no links. The schedule-events proposal removes this
    path and has schedules go through `Router.create`.
- **`CreateLink`** (`apiserver.subscribeLink`) canonicalizes the URL with the
  kind's link type and rejects one that isn't of it. It doesn't check that the
  resource exists, and nothing stops a task from holding two links to the same
  URL.

## Design

A link kind gets a **link on create** list of URLs. Every task of the agent
gets a subscribed link of that kind to each one when the task is created,
whatever creates it: a trigger, a person, the API, a schedule. From then on
they are ordinary links: the kind's events reach the task through them, and
the task holds the kind's claim on each URL while it is unarchived.

```yaml
# agent "Release Shepherd"
links:
  - type: github.issue
    kind: tracker
    description: The release tracking issue every task reports to.
    events:
      - type: issue_comment
        wake: true
    link_on_create:
      - https://github.com/acme/app/issues/100
triggers:
  - source: github
    type: pull_request_opened
    link: github.pr
```

Every task of the agent, whether the PR trigger created it or someone pressed
**Run**, is linked to issue 100 from creation and woken by comments on it.

### Validation

`SchemaRegistry.ValidateAgent` canonicalizes each entry with the kind's link
type, rejects one that isn't of it (the same error `CreateLink` gives), and
rejects duplicates within the kind. The canonical URL is what is saved, so the
editor shows what will be linked. As with `CreateLink`, nothing checks that
the resource exists.

### Writing the links

`model.Agent` gets `CreateLinks`, which returns one `model.Link` per entry of
every kind, in the agent's order: the entry's URL, the kind's name and claim,
relevance `on create`. Every task-creation path writes them, with their link
events, in the transaction that inserts the task, after the created lifecycle
event and before the instructions, so the timeline reads Created, Link,
Instruction as it does for a trigger's link.

- `apiserver.CreateTask` writes them for drafts too. A delivery to a draft
  adds the event to it, as for a draft's other links; whether a waking
  delivery starts a draft is #2469's, and out of scope.
- `Router.create` writes them beside the trigger's link.
- `scheduler.fire` writes them, until schedule-events moves it onto
  `Router.create`.

A shared store method, `Store.CreateLinks(ctx, tx, taskID, links)`, inserts the
rows and their events, so the three paths don't each repeat the loop. The
trigger's link goes through it too.

Links are written at creation only. Editing the list changes what new tasks
get and leaves existing tasks' links as they are; a task that should drop one
deletes it as it would any other.

### Web UI

The link kind form in the agent editor gets a **Link on create** list, one row
per URL with the link type's placeholder, edited as a kind's event entries are.
The kind's summary on the agent page reads "Links every task to `<url>` on
create". The task page shows these links like any other, with their relevance.

### Schedule targets

Depends on schedules as an event source
([#2535](https://github.com/gritzapp/gritz/pull/2535)),
which adds the `gritz.schedule` link type (`gritz://schedule/<id>`) and the
`schedule.fired` event.

For a `gritz.schedule` kind an entry is not a URL but the **name** of one of
the agent's schedules, as a trigger's `schedule` condition is. A schedule has
no ID until the agent is saved, so the editor couldn't otherwise link a new
schedule in the same save; and names are required and unique within an agent
under schedule-events.

```yaml
# agent "Issue Implementer"
schedules:
  - name: nightly
    cron_expr: "0 3 * * *"
links:
  - type: github.issue
    claim: owner
    events:
      - type: issue_comment
        wake: true
  - type: gritz.schedule
    kind: schedule
    description: The nightly clock every task of this agent is woken by.
    events:
      - type: schedule.fired
        wake: true
    link_on_create: [nightly]
triggers:
  - source: github
    type: issue_assigned
    link: github.issue
    prompt: On each nightly wake, rebase the pull request and fix what CI reports.
```

A GitHub trigger creates the tasks; each is linked to `nightly` on creation,
so every occurrence wakes every unarchived task of the agent. No trigger fires
on the schedule: it only wakes linked tasks, which schedule-events allows.

- **Validation.** `apiserver.validateAgent`, which has the agent's schedules,
  checks that each entry of a `gritz.schedule` kind names one of them.
  `ValidateAgent` skips canonicalizing those entries.
- **Resolution.** The creation path resolves names to
  `gritzevents.ScheduleURL(id)` in its transaction. Agents loaded for routing
  carry no schedules, so `CreateLinks` takes a `map[string]int64` of the
  agent's schedule IDs by name, loaded with a new
  `Store.ScheduleIDs(ctx, tx, orgID, agentID)` only when the agent has a
  `gritz.schedule` kind with entries. A name that no longer resolves can't
  happen: the agent is locked, and saving it validates the names.
- **Editor.** The row is a dropdown of the agent's schedules, a schedule
  already listed isn't offered again, renaming a schedule renames its
  entries, and removing a schedule removes them. Each schedule's routing line
  (schedule-events) marks a kind that links every task to it on create.

### API

```go
package model

type AgentLink struct {
	// ...
	// LinkOnCreate are what every task of the agent is linked to with this
	// kind when it is created: canonical URLs, or for a gritz.schedule kind
	// the names of the agent's schedules. // new
	LinkOnCreate []string `json:"link_on_create,omitempty"`
}

// CreateLinks returns the links a new task of the agent gets from its
// kinds' LinkOnCreate, resolving schedule names with schedules. // new
func (a *Agent) CreateLinks(schedules map[string]int64) []*Link
```

```go
package store

// CreateLinks inserts links on task taskID, each with its link event. // new
func (s *Store) CreateLinks(ctx context.Context, tx *sql.Tx, taskID int64, links []*model.Link) error

// ScheduleIDs returns the IDs of the agent's schedules by name. // new
func (s *Store) ScheduleIDs(ctx context.Context, tx *sql.Tx, orgID, agentID int64) (map[string]int64, error)
```

```go
package eventrouter

// ValidateAgent also canonicalizes every kind's LinkOnCreate. // changed
func (r *SchemaRegistry) ValidateAgent(a *model.Agent) error
```

**How it fits:** `PutAgent` validates and saves the list in `agents.links`.
`apiserver.CreateTask`, `Router.create` and `scheduler.fire` call
`agent.CreateLinks` and `Store.CreateLinks` in their transaction, after
`LockLiveAgent`.

Proto changes:

```proto
message AgentLink {
  // ...
  // What every task of the agent is linked to with this kind when it is
  // created, whatever creates it: URLs of the kind's link type, or for a
  // gritz.schedule kind the names of the agent's schedules. Editing it
  // doesn't touch existing tasks.
  repeated string link_on_create = 7;
}
```

No migration: `agents.links` is JSONB and the field is omitted when empty.

## Implementation Plan

1. **Model and validation** — Delivers: `AgentLink.LinkOnCreate`, the proto
   field, canonicalization and duplicate checks in `ValidateAgent`. Depends on:
   nothing. Verifiable by: saving an agent with a URL of the wrong link type
   fails; a valid one round-trips canonicalized.
2. **Links on create** — Delivers: `Agent.CreateLinks`, `Store.CreateLinks`,
   and the three creation paths writing them. Depends on: (1). Verifiable by:
   e2e tests that a task created by `CreateTask`, by a trigger and by a
   schedule is linked, and that an event on the URL is delivered to it.
3. **Web UI** — Delivers: the **Link on create** list in the link kind form
   and the summary line. Depends on: (1). Verifiable by: building the first
   example in the editor.
4. **Schedule targets** — Delivers: schedule names as entries,
   `Store.ScheduleIDs`, the check in `validateAgent`, and the editor's
   dropdown, rename and removal. Depends on: (2), (3), and schedule-events.
   Verifiable by: an e2e test where a GitHub-triggered task linked to a
   schedule on create is woken by `FireSchedule`.

## Trade-offs

- **Per trigger instead of per kind.** A trigger could list extra links for
  the task it creates, next to its `link`. That reaches only triggered tasks,
  which leaves out exactly the tasks #2469 is about: those a person or the API
  creates. Per kind covers every task and keeps one place that says what an
  agent's tasks listen to. It can't link only the tasks one trigger creates;
  see the open questions.
- **Agent-level subscriptions without links.** The router could deliver an
  event on a listed URL to every unarchived task of the agent without writing
  `task_links` rows. No rows to write, and editing the list would apply to
  existing tasks. But delivery, claims and `yield_to` all work on links, the
  task page and `get_my_task` list a task's links, and a task couldn't drop
  one. Writing real links keeps one mechanism.
- **Apply edits to existing tasks.** Adding an entry could link every
  unarchived task. It is a bulk write on save that no other agent edit does,
  and removing an entry would have to tell links on create from links a task
  made. Edits apply to new tasks, as every other agent field does.
- **Schedule targets by ID or URL.** Stable across renames, but a new
  schedule has no ID before the agent is saved, so the editor couldn't add a
  schedule and link to it in one save.

## Open Questions

1. **The same link twice.** A trigger whose `link` names a kind that also
   links on create to the same resource, such as a `schedule.fired` trigger
   with `link: schedule` on a kind that links `nightly` on create, would write
   two identical links. Should `CreateLinks` skip an entry equal (kind and
   URL) to the trigger's link, should `ValidateAgent` reject the
   configuration, or are two links harmless (the router delivers once per
   task)?
2. **The claim every task holds.** If the kind carries a claim, every
   unarchived task of the agent holds it on each listed URL. A trigger on an
   event of that resource that yields to the claim then creates nothing while
   any task of the agent is unarchived. That may be the point ("one at a
   time") or a surprise. Should the editor warn when a kind with a claim links
   on create and a trigger yields to that claim, or should link on create be
   disallowed on kinds with a claim?
3. **Per agent or per trigger.** Is per kind enough, or does a trigger need a
   way to opt its tasks out (or in), for agents whose triggers create
   different kinds of task?
