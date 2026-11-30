---
title: "Manual Triggers: Opt-in Run for Agents"
description: "Every agent has a Run button that opens the generic new-task page with the agent's prompt pasted into the instruction box, which builds a task unlike the ones the agent was designed to create."
---

There is no issue for this proposal; it was requested directly as a design task.

## Problem

### What happens today

**Where the button is.** Every agent has a **Run** button, in three places:

- The **Agents** list, in both of its layouts: each row of the table
  ([`agents-list.tsx`](https://github.com/gritzapp/gritz/blob/master/webui/src/components/agents-list.tsx))
  and each card
  ([`agents-cards.tsx`](https://github.com/gritzapp/gritz/blob/master/webui/src/components/agents-cards.tsx)),
  both through `AgentActions` in
  [`agent-overview.tsx`](https://github.com/gritzapp/gritz/blob/master/webui/src/components/agent-overview.tsx).
- The header of the agent's page. The agent page *is* the agent editor: `/agents/$id`
  renders `AgentForm`
  ([`agent-form.tsx`](https://github.com/gritzapp/gritz/blob/master/webui/src/components/agent-form.tsx)),
  which shows **Run** beside **Test event** and **⋯** once the agent is saved.

**Which agents get it.** All of them. Nothing about the agent is consulted: an
agent whose only starter is a `github` `pull_request` trigger has the same button
as one with no triggers and no schedules, which the **Starts on** column labels
*Manual only*.

**What it does.** **Run** is a link, not an action: it navigates to
`/tasks/new?agent=<id>`, the same page **+ Task** opens
([`tasks.new.tsx`](https://github.com/gritzapp/gritz/blob/master/webui/src/routes/tasks.new.tsx)).
That page pre-selects the agent and, client side, copies the agent's `prompt`
into the instruction composer. Nothing is created until the user presses send.
Sending calls `CreateTask` with `agent_id` and one instruction holding whatever is
in the composer.

**What the task gets.** `CreateTask`
([`apiserver/task.go`](https://github.com/gritzapp/gritz/blob/master/internal/server/apiserver/task.go))
gives the task the agent's runner, workspace, auto-archive, variables and features,
and exactly the instructions in the request. It never adds the agent's prompt
itself. So the created task has:

- the agent's prompt *as the browser copied it*, possibly edited, sent as a
  user-typed instruction indistinguishable from anything else the user typed;
- none of the agent's trigger prompts or schedule prompts (`AgentTrigger.Prompt`,
  `Schedule.Prompt`);
- no link, even when every task the agent normally creates starts with a
  subscribed link of a kind (`AgentTrigger.Link`);
- no triggering event, which the agent's prompt usually assumes exists
  ("review the pull request that triggered you").

### What is confusing

1. **The button promises something it doesn't do.** "Run" next to an agent
   reads as "start one of this agent's tasks the way the agent starts them". It
   actually opens a free-form new-task page with some text pasted in. The task
   it creates is not the one any trigger or schedule would have created: no
   trigger prompt, no link, no event.
2. **It is offered for agents that cannot meaningfully run by hand.** A PR
   reviewer run from the button gets a prompt about "the pull request" and no
   pull request. Nothing asks for one, and there is nowhere to give one but
   free text in the composer, where it doesn't become a link, so the task never
   hears about later pushes or review comments.
3. **The prompt is a copy, not the agent's prompt.** The agent's prompt is
   pasted into an editable box. Whatever ends up in it is sent as the user's
   instruction. The docs say the agent's prompt is "the first instruction of the
   tasks its triggers and schedules create" and that "tasks you create by hand
   get their own instructions instead". Run does neither: it creates a task by
   hand whose instruction happens to start as the prompt's text.
4. **The agent can change under the pasted prompt.** The agent picker on the
   page stays live. Picking another agent changes the task's agent but leaves
   the first agent's prompt in the composer (`urlAgent` in `tasks.new.tsx`), so
   one agent's prompt can be sent to another agent's task.
5. **"Manual only" says nothing.** The **Starts on** column calls agents with
   no triggers and no schedules "Manual only", yet every agent is equally
   manual. The label marks the absence of other starters, not the presence of
   a way to run the agent.

### What a user expects

The author of an agent knows whether it makes sense to run by hand, and how:
"review this PR" needs a PR URL; "write release notes" needs nothing; "do this
chore" needs a sentence of instruction. A user pressing **Run** expects the
agent to ask for exactly that, and then to get a task like the ones its
triggers and schedules create: the agent's prompt, the starter's own prompt, a
subscribed link to the resource, and what they typed. An agent its author never
meant to run by hand shouldn't offer the button at all.

## Design

**Run becomes opt-in.** An agent gets a list of *manual triggers*, beside its
event triggers and schedules. Each manual trigger is one way a person can start
a task of the agent, with its own label, prompt, optional link and input. The
**Run** button exists only for an agent with at least one manual trigger. It
opens a small run dialog, not the new-task page, and the server, not the
browser, assembles the task's instructions, through the same model code
schedules use.

The new-task page and the other ad-hoc paths (`CreateTask`, `create_task`,
`gritz task create`) stay as they are: they create a task of any agent with only
the caller's instructions. They are the "use this agent as a template for a
one-off task" path; manual triggers are the "run this agent the way it is meant
to run" path.

### The agent model

```go
package model // github.com/gritzapp/gritz/internal/model

// Agent gains one field.
type Agent struct {
	// ...
	// Manual are the ways a person starts a task of the agent, in the order
	// the web UI offers them. With none, the agent has no Run button. // new
	Manual []AgentManualTrigger
}

// AgentManualTrigger lets a person start a task of its agent by hand. // new
type AgentManualTrigger struct {
	// Name labels the run button and identifies the trigger within the
	// agent: required, and unique among the agent's manual triggers.
	Name string `json:"name"`
	// Description is shown in the run dialog: what the run does and what
	// to give it.
	Description string `json:"description,omitempty"`
	// Prompt is static text the created task gets as an instruction after
	// the agent's prompt. Empty adds none.
	Prompt string `json:"prompt,omitempty"`
	// Input is whether the person running it types an instruction, added
	// after the trigger's prompt.
	Input ManualInput `json:"input,omitempty"`
	// Link is a link kind of the same agent: the person running it gives a
	// URL of the kind's type, and the task gets a subscribed link of that
	// kind to it. Empty asks for no URL.
	Link string `json:"link,omitempty"`
}

// ManualInput is whether a manual trigger asks for an instruction. // new
type ManualInput string

const (
	ManualInputNone     ManualInput = ""         // Asks for none.
	ManualInputOptional ManualInput = "optional" // Asks for one; it may be empty.
	ManualInputRequired ManualInput = "required" // Asks for one; it may not be empty.
)

// Manual returns the manual trigger named name, and false if the agent has none. // new
func (a *Agent) Manual(name string) (AgentManualTrigger, bool)

// Events returns the events seeding task: its created lifecycle event, its
// start command event, the link event of link when it is non-nil, then a
// wake-carrying instruction for the agent's prompt and for each of prompts,
// each only when set. // changed: link added, prompt became variadic
func (a *Agent) Events(task *Task, actor Actor, link *Link, prompts ...string) []*Event
```

**Why a list, keyed by name.** It sits next to `Triggers` and `Schedules`,
which are lists, and an agent can reasonably be run by hand in more than one way
("Review a PR", "Review my working branch"). The name is what the button says and
what `RunAgent` names, so an agent edited between loading the page and pressing
Run can't make the click land on a different trigger, which an index could. Most
agents will have one.

**What a manual trigger carries, against its siblings:**

| | Event trigger | Schedule | Manual trigger |
| --- | --- | --- | --- |
| Starts when | an event matches | the cron fires | a person runs it |
| Own prompt | `prompt` | `prompt` | `prompt` |
| Link | `link`, to the event's resource | none | `link`, to a URL the person gives |
| Person's input | none | none | `input`: none, optional or required |
| Label | none | `name` (the task's name) | `name` (the button's label) |
| Claims (`yield_to`) | yes | no | no |
| First event | the external event | none | none |

A manual trigger has no `yield_to`: a person asked for this task explicitly, so
another task's claim on the resource doesn't silently swallow the click. It has no `public` and no conditions:
those are about event actors and event attributes.

**Validation**, in `validateAgent`
([`apiserver/agent.go`](https://github.com/gritzapp/gritz/blob/master/internal/server/apiserver/agent.go))
and `SchemaRegistry.ValidateAgent` (for the link kind, as for a trigger's link):

- `name` is non-empty and unique among the agent's manual triggers.
- `link`, when set, names one of the agent's link kinds.
- `input` is one of the three values.
- The task gets *something* to start from: the agent's prompt, the trigger's
  prompt, a link, or a required input. A manual trigger that would start an
  empty task is rejected, naming the trigger.

### The task a manual run creates

Run on manual trigger `M` of agent `A`, with instruction text `I` and URL `U`:

1. `A.Task("")`: the agent's runner, workspace, auto-archive, variables and
   features as saved, exactly as for schedules and triggers. The task is
   unnamed; the coding agent names it with `update_my_task`, as triggered tasks
   are named.
2. When `M.Link` is set: a subscribed link of that kind to `U` canonicalized by
   the kind's link type (`LinkType.Canonical`), relevance `"trigger"`, the kind's
   claim stamped. A URL the type doesn't accept is `invalid_argument`, unlike a
   trigger's event URL, which silently skips the link: here a person can fix it.
3. Events, in timeline order: `Created` by the user (`model.UserActor`), the
   start command, the link, then instructions: `A.Prompt`, `M.Prompt`, `I`, each
   only when non-empty. The user's input is an instruction whose `url` is `U`, so
   the timeline shows what was asked about.

The instructions are the same ordering as a triggered task (agent prompt, then
trigger prompt) and a scheduled one (agent prompt, then schedule prompt), so
an agent prompt written for its triggers reads the same when run by hand,
provided the manual trigger supplies the link the prompt refers to.

Running is the `OpTaskCreate` permission on the agent's workspace and runner,
exactly as `CreateTask` checks it, and fails fast with `failed_precondition`
the same way when the agent's workspace is gone or no longer accepts its
variables or features.

### API

```proto
service GritzService {
  // RunAgent creates and starts a task of the agent from one of its manual
  // triggers: the agent's prompt, the trigger's prompt and the caller's
  // instruction, each as an instruction when set, and a subscribed link to
  // url when the trigger has a link kind. It fails with `not_found` when the
  // agent has no manual trigger named manual_trigger, and `invalid_argument`
  // when an instruction is required and empty, or url is missing or isn't a
  // resource of the link kind's type.
  rpc RunAgent(RunAgentRequest) returns (RunAgentResponse);
}

message RunAgentRequest {
  int64 agent_id = 1;
  string manual_trigger = 2;  // The name of one of the agent's manual triggers.
  string instruction = 3;     // Ignored unless the trigger asks for input.
  string url = 4;             // Required when the trigger has a link kind, ignored otherwise.
}

message RunAgentResponse {
  Task task = 1;
}

message Agent {
  // ...
  // The ways a person starts a task of the agent by hand, in order. An agent
  // with none has no Run button in the web UI.
  repeated AgentManualTrigger manual_triggers = 14;
}

// AgentManualTrigger lets a person start a task of its agent by hand.
message AgentManualTrigger {
  string name = 1;         // Required, unique within the agent; labels the Run button.
  string description = 2;  // Shown in the run dialog.
  // Static text the created task gets as an instruction after the agent's
  // prompt. Empty adds none.
  string prompt = 3;
  ManualInput input = 4;
  // A link kind of the same agent. Running asks for a URL of the kind's
  // type, and the task gets a subscribed link of that kind to it.
  string link = 5;
}

enum ManualInput {
  MANUAL_INPUT_NONE = 0;      // No instruction is asked for.
  MANUAL_INPUT_OPTIONAL = 1;  // An instruction is asked for and may be empty.
  MANUAL_INPUT_REQUIRED = 2;  // An instruction is asked for and may not be empty.
}
```

The `Agent.prompt` comment becomes "The first instruction of the tasks its
triggers, schedules and manual triggers create."

```go
package apiserver // github.com/gritzapp/gritz/internal/server/apiserver

// RunAgent creates and starts a task of an agent from one of its manual triggers. // new
func (s *Server) RunAgent(ctx context.Context, req *gritzv1.RunAgentRequest) (*gritzv1.RunAgentResponse, error)
```

```go
package mcpserver // github.com/gritzapp/gritz/internal/server/mcpserver

// run_agent: a new tool calling RunAgent, described as "Run one of an
// agent's manual triggers"; arguments agent_id, manual_trigger, instruction
// and url. // new
```

**How it fits:** `RunAgent` loads the agent, checks scope and workspace as
`CreateTask` does (both call one shared helper extracted from `CreateTask`),
resolves the manual trigger and its link, then in one transaction locks the live
agent (`LockLiveAgent`), inserts `agent.Task("")` and its
`agent.Events(task, UserActor, link, m.Prompt, req.Instruction)`, and publishes
the created-task notification. The scheduler's call becomes
`agent.Events(task, ScheduleActor, nil, sched.Prompt)`. `put_agent`, `get_agent`
and `list_agents` carry manual triggers with no change: they pass the `Agent`
proto through as JSON. `gritz mcp` proxies the server's tools, so it gets
`run_agent` for free.

### Storage

```sql
-- migrate:up

-- The ways a person starts a task of the agent by hand.
ALTER TABLE agents ADD COLUMN manual_triggers jsonb NOT NULL DEFAULT '[]';

-- migrate:down

ALTER TABLE agents DROP COLUMN IF EXISTS manual_triggers;
```

A JSON column like `triggers` and `links`, marshalled in `agentColumns`
([`store/agent.go`](https://github.com/gritzapp/gritz/blob/master/internal/store/agent.go)).
Manual triggers have no run state to keep between saves, so they don't need a
table of their own the way schedules do. The router's agent query doesn't read
the column.

### Web UI

**Agents list (table and cards).** `AgentActions` shows a **Run** button only
for an agent with manual triggers:

- one manual trigger: a button labelled with its name (`▶ Review a PR`);
- several: `▶ Run ▾`, a menu of their names;
- none: no button. The **⋯** menu (Edit, Delete) is unchanged.

`Starters` lists manual triggers with the triggers and schedules, with a hand
icon and the trigger's name. An agent with no starters of any kind shows
*None* instead of *Manual only*.

**Agent page / editor.** The header shows the same Run control as the list,
computed from the *saved* agent, not the form's unsaved values: running
always uses what the server has. **Starts on** gets a third button, **Add manual
trigger**, and a *Manual* group after *Schedules*. Each entry edits name,
description, prompt, input (a None / Optional / Required control) and link (a
select of the agent's link kinds, as for an event trigger's link). The empty
state becomes "Nothing starts this agent's tasks. Add a trigger, a schedule or a
manual trigger. You can still create a task of it from **+ Task**."

**The run dialog.** Clicking a manual trigger opens a dialog, not a page:

- title: the trigger's name; its description beneath;
- a URL field, required, when it has a link, labelled with the link kind's
  label (`linkKindLabel`), e.g. "GitHub pull request";
- an instruction box when `input` is not none, marked required or optional;
- a collapsed "Starts with" preview of the agent's prompt and the trigger's
  prompt, read-only, so the person sees what the task gets without being able
  to edit it;
- **Run**, which calls `RunAgent` and navigates to the new task.

**New-task page.** `/tasks/new` loses its `agent` search parameter and the
prompt pre-fill (`urlAgent`, `initialInstruction`): nothing links to it with an
agent any more, and the pre-fill was the source of the confusion. It is
otherwise unchanged: pick any agent, type the first instruction, send.

### The other ways a person creates a task

Deliberately left alone:

- **`+ Task` / `/tasks/new`**, apart from losing the pre-fill above.
- **`CreateTask`** RPC: any agent, the caller's instructions only, optional
  draft. No agent prompt is added. It is the primitive for an ad-hoc task of an
  agent, and draft tasks have no manual-trigger equivalent.
- **`create_task`** in the server MCP and `gritz mcp`: a thin wrapper over
  `CreateTask`; an assistant composing its own instructions wants exactly that.
- **`gritz task create`**: same.

Gating these on manual triggers would make an agent with only event triggers
impossible to use for a one-off task, and they don't have the confusion this
proposal fixes: nothing in them suggests the agent's own prompt or links are
applied.

Added: **`run_agent`** in the server MCP (and so in `gritz mcp`), so an
assistant can do what the button does. No CLI command is added in this
proposal (see Open Questions).

### Existing agents

A migration gives one manual trigger to every live agent with **no event
triggers and no schedules**, the agents the UI calls *Manual only* today:

```json
[{"name": "Run", "input": "optional"}]
```

with `"input": "required"` instead when the agent's prompt is empty, so the
validation above holds. Their button keeps its label and gains a dialog with an
instruction box; the agent's prompt is applied by the server rather than pasted.

Agents with triggers or schedules get no manual trigger and lose their Run
button. That is the point: they were built for events and cron, and their run
was the confusing one. Their owners add a manual trigger if they want one,
typically with the link kind their main trigger uses.

```sql
-- migrate:up

UPDATE agents SET manual_triggers = jsonb_build_array(
  jsonb_build_object('name', 'Run', 'input',
    CASE WHEN prompt = '' THEN 'required' ELSE 'optional' END))
WHERE deleted_at IS NULL
  AND triggers = '[]'::jsonb
  AND NOT EXISTS (SELECT 1 FROM schedules s WHERE s.agent_id = agents.id);

-- migrate:down

UPDATE agents SET manual_triggers = '[]'::jsonb;
```

### Docs

The behaviour pages change with the slices that change behaviour:
`concepts/agents` (the template's prompt, a new "Manual triggers" section beside
triggers and schedules), `using/web-ui` (the Agents list, the agent page and the
run dialog, and **+ Task** without the pre-fill), and `integrations/mcp`
(`run_agent`).

## Implementation Plan

1. **Model and storage** — Delivers: `AgentManualTrigger`, `ManualInput`,
   `Agent.Manual`, the `manual_triggers` column and its `agentColumns`
   round-trip, the `Agent.manual_triggers` proto field with
   `Proto`/`AgentFromProto`, and validation in `validateAgent` /
   `ValidateAgent`. Nothing reads the field yet; `put_agent` can already set it.
   Depends on: nothing. Verifiable by: store round-trip test; `UpdateAgent`
   tests for a duplicate name, an unknown link kind and an empty-start trigger.
2. **`Agent.Events` takes a link and several prompts** — Delivers: the changed
   signature, the scheduler moved to it. A refactor with no behaviour change.
   Depends on: nothing. Verifiable by: existing scheduler tests; a model test for
   the event order with a link.
3. **`RunAgent` RPC** — Delivers: the RPC, the scope/workspace check extracted
   from `CreateTask` into a helper both call, the link canonicalization.
   Depends on: (1), (2). Verifiable by: apiserver tests for each input mode, a
   bad URL, an unknown trigger, and the created events in order; an e2e test
   running an agent with a link kind and checking that a webhook for the URL
   reaches the task.
4. **`run_agent` MCP tool** — Delivers: the server tool, proxied by `gritz mcp`.
   Depends on: (3). Verifiable by: mcpserver test against a mocked service;
   by hand through the `gritz` MCP tools on the dev stack.
5. **Editor: manual triggers under Starts on** — Delivers: **Add manual
   trigger**, the Manual group and its fields, `Starters` listing them, *None*
   in place of *Manual only*. The Run buttons are untouched. Depends on: (1).
   Verifiable by: creating, editing and saving manual triggers on the dev stack;
   `pnpm lint`.
6. **Run dialog and opt-in button** — Delivers: the run dialog, `AgentActions`
   and the agent page header showing Run only for agents with manual triggers
   and calling `RunAgent`; `/tasks/new` loses `?agent=` and the pre-fill; the
   `concepts/agents` and `using/web-ui` pages. Depends on: (3), (5). Verifiable
   by: on the dev stack, an agent without manual triggers has no Run; one with a
   link-kind trigger asks for a URL and creates a task with the link and both
   prompts.
7. **Migration for manual-only agents** — Delivers: the data migration above.
   Depends on: (1). Verifiable by: migration test on
   fixtures — an agent with no starters and a prompt gets an optional "Run",
   one with an empty prompt a required one, one with a trigger or a schedule
   and a deleted one get nothing.
(7) can merge any time after (1): until (6) ships, every agent still has
today's button and the field is only data. It must be on master no later than
(6).

## Trade-offs

- **A flag instead of a trigger** (`runnable: true` on the agent). Fixes the
  "button for every agent" half, but not the other half: the task would still
  have no link and no trigger-specific prompt, and the agent author still
  couldn't say "ask for a PR URL". A trigger is the shape the agent already uses
  for "a way a task of mine starts".
- **Reuse an event trigger** (`AgentTrigger.manual: true`, the run fires a
  synthetic event). It would get the event trigger's prompt and link for free,
  but there is no event: conditions, `public` and `yield_to` don't apply, the
  external event at the head of the timeline would be fake, and the dry-run and
  test-event tooling would have to skip it. A separate type keeps each one's
  fields meaningful.
- **Keep the new-task page and fix the pre-fill** (show the agent prompt
  read-only, add it server-side). It fixes point 3 but not 1 and 2, and puts
  agent-aware behaviour into the one form that is meant to be agent-agnostic.
- **Gate `CreateTask`, `create_task` and `gritz task create` too.** Rejected:
  they never claimed to apply the agent's starters, and an ad-hoc task of an
  event-only agent's template is a legitimate use. Only the button implied more.
- **One manual trigger per agent.** Simpler UI (one button, never a menu), but
  an agent run on either a PR or an issue needs two link kinds and two URL
  fields. The list costs one dropdown in the UI.
- **Give every existing agent a manual trigger.** Keeps every button, and keeps
  every confusing one. Only agents that had nothing else to start them are
  certainly meant to be run by hand.

## Open Questions

- **Task name.** Manual runs are unnamed and the coding agent names them. Should
  the dialog take an optional name, as **+ Task** does, or should a manual
  trigger carry a default task name, as a schedule does?
- **Claims.** A manual run ignores claims, so running a PR trigger on a PR an
  open task already owns creates a second task. Should the run dialog warn
  about it (which needs a way to find tasks by link URL, which neither
  `ListTasks` nor `ListLinks` has), or should a manual trigger be able to
  `yield_to` claims and refuse to run?
- **CLI.** Add `gritz agent run <agent> <manual-trigger> [--url] [--instruction]`
  now, or wait until there is a `gritz agent` command group for something else?
- **Recording which trigger ran.** The `Created` lifecycle event names the user
  but not the manual trigger. Is the trigger name worth a field there, or is the
  trigger prompt in the timeline enough?
