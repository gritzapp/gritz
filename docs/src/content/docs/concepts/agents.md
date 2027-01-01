---
title: Agents
description: How an agent defines a kind of task, how its triggers create tasks from events, how its link kinds decide which events reach its tasks, how claims stop two agents working on the same resource, which agents its tasks can call over A2A, and testing agents with a test event.
sidebar:
  order: 5
---

An agent is one kind of task in an organisation, such as "implement a Jira
issue" or "answer `@gritz` on pull requests". Every task belongs to exactly one
agent, and the agent decides four things about its tasks:

- **The template** every task of the agent starts from: where it runs and with
  what.
- **Triggers**, which create a new task of the agent when a matching event
  arrives: a [GitHub](/integrations/github/) comment, a
  [Jira](/integrations/jira/) label, a
  [PagerDuty](/integrations/pagerduty/) incident, a
  [custom event](/integrations/custom-events/), or one of the agent's own
  schedules firing.
- **[Schedules](/concepts/schedules/)**, clocks that emit a `schedule.fired`
  event on a cron schedule, for the agent's triggers to create tasks from.
- **Link kinds**, the only links its tasks may subscribe to, and the events each
  one delivers to the task.

The coding agent that runs in a task's sandbox, such as Claude Code or Codex, is
set by the task's [workspace](/concepts/workspaces/), or by one of the
[features](#the-template) the agent picks, not here.

An agent can also be [published over A2A](/integrations/a2a/), so that
agents and platforms outside gritz can hand it work, and it can list the
[agents its tasks can call](#calling-other-agents), which hand work to other
agents of the organisation. A2A messages create and wake tasks directly,
without triggers or link kinds.

Agents are on the **Agents** page of the [Web UI](/using/web-ui/#agents).
**+ Agent** creates one, clicking an agent's name opens it for editing, and its
**Run** button opens a new task of the agent with its prompt filled in.
**Clone**, in the **⋯** menu of an agent's page or its row, opens a new agent's form filled
in with a copy of the agent, named `<name> (copy)`; nothing is created until
you save it. MCP clients manage agents with
[`put_agent`](/integrations/mcp/#agents) and the other agent tools.

An organisation needs an agent before it can create any task, by hand, from a
[schedule](/concepts/schedules/) or from an event. An agent with no triggers and
no link kinds is just a template for tasks you create yourself.

## The template

- **Name**: unique in the organisation.
- **Runner** and **Workspace**: where its tasks run. Pick a runner first; the
  workspace list shows only that runner's workspaces.
- **Variables**: one field per [variable](/operators/workspaces-yaml/#variables)
  the workspace declares. They are fixed values: every task gets the same ones,
  and nothing from an event is copied into them. Leave an optional variable
  empty to use the workspace's default when each task starts.
- **Features**: a switch for each
  [feature](/operators/workspaces-yaml/#features) the workspace declares, with
  its description. Each feature that is on adds its environment, secrets, MCP
  servers and setup commands to the workspace's, and can replace its coding
  agent. Their order matters: where two set the same thing, the later one wins,
  and their setup commands run in that order. The order is the one you turn them
  on in, and each feature that is on shows its position. To move a feature to
  the end, turn it off and on again. Changing the runner or workspace clears
  the features, as it clears the variables.
- **Prompt**: the first message of the tasks its triggers create. A trigger can
  add [its own prompt](#the-triggers-prompt) as a second message. Left blank,
  the tasks start with only the trigger's prompt, or with no message when that
  is blank too. A triggered task's first event is the one that created it, so
  the agent gets the event's text either way. Tasks you create by hand get
  your own message instead.
- **Auto-archive**: the [auto-archive](/concepts/tasks/#auto-archive) delay of
  its tasks.

The workspace, variables and features are checked when you save the agent, and
it isn't saved if the workspace isn't registered on the runner, doesn't accept
the variables, or doesn't declare one of the features. A saved feature the
workspace no longer declares is flagged in the editor: turn it off to save the
agent.

A task copies its runner, workspace, auto-archive delay, variables and features
from the agent when it is created. Editing the agent changes the tasks it creates from
then on; tasks it already created keep theirs.

The runner checks a task's variables again when it starts the task. If the
workspace's `variables:` changed after you saved the agent, and no longer
accepts its values (a new required variable, or one the agent sets that the
workspace no longer declares), its triggers still create tasks, and each task
fails with the reason on its timeline. The same goes for a feature the
workspace no longer declares, and creating a task by hand fails until the agent
is fixed. Edit the agent to fix it.

## Triggers

A trigger creates a task of its agent when an event matches it. It never wakes
an existing task: that is what [link kinds](#link-kinds) do.

### Matching

A trigger matches an event by:

- **Event type**: the event's source and type, such as a GitHub pull request
  review comment, a Jira issue comment, or one of the organisation's custom
  types.
- **Conditions**, each an attribute, an operator and a value, optionally
  negated. The attributes on offer depend on the event type. Every type has `url`, the event's own URL (a
  comment's URL rather than its issue's), and all but `schedule.fired` have
  `body`, the event's text; built-in types add others, such as the users
  mentioned in a comment, an issue's new label or its new assignee. See [Event types](/reference/event-types/) for every
  built-in type and its attributes.

| Operator | Holds when the attribute's value |
| --- | --- |
| `equals` | is exactly the value |
| `prefix` | starts with the value |
| `contains` | contains the value anywhere |
| `glob` | matches the value as a pattern, such as `internal/store/**` or `release/*` |

Each operator also has a negated form, offered in the operator list as **does
not equal**, **does not start with**, **does not contain** and **does not match
glob**. A negated condition holds exactly when the same condition without
negation doesn't, so `label` does not equal `wontfix` holds for an issue none of
whose labels is `wontfix`.

A `glob` pattern must match the whole value:

| Pattern | Matches |
| --- | --- |
| `*` | any run of characters except `/` |
| `**` | as a whole path segment, any number of segments, including none |
| `?` | any one character except `/` |
| `[abc]`, `[a-z]`, `[^a]` | one character from the class |
| `{a,b}` | either alternative |
| `\x` | a literal `x` |

So `**/*.sql` matches every `.sql` file at any depth and `{go.mod,go.sum}`
matches either file. Because `*` stops at `/`, use `prefix` or `contains` for
URLs and text. An agent with a malformed pattern can't be saved.

Comparisons are exact and case-sensitive. An attribute can have several values,
such as the labels on an issue, and a condition holds when any of them
satisfies it; a negated condition holds when none of them does. A condition on
an attribute the event doesn't have never holds, and a negated one always
does.

A trigger matches when every condition holds. A trigger with no conditions
matches every event of its type.

### One task per agent

An agent's triggers are checked from the top of its list down, and the first
one that matches is the only one that acts: an event creates at most one task
per agent. Put narrow triggers above broad ones. The arrows on each trigger
change its position.

Agents don't affect each other. Every agent whose trigger matches creates its
own task, so a reviewer agent and an implementer agent can both act on the same
event. To have one agent stay out of the way of another's tasks, use
[claims](#claims).

### The trigger's link

A trigger can name one of its agent's link kinds as its **Link**. The task it
creates then gets a subscribed link of that kind to the event's resource, so
the next events about the same pull request or issue reach that task, if the
kind lists them. Only kinds whose link type the event type can name are offered.
An event whose URL isn't a resource of the kind's type, such as a check run
outside GitHub Actions for a workflow run kind, still creates the task, without
the link.

Without a link, the created task is subscribed only to its agent's
[autolinks](#autolinks), unless its agent creates links itself.

### The trigger's prompt

A trigger can have its own **Prompt**, a message for the tasks it creates
only. The task gets it after the agent's prompt, as a second message, or as
its only one when the agent has none. Use it when an agent's triggers need
different instructions, such as "Review the pull request" on one and "Answer
the comment" on another, while the agent's prompt holds what they share.

## Link kinds

A link kind is a kind of subscribed link the agent's tasks may create. An agent
creates links with the [`create_link`](/using/agent-tools/#create_link) tool,
and every link needs one of its agent's kinds; gritz tells it the kinds its
agent has, with their descriptions. An agent with no link kinds can't create
links. See [Events and links](/concepts/events-and-links/).

Each link kind has:

- **Link type**: the kind of resource its links name, such as a GitHub pull
  request or a Jira issue. See [Link types](/reference/event-types/#link-types).
- **Kind**: its name, which agents pass to `create_link`. Defaults to the link
  type's name, such as `github.pr`; give one only when the agent has two kinds
  of the same type, such as `owned-pr` for the pull requests its tasks open and
  `github.pr` for the ones they only watch.
- **Claim**: an optional name the links of this kind hold. See [Claims](#claims).
- **Description**: optional free text saying what the kind is for and when to
  create a link of it, such as "Pull requests the task opens". gritz shows it to
  the agent's tasks beside the kind, so they pick the right one.
- **Events**: the event types a link of this kind delivers, each with optional
  conditions on the event's attributes, as a [trigger's](#triggers). Only event
  types that can name the link type are offered. A kind with no events checked
  delivers nothing; its links still hold its claim. Each event type also has:
  - **Wake**: delivering one of its events wakes the task. On for a new event
    type.
  - **Public**: also deliver its events from people who aren't members of the
    organisation. See [Members and public](#members-and-public).
- **Autolink**: resources every task of the agent is linked to with this kind.
  See [Autolinks](#autolinks).

An event on a subscribed link's resource is delivered to the task when the
link's kind lists the event's type and the event meets every condition on that
type. When that event type has **Wake**, delivery wakes the task: a finished
task starts a new run, and a running one runs again when its current run ends.
Without it, the event is only added to the task, which is left as it is: the
agent sees it the next time something else wakes the task, such as a
message or an event that wakes. Use that for events worth knowing about but
not worth a run, such as successful checks.
A task with several links to the same resource gets each event once. Delivery
doesn't depend on any trigger: an event can be delivered to one task and create
another through a trigger, of the same agent or another one.

Which events a link receives is read from its kind on the agent each time an
event arrives, so editing a kind's events or their conditions applies to
existing links too.
Removing a kind stops delivery to the links created with it. A task can also
stop one of its links itself with
[`disable_link`](/using/agent-tools/#disable_link): a disabled link receives no
events and holds no claim.

### Autolinks

A link kind's **Autolink** list names resources, by URL, that every task of the
agent is linked to with that kind when the task is created, whatever creates
it: a trigger, a person with **Run**, the CLI or the API, drafts included. Use
it for a resource every task should hear about from the start, such as a
release tracking issue or one of the agent's
[schedules](/concepts/schedules/#waking-every-task).

Each URL must be a resource of the kind's link type, and a kind can't list the
same resource twice; gritz saves the resource's own URL, as for
`create_link`. Nothing checks that the resource exists, except for schedules: a
**gritz: Schedule** kind can only list the agent's own schedules, picked from a
list of them in the agent form. **Clone** points the copy's schedule autolinks
at its own copies of the schedules.

An autolink is an ordinary link of its kind, with the relevance `autolink`: it
receives the events the kind lists, holds the kind's claim while the task is
unarchived, and the task can disable it. A kind with a claim that autolinks a
resource therefore holds that claim for as long as any task of the agent is
unarchived, and a trigger that yields to it creates nothing on that resource in
the meantime. A trigger whose link names the same resource as an autolink gives
the task both links.

Links are made only when a task is created: editing the list changes what the
agent's new tasks get, and existing tasks keep the links they have. The kind's
summary on the agent page reads "Autolinks every task to …".

## Claims

A claim is a name, such as `pr-owner`, that a link kind gives its links. A task
holds the claim on its link's resource while the task is unarchived and the
link isn't disabled. A trigger's
**Yield to claims** lists claims: the trigger creates no task while any
unarchived task in the organisation holds one of them on the event's resource.
The event isn't passed to the holder by the trigger; the holder gets it only if
its own link kind lists the event type.

Claims are free-form names shared across the organisation: a trigger can yield
to a claim held by another agent's tasks. Nothing checks that a claim you yield
to is given by some link kind, so a misspelled name yields to nothing. A test
event shows which triggers yield.

A link keeps the claim it was created with: changing a kind's claim only
applies to links created after the change. A task holds its claims until it is
archived or disables the link.

For example, an implementer agent's tasks link the pull requests they open with
an `owned-pr` kind that has the claim `pr-owner`. A responder agent answers
`@gritz` mentions on pull requests, with a trigger for
**GitHub: PR Comment** that has the condition `mention equals gritz`, yields
to `pr-owner`, and links the pull request. A mention on a pull request an
implementer task opened creates no responder task, and reaches the implementer
task if its `owned-pr` kind lists comments. A mention anywhere else creates a
responder task. For the next mention on that pull request to wake the responder
task rather than create another, give the responder's link kind a claim too,
such as `responding`, and add it to the trigger's yield list.

## Members and public

By default an agent only acts on events from members of the organisation: a
GitHub or Jira event counts as a member's when its author has linked that
account to a gritz user in the organisation.

A **Public** trigger also creates tasks for events from anyone else, and a link
kind delivers them for each event type it marks **Public**, as long as the
event belongs to the organisation:

- a GitHub event from a repository where the organisation installed the gritz
  GitHub App;
- a Jira event sent to the organisation's Atlassian webhook;
- a PagerDuty event sent to the organisation's PagerDuty webhook;
- a custom event sent with one of the organisation's API keys.

A `schedule.fired` event comes from gritz itself, so it always counts as a
member's, and its triggers and link kind entries have no **Public** switch.

Make a trigger or a link kind's event type public to let people outside the
organisation, such as outside contributors or a team without gritz accounts,
reach it. A link kind can deliver failed checks from anyone, say, while
keeping comments to members.

Some event types must be public: gritz refuses to save an agent with a trigger
or a link kind's event type that selects one and isn't, and the agent form keeps
**Public** on for them.

- Custom events have no author. See
  [Why custom event triggers must be public](/integrations/custom-events/#why-custom-event-triggers-must-be-public).
- GitHub: Check Run Completed and GitHub: PR Check Run Completed are attributed
  to the pusher, which is a bot for a bot's push.
- PagerDuty events have no gritz member as their author. See
  [Which events reach your organisation](/integrations/pagerduty/#which-events-reach-your-organisation).

## Calling other agents

An agent's **Agents it can call**, in the **A2A** section of its form, lists the
agents of the organisation its tasks can create new tasks of with
[`send_a2a_message`](/using/agent-tools/#send_a2a_message). The list is empty by
default, so its tasks can create tasks of no agent. With the MCP tools, it is
[`put_agent`](/integrations/mcp/#agents)'s `a2a_agents`, a list of agent IDs.

- A called agent doesn't need to be [published over A2A](/integrations/a2a/):
  publishing is only for clients outside gritz.
- An agent can list itself, so that its tasks fan work out to other tasks of
  the same agent.
- Saving an agent drops the agents on its list that have been deleted since,
  and refuses an ID that isn't an agent of the organisation, or one listed
  twice.
- The list decides only which agents a task can create new tasks of. It
  doesn't limit sending work to an existing task by its context ID (below).
  Work already sent carries on, and the task can still answer its questions,
  after the list changes or either agent is unpublished or deleted.
- Nothing limits how deep calls go: an agent can call one that calls it back,
  and every new piece of work can create a task. The lists are the only bound.

A task that calls an agent is the **caller**. Its message is an A2A task, as an
outside client's is: it creates a task of the called agent, which starts with
the agent's prompt and then the message, and that task reports on it with
[`update_a2a_task`](/using/agent-tools/#update_a2a_task) and is held to it by
the [stop check](/integrations/a2a/#when-the-agent-stops-without-reporting).

Every task has a **context ID**, its address for A2A work, which never changes.
A caller can send new work to any other unarchived task of the organisation by
its context ID instead, whatever its agent and whatever the lists say: the task
gets the message as it would from an outside client, without restarting from
the agent's prompt. A task's coding agent finds its own context ID in its
prompt, and can pass it on to a task that should send it work; the reply to a
message that creates a task gives the new task's. A context ID gives no hold on
work somebody else started: only the caller that started an A2A task can
continue or cancel it, and an outside client can't see or cancel a call.

The caller doesn't wait. It carries on or finishes, and is woken when the work
needs it:

- **A question or an outcome** from the called agent (`input-required`,
  `completed`, `failed` or `rejected`) arrives as a message from the agent's
  task, with the state, and wakes the caller. It answers a question with
  `send_a2a_message` and the A2A task's ID. A `waiting` report doesn't reach
  the caller.
- **An end nobody wrote**, because the called task failed or was archived, the
  stop check gave up, or a member cancelled the A2A task in the Web UI, arrives
  as an `a2a` `status` event that names the agent, the state and the reason,
  and wakes the caller.

A message from the other side can arrive a moment after it was written, and
two written close together can arrive in either order.

The caller can cancel work it sent with
[`cancel_a2a_task`](/using/agent-tools/#cancel_a2a_task). Archiving the caller
cancels every A2A task it sent that is still open. Either way the called task
gets an `a2a` `cancel` event and carries on, as with an outside client's
[`CancelTask`](/integrations/a2a/#canceltask). A caller that fails or is
cancelled keeps its calls open, and their outcomes still wake it.

A caller that is itself serving an A2A task has to report `waiting` on it
before it stops to wait for the agent it called, or the stop check reminds it.
An idle caller is a finished task, so [auto-archive](/concepts/tasks/#auto-archive)
counts down while it waits, and archiving it cancels the work: give the calling
agent a delay longer than the work takes, or none.

Both tasks show the call as one conversation on their timelines, and list it in
the **A2A** section of their sidebars. See [the task page](/using/web-ui/#the-task-page).

## Testing with a test event

**Test event** on the **Agents** page opens a form to compose an event: its
type, an optional description, its attributes such as `body` and `url`, and
details.

- **Dry run** shows, for each agent, which trigger would match the event and
  whether it would create a task or yield, and to which tasks, and which tasks
  the event would be delivered to, through which link kind, and whether it
  would wake each one. It changes nothing.
- **Fire** routes the event for real, as if it had arrived from its source: it
  delivers the event to tasks, waking them where it would, and creates tasks.
  It doesn't post anything back to GitHub or Jira.

Both run the event only for the organisation you are in, and both reject an
event that doesn't fit its type: the URL must be an absolute `http` or `https`
URL, and every attribute must be one the type declares. An event without a
description gets its type's label. A GitHub or Jira event runs as yours, so
member-only triggers and link kinds admit it. A
[custom event](/integrations/custom-events/) is routed like one posted to the
webhook: it has no actor, so only public triggers and the public event types
of link kinds admit it.

## Deleting an agent

An agent can't be deleted while it has an unarchived task: archive its tasks
first. Deleting it also deletes its [schedules](/concepts/schedules/). Its
archived tasks keep their history.
