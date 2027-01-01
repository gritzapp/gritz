---
title: Agent tools
description: The gritz tools every agent gets (update_my_task, create_link, disable_link, reply, get_github_token, and the A2A tools update_a2a_task, list_a2a_agents, send_a2a_message and cancel_a2a_task), what gritz tells agents to do with them, and how to write messages that use them.
sidebar:
  order: 3
---

gritz adds an MCP server named `gritz` to every agent it runs, alongside the MCP
servers in the task's [workspace](/concepts/workspaces/). Its tools let the
agent read and update its own task, and nothing else: they work with a token
that only grants access to that task (see
[Task tokens](/concepts/orgs-members-keys/#task-tokens)).

## What agents are told

On a task's first run, before your messages, gritz tells the agent to:

- name the task with `update_my_task` if it has no name;
- create a link with the fitting link kind of the task's agent for each
  resource it creates, such as a pull request, an issue or a comment, so replies
  reach the task even after it finishes. Every link needs a kind. gritz lists
  the agent's link kinds, each with its link type, claim and
  [description](/concepts/agents/#link-kinds), or says the agent has none and
  so can't create links;
- prefer URLs a person can open over API URLs;
- use `reply` for anything you should see, since its text responses aren't
  shown;
- answer questions or problems on the platform the latest message or event
  came from, such as the pull request, and say which task it is from, or with
  `update_a2a_task` when it came from an A2A client or another agent.

Then it gives the agent the task: its messages, events and links, each link
with its ID, so it doesn't need a tool call to start. On later runs the agent
gets only what is new. See [Messages and runs](/concepts/tasks/#messages-and-runs).

## Tools

### `update_my_task`

Renames the task. It takes `name`, the new name. Agents can't change anything
else about their task, including its auto-archive delay.

### `create_link`

Links the task to an external resource, and appears on the task's timeline and
in its sidebar.

| Parameter | |
| --- | --- |
| `url` | The resource's URL. |
| `relevance` | How the resource relates to the task, such as "PR implementing the fix". |
| `title` | Optional. A title to show for the link. |
| `kind` | A link kind of the task's agent, such as `owned-pr`. The link receives the events that kind lists. |

A link is how a task hears about review comments on its pull request,
or replies on its Jira issue. Which events reach it is up to the kind, as
defined on the task's [agent](/concepts/agents/#link-kinds). The URL must be a
resource of the kind's link type, such as a pull request for a `github.pr` kind,
and the link stores the resource's own URL; a missing or unknown kind fails,
listing the agent's kinds. The reply gives the link's ID, which `disable_link`
takes. See [Events and links](/concepts/events-and-links/).

### `disable_link`

Stops one of the task's links, given its `link_id`: the link receives no more
events and gives up its [claim](/concepts/agents/#claims), so other agents'
triggers that yield to it can act on the resource again. The link stays on the
task, shown as disabled. Disabling can't be undone: to receive the resource's
events again, `create_link` adds a new link to it. An unknown or already disabled ID fails.

### `reply`

Posts `text` to the task's timeline as a reply from the task. This is how an
agent tells you what it did, what it found or what is blocking it: the agent's
own text responses only appear in the task's log. A reply doesn't wake the
task.

### `get_github_token`

Meant to return a short-lived GitHub token for the organisation's GitHub App
installation. Only tasks whose workspace has the `github_token`
[capability](/operators/workspaces-yaml/#capabilities) get this tool, and the
server doesn't issue these tokens yet, so the tool always fails.

Agents get GitHub access today from their workspace instead: a token under
`secrets:`, such as `GH_TOKEN`, which `gh`, git and the GitHub MCP server can
use. See [`secrets`](/operators/secrets/).

### `update_a2a_task`

Reports on an A2A task the task is serving, for an outside
[A2A](/integrations/a2a/) client or for another agent's task that
[called](/concepts/agents/#calling-other-agents) this agent. Every task gets
this tool, and a task that serves no A2A task never needs it.

| Parameter | |
| --- | --- |
| `a2a_task_id` | The A2A task's ID, from the details of the message that sent the work. |
| `state` | `completed`, `failed`, `rejected`, `input-required` or `waiting`. |
| `message` | Required. Shown to whoever sent the work as the A2A task's status message: the result, what was tried and what stopped it, why the work is declined, a question, or what the task is waiting for. |

`completed`, `failed` and `rejected` finish the A2A task, and `input-required`
asks a question, whose answer arrives as a new message from whoever sent the
work. When another agent's task sent it, every report but `waiting` also
reaches that task as a message, and wakes it.
`waiting` leaves it working, with the message as the reason, for the current run
only: every run has to report each of its A2A tasks again before it stops. A
run that stops without reporting on one is restarted with a reminder, and the
A2A task fails after two. See
[When the agent stops without reporting](/integrations/a2a/#when-the-agent-stops-without-reporting).

Each report shows on the task's timeline, with the state it reported. The
tool's description tells the agent what each state is for. It fails for an A2A
task that is already finished, canceled included, and for one another task
serves.

### `list_a2a_agents`

Lists the agents the task can create new tasks of with `send_a2a_message`,
each with its ID and name: the agents on its agent's list of
[agents it can call](/concepts/agents/#calling-other-agents). An empty list
means the task can create no new tasks, though it can still send work to a task
by its context ID.

### `send_a2a_message`

Hands work to another task of the organisation, as an A2A message. The called
agent works on it in its own task, and the calling task doesn't wait: it
carries on or finishes, and is woken when the agent asks a question, finishes,
fails or rejects the work, or when the work ends without a word from it. See
[Calling other agents](/concepts/agents/#calling-other-agents).

| Parameter | |
| --- | --- |
| `message` | Required. The work, with everything the agent needs to know; an answer to its question; or a follow-up. |
| `agent_id` | An agent from `list_a2a_agents`, to start new work in a new task of it. |
| `context_id` | The context ID of an existing task, to send it new work. |
| `a2a_task_id` | An open A2A task the task started, to answer its question or add to it. |

Pass `message` and exactly one of the other three:

- **`agent_id`** starts new work in a new task of the agent. The reply gives
  the A2A task's `a2a_task_id` and the new task's `context_id`.
- **`context_id`** starts new work on the task with that context ID, which
  still has its session: one that did earlier work, from an earlier reply, or
  one whose context ID the task was given, such as in a message. It can be any
  unarchived task of the organisation but the task itself, of any agent; the
  agents' lists don't matter here.
- **`a2a_task_id`** continues open work the task started, and sets it working
  again. The agents' lists don't matter here either.

A task's coding agent finds its own context ID in its prompt, and can put it in
a message to a task that should send it work.

The message shows on the task's own timeline, addressed to the agent's task. It
fails for an agent the task's agent doesn't list, for a `context_id` that is no
task's, the task's own or an archived task's, and for an A2A task the task
didn't start or that is already finished.

### `cancel_a2a_task`

Cancels an open A2A task the task started, given its `a2a_task_id`, when its
result is no longer needed. The agent's task gets a cancel event, as with an
A2A client's [`CancelTask`](/integrations/a2a/#canceltask), and the calling task
isn't told about the A2A task again. It fails for an A2A task the task didn't
start or that is already finished.

## Writing messages that use them

The agent already uses these tools as above without being asked. Mention them
when you want something specific:

- **To get a summary where you'll see it**: "When you're done, reply with a
  summary of the changes and anything you couldn't do."
- **To keep a task listening**: "Open a draft pull request and link it with
  the `owned-pr` kind." The task finishes, and a review comment on the pull
  request wakes it if the kind lists that event.
- **To let go of a resource**: "Once the pull request is merged, disable its
  link." Other agents that yield to its claim can then pick the resource up.
- **To name it predictably**: "Name this task `deps: bump <package>`."
- **To hand work to another agent**: "Send the diff to the `reviewer` agent
  with `send_a2a_message`, and address its review when it replies." Naming the
  tool helps: without it, an agent may do the work itself. The agent must be on
  the task's agent's list of
  [agents it can call](/concepts/agents/#calling-other-agents).

The agent's other tools, such as for GitHub or Jira, come from the MCP servers
and credentials in its workspace. Ask your operator what a workspace provides,
or see [`workspaces.yaml`](/operators/workspaces-yaml/).
