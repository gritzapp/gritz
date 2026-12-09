---
title: Link on create
description: A task can only be subscribed to a resource by the trigger that created it or by calling create_link itself, so an agent can't have every task listen to a fixed resource from the start.
---

Issue: https://github.com/gritzapp/gritz/issues/2537

Split out of the schedule-events proposal
([implemented](/proposals/implemented/schedule-events/)), which points here for
linking every task of an agent to a schedule.

## Problem

A task receives the events of a resource only through an enabled link to it,
and gets one in two ways:

- **A trigger's `link`.** `Router.create` links the task it creates to the
  resource of the event that fired the trigger. It can't link anything else,
  and a task that no trigger created gets nothing.
- **`create_link`.** The task calls it itself. It can only do so once it is
  running, after its first run has started, and only with a URL its prompt or
  an event gave it.

So there is no way to say "every task of this agent listens to X": a tracking
issue, a PagerDuty incident that every task of an on-call agent should hear
about, or one of the agent's schedules. Events on X that arrive before the
task links it are lost to it, and a task created by a person or the API
depends on its prompt telling it the URL.

Schedules make the gap concrete. A schedule emits `schedule.fired` on
`gritz://schedule/<id>`, and a link kind with a waking `schedule.fired` entry
wakes every task linked to it. But only a task that the schedule's own trigger
created (with `link:`) or that calls `create_link` with the schedule's URL is
linked. A task a GitHub trigger or a person created can't be woken by the
agent's schedule from the start. That is the gap behind
[#2469](https://github.com/gritzapp/gritz/issues/2469). #2469 also asks for
triggers that create drafts and for a waking delivery that starts a draft;
neither is part of this proposal.

### Today's code

- **Link kinds** (`model.AgentLink`, stored in the `agents.links` JSONB column)
  have a `Type`, a `Kind`, a `Claim`, a `Description` and the `Events` they
  deliver. `SchemaRegistry.ValidateAgent` checks them when the agent is saved,
  called from `apiserver.validateAgent`, which also validates the agent's
  schedules.
- **Links** (`task_links`, `model.Link`) carry a canonical `URL`, the `Kind`
  they were created with and the kind's `Claim`. `AgentLink.NewLink` builds
  one. Each is written with its link event (`link.EventPayload()`) in the same
  transaction. A task can disable one with `disable_link`, which stops its
  deliveries and releases its claim.
- **One path creates tasks.**
  [`taskservice.Tx.Create`](https://github.com/gritzapp/gritz/blob/master/internal/server/taskservice/create.go)
  share-locks the agent with `LockLiveAgent`, inserts the task and seeds its
  stream: the trigger's external event, the created lifecycle event, the start
  command event, at most one link (`CreateParams.Link`) with its event, then
  the instructions. Its callers are
  [`apiserver.CreateTask`](https://github.com/gritzapp/gritz/blob/master/internal/server/apiserver/task.go)
  (the Web UI's **Run**, `gritz task create`, `gritz mcp`'s `create_task`,
  drafts included), which passes no link, and
  [`eventrouter.Router.create`](https://github.com/gritzapp/gritz/blob/master/internal/server/eventrouter/eventrouter.go),
  which passes the trigger's link when the kind's link type accepts the
  event's URL. Schedules create tasks only through `Router.create`, from their
  `schedule.fired` event.
- **`CreateLink`** (`taskservice.Tx.CreateLink`) canonicalizes the URL with the
  kind's link type and rejects one that isn't of it. It doesn't check that the
  resource exists, and nothing stops a task from holding two links to the same
  URL.
- **Schedules** (`model.Schedule`) are saved with the agent and keep their `ID`
  across `UpdateAgent`; a new one gets its ID on save. Names are optional and
  not unique within an agent. The `gritz.schedule` link type canonicalizes
  `gritz://schedule/<id>` and doesn't check that the schedule exists.

## Design

A link kind gets a **link on create** list of URLs. Every task of the agent
gets a link of that kind to each one when the task is created, whatever
creates it: a trigger, a person, the API. From then on they are ordinary
links: the kind's events reach the task through them, the task holds the
kind's claim on each URL while it is unarchived, and it can disable them with
`disable_link`.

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
the resource exists, except for schedules (below).

### Writing the links

`model.AgentLink` gets `CreateLinks`, which returns one `model.Link` per entry,
built with `NewLink`: the entry's URL, the kind's name and claim, relevance
`on create`. `model.Agent.CreateLinks` concatenates them over the agent's
kinds, in order.

`taskservice.Tx.Create` writes them from `p.Agent`, so both callers get them
without passing anything. `CreateParams.Link` becomes `Links []*model.Link`:
`Create` writes the caller's links (the trigger's, from `Router.create`) and
then the agent's, each with its link event, after the start command event and
before the instructions, so the timeline reads Created, Link, Instruction as
it does for a trigger's link today. The loop that writes one link and its
event moves into a `Tx.writeLink` helper that `CreateLink` uses too.

Drafts get them like any other task. A delivery to a draft adds the event to
it, as for a draft's other links; whether a waking delivery starts a draft is
#2469's, and out of scope.

Links are written at creation only. Editing the list changes what new tasks
get and leaves existing tasks' links as they are; a task that should stop
hearing one disables it with `disable_link` as it would any other.

### Schedules

A `gritz.schedule` kind lists schedule URLs, `gritz://schedule/<id>`, like any
other link type; nothing about the mechanism is special. With a waking
`schedule.fired` entry, every occurrence wakes every unarchived task of the
agent:

```yaml
# agent "Issue Implementer"
schedules:
  - name: nightly # saved as schedule 42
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
    link_on_create:
      - gritz://schedule/42
triggers:
  - source: github
    type: issue_assigned
    link: github.issue
    prompt: On each nightly wake, rebase the pull request and fix what CI reports.
```

A GitHub trigger creates the tasks; each is linked to schedule 42 on creation.
The agent has no `schedule.fired` trigger, so the schedule creates nothing and
only wakes linked tasks, which schedule-events allows.

- **Validation.** `apiserver.validateAgent`, which has the agent's schedules,
  requires each entry of a `gritz.schedule` kind to be the URL of one of the
  agent's saved schedules (a non-zero `ID` in `agent.Schedules`). That rejects
  a schedule removed in the same save and one of another agent or org. Since a
  schedule can only be removed by saving its agent, no task is created with a
  link to a schedule that doesn't exist.
- **Not by name.** Schedule names are optional and not unique within an agent,
  so an entry can't name a schedule. The cost of the ID is that a new schedule
  has none until the agent is saved: the editor offers a schedule only once it
  is saved, so linking a new one takes a second save.
- **Editor.** For a `gritz.schedule` kind each row is a dropdown of the agent's
  saved schedules, by name and cron (`schedule 42` when unnamed); one already
  listed isn't offered again. Removing a schedule removes its entries. What
  each schedule's occurrence reaches (schedule-events) also lists the kinds
  that link every task to it on create.

### Web UI

The link kind form in the agent editor gets a **Link on create** list, one row
per URL with the link type's placeholder, edited as a kind's event entries are
(a dropdown for `gritz.schedule`, above). The kind's summary on the agent page
reads "Links every task to `<url>` on create". The task page shows these links
like any other, with their relevance.

### API

```go
package model

type AgentLink struct {
	// ...
	// LinkOnCreate are the canonical URLs every task of the agent is linked
	// to with this kind when it is created. // new
	LinkOnCreate []string `json:"link_on_create,omitempty"`
}

// CreateLinks returns the links a new task gets from the kind's
// LinkOnCreate. // new
func (l AgentLink) CreateLinks() []*Link

// CreateLinks returns the links a new task of the agent gets from its
// kinds' LinkOnCreate, in the agent's order. // new
func (a *Agent) CreateLinks() []*Link
```

```go
package taskservice

type CreateParams struct {
	// ...
	// Links are linked to the task before its instructions, ahead of the
	// agent's links on create. Create sets their task and IDs. // changed: was Link *model.Link
	Links []*model.Link
}

// Create ... seeds its stream: the trigger's external event, the created
// lifecycle event, the start command event, p.Links and then the agent's
// links on create, each with its event, then the instructions. // changed
func (tx *Tx) Create(ctx context.Context, a Actor, p CreateParams) (*model.Task, error)
```

```go
package eventrouter

// ValidateAgent also canonicalizes every kind's LinkOnCreate and rejects
// duplicates within a kind. // changed
func (r *SchemaRegistry) ValidateAgent(a *model.Agent) error
```

**How it fits:** `PutAgent` validates and saves the list in `agents.links`;
`apiserver.validateAgent` checks schedule entries against `agent.Schedules`.
`Tx.Create` calls `p.Agent.CreateLinks()` in its transaction, after
`LockLiveAgent`. `Router.create` passes its trigger's link in `Links`.

Proto changes:

```proto
message AgentLink {
  // ...
  // URLs of the kind's link type that every task of the agent is linked to
  // with this kind when it is created, whatever creates it. For a
  // gritz.schedule kind, they must be the agent's own schedules. Editing it
  // doesn't touch existing tasks.
  repeated string link_on_create = 7;
}
```

No migration: `agents.links` is JSONB and the field is omitted when empty.

## Implementation Plan

1. **Model and validation** — Delivers: `AgentLink.LinkOnCreate`, the proto
   field, canonicalization and duplicate checks in `ValidateAgent`, and the
   schedule check in `apiserver.validateAgent`. Depends on: nothing.
   Verifiable by: saving an agent with a URL of the wrong link type, or of a
   schedule that isn't the agent's, fails; a valid one round-trips
   canonicalized.
2. **Links on create** — Delivers: `AgentLink.CreateLinks`,
   `Agent.CreateLinks`, `CreateParams.Links` and `Tx.Create` writing them.
   Depends on: (1). Verifiable by: e2e tests that a task created by
   `CreateTask` (draft or not) and by a trigger is linked, that an event on
   the URL is delivered to it, and that a GitHub-triggered task linked to a
   schedule on create is woken by `FireSchedule`.
3. **Web UI** — Delivers: the **Link on create** list in the link kind form,
   the schedule dropdown, removal with the schedule, and the summary line.
   Depends on: (1). Verifiable by: building both examples in the editor.

## Trade-offs

- **Per trigger instead of per kind.** A trigger could list extra links for
  the task it creates, next to its `link`. That reaches only triggered tasks,
  which leaves out exactly the tasks #2469 is about: those a person or the API
  creates. Per kind covers every task and keeps one place that says what an
  agent's tasks listen to. It can't link only the tasks one trigger creates;
  see the open questions.
- **In `Tx.Create` instead of its callers.** Every task is created by
  `Tx.Create` and every task has an agent, so writing the links there can't be
  missed by a future caller. The cost is that `Create` now does something the
  caller didn't ask for; that is the point of the field.
- **Agent-level subscriptions without links.** The router could deliver an
  event on a listed URL to every unarchived task of the agent without writing
  `task_links` rows. No rows to write, and editing the list would apply to
  existing tasks. But delivery, claims, `yield_to` and `disable_link` all work
  on links, and the task page lists a task's links. Writing real links keeps
  one mechanism.
- **Apply edits to existing tasks.** Adding an entry could link every
  unarchived task. It is a bulk write on save that no other agent edit does,
  and removing an entry would have to tell links on create from links a task
  made. Edits apply to new tasks, as every other agent field does.
- **Schedules by name.** Readable, and a new schedule could be linked in the
  save that adds it. But names are optional and not unique within an agent, so
  a name doesn't identify a schedule; requiring unique names for this alone
  was dropped from schedule-events for the same reason.

## Open Questions

1. **The same link twice.** A trigger whose `link` names a kind that also
   links on create to the same resource, such as a `schedule.fired` trigger
   with `link: schedule` on a kind that links `gritz://schedule/42` on create,
   would write two identical links. Should `Tx.Create` skip an agent link
   equal (kind and URL) to one in `p.Links`, should `ValidateAgent` reject the
   configuration, or are two links harmless (the router delivers once per
   task)?
2. **The claim every task holds.** If the kind carries a claim, every
   unarchived task of the agent holds it on each listed URL. A trigger on an
   event of that resource that yields to the claim then creates nothing while
   any task of the agent is unarchived, unless each task disables its link
   when it is done. That may be the point ("one at a time") or a surprise.
   Should the editor warn when a kind with a claim links on create and a
   trigger yields to that claim, or should link on create be disallowed on
   kinds with a claim?
3. **Per agent or per trigger.** Is per kind enough, or does a trigger need a
   way to opt its tasks out (or in), for agents whose triggers create
   different kinds of task?
4. **Other agents' schedules.** Should a `gritz.schedule` kind be able to link
   to a schedule of another agent in the org, as `create_link` can, so several
   agents share one clock?
