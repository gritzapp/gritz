---
title: Upgrading from v5 to v6
description: How to upgrade a gritz deployment from v5.10.0 to v6, exporting the agent definitions, upgrading the server and runners, and restoring the definitions, with every breaking change, how to tell whether it affects you, and what to do about it.
sidebar:
  order: 9
---

This page takes a deployment from v5.10.0, the last v5 release, to v6. It is
written for whoever carries out the upgrade, a person or an agent: follow
[the procedure](#the-procedure), and use the sections after it to work out
which of your agent definitions, prompts, workspaces, scripts and clients need
changing.

The server, runners and CLI must all move to v6 together. Nothing from v5
keeps talking to a v6 server: see [Server, runner and CLI versions](#server-runner-and-cli-versions).

## What breaks, at a glance

| Area | Change | Affects you if |
| --- | --- | --- |
| [Schedules](#schedules) | A schedule no longer creates tasks or has a prompt. It emits a `schedule.fired` event, and a trigger of its agent creates the task. | An agent has schedules, above all several with different prompts. |
| [Agent tools](#agent-tools) | `get_my_task` is removed, and `report` is replaced by `reply`. | A prompt or a `dummy` agent names either tool. |
| [Instructions and reports](#instructions-and-reports-are-messages) | Both are now messages, everywhere: the agent's prompt, the API, the MCP tools, the CLI. An instruction's URL is gone. | You create or update tasks from scripts, or read task timelines. |
| [Existing tasks](#existing-tasks-and-their-sandboxes) | A sandbox created by v5 fails every run until it is reset. | Any unarchived task has a sandbox. |
| [Task tokens](#task-tokens) | A run's token expires after 8 hours. | Runs last longer than that, or something in a sandbox keeps the token. |
| [`workspaces.yaml`](#workspacesyaml) | A `type: gritzrpc` agent gets protocol version 2 unless the workspace says otherwise. | A workspace has a `gritzrpc` agent. |
| [Events](#events-and-webhooks) | GitHub and Jira events reach only the organisations the delivery belongs to. Webhooks answer `202`, and custom events no longer return `routed`. | Members' events reached an organisation that hasn't linked the installation, or a sender reads the custom event response. |
| [MCP tools](#mcp-tools) | `create_task` and `update_task` take `message`; schedules have no `prompt`. | An MCP client or its prompts use the old parameters. |
| [CLI](#cli) | `--instruction` and `--add-instruction` are now `--message`. | Scripts call `gritz task create` or `gritz task update`. |
| [API](#api) | Renamed and removed fields and one removed procedure. JSON requests with the old field names are accepted and the fields ignored. | You call the API directly. |
| [Server](#server) | The database user must be able to create a schema, and the server needs session-level database connections. | Your database user is restricted, or a transaction-mode pooler sits in front of Postgres. |

## The procedure

The upgrade keeps your agents, tasks and events: the server converts the
database when it starts. Two things are lost in that conversion and can only be
put back from an export made before it:

- **Schedule prompts.** Each agent that has schedules gets one new trigger,
  which carries the prompt of the agent's first schedule. The prompts of its
  other schedules are dropped.
- **Instruction URLs.** The URL an instruction could carry is dropped from
  every task's timeline. Nothing restores it; the export is only a record.

There is no downgrade. Back up the database before you start.

### 1. Before the upgrade

Do these on v5, with the v5 CLI:

1. **Export every agent**, in every organisation. With an MCP client, call
   `list_agents` and save the result as it is; over the API, call `ListAgents`.
   Either returns each agent whole: its prompt, triggers, link kinds and
   schedules, with every schedule's `prompt`. An API key and an MCP connection
   act in one organisation, so repeat it for each (`switch_org` with
   `gritz mcp`). Keep the files: step 3 reads them.
2. **Set `protocol: 1`** on every `type: gritzrpc` workspace whose program was
   written for v5, in `workspaces.yaml`. The v5 runner ignores the field, so it
   is safe to add now. See [`workspaces.yaml`](#workspacesyaml).
3. **Let running tasks finish, or cancel them.** A run in flight during the
   upgrade loses its connection to the server and fails.
4. **Save what tasks have in their sandboxes.** Every unarchived task's sandbox
   has to be reset after the upgrade, which deletes its files and the agent's
   session. Have tasks push their branches, and archive the tasks you no longer
   need. See [Existing tasks](#existing-tasks-and-their-sandboxes).
5. **Back up the database.**

### 2. Upgrade

1. Check the [server](#server) requirements, then upgrade the server. It
   converts the database when it starts.
2. Upgrade every runner. A runner that installed driver binaries with
   `gritz download` downloads them again; for the Lambda MicroVMs backend,
   rebuild the image with the v6 `gritz` binary. See
   [Upgrades](/operators/deployment/#upgrades).
3. Upgrade the `gritz` CLI wherever it runs: your machine, CI, and any
   `gritz mcp` or `gritz notify` still running the old binary.

### 3. After the upgrade

The agents are already in the database, converted. Don't write the export back
as it is: [restoring a v5 definition unchanged](#dont-restore-a-v5-definition-unchanged)
either fails or silently removes the triggers the upgrade added. Instead, for
each agent, read the upgraded agent with `get_agent`, change it, and save it
with [`put_agent`](/integrations/mcp/#agents):

1. **Schedules.** If the export shows schedules with different prompts, or
   some with a prompt and some without, give each its own trigger. See
   [Schedules](#schedules).
2. **Prompts.** Search the agent's prompt, its triggers' prompts and its link
   kinds' descriptions for `get_my_task`, `report` and the other names in
   [Prompts](#prompts), and rewrite what you find. Do the same for the `prompt`
   of each workspace's `agent:` in `workspaces.yaml`.
3. **Check a schedule.** Call `fire_schedule` with one schedule's ID, or use
   **Fire now** in the agent form: it returns the task the schedule's trigger
   created. No task means no trigger matched.
4. **Reset the sandbox** of each unarchived task you kept, with **Reset
   sandbox** or the `reset_sandbox` MCP tool.

Then update what lives outside gritz: scripts that use the [CLI](#cli),
[MCP](#mcp-tools) clients, [API](#api) clients, and custom event senders.

## Schedules

In v5 a schedule created a task itself, named after the schedule, with the
agent's prompt and then the schedule's own. In v6 a
[schedule](/concepts/schedules/) only emits a `schedule.fired` event, and a
[trigger](/concepts/agents/#triggers) of the same agent on that event creates
the task.

| | v5 | v6 |
| --- | --- | --- |
| What creates the task | The schedule. | A trigger of the agent with source `gritz` and type `schedule.fired`. Without one, the schedule fires and creates nothing. |
| The schedule's prompt | The schedule's `prompt`. | The trigger's `prompt`. A schedule has no `prompt`. |
| The schedule's name | The name of every task it creates. | The event's `name` attribute, which a trigger's condition can match. |
| The task's name | The schedule's name. | Empty. gritz tells the coding agent to name an unnamed task with `update_my_task`. |
| The task's first events | The prompts. | The `schedule.fired` event, then the prompts. |

**What the upgrade does.** Every agent with at least one schedule gets one
trigger on `schedule.fired`, with no conditions, placed first. Its prompt is
the prompt of the agent's first schedule, or none if that schedule had none.
The schedules keep their IDs, names, cron expressions, timezones, enabled
state and next runs.

**Whether you're affected.** In the export, look at each agent's `schedules`:

- One schedule, or several with the same `prompt`: nothing to do. The trigger
  the upgrade added gives every run the same prompt as before.
- Several schedules whose `prompt` differs, including some with one and some
  without: after the upgrade they all get the first schedule's prompt. Fix it
  as below.

**What to do.** Replace the trigger the upgrade added with one per schedule,
each with a condition on `name` and that schedule's prompt from the export:

```json
{
  "triggers": [
    {
      "source": "gritz",
      "type": "schedule.fired",
      "conditions": [{"attr": "name", "op": "equals", "value": "bump deps"}],
      "prompt": "Bump the dependencies."
    },
    {
      "source": "gritz",
      "type": "schedule.fired",
      "conditions": [{"attr": "name", "op": "equals", "value": "weekly report"}],
      "prompt": "Write the weekly report."
    },
    {"source": "gritz", "type": "schedule.fired"}
  ]
}
```

- The agent's first matching trigger wins, so put the triggers with conditions
  before one without.
- A schedule that no trigger matches creates no task. Keep a last trigger
  without conditions, as above, for the schedules that had no prompt: their
  tasks start with the agent's prompt alone, as in v5.
- Schedules told apart by `name` need distinct, non-empty names. Renaming a
  schedule is safe: the name no longer names tasks. Keep each schedule's `id`
  when you save, or the schedule is deleted and added again and loses its last
  run.
- Leave the agent's other triggers as they are. A trigger on `schedule.fired`
  only ever matches the schedules of its own agent.

If something depended on a scheduled task being named after its schedule, such
as a script that finds tasks by name, say so in the trigger's prompt: "Name
this task `nightly bump` with `update_my_task`."

### Don't restore a v5 definition unchanged

Saving an agent replaces it whole, triggers included. A v5 export has
`prompt` on its schedules and no trigger on `schedule.fired`, so:

- **`put_agent` rejects it** with `invalid agent: … unknown field "prompt"`.
- **The API accepts it as JSON and ignores the schedules' `prompt`.** The save
  removes the trigger the upgrade added, and the agent's schedules then fire
  without creating tasks.

Start from the upgraded agent, as `get_agent` returns it, and take only the
schedule prompts from the export.

## Agent tools

The tools gritz gives the coding agent in every task changed. The
[agent tools](/using/agent-tools/) page has the full v6 list.

| v5 | v6 |
| --- | --- |
| `get_my_task` | Removed, with no replacement. The agent gets its whole task at the start of its first run and what is new at the start of each later run, and cannot fetch it again during a run. |
| `report`, with `message` | `reply`, with `text`. It posts to the task's timeline, as `report` did. |
| `create_link` | Unchanged, and its result now ends with the link's ID. |
| `update_my_task`, `get_github_token` | Unchanged. |

A call to a removed tool fails with `unknown tool "report"`. For a coding agent
that is an error it reads and may recover from. For a workspace with a
`type: dummy` agent, whose `tool_calls` are fixed, it fails the run: rename
`report` to `reply` with a `text` argument, and delete calls to `get_my_task`.

### Prompts

gritz's own instructions to the agent now name the new tools, but your prompts
are not rewritten. A prompt that names a removed tool sends the agent looking
for something that isn't there. Search these for the names below:

- each agent's `prompt`;
- each trigger's `prompt`;
- each link kind's `description`;
- the `prompt` of each workspace's `agent:` in `workspaces.yaml`;
- prompts and skills of MCP clients that drive gritz, and the messages your
  scripts send to tasks.

| Search for | Replace with |
| --- | --- |
| `get_my_task` | Nothing: remove the sentence. If the prompt used it to re-read the task's links, they are in the first run's prompt, each with its ID. |
| `report`, `gritz:report` | `reply`, `gritz:reply`. |
| "instruction", "instructions" | "message", "messages". The agent sees each one under a `### Message from <author>` heading, not `### Instruction`. |
| "the instruction's URL", "Source:" | Nothing: a message has no URL. Put the URL in the message's text. |
| "the schedule's prompt", "named after the schedule" | See [Schedules](#schedules). |

## Instructions and reports are messages

v5 had two kinds of text on a task: instructions, written to the agent, and
reports, written by it. v6 has one, the message. A message from a user, a
trigger or a schedule's trigger goes to the agent; a message from the task
itself is the agent's reply.

- The upgrade converts every stored instruction and report. A converted
  instruction has no author. A report becomes a reply from the task.
- An instruction could carry a `url`. A message can't, and the upgrade drops
  the URLs of stored instructions.
- New messages record who wrote them: a user by name, or the trigger.
- In the agent's prompt, a message is headed `### Message from <author>`, or
  `### Message` when it has no author, where v5 wrote `### Instruction`.
  The `Source: <url>` line is gone. Each link is now shown with its ID.

The rename runs through the [MCP tools](#mcp-tools), the [CLI](#cli) and the
[API](#api), below.

## Existing tasks and their sandboxes

A sandbox keeps the gritz driver it was created with, and a v5 driver cannot
work with a v6 runner or server.

- **Runs in flight during the upgrade fail.** Their tools can no longer reach
  the server.
- **Every sandbox created by v5 fails its next run**, with "this sandbox's
  driver is too old for this runner (requires driver/1): reset the task's
  sandbox" on the task's timeline. The task still receives messages and
  events, and each one that wakes it fails the same way.
- **[Resetting the sandbox](/concepts/tasks/#resetting-the-sandbox) fixes it.**
  The next run gets a new sandbox with the v6 driver, runs the workspace's
  setup commands again, and starts a new agent session with the whole task.
  The task keeps its messages, events and links.

A reset deletes the files in the sandbox and the agent's session, so anything
a task hasn't pushed or posted is lost: step 1 of the procedure is the time to
save it. A task that is archived needs nothing. A task that has never run has
no sandbox and needs nothing either.

If a new sandbox also fails with that error, the runner is still handing out
v5 driver binaries: run `gritz download` again, or rebuild the MicroVM image.

## Task tokens

In v5 the token a run used to call gritz never expired while the task was
unarchived. In v6 it expires 8 hours after the run starts. Each run gets a new
one.

- **Affected:** a run that lasts longer than 8 hours. After that its gritz
  tools fail, including `reply`, `create_link` and `get_github_token`. So
  does anything in a sandbox that saved a token and uses it after the run
  that got it.
- **What to do:** split work that runs longer than 8 hours across runs, such
  as by ending the run and letting an event or a schedule wake the task.

A task's token can also no longer add messages to its own task: only `reply`
writes from the task.

## `workspaces.yaml`

One change, and only for workspaces whose agent is
[`type: gritzrpc`](/operators/workspaces-yaml/#gritzrpc-agent).

v6 has two versions of the [gritzrpc](/reference/gritzrpc/) protocol and sends
version 2 unless the workspace sets `gritzrpc.protocol`. Version 1 is what v5
sent. A program written for v5 that receives version 2 reads a `run/start` it
doesn't understand.

```yaml
agent:
  type: gritzrpc
  gritzrpc:
    command: /usr/local/bin/my-agent
    protocol: 1
```

Set `protocol: 1` before the upgrade, then move the program to version 2 when
you choose to. Version 2 differs from version 1 in these ways:

| | Version 1 | Version 2 |
| --- | --- | --- |
| `protocolVersion` | `1` | `2` |
| IDs | JSON strings | JSON numbers |
| `task` | Every field of the API's task. | `id`, `name`, `url` and `variables` only. |
| An event's kind | The one key it carries: `instruction` or `external`. | A `type` field, `message` or `external`, and the key of that name. |
| Text written to the task | `instruction`, with `text`. | `message`, with `text`, `from` and `details`. |
| `links` entries | Every field of the API's link. | `id`, `kind`, `url`, `title` and `relevance`. |
| `log` notifications | Written to the task's log. | Ignored, with a warning in the task's log. Write to stderr. |

Even with `protocol: 1`, three things differ from v5:

- An `instruction` never has a `url`.
- A program that called `get_my_task` or `report` through the `gritz` MCP
  server has to stop calling the first and call `reply` for the second. On a
  resumed run `links` is absent, and nothing fetches them again: keep them
  from the first run.
- A task created by a schedule starts with an `external` event of source
  `gritz` and type `schedule.fired`, and has an empty `name`.

Every other field of `workspaces.yaml` means what it did in v5. Review the
`prompt` of each `agent:` and the `tool_calls` of `dummy` agents as described
under [Agent tools](#agent-tools).

## Events and webhooks

### Which organisations an event reaches

In v5, an event caused by someone with a linked GitHub or Atlassian account was
routed in every organisation that person was a member of, on top of the
organisations the delivery belonged to. In v6 an event is routed only in:

- **GitHub:** the organisations that linked the GitHub App installation the
  event came through.
- **Jira:** the organisation whose webhook URL received it.

Linking an account still decides whether the person counts as a member there,
and so whether member-only triggers and link kinds act on the event.

- **Affected:** an organisation whose agents reacted to its members' GitHub
  activity in repositories whose installation it never linked, or to Jira
  events sent to another organisation's webhook. After the upgrade those
  events never arrive: no task is created or woken, and nothing shows on the
  **Events** page.
- **What to do:** link the installation in that organisation, on **Settings →
  Organisation**; several organisations can link the same one. For Jira, add
  that organisation's own webhook.

PagerDuty and custom events already reached only the organisation they were
sent to.

### Webhook responses

The server now queues each delivery and routes it right after, so every
webhook answers before routing happens.

| Endpoint | v5 | v6 |
| --- | --- | --- |
| [Custom events](/integrations/custom-events/) | `200` with `{"routed": n}` | `202` with an empty body |
| GitHub, Jira, PagerDuty | `200` | `202` |

- **Affected:** a custom event sender that checks for status `200`, parses the
  response as JSON, or reads `routed` to learn whether a task picked the event
  up.
- **What to do:** treat any `2xx` as accepted and don't read the body. To see
  which tasks an event reached, open the **Events** page or call `list_events`.

The envelope a sender posts is unchanged, and so are the built-in event types
and their attributes.

## MCP tools

For clients that drive gritz over [MCP](/integrations/mcp/), at `/mcp` or with
`gritz mcp`. A call with a parameter the tool no longer has fails; nothing is
silently ignored here.

| Tool | v5 | v6 |
| --- | --- | --- |
| `create_task` | `instruction` | `message` |
| `update_task` | `instruction`, `url` | `message`. There is no `url`. |
| `get_task` | `event_types` takes `instruction` and `report`. Timeline entries are `instruction` and `report`. | `event_types` takes `message` for both. Timeline entries are `message`, with an `actor` whose `kind` is `task` for the agent's replies. |
| `put_agent`, `get_agent`, `list_agents` | Schedules have `prompt`. | Schedules have no `prompt`; `put_agent` rejects one. See [Schedules](#schedules). |

`fire_schedule` is new and is the quickest check that a schedule still creates
a task.

- **Affected:** prompts, skills and scripts that call these tools with the old
  parameter names, and anything that reads a task's timeline for `instruction`
  or `report` entries.
- **What to do:** rename the parameters. An MCP client lists the tools when it
  connects, so an interactive agent picks up the new names by itself once it
  reconnects; text you wrote that names the old ones needs editing.

## CLI

| Command | v5 | v6 |
| --- | --- | --- |
| `gritz task create` | `--instruction`, `-i` | `--message`, `-m` |
| `gritz task update` | `--add-instruction`, `-i` | `--message`, `-m` |

The old flags are gone: a command that uses one exits with an error. Every
other command and flag is unchanged, and `.gritz.yml` files work as they are.
`gritz task wait` is new: see the [CLI reference](/reference/cli/).

The v5 `gritz` binary itself stops working against a v6 server: see below.

## Server, runner and CLI versions

A v6 server turns away every v5 gritz binary:

```
this gritz client is too old for the server (v6.0.0, requires a client that sends Gritz-Compat): upgrade gritz
```

| v5 component | What happens against a v6 server |
| --- | --- |
| `gritz runner` | Logs the error and keeps retrying. It starts no tasks until it is upgraded. |
| `gritz task`, `gritz logs`, `gritz shell`, `gritz login` | The command fails with the error. |
| `gritz mcp` | Every tool returns the error. Restart it after updating the binary. |
| `gritz notify` | Logs the error and keeps retrying. Restart it after updating the binary. |
| The driver and tools inside a v5 sandbox | See [Existing tasks](#existing-tasks-and-their-sandboxes). |

MCP clients connected over HTTP to `/mcp` and browsers are not gritz binaries
and keep working.

## API

For clients that call the [API](/reference/api/) directly. Regenerate clients
from the v6 definition.

**Renamed fields are not rejected in JSON.** A JSON request that still uses a
v5 field name succeeds, and the field is ignored. `CreateTask` with
`instructions` creates and starts a task with no message. `UpdateAgent` with a
schedule's `prompt` saves the agent without it. Check every JSON request you
build by hand against the table.

| v5 | v6 |
| --- | --- |
| `CreateTaskRequest.instructions` | `messages`. Each has `text` only: `url` is removed. |
| `UpdateTaskRequest.add_instructions` | `add_messages`, likewise. |
| `Event.instruction`, `Event.report` | `Event.message`, with `text` and `actor`. The actor's `kind` is `task` for the agent's replies, `user` or `router` for messages to it, and empty for instructions converted by the upgrade. |
| `ListEventsByTaskRequest.types` values `instruction`, `report` | `message` for both. The old values match nothing and return no events. |
| `UploadLogs` | Removed. A task's own token calls `Reply`, with `text`. |
| `AgentSchedule.prompt` | Removed. Use the `prompt` of a trigger on `schedule.fired`. |
| `AgentSchedule.name`: the name of the tasks it creates | The `name` attribute of its events. |
| `AgentSchedule.last_task_id` | Unset when a run created no task. |
| `TestEventAgent.created_event_id` | Removed. |
| Lifecycle events: `fields` contains `instructions` | `messages`. Stored events are converted. |
| Lifecycle events: actor `kind` `schedule` on a scheduled task's creation | `router`, as for any task a trigger creates. |
| `ArchiveTask`, `UnarchiveTask`, `CancelTask` and `RestartTask` on a task whose status doesn't allow it: `internal` | `failed_precondition` |

Three more changes apply to every client:

- **Go clients built on connect-go must set a `User-Agent`.** The server takes
  a request with connect-go's default `User-Agent` and no `Gritz-Compat`
  header for a v5 gritz binary and rejects it with `failed_precondition`. Any
  other `User-Agent` is accepted.
- **`UpdateTask` with `add_messages` from a task's own token** is rejected with
  `permission_denied`.
- **Task tokens expire.** See [Task tokens](#task-tokens).

## Server

The `gritz server` flags and environment variables of v5 all still exist with
the same meaning and defaults. Two were added, both optional:
[`--auth-session-max-age`](/operators/server/#authentication) and
[`--jobs-workers`](/operators/server/#background-jobs). What changed is what
the server needs from its database:

- **The database user must be allowed to create a schema.** On its first start
  v6 creates a schema named `river` in the same database for its job queue,
  next to its own tables. A user that can't fails the start: grant it
  `CREATE` on the database.
- **The server needs session-level connections to Postgres.** It holds
  connections open to listen for notifications and takes a lock for the length
  of its migrations. Connect it to Postgres directly, or through a pooler in
  session mode. A pooler in transaction mode breaks both.
- **Back up before starting v6.** The conversion of schedules, instructions
  and reports happens on the first start and is not undone by starting v5
  again.

Web UI sessions are now stored in the database and last 30 days by default.
Everyone signs in once after the upgrade, as after any v5 restart.

Runners need nothing new in their configuration: the `gritz runner` flags and
the runner's state are unchanged. Upgrade them with the server, as in
[Upgrades](/operators/deployment/#upgrades).

## After the upgrade: a checklist

- [ ] Every runner is on v6 and shows its workspaces under **Workspaces**.
- [ ] Each agent with schedules has a trigger on `schedule.fired` for every
      schedule that should create tasks, and **Fire now** on one returns a
      task.
- [ ] No agent prompt, trigger prompt, link kind description or workspace
      prompt names `get_my_task` or `report`.
- [ ] Each `gritzrpc` workspace sets `protocol: 1`, or its program speaks
      version 2.
- [ ] Every unarchived task you kept has had its sandbox reset.
- [ ] Scripts use `--message`, MCP clients use `message`, and API clients use
      `messages` and `add_messages`.
- [ ] Custom event senders accept `202` with an empty body.
- [ ] Each organisation that should receive GitHub events has linked the
      installation.
