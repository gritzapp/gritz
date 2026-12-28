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
  across `UpdateAgent`; a new one gets its ID on save, when
  `store.CreateAgent` or `store.UpdateAgent` inserts it after writing the
  agent's row (`agents.links` included). Names are optional and not unique
  within an agent. The `gritz.schedule` link type canonicalizes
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

Link on create does what is configured, and nothing more:

- **Every task, per kind.** The list belongs to the kind, so it reaches every
  task of the agent. Triggers get no way to opt their tasks in or out.
- **Claims.** If the kind has a claim, every unarchived task holds it on each
  listed URL, and a trigger that yields to that claim on one of those
  resources creates nothing while any task of the agent is unarchived. That is
  what the configuration says; the editor doesn't warn about it, and claims
  aren't disallowed on kinds that link on create.
- **The same link twice.** A trigger whose `link` names a kind that also links
  on create to the event's resource, such as a `schedule.fired` trigger with
  `link: schedule` on a kind that links that schedule on create, gives the
  task two identical links. `Tx.Create` writes both and validation doesn't
  reject the configuration; the router delivers an event once per task.

### Validation

`SchemaRegistry.ValidateAgent` canonicalizes each entry with the kind's link
type, rejects one that isn't of it (the same error `CreateLink` gives), and
rejects duplicates within the kind. The canonical URL is what is saved, so the
editor shows what will be linked. As with `CreateLink`, nothing checks that
the resource exists, except for schedules (below), whose kinds also accept a
schedule template.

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
# agent "Issue Implementer", as saved
schedules:
  - id: 42
    name: nightly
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

- **Saved schedules by URL.** A saved schedule is listed by its URL, and
  `apiserver.validateAgent`, which has the agent's schedules, requires each
  URL entry of a `gritz.schedule` kind to be the URL of one of the agent's
  saved schedules (a non-zero `ID` in `agent.Schedules`). That rejects a
  schedule removed in the same save and one of another agent or org; linking
  another agent's schedule on create is out of scope. Since a schedule can
  only be removed by saving its agent, no task is created with a link to a
  schedule that doesn't exist.
- **Not by name.** Schedule names are optional and not unique within an agent,
  so an entry can't name a schedule. A new schedule has no ID until it is
  saved, so the request names it by a ref instead (below), and the save that
  adds a schedule can also link it.

#### Linking a new schedule in the save that adds it

A new schedule carries a temporary `ref` that the caller makes up, and a
`link_on_create` entry of a `gritz.schedule` kind refers to it with a
template, `${schedule.<ref>}`. The save replaces the template with the
schedule's URL once the schedule has its ID.

Request:

```yaml
schedules:
  - id: 42 # existing
    name: weekly
  - ref: s1 # new
    name: nightly
    cron_expr: "0 3 * * *"
links:
  - type: gritz.schedule
    kind: schedule
    link_on_create:
      - gritz://schedule/42
      - ${schedule.s1}
```

Saved and returned:

```yaml
schedules:
  - id: 42
    name: weekly
  - id: 43
    name: nightly
    cron_expr: "0 3 * * *"
links:
  - type: gritz.schedule
    kind: schedule
    link_on_create:
      - gritz://schedule/42
      - gritz://schedule/43
```

- **`ref`** is an input-only field of a schedule: an arbitrary string, unique
  within the request, only on a schedule without an ID, and never stored or
  returned. No column, no migration. `CreateAgent` and `UpdateAgent` accept
  it alike, and API and MCP callers choose their own.
- **The template** is the whole entry, matched exactly as `${schedule.<ref>}`;
  it is not general interpolation. It is valid only in `link_on_create` of a
  `gritz.schedule` kind; `ValidateAgent` rejects it anywhere else, as a URL
  that isn't of the kind's link type.
- **Validation.** `apiserver.validateAgent` rejects with `InvalidArgument` a
  template whose ref matches no schedule in the request, a ref that appears
  twice, and a ref on a schedule with an ID. Two entries with the same
  template are duplicates within the kind, like two equal URLs. A template
  can't equal a URL entry, since it names a schedule that has no ID yet.
- **Saving.** The save is one transaction. `store.CreateAgent` and
  `store.UpdateAgent` write the agent's row and then insert the new schedules,
  which sets their IDs. When a kind has a template, the API handler then calls
  `Agent.ResolveScheduleRefs`, which replaces each template with
  `gritz://schedule/<id>` of the schedule with that ref, and writes the
  resolved `links` with `store.UpdateAgentLinks` before committing. The
  stored and returned agent never holds a template, so `Tx.Create`,
  `create_link` and the router never see one.
- **Editor.** For a `gritz.schedule` kind each row is a dropdown of the
  agent's schedules, saved and unsaved, by name and cron (`schedule 42` when
  unnamed and saved, `new schedule` when unnamed and unsaved); one already
  listed isn't offered again. The editor generates a schedule's `ref` when
  it is added, and a row that picks an unsaved schedule holds its template.
  Removing a schedule, saved or not, removes its entries. After the save the
  editor shows the returned agent, whose entries are all URLs. What each
  schedule's occurrence reaches (schedule-events) also lists the kinds that
  link every task to it on create.

### Web UI

The link kind form in the agent editor gets a **Link on create** list, one row
per URL with the link type's placeholder, edited as a kind's event entries are
(a dropdown of saved and unsaved schedules for `gritz.schedule`, above). The kind's summary on the agent page
reads "Links every task to `<url>` on create". The task page shows these links
like any other, with their relevance.

### API

