---
title: Organisations, members and API keys
description: How organisations own tasks, runners and agents, what members and the owner can do, and what CLI logins, API keys and task tokens can access.
sidebar:
  label: Orgs, members and keys
  order: 8
---

## Organisations

An organisation owns everything in gritz: its tasks, the runners connected to it
and their workspaces, agents, custom event types, schedules and API keys.
Nothing is shared between organisations, and an event is routed by each
organisation's own [agents](/concepts/agents/).

The first time you sign in, gritz creates a personal organisation for you, your
default. You can create more under **Settings → Account → My Organisations**,
and switch between those you belong to with the selector at the top of the
[Web UI](/using/web-ui/). The current organisation is in each page's `?org=`
parameter.

A person can belong to at most 20 organisations, counting those they created
and those they were added to; deleted organisations don't count. The server's
operator can change the limit with
[`--max-orgs-per-user`](/operators/server/#limits).

## Members

Every member of an organisation can do everything in it: create, run and
archive any of its tasks, edit its agents and schedules, and create and
delete its API keys. The one exception is managing the organisation itself,
which only its owner can do. The owner is whoever created it.

| | Members | Owner |
| --- | --- | --- |
| Tasks, agents, schedules, custom event types | ✓ | ✓ |
| API keys, workspaces, integration settings | ✓ | ✓ |
| Add and remove members | | ✓ |
| Delete the organisation | | ✓ |

The owner adds members on the **Members** page, by the email address they sign
in with. A person has to have signed in to gritz once before they can be added,
and can't be added once they belong to the maximum number of organisations.
The owner can't be removed.

Membership also decides whose GitHub and Jira activity counts as the
organisation's: a trigger or a link kind's event type that isn't public acts on events from members who have
linked their [GitHub](/integrations/github/#link-your-github-account) or
[Atlassian](/integrations/jira/#link-your-atlassian-account) account under
**Settings → Account**. See
[Members and public](/concepts/agents/#members-and-public).

### Deleting an organisation

The owner can delete an organisation from **My Organisations**, except their
default one. Archive all of its tasks first, so their runners destroy the
sandboxes: gritz refuses to delete an organisation with unarchived tasks.
Deleting it disables its schedules and stops its API keys from working.

## API keys

An API key lets a program act for the organisation: a [runner](/concepts/runners/),
the [CLI](/using/cli/) in CI, or a system sending
[custom events](/integrations/custom-events/). Create one on the **Keys** page.
The key, starting with `xat_`, is shown once, when it is created; store it then.

People using the CLI on their own machine don't need a key:
[`gritz login`](/using/cli/#configuration) logs them in with the browser, and
the CLI then acts as them, like the Web UI. That login stops working when they
leave the organisation, or after 30 days without use. Keys are for what runs
unattended, such as CI and deployed runners.

- A key belongs to the organisation it was created in, not to the member who
  created it, and keeps working if they leave.
- It can do what a member can, in that organisation only, apart from the owner's
  actions.
- Actions taken with it, such as creating a task, are recorded under the key's
  name, so give each key a name that says what uses it.
- Keys created in the Web UI don't expire. Delete a key on the **Keys** page to
  revoke it.

Send it as a bearer token, `Authorization: Bearer xat_…`. The CLI reads it from
`--key`, `GRITZ_API_KEY` or its [config file](/using/cli/#logging-in-with-an-api-key);
a program calling the [API](/reference/api/) sends it on every request.

## Task tokens

Agents don't use API keys. Each run of a task gets a token of its own that can
only update that task: rename it, add and disable links and post replies,
through the [agent tools](/using/agent-tools/). It can't see or change other
tasks, and can't send the task messages. The token expires 8 hours after the run
starts, and stops working sooner when the task is archived. Everything the
task records with it, such as renaming itself, shows on the timeline as done by
the task.

A workspace can ask for more permissions for its tasks' tokens with
[capabilities](/operators/workspaces-yaml/#capabilities): `github_token` to get
GitHub tokens through the organisation's GitHub App. The server doesn't issue
these tokens yet, so agents get GitHub access from a token in their workspace's
`secrets:` instead, such as `GH_TOKEN`. Every task's token can also report on
the [A2A tasks](/integrations/a2a/) its task serves, send A2A messages to the
[agents its agent can call](/concepts/agents/#calling-other-agents), and cancel
the A2A tasks its task sent.
