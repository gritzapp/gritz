---
title: Web UI
description: A tour of the gritz Web UI, the task list and task page, agents and their schedules, A2A tasks, events, workspaces, members, keys and settings.
sidebar:
  order: 1
---

The Web UI is served by the gritz server under `/ui/`, for example
`https://gritz.dev/ui/`. It updates live: task statuses, timelines and logs
change as they happen, without reloading. The dot next to the organisation
selector shows whether the live connection is up.

The bar at the top links to every page, and holds the organisation selector, the
light and dark theme toggle, the **Settings** gear and **Logout**. Press Ctrl+K
(⌘K on a Mac) anywhere to jump to one of the recent tasks by name.

## Tasks

**Tasks** lists the organisation's tasks, newest first: each one's name with its
[agent](/concepts/agents/)'s monogram before it and the agent's name beneath
it, its [status](/concepts/tasks/#statuses) and when it was created. Click the
monogram or the agent's name to open the agent's page. A `command:` badge next to the status is an action the runner
hasn't carried out yet. Check one or more agents in the agent filter to list
only their tasks, or pick **All agents** for every task. Turn on **Show
archived** to include archived tasks, and archive or unarchive a task from its
row. The filters are remembered per organisation.

**+ Task** opens the page of a new task. Pick its [agent](/concepts/agents/);
the name is optional. The task runs with the agent's runner, workspace,
auto-archive delay, variables and features. Sending the first message creates the
task and starts it. An agent's **Run** button, on the **Agents** page or the
agent's page, opens it with that agent picked and its prompt in the message
box.

## The task page

The sidebar on the left holds the task's status, its agent, name, ID, runner and
workspace, its three views, its created and updated times, its variables, the
links it **Follows** with their [kind and claim](/concepts/agents/#link-kinds),
and its actions. A link the agent [disabled](/using/agent-tools/#disable_link)
is greyed out and marked **disabled**, with when in its tooltip. When the task
is on either side of an [A2A task](/integrations/a2a/), an **A2A** section under
**Follows** lists them, newest first, each with its state, and its question
while it waits for an answer:

- work the task [sent to another agent](/concepts/agents/#calling-other-agents)
  is a **child** card, and work another agent's task sent it a **parent** card.
  Each is titled with the other task's name and shows that task's agent, and
  opens the other task;
- work from an outside A2A client is titled with the client's first message,
  says **A2A client**, and opens the A2A task's [page](#a2a-tasks).

- **Archive** or **Unarchive**. When an auto-archive delay is counting down, the
  time left shows next to it.
- **Cancel**, while the task is pending or running.
- **Restart**, once it is running or finished.
- **Reset sandbox**, once it is finished, to delete its sandbox so the next run
  starts in a new one. See [Resetting the sandbox](/concepts/tasks/#resetting-the-sandbox).
- **Auto-archive**, to change the delay: never, immediately, 1 hour, 6 hours,
  24 hours or 7 days.

The arrow at the top collapses the sidebar to icons.

### Timeline

The timeline is everything that happened to the task, in order: messages, each
headed with who sent it (a member's name, or **Trigger** for the prompts of the
trigger that created the task), events from GitHub, Jira, custom sources and
schedules, the agent's replies under the agent's name, links it created or
disabled, and status changes with who caused them. It opens at the
latest entry and loads older ones as you scroll up.

An [A2A task](/integrations/a2a/) reads as a conversation on the timeline,
with the A2A icon. Messages from the other side are under its name, and the
task's own messages and reports are addressed to it, each report with a badge
of the state it reported, linking to the [A2A task](#a2a-tasks). The other side
is **A2A client** for an outside client, which links to the A2A task, or the
agent of the other task when one task
[called another](/concepts/agents/#calling-other-agents), which links to that
task. A call both tasks are on shows on both timelines. **A2A event** entries
record a cancel, a reminder to report, and an A2A task that gritz failed. On the
calling task, a call that ended without the other agent's message, because
gritz failed it or a member cancelled it, is one line: the agent, the state and
the reason.

The box at the bottom sends a message: Enter sends it, Shift+Enter adds a
new line. An archived task has no box. A finished task starts again with it; a running task picks it up when
its current run ends. See [Messages and runs](/concepts/tasks/#messages-and-runs).

### Logs

The task's log, as the sandbox writes it: setup commands, the agent's messages
and tool calls, and gritz's own lines. It follows new output while the task
runs. Declared [secrets](/operators/secrets/) are masked.

### Shell

A terminal in the task's sandbox, for looking at what the agent left behind. It
can be opened once the task has finished, and works like
[`gritz shell`](/using/cli/#gritz-shell): the runner starts the sandbox again
with a shell in place of the agent.

## Agents

**Agents** lists the organisation's [agents](/concepts/agents/), each with its
runner and workspace, what it **Starts on** (its triggers and
[schedules](/concepts/schedules/), or **Manual only**), what it **Follows** (its
link kinds) and how **Recent** its newest task is. **Recent** links to the
[task list](#tasks) filtered to that agent. **List**, **Cards** and **Routing**
switch between the table, a card per agent with everything written out, and a
diagram of which events reach which agents and link types.

**+ Agent** creates an agent. Each row has a **Run** button, which opens a
[new task](#tasks) of the agent with its prompt as the first message, and a
**⋯** menu to **Edit**, **Clone** or **Delete** it; clicking anywhere else on the row
opens it.

An agent's page is its form, with **Run**, **Test event** and **⋯** at the top.
**⋯** holds **Delete** and **Clone**, which opens a new agent's form filled in
with a copy of this one, named `<name> (copy)`; the copy is created only when
you save it. Click the agent's monogram to pick its colour, and an emoji to
show in place of its initials; every monogram of the agent shows them. The form
has five sections:

- **Template**: name, runner, workspace, variables,
  [features](/concepts/agents/#the-template), prompt and auto-archive delay.
- **Schedules**: **Add schedule**. Each [schedule](/concepts/schedules/) has a
  name, a cron expression and a timezone, and an on/off switch on its header.
  A saved schedule shows its next run and its last run, with a link to the
  task it created or "no task created", and a **Fire now** button. Adding the
  agent's first schedule also adds a trigger on **gritz: Schedule Fired**.
- **Starts on**: **Add trigger**. Each [trigger](/concepts/agents/#triggers)
  has an event type, conditions, a link kind, claims to yield to, a prompt and
  **Public** (except for gritz events). Triggers are checked from the top; the
  arrows reorder them.
- **Follows**: the [link kinds](/concepts/agents/#link-kinds), each with a link
  type, a kind name, a claim, a description, a switch per event type it
  delivers, and its [**Autolink**](/concepts/agents/#autolinks) list, URLs
  every new task is linked to, or for a **gritz: Schedule** kind a pick of the
  agent's schedules. A switched-on event type has its conditions, **Public**
  and **Wake**.
- **A2A**: the **Publish over A2A** switch, which
  [publishes the agent](/integrations/a2a/#1-publish-an-agent) to outside A2A
  clients. Once it is saved on, the section shows the agent's **Agent card
  URL**, with a copy button. Below it, **Agents it can call** lists the
  [agents its tasks can send work to](/concepts/agents/#calling-other-agents),
  each with a button to remove it, and a picker adds another of the
  organisation's agents, this one included. The two settings are independent.

The bar at the bottom saves the agent, or discards the changes.

**Test event**, on the **Agents** page, the **Events** page or an agent's page,
composes an event and shows what each agent would do with it, or fires it. See
[Testing with a test event](/concepts/agents/#testing-with-a-test-event).

## A2A tasks

**A2A** lists the organisation's [A2A tasks](/integrations/a2a/), newest first:
each one's title, the first line of its first message, with its latest status
message beneath, its state, who sent it under **From** (the sending task and its
agent, or **A2A client**), its agent, the gritz task working on it and when it
was last updated. Click a row to open the A2A task's page, which shows the whole
first message, its state and status message, how many
[reminders](/integrations/a2a/#when-the-agent-stops-without-reporting) the
agent has had, its context ID, its agent, who sent it under **Sent by** (the
task that [called the agent](/concepts/agents/#calling-other-agents), or an
outside A2A client) and its gritz task. Both pages refresh every few seconds.

While the A2A task is open, its page has a **Cancel** button. It cancels the A2A
task as the client's `CancelTask` does: the client sees it canceled, or the task
that sent it is woken and told so, and the gritz task working on it carries on
and learns of the cancel when its next run starts. See
[`CancelTask`](/integrations/a2a/#canceltask).

## Events

**Events** has two tabs:

- **Recent**: the latest events delivered to the organisation's tasks. Open
  one to see its description, URL, body, details and the task it was delivered
  to, and whether it woke that task.
- **Custom types**: the organisation's custom event types. **+ Type** adds one.
  See [Custom events](/integrations/custom-events/).

**Test event** opens the [test event](/concepts/agents/#testing-with-a-test-event)
form.

## Workspaces

**Workspaces** lists the [workspaces](/concepts/workspaces/) the organisation's
[runners](/concepts/runners/) have registered, with their runner and
description, the [features](/operators/workspaces-yaml/#features) and
[variables](/operators/workspaces-yaml/#variables) they declare, the agents that
use them and when they were last registered. Filter by runner, and **Clear** to
remove the listed runner's workspaces, or every runner's. A workspace's page
lists its features and variables with their descriptions, and the agents that
use it and each of its features.

## Members and Keys

**Members** lists the organisation's members and their role. The owner adds
members by email here, and removes them from a member's **⋯** menu. **Keys**
lists the organisation's API keys. **+ Key** creates one and shows its token
once, and a key's **⋯** menu deletes it. See
[Organisations, members and API keys](/concepts/orgs-members-keys/).

## Settings

**Settings** has two tabs:

- **Account**: **My organisations**, the organisations you own, where you
  create new ones and delete them, and **Connected accounts**, your linked
  [GitHub](/integrations/github/#link-your-github-account) and
  [Atlassian](/integrations/jira/#link-your-atlassian-account) accounts. Linking them lets
  [agents](/concepts/agents/#members-and-public) recognise your comments
  as a member's.
- **Organisation**: the URLs and settings that connect the organisation to
  other systems: the [MCP server URL](/integrations/mcp/) for MCP clients, the
  [custom events](/integrations/custom-events/) webhook URL, the
  [GitHub App installation](/integrations/github/#install-the-github-app),
  the [Atlassian webhook](/integrations/jira/#connect-jira) URL and secret, and
  the [PagerDuty](/integrations/pagerduty/#connect-pagerduty) webhook URL and
  the webhooks whose signing secrets the organisation accepts.

The server's version is at the bottom of the page.