```go
package model

type AgentLink struct {
	// ...
	// LinkOnCreate are the canonical URLs every task of the agent is linked
	// to with this kind when it is created. Before a save resolves them, an
	// entry of a gritz.schedule kind may be a schedule template. // new
	LinkOnCreate []string `json:"link_on_create,omitempty"`
}

type Schedule struct {
	// ...
	// Ref names a new schedule in a CreateAgent or UpdateAgent request, for
	// LinkOnCreate templates. Input only: never stored or returned. // new
	Ref string `json:"-"`
}

// ScheduleTemplateRef returns the ref of a LinkOnCreate entry that is
// exactly "${schedule.<ref>}", and false for any other entry. // new
func ScheduleTemplateRef(entry string) (ref string, ok bool)

// ResolveScheduleRefs replaces each schedule template in the agent's
// gritz.schedule kinds with the URL of its schedule, by Ref, once the
// schedules have their IDs. It reports whether it replaced any. It panics on a
// ref that matches no schedule or one without an ID: validateAgent rejects
// the first, and the save sets the IDs before calling it. // new
func (a *Agent) ResolveScheduleRefs() bool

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
// duplicates within a kind. It leaves a schedule template in a gritz.schedule
// kind as is. // changed
func (r *SchemaRegistry) ValidateAgent(a *model.Agent) error
```

```go
package store

// UpdateAgentLinks writes a.Links to the agent's row, in tx. // new
func (s *Store) UpdateAgentLinks(ctx context.Context, tx pgx.Tx, a *model.Agent) error
```

**How it fits:** `CreateAgent` and `UpdateAgent` validate and save the list in
`agents.links`; `apiserver.validateAgent` checks schedule URLs against the
agent's saved schedules and templates against the request's refs, and after
the store has inserted the schedules the handler resolves the templates and
writes `links` again, in the same transaction. `gritz mcp`'s agent tools take
the same proto, so they get `ref` and templates too.
`Tx.Create` calls `p.Agent.CreateLinks()` in its transaction, after
`LockLiveAgent`. `Router.create` passes its trigger's link in `Links`.

Proto changes:

```proto
message AgentLink {
  // ...
  // URLs of the kind's link type that every task of the agent is linked to
  // with this kind when it is created, whatever creates it. For a
  // gritz.schedule kind, they must be the agent's own schedules; in a request
  // an entry may instead be exactly "${schedule.<ref>}", naming a new
  // schedule of the request by its ref, and the save replaces it with that
  // schedule's URL. Editing it doesn't touch existing tasks.
  repeated string link_on_create = 7;
}

message AgentSchedule {
  // ...
  // Input only: names a new schedule (id 0) within the request, for
  // "${schedule.<ref>}" entries of link_on_create. Unique within the request;
  // never stored or returned.
  string ref = 10;
}
```

No migration: `agents.links` is JSONB and the field is omitted when empty, and
`ref` is never stored.

## Implementation Plan

1. **Model and validation** — Delivers: `AgentLink.LinkOnCreate`,
   `Schedule.Ref`, the proto fields, canonicalization and duplicate checks in
   `ValidateAgent`, the schedule URL and ref checks in
   `apiserver.validateAgent`, and resolving templates on save
   (`ScheduleTemplateRef`, `Agent.ResolveScheduleRefs`,
   `store.UpdateAgentLinks`). Depends on: nothing. Verifiable by: saving an
   agent with a URL of the wrong link type, a schedule that isn't the agent's,
   a template whose ref matches no schedule, or a template outside a
   `gritz.schedule` kind fails; a valid one round-trips canonicalized; a
   `CreateAgent` and an `UpdateAgent` that add a schedule with a ref and link
   it by template return the new schedule's URL and no ref.
2. **Links on create** — Delivers: `AgentLink.CreateLinks`,
   `Agent.CreateLinks`, `CreateParams.Links` and `Tx.Create` writing them.
   Depends on: (1). Verifiable by: e2e tests that a task created by
   `CreateTask` (draft or not) and by a trigger is linked, that an event on
   the URL is delivered to it, and that a GitHub-triggered task linked to a
   schedule on create is woken by `FireSchedule`.
3. **Web UI** — Delivers: the **Link on create** list in the link kind form,
   the schedule dropdown with unsaved schedules (refs generated on add),
   removal with the schedule, and the summary line. Depends on: (1).
   Verifiable by: building both examples in the editor, and adding a schedule
   and linking it on create in one save.

## Trade-offs

- **Per trigger instead of per kind.** A trigger could list extra links for
  the task it creates, next to its `link`. That reaches only triggered tasks,
  which leaves out exactly the tasks #2469 is about: those a person or the API
  creates. Per kind covers every task and keeps one place that says what an
  agent's tasks listen to. It can't link only the tasks one trigger creates,
  and triggers get no opt-in or opt-out.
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
  was dropped from schedule-events for the same reason. A request-scoped
  `ref` gives the same single save without a stored identifier.
- **Linking a new schedule in a second save.** Offering only saved schedules
  needs no `ref` or template, but adding a schedule and linking it takes two
  saves, and an API or MCP caller has to read the new ID back in between.
- **Reserving schedule IDs before writing the agent.** The save could take the
  new schedules' IDs from the sequence first, resolve the templates, and write
  `links` once. That needs the store to insert schedules with a given ID and
  to tell those from existing ones; writing `links` a second time, only when a
  template is present, leaves the schedule writes as they are.
- **General interpolation.** Templates could be allowed anywhere in an entry
  or in other fields. Only a whole `link_on_create` entry of a
  `gritz.schedule` kind needs one, so it is matched exactly.
