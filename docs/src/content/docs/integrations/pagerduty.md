---
title: PagerDuty
description: Connect PagerDuty to gritz with a v3 webhook subscription and its signing secret, route incident events to tasks, and give agents PagerDuty API access to act on incidents.
sidebar:
  order: 3
---

The PagerDuty integration turns the lifecycle of PagerDuty incidents into
[events](/concepts/events-and-links/): an incident is triggered, acknowledged,
escalated, reassigned, annotated, resolved or reopened.
[Agents](/concepts/agents/) then decide what each event does: create a task to
investigate a new incident, tell the task already working on it, or nothing.

PagerDuty sends events to gritz through
[v3 webhook subscriptions](https://docs.pagerduty.com/developer/webhooks-overview)
pointed at your organisation's PagerDuty webhook URL. Nothing needs configuring
on the gritz server, and there are no PagerDuty accounts to link.

## Connect PagerDuty

### 1. Copy the webhook URL

On **Settings → Organisation**, the **PagerDuty** section shows the
organisation's webhook URL:

```
https://gritz.dev/webhook/pagerduty?org=<org-id>
```

### 2. Create the subscription in PagerDuty

In PagerDuty, open **Integrations → Generic Webhooks (v3)**, or the
**Integrations** tab of a service, and create a webhook subscription:

- **Webhook URL**: the URL from that section, including `?org=`.
- **Scope**: the account, a service or a team, depending on which incidents
  should reach gritz.
- **Event subscription**: any of `incident.triggered`,
  `incident.acknowledged`, `incident.unacknowledged`, `incident.escalated`,
  `incident.reassigned`, `incident.priority_updated`, `incident.resolved`,
  `incident.reopened` and `incident.annotated`. gritz accepts and ignores
  every other event type, so subscribing to more does no harm.

When you save the subscription, PagerDuty shows its signing secret once. Copy
it.

### 3. Add the secret to gritz

Back in the **PagerDuty** section, click **Add webhook**, give it a label, such
as the service the subscription covers, and paste the secret. gritz lists the
label and when it was added, and never shows the secret again.

PagerDuty signs each delivery with the subscription's secret, and gritz checks
the signature before it reads the event: a delivery that isn't signed with one
of the organisation's secrets is refused with `403`, and so is every delivery
while the organisation has none. **Remove** deletes a secret, and deliveries
signed only with it are refused from then on.

An organisation can have up to 20 webhooks, so you can create one subscription
per service or team, each with its own secret. The URL names one gritz
organisation: to send the same PagerDuty account's incidents to two
organisations, create a subscription for each.

## Which events reach your organisation

Every event sent to your organisation's webhook belongs to your organisation,
and to no other. PagerDuty events have no gritz member as their author: many
come from a monitoring integration or an escalation policy rather than a
person. So every PagerDuty event type is
[public](/concepts/agents/#members-and-public): a trigger or a link kind's event
type that selects one must have **Public** on, and the agent form keeps it on.
Only someone who can create subscriptions in your PagerDuty account and add
their secret to your organisation can send these events.

To act only on what one person does, such as their acknowledgement, use a
condition on the `user` attribute.

## Events

| PagerDuty event | Event type |
| --- | --- |
| `incident.triggered` | PagerDuty: Incident Triggered |
| `incident.acknowledged` | PagerDuty: Incident Acknowledged |
| `incident.unacknowledged` | PagerDuty: Incident Unacknowledged |
| `incident.escalated` | PagerDuty: Incident Escalated |
| `incident.reassigned` | PagerDuty: Incident Reassigned |
| `incident.priority_updated` | PagerDuty: Incident Priority Changed |
| `incident.resolved` | PagerDuty: Incident Resolved |
| `incident.reopened` | PagerDuty: Incident Reopened |
| `incident.annotated` | PagerDuty: Incident Note |

Every event's URL is its incident's, such as
`https://your-subdomain.pagerduty.com/incidents/Q2X5ZR0JHSP1KR`, or
`https://your-subdomain.eu.pagerduty.com/incidents/…` for an EU account. A task
with a [subscribed link](/concepts/events-and-links/#subscriptions) to an
incident gets its events whichever form of the incident's URL the link was
created with, such as its `/timeline` page.

The incident events carry the incident's title, service, teams, escalation
policy, urgency, priority and assignees as attributes. PagerDuty identifies
services, teams, escalation policies and people by ID, such as `PF9KMXH`, and so
do these attributes, so renaming a service doesn't stop a trigger from matching
it. An ID is the last segment of the object's URL in PagerDuty. A note carries
only its text, its incident's URL and its author. See
[Event types](/reference/event-types/#pagerduty) for every attribute.

Each event on a task's timeline has a description, such as
`Ada Lovelace acknowledged #1234: Checkout latency above SLO`, or
`#1234 triggered: Checkout latency above SLO` when no person caused it. The
agent also sees the incident's number, title, status, service and assignee
names, urgency, priority and incident key. gritz doesn't post anything back to
PagerDuty.

PagerDuty retries a delivery that doesn't get an answer in time, so a task can
occasionally see the same event twice. Yielding to the claim of the task's own
link kind, as in the example below, keeps a repeated Incident Triggered from
creating a second task.

## Example

Start a task for every high-urgency incident on one service, and keep it up to
date as the incident progresses:

- **Link kind**: link type PagerDuty: Incident, kind `incident`, claim `owner`,
  with these event types, all **Public**:
  - PagerDuty: Incident Acknowledged, without **Wake**;
  - PagerDuty: Incident Escalated, PagerDuty: Incident Note,
    PagerDuty: Incident Resolved and PagerDuty: Incident Reopened, with
    **Wake**.
- **Trigger**: event type PagerDuty: Incident Triggered, **Public** on,
  conditions `service equals PF9KMXH` and `urgency equals high`, link
  `incident`, yield to `owner`.
- **Prompt**: "Investigate the incident: gather context, look at recent
  deploys, and post what you find as a note on the incident."

## Acting on PagerDuty

To read an incident's alerts, add notes, acknowledge or resolve it, the agent
needs its own PagerDuty API token in the sandbox. Give it one under the
workspace's [`secrets:`](/operators/secrets/), or a
[feature's](/operators/workspaces-yaml/#features) so only the agents that pick
the feature get it:

```yaml
workspaces:
  app:
    features:
      pagerduty:
        description: PagerDuty REST API access
        secrets:
          PAGERDUTY_USER_API_KEY: ${env:PAGERDUTY_USER_API_KEY}
```

The agent then calls the
[PagerDuty REST API](https://developer.pagerduty.com/api-reference/) with the
header `Authorization: Token token=${PAGERDUTY_USER_API_KEY}`. The alerts behind
an incident, with the details the monitoring tool attached, aren't in the
event; the agent reads them with `GET /incidents/{id}/alerts`.

Use a user API token of a PagerDuty user created for gritz. Its notes and
acknowledgements then show under a name your responders recognise. An
account-level API key works too, but PagerDuty requires a `From` header with a
real user's email address on every request that changes an incident.

PagerDuty's hosted MCP server signs in through the browser, which a sandbox
can't do. The local [`pagerduty-mcp`](https://github.com/PagerDuty/pagerduty-mcp-server)
server takes the same user API token, so it can run from the feature's
`mcp_servers:`; PagerDuty no longer develops it in favour of the hosted one:

```yaml
workspaces:
  app:
    features:
      pagerduty:
        description: PagerDuty MCP server
        secrets:
          PAGERDUTY_USER_API_KEY: ${env:PAGERDUTY_USER_API_KEY}
        mcp_servers:
          pagerduty:
            type: stdio
            command: uvx
            args: [pagerduty-mcp, --enable-write-tools]
            env:
              PAGERDUTY_USER_API_KEY: ${env:PAGERDUTY_USER_API_KEY}
```
