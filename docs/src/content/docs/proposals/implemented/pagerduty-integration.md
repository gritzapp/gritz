---
title: PagerDuty integration
description: PagerDuty incidents can't reach gritz agents, so a team can't have a task created when an incident triggers or tell that task when the incident is acknowledged, annotated or resolved.
---

Issue: https://github.com/gritzapp/gritz/issues/2511

## Problem

gritz turns GitHub and Jira activity into events, and an org can post its own
[custom events](/integrations/custom-events/). Agents act on those events with
[triggers and link kinds](/concepts/agents/). There is no PagerDuty support. A
team that wants a task created when an incident triggers (to gather context,
look at recent deploys, draft a fix), and wants that task to hear when the
incident is acknowledged, annotated, escalated or resolved, has nothing built in
for it.

The request from the repo owner was just "add support for PagerDuty", so most of
this proposal is about scope.

## Scope

**In scope:**

- **Inbound incident events.** A new event source, `pagerduty`, receives
  [PagerDuty v3 webhook subscriptions](https://docs.pagerduty.com/developer/webhooks-overview).
  It is shaped like the Jira integration: an org-addressed webhook URL, a
  signature check, and events registered with the event router.
- **An incident link type**, `pagerduty.incident`, so a trigger can link the
  task it creates to the incident and a link kind can deliver later events on
  that incident to it.
- **A short list of incident lifecycle event types** (below), picked for what
  an agent can act on.
- **Org settings to connect PagerDuty**, plus docs.

**Out of scope, and why:**

- **Acting on PagerDuty from inside gritz** (acknowledge, add a note, resolve).
  Tasks that need this get a PagerDuty API token through workspace `secrets:`,
  the same way the docs already tell operators to give agents GitHub access (see
  [Acting on PagerDuty](#acting-on-pagerduty)). gritz stores no PagerDuty API
  credentials in v1.
- **PagerDuty account linking.** Every PagerDuty event type is
  [public](#actors-and-public). There is no OAuth link on **Settings → Account**.
- **Server-side write-back**, the PagerDuty version of the GitHub reactions
  (`githubserver.react`). It would need a stored API key; see
  [Open Questions](#open-questions).
- **Non-incident event types**: `service.*`, `incident.workflow.*`,
  `incident.task.*`, `incident.action_invocation.*`, `incident.status_update_published`,
  `incident.custom_field_values.updated`, `incident.conference_bridge.updated`,
  `incident.role.assigned`, `incident.responder.*` and `scribe.summary.created`.
  Each is either about something other than an incident's progress, or tied to
  a paid PagerDuty feature (workflows, status updates, Scribe) that we can't
  test. Each can be added later as one more `MustRegister` and one more
  extractor case. Until then, an org that needs one can relay it as a custom
  event.
- **Polling.** No integration polls; PagerDuty's webhooks cover the incident
  lifecycle.

## Why not a custom event type?

The alternative to building anything is to point a PagerDuty webhook
subscription at `POST /webhook/custom`. That alone doesn't work, and getting it
to work costs more than it looks:

- **The body doesn't fit.** `customserver.WebhookHandler` decodes the request
  into its `Envelope` (`type`, `description`, `body`, `url`, `attrs`,
  `details`) with `DisallowUnknownFields`. A PagerDuty payload, whose top level
  is `{"event": {...}}`, fails that decode with `400`. PagerDuty
  [treats a 4xx other than 429 as permanent](https://docs.pagerduty.com/developer/webhook-behavior),
  drops the webhook without retrying, and disables the subscription for 24 hours
  after three drops in a row. So every org would need a relay of its own (a
  Lambda, an n8n flow) that translates the payload, and that relay also has to
  answer `2xx` for event types it doesn't map.
- **The org writes the schema by hand.** Custom event types are defined per org
  (`SetCustomEventTypes`): type names, attr keys and labels. Each org that wants
  PagerDuty writes the same nine types and the same mapping in its relay. A
  built-in source registers them once, with help text and a closed value set
  for `urgency` in the trigger editor.
- **The URL isn't canonicalized.** The custom link type `custom.url` has an
  identity `Canonical`, so a link only receives an event whose URL is
  byte-for-byte the same. An agent that links
  `https://acme.pagerduty.com/incidents/PGR0VU2/timeline`, or the relay that
  sends a trailing slash, silently gets nothing. `pagerduty.incident`
  canonicalizes every incident URL form to one.
- **Authentication works, but differently.** A v3 subscription can send custom
  headers, so `Authorization: Bearer <API key>` would pass
  `RequireBearerAuth`. That ties the subscription to a gritz API key rather than
  to PagerDuty's own signature, so rotating either means editing the other.

What the custom route does well, and keeps doing, is cover what this proposal
leaves out: an org that wants `service.updated` events can still relay them as a
custom type.

A first-class source costs one server package, one small table, two RPCs, a
settings section and docs pages. Doing it in gritz rather than in every org's
relay is worth that.

## Design

### Connecting an org

PagerDuty v3 webhooks are **subscriptions**. Each has a URL, a list of event
types, a filter (`account_reference`, `service_reference` or `team_reference`),
and optional custom headers. They are created in the PagerDuty web app
(**Integrations → Generic Webhooks (v3)**, or a service's **Integrations** tab)
or with the Webhook Subscriptions API. When a subscription is created,
**PagerDuty generates its signing secret** and shows it in the confirmation
dialog. Every delivery is
signed with it: `X-PagerDuty-Signature` carries one or more comma-separated
`v1=<hex HMAC-SHA256 of the raw body>` entries, more than one while a secret
rotates. There is no timestamp. (PagerDuty's current docs only name the header; the
"Verifying Signatures" page they link to has moved. The `v1=` format comes from
third-party implementations and PagerDuty's own
[`go-pagerduty/webhookv3`](https://pkg.go.dev/github.com/PagerDuty/go-pagerduty/webhookv3)
`VerifySignature`. Layer 1 confirms it against a real delivery.)

Unlike Jira, then, gritz can't generate the secret and have the admin paste it
into PagerDuty: the secret goes the other way. One org can also have several
subscriptions, for example one per service on a plan without account-level
scope, each with its own secret. So the org keeps a **list** of secrets instead
of the single `orgs.atlassian_webhook_secret` column.

The flow:

1. On **Settings → Organisation**, the **PagerDuty** section shows the org's
   webhook URL, `<base-url>/webhook/pagerduty?org=<org-id>`, in the same form as
   Jira's (`atlassianserver.Server.WebhookURL`).
2. In PagerDuty, the admin creates a v3 subscription with that URL, the event
   types gritz handles, and whatever service or team filter they want.
3. PagerDuty shows the signing secret. The admin clicks **Add webhook** in gritz
   and pastes it with a label ("payments service"). gritz stores it, never
   displays it again, and lists the label and creation time.
4. **Remove** deletes a secret. Deliveries signed only with it are refused from
   then on.

**Attribution:** the `?org=` parameter names the org, as for Jira. A delivery
is accepted when one of its `v1=` signatures matches one of that org's
secrets, compared in constant time (`hmac.Equal`). An org can have at most 20
secrets (`AddPagerDutyWebhook` rejects a 21st), which keeps the
every-secret-times-every-signature loop trivially cheap. Every event of the
delivery gets `InputEvent.Orgs = []int64{orgID}`.

The secrets are stored in plaintext, like `atlassian_webhook_secret`: the
server needs the raw value to compute the HMAC.

**No server configuration.** PagerDuty needs no app registration or OAuth
client, so, like `customserver`, `pagerdutyserver` is always constructed and
`/webhook/pagerduty` is always mounted. An org with no secrets has every
delivery refused with `403`.

### Webhook handling

`pagerdutyserver.WebhookHandler.ServeHTTP` follows
`atlassianserver.WebhookHandler.ServeHTTP` step by step. It differs only where
PagerDuty's delivery semantics require it:

| Condition | Response | Why |
| --- | --- | --- |
| Missing or non-numeric `?org=` | `400` | As Jira. |
| Org archived, or has no secrets | `403` | As Jira (`webhook not configured`). |
| Body over 1 MiB | `413` | PagerDuty drops payloads over 256 KB itself. |
| No signature matches | `403` | As Jira. |
| Signed but unparseable JSON | `400` | Can't succeed on retry. |
| Event type or resource type gritz doesn't handle | `200 ignored` | The subscription may list more types than gritz maps. A 4xx would count toward PagerDuty disabling the subscription. |
| `Router.Route` fails | `500` | PagerDuty retries 5xx for up to 48 hours. |
| Routed | `200 processed` | |

PagerDuty times a delivery out after **5 seconds** and retries it. Routing is
synchronous today for every source; the Jira handler calls `Router.Route` inline
too. That's fine for v1. Moving routing onto an outbox is an
[open question](#open-questions).

Delivery is **at least once**: a retry after a timeout can follow a delivery
that did route. No integration deduplicates today. For `incident_triggered`,
the documented trigger pattern below (link the task with a claimed kind, yield
to that claim) already makes a duplicate a no-op. Deduplicating by
`X-Webhook-Id` is an open question.

Ordering: PagerDuty delivers a subscription's webhooks for one incident in the
order they were generated, and holds later ones back while one is being retried.
So a task sees `acknowledged` before `resolved`.

### Event types

Source `pagerduty`. Each v3 delivery carries exactly one event, so a payload
becomes at most one `InputEvent` (Jira's `toInputEvents` can return several).

| gritz type | PagerDuty `event_type` | `data.type` | Label |
| --- | --- | --- | --- |
| `incident_triggered` | `incident.triggered` | `incident` | PagerDuty: Incident Triggered |
| `incident_acknowledged` | `incident.acknowledged` | `incident` | PagerDuty: Incident Acknowledged |
| `incident_unacknowledged` | `incident.unacknowledged` | `incident` | PagerDuty: Incident Unacknowledged |
| `incident_escalated` | `incident.escalated` | `incident` | PagerDuty: Incident Escalated |
| `incident_reassigned` | `incident.reassigned` | `incident` | PagerDuty: Incident Reassigned |
| `incident_priority_updated` | `incident.priority_updated` | `incident` | PagerDuty: Incident Priority Changed |
| `incident_resolved` | `incident.resolved` | `incident` | PagerDuty: Incident Resolved |
| `incident_reopened` | `incident.reopened` | `incident` | PagerDuty: Incident Reopened |
| `incident_annotated` | `incident.annotated` | `incident_note` | PagerDuty: Incident Note |

The names follow the existing `<resource>_<verb>` style (`issue_created`,
`issue_status_changed`). The status is in the type, so there is no `status`
attr. PagerDuty's payload carries the new status but not the old one, so there
is no `from` like Jira's `issue_status_changed` either.

Every type declares `LinkTypes: []string{"pagerduty.incident"}` and
`Public: true`.

**Attributes** of the eight `incident` types, read from `event.data` (an
incident) and `event.agent`:

| Attr | Value | Source field |
| --- | --- | --- |
| `body` | The incident title | `data.title` (derived from `InputEvent.Data`) |
| `url` | The incident URL | `data.html_url` (derived from `InputEvent.URL`) |
| `service` | Service ID, e.g. `PF9KMXH` | `data.service.id` |
| `team` | Team IDs, one value each | `data.teams[].id` |
| `escalation_policy` | Escalation policy ID | `data.escalation_policy.id` |
| `urgency` | `high` or `low` (`AttrDef.Values`) | `data.urgency` |
| `priority` | Priority name, e.g. `P1`; absent when unset | `data.priority.summary` |
| `assignee` | Assigned user IDs, one value each | `data.assignees[].id` |
| `user` | ID of the user who caused the event; absent when PagerDuty has none | `event.agent.id` when `event.agent.type` is `user_reference` |

`incident_annotated` carries an `incident_note`, which references its incident
but not its service, team or urgency. Its attrs are only `body` (the note's
`content`), `url` (`data.incident.html_url`) and `user`.

IDs rather than names are used for `service`, `team`, `escalation_policy`,
`assignee` and `user`, for the same reason the Jira attrs use account IDs:
renaming a service mustn't silently stop a trigger. An ID is the last path
segment of the object's PagerDuty URL, and each attr's `Help` says so.
`priority` is the exception: priority IDs are opaque and the names (`P1`…`P5`)
are what people configure against.

**Description and details.** `Description` is a sentence like Jira's:
`"Jane Doe acknowledged #1234: Checkout latency above SLO"`, or
`"#1234 triggered: Checkout latency above SLO"` when there is no user. Display
names go into `Details`, which is persisted on the event and shown to the agent
in `get_my_task` without being matchable: `number`, `title`, `status`,
`service` (name), `urgency`, `priority`, `assignees` (names, comma-joined), and
`incident_key`. `Meta` is a `PagerDutyMeta` holding the event ID and the
`X-Webhook-Id`, for logs.

Not carried: an incident's alerts and their `custom_details` (the monitoring
payload) aren't part of the v3 incident data. A task that needs them reads them
with the REST API (`GET /incidents/{id}/alerts`). See
[Acting on PagerDuty](#acting-on-pagerduty) and the open questions.

### Link type and canonical URL

```go
LinkTypeDef{
	Name:      "pagerduty.incident",
	Source:    "pagerduty",
	Label:     "PagerDuty: Incident",
	Canonical: pagerduty.CanonicalIncident,
}
```

An incident's `html_url` is `https://<subdomain>.pagerduty.com/incidents/<ID>`,
and `https://<subdomain>.eu.pagerduty.com/incidents/<ID>` for EU accounts.
`CanonicalIncident` accepts an `https` URL whose host is
`<subdomain>.pagerduty.com` or `<subdomain>.eu.pagerduty.com` (not `api.`,
`app.` or `events.`), with path `/incidents/<ID>` followed by optional segments
(`/timeline`, `/log_entries`). `<ID>` is `[A-Z0-9]+`. It drops the query, the
fragment and the trailing segments and returns
`https://<host>/incidents/<ID>`, the same shape as `atlassian.CanonicalIssue`
returning `https://<host>/browse/<KEY>`. An API URL
(`https://api.pagerduty.com/incidents/<ID>`) is rejected: it doesn't name the
account subdomain, so it can't map to the same canonical URL.

`CreateLink` already resolves the kind's link type and calls its `Canonical`
(`internal/server/apiserver/link.go`), so an agent's `create_link` with any
incident URL form works without changes.

### Actors and public

`public` on a trigger or a link-kind event entry admits events whose actor isn't
an org member. Membership comes from the actor's linked account
(`GetUserByAtlassianAccountID` for Jira), and `ListAgentsForEvent` returns the
actor's member orgs with `is_member = TRUE` and the event's `Orgs` with
`FALSE`.

PagerDuty events route with an **empty `UserID`**, and every PagerDuty event type
is **`Public: true`**, like custom events and the two GitHub check-run types.
`validatePublic` then refuses to save an agent that selects one without
`public`, and the agent form keeps **Public** on for them. The reasons:

- **Many events have no person behind them.** `incident.triggered` usually comes
  from a monitoring integration, and PagerDuty sends `agent: null` for
  automation. An escalation is done by the escalation policy. A member-only
  trigger on `incident_triggered` would never fire.
- **The trust boundary is the subscription.** Only an org admin who holds a
  secret the org stored can get an event into the org. That is the same
  guarantee a public trigger relies on for Jira (an event sent to the org's
  webhook) and for custom events (sent with the org's API key).
- **Linking would fan out.** A linked actor routes to every org they are a
  member of (the member branch of `ListAgentsForEvent`), not only the org whose
  webhook received the event. For Jira that is deliberate. For an on-call
  engineer in several orgs, it would send one team's incident to the others.
- **The actor stays matchable.** The `user` attr carries the PagerDuty user ID, so
  a trigger that should only fire on a particular person's acknowledgement can
  say so with a condition.

Linking PagerDuty accounts can come later if member-only PagerDuty rules turn
out to be wanted. It is an open question.

### Example agent

An agent that investigates high-urgency incidents on one service and hears how
they progress, in the shape of `model.Agent`:

```yaml
links:
  - type: pagerduty.incident
    kind: incident
    claim: owner
    description: The incident this task investigates.
    events:
      - { type: incident_acknowledged, public: true }
      - { type: incident_escalated, public: true, wake: true }
      - { type: incident_annotated, public: true, wake: true }
      - { type: incident_resolved, public: true, wake: true }
      - { type: incident_reopened, public: true, wake: true }
triggers:
  - source: pagerduty
    type: incident_triggered
    public: true
    conditions:
      - { attr: service, op: equals, value: PF9KMXH }
      - { attr: urgency, op: equals, value: high }
    link: incident
    yield_to: [owner]
```

`link: incident` stamps the `owner` claim on the new task's incident link.
`yield_to: [owner]` then makes a retried `incident.triggered` delivery, or a
second agent's trigger, a no-op while that task is unarchived.

### Acting on PagerDuty

Tasks that should acknowledge, annotate or resolve an incident need PagerDuty
API credentials in the sandbox. Options:

1. **Workspace config (proposed).** The operator puts a token under `secrets:`.
   That masks it in the shipped log (`internal/x/redact`), and the agent calls the
   [REST API](https://developer.pagerduty.com/api-reference/) with
   `Authorization: Token token=${PAGERDUTY_TOKEN}`. This is what gritz already
   recommends for GitHub: the `github_token` capability exists, but
   `CreateGitHubToken` returns `Unimplemented` on the server, and
   [workspaces.yaml → capabilities](/operators/workspaces-yaml/#capabilities)
   tells operators to give GitHub access through `secrets:` instead. Two
   PagerDuty-specific points belong in the docs:
   - Incident updates made with an **account-level** API key need a `From`
     header naming a real PagerDuty user's email. A **user** API token for a
     dedicated "gritz" PagerDuty user avoids that, and puts the agent's actions
     under a name responders recognize.
   - PagerDuty's [hosted MCP server](https://docs.pagerduty.com/ai-automation/advance/pagerduty-mcp-server)
     (`https://mcp.pagerduty.com/mcp`) authenticates with interactive OAuth,
     which a headless sandbox can't complete. The local
     [`pagerduty-mcp`](https://github.com/PagerDuty/pagerduty-mcp-server) server
     takes `PAGERDUTY_USER_API_KEY` and `--enable-write-tools`, so it works in a
     workspace's `mcp_servers:`, but its repository is deprecated in favour of
     the hosted one. The docs show REST with `curl` as the primary path and the
     local MCP server as an option.
2. **A gritz-brokered token** (a `pagerduty_token` capability and a
   `get_pagerduty_token` tool). Rejected for v1. gritz would have to store a
   long-lived PagerDuty key per org and hand it out, which is the access
   pattern issue #806 moved GitHub away from. PagerDuty has no short-lived
   installation tokens to mint either.
3. **gritz MCP tools** (`acknowledge_incident`, `add_incident_note`) calling
   PagerDuty from the server. Rejected for v1 for the same reason as (2), and
   because the agent MCP surface stays source-agnostic today.

### Database

New migration `internal/store/sql/migrations/<timestamp>_pagerduty_webhooks.sql`:

```sql
CREATE TABLE pagerduty_webhooks (
    id BIGSERIAL PRIMARY KEY,
    org_id BIGINT NOT NULL REFERENCES orgs(id) ON DELETE CASCADE,
    label TEXT NOT NULL,
    secret TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX pagerduty_webhooks_org_id_idx ON pagerduty_webhooks (org_id);
```

Queries (`internal/store/sql/queries/pagerduty.sql`):

- `ListPagerDutyWebhookSecrets`: the secrets of a non-archived org, joined on
  `orgs.archived = FALSE` like `GetOrgAtlassianWebhookSecret`.
- `ListPagerDutyWebhooks`: id, label and created_at for settings (no secret).
- `CountPagerDutyWebhooks`, `CreatePagerDutyWebhook` and `DeletePagerDutyWebhook`
  (by id and org id).

### Proto

```proto
service GritzService {
  // new
  rpc AddPagerDutyWebhook(AddPagerDutyWebhookRequest) returns (AddPagerDutyWebhookResponse);
  rpc DeletePagerDutyWebhook(DeletePagerDutyWebhookRequest) returns (DeletePagerDutyWebhookResponse);
}

message GetOrgSettingsResponse {
  // ... existing fields 1-6
  // Where to point PagerDuty v3 webhook subscriptions, e.g. https://gritz.dev/webhook/pagerduty?org=12.
  string pagerduty_webhook_url = 7;
  // The org's PagerDuty webhook secrets, without their values.
  repeated PagerDutyWebhook pagerduty_webhooks = 8;
}

// PagerDutyWebhook is a PagerDuty subscription's signing secret stored for an org.
message PagerDutyWebhook {
  int64 id = 1;
  string label = 2;
  google.protobuf.Timestamp created_at = 3;
}

message AddPagerDutyWebhookRequest {
  string label = 1;  // required
  string secret = 2; // the subscription's signing secret, as PagerDuty shows it
}

message AddPagerDutyWebhookResponse {
  PagerDutyWebhook webhook = 1;
}

message DeletePagerDutyWebhookRequest {
  int64 id = 1;
}

message DeletePagerDutyWebhookResponse {}
```

Both new RPCs require `authscope.OpOrgWrite`, like
`GenerateAtlassianWebhookSecret`. `GetOrgSettings` (`OpOrgRead`) fills the new
fields.

### Web UI

- **Settings → Organisation**: a **PagerDuty** section under the Atlassian
  webhook one. It shows the webhook URL with a copy button, the list of
  webhooks (label, created, **Remove**), and an **Add webhook** dialog with
  label and secret fields.
- **Source presentation**: a `PagerDutyIcon`; `'pagerduty'` cases in
  `externalSourceStyle` (`components/external-source.tsx`) and `SourceIcon`
  (`components/agent-overview.tsx`); `pagerduty: 'PagerDuty'` in
  `SOURCE_LABELS` (`components/event-type-picker.tsx`); and `sourceFromUrl` /
  `linkTypeFromUrl` (`lib/timeline.ts`) recognizing incident URLs as
  `pagerduty` / `pagerduty.incident`.
- The trigger and link-kind editors, the event-type picker and **Test event**
  are driven by `GetEventTypes` and need no other change.

### Docs

- **New `integrations/pagerduty.md`**: connecting (the URL, creating the
  subscription and which event types to tick, adding the secret), which events
  reach the org and why they are public, the example agent, and acting on
  PagerDuty from a task (a `secrets:` example, the `From` header, the MCP
  options).
- **`reference/event-types.md`**: a PagerDuty section with the nine types and
  their attrs, and `pagerduty.incident` in the link types table and in "URLs and
  resources".
- **`concepts/agents.md`, "Members and public"**: add PagerDuty events to the list
  of events that belong to an org, and to the list of types that must be public.
- **`operators/server.md`, "Endpoints"**: `/webhook/pagerduty`.
- **`using/web-ui.md`**: the PagerDuty settings section, if the page describes
  org settings.
- **`CLAUDE.md`**: "Event System" names PagerDuty among the webhook sources, and
  the code-to-docs table gets a row mapping `internal/server/pagerdutyserver` to
  `integrations/pagerduty` and `reference/event-types`.

### API

```go
package pagerduty // github.com/gritzapp/gritz/internal/x/pagerduty

// SignatureHeader is the header a v3 webhook delivery is signed in.
const SignatureHeader = "X-PagerDuty-Signature"

// WebhookIDHeader is the header carrying a delivery's ID, the same across retries.
const WebhookIDHeader = "X-Webhook-Id"

// VerifyWebhook reports whether one of header's v1 signatures is the HMAC-SHA256 of body under one of secrets.
func VerifyWebhook(body []byte, header string, secrets []string) error

// Webhook is a v3 webhook payload.
type Webhook struct {
	Event Event `json:"event"`
}

// Event is the single event a v3 payload carries.
type Event struct {
	ID           string          `json:"id"`
	EventType    string          `json:"event_type"`
	ResourceType string          `json:"resource_type"`
	OccurredAt   time.Time       `json:"occurred_at"`
	Agent        *Reference      `json:"agent"`
	Data         json.RawMessage `json:"data"`
}

// Reference is a PagerDuty object reference (user, service, team, ...).
type Reference struct {
	ID      string `json:"id"`
	Type    string `json:"type"`
	Summary string `json:"summary"`
	HTMLURL string `json:"html_url"`
}

// Incident is the data of an event whose data.type is "incident".
type Incident struct {
	ID               string      `json:"id"`
	Number           int         `json:"number"`
	Title            string      `json:"title"`
	Status           string      `json:"status"`
	Urgency          string      `json:"urgency"`
	IncidentKey      string      `json:"incident_key"`
	HTMLURL          string      `json:"html_url"`
	Service          Reference   `json:"service"`
	EscalationPolicy Reference   `json:"escalation_policy"`
	Teams            []Reference `json:"teams"`
	Assignees        []Reference `json:"assignees"`
	Priority         *Reference  `json:"priority"`
}

// IncidentNote is the data of an incident.annotated event.
type IncidentNote struct {
	ID       string    `json:"id"`
	Content  string    `json:"content"`
	Incident Reference `json:"incident"`
}

// ParseWebhook decodes a v3 webhook payload.
func ParseWebhook(body []byte) (*Webhook, error)

// Incident decodes e's data as an incident.
func (e *Event) Incident() (*Incident, error)

// Note decodes e's data as an incident note.
func (e *Event) Note() (*IncidentNote, error)

// CanonicalIncident returns the canonical URL of the incident raw names, and false if raw isn't an incident URL.
func CanonicalIncident(raw string) (string, bool)
```

```go
package pagerdutyserver // github.com/gritzapp/gritz/internal/server/pagerdutyserver

// LinkTypeIncident is the link type of a PagerDuty incident.
const LinkTypeIncident = "pagerduty.incident"

// Event types set on eventrouter.InputEvent.Type.
const (
	EventTypeIncidentTriggered       = "incident_triggered"
	EventTypeIncidentAcknowledged    = "incident_acknowledged"
	EventTypeIncidentUnacknowledged  = "incident_unacknowledged"
	EventTypeIncidentEscalated       = "incident_escalated"
	EventTypeIncidentReassigned      = "incident_reassigned"
	EventTypeIncidentPriorityUpdated = "incident_priority_updated"
	EventTypeIncidentResolved        = "incident_resolved"
	EventTypeIncidentReopened        = "incident_reopened"
	EventTypeIncidentAnnotated       = "incident_annotated"
)

// RegisterSchemas records the incident link type and every PagerDuty event type on reg.
func RegisterSchemas(reg *eventrouter.SchemaRegistry)

// Server handles the PagerDuty webhook route and the org's webhook secrets.
type Server struct{ ... }

// Options configures a Server.
type Options struct {
	Log       *slog.Logger
	Store     *store.Store
	BaseURL   string
	Publisher pubsub.Publisher
}

// New returns a new Server.
func New(opts Options) *Server

// WebhookHandler returns the HTTP handler for PagerDuty v3 webhooks.
func (s *Server) WebhookHandler() http.Handler

// WebhookURL returns the webhook URL for the given org.
func (s *Server) WebhookURL(orgID int64) string

// AddWebhook stores secret under label for the org, refusing more than 20.
func (s *Server) AddWebhook(ctx context.Context, orgID int64, label, secret string) (*model.PagerDutyWebhook, error)

// DeleteWebhook removes one of the org's webhook secrets.
func (s *Server) DeleteWebhook(ctx context.Context, orgID, id int64) error

// WebhookHandler verifies, parses and routes one PagerDuty v3 webhook delivery.
type WebhookHandler struct {
	Router Router
	Store  Store
}

// Router routes events to subscribed tasks.
type Router interface {
	Route(ctx context.Context, input eventrouter.InputEvent) (int, error)
}

// Store is the subset of store.Store the webhook handler uses.
type Store interface {
	ListPagerDutyWebhookSecrets(ctx context.Context, tx *sql.Tx, orgID int64) ([]string, error)
}

// PagerDutyMeta is attached to an InputEvent's Meta.
type PagerDutyMeta struct {
	EventID   string
	WebhookID string
}
```

```go
package model // github.com/gritzapp/gritz/internal/model

// PagerDutyWebhook is a PagerDuty subscription's signing secret stored for an org. // new
type PagerDutyWebhook struct {
	ID        int64
	OrgID     int64
	Label     string
	CreatedAt time.Time
}
```

```go
package store // github.com/gritzapp/gritz/internal/store

// ListPagerDutyWebhookSecrets returns the secrets of a non-archived org. // new
func (s *Store) ListPagerDutyWebhookSecrets(ctx context.Context, tx *sql.Tx, orgID int64) ([]string, error)

// ListPagerDutyWebhooks returns the org's webhooks, oldest first, without secrets. // new
func (s *Store) ListPagerDutyWebhooks(ctx context.Context, tx *sql.Tx, orgID int64) ([]*model.PagerDutyWebhook, error)

// CountPagerDutyWebhooks returns how many webhooks the org has. // new
func (s *Store) CountPagerDutyWebhooks(ctx context.Context, tx *sql.Tx, orgID int64) (int, error)

// CreatePagerDutyWebhook stores a webhook secret for the org. // new
func (s *Store) CreatePagerDutyWebhook(ctx context.Context, tx *sql.Tx, orgID int64, label, secret string) (*model.PagerDutyWebhook, error)

// DeletePagerDutyWebhook removes the org's webhook id. // new
func (s *Store) DeletePagerDutyWebhook(ctx context.Context, tx *sql.Tx, orgID, id int64) error
```

**How it fits:** `pagerdutyserver`'s `init` calls `RegisterSchemas` on
`eventrouter.DefaultSchemaRegistry`, as `atlassianserver` does. `gritz server`
always constructs a `pagerdutyserver.Server` and passes it to `server.Options`,
which mounts `WebhookHandler` at `/webhook/pagerduty` (no auth middleware, like
`/webhook/atlassian`). The handler builds an `eventrouter.Router` with no
`OnRouteOutcome`. `apiserver` holds the `pagerdutyserver.Server`. It calls
`WebhookURL` and `Store.ListPagerDutyWebhooks` from `GetOrgSettings`, and
`AddWebhook` and `DeleteWebhook` from the two new RPCs.

## Implementation Plan

1. **`x/pagerduty`.** Delivers: payload types, `ParseWebhook`, `VerifyWebhook`
   and `CanonicalIncident`. Depends on: nothing. Verifiable by: unit tests
   against PagerDuty's documented sample payloads, multi-signature headers and
   URL forms (US, EU, `/timeline`, API URL rejected).
2. **Schema registration.** Delivers: `pagerdutyserver.RegisterSchemas` with the
   link type and nine event types, imported by the server. Depends on: (1).
   Verifiable by: `GetEventTypes` lists them; an agent with a PagerDuty trigger
   saves (and is refused without `public`); **Test event** dry-runs and fires
   them; `create_link` with kind of type `pagerduty.incident` canonicalizes.
3. **Migration and store.** Delivers: the `pagerduty_webhooks` table and its
   queries. Depends on: nothing. Verifiable by: store tests, including the
   archived-org exclusion.
4. **Webhook handler.** Delivers: `WebhookHandler`, the extractor and the
   `/webhook/pagerduty` mount, plus an e2e harness helper like
   `internal/e2e/harness/atlassian.go`. Depends on: (2), (3). Verifiable by:
   handler tests with signed fixtures for every row of the response table, and
   an e2e test where a signed `incident.triggered` creates a task and a
   following `incident.resolved` wakes it.
5. **RPCs.** Delivers: `AddPagerDutyWebhook`, `DeletePagerDutyWebhook` and the
   `GetOrgSettings` fields. Depends on: (3), (4). Verifiable by: apiserver tests;
   before the UI exists, adding a secret with `curl` against the Connect
   endpoint and delivering a webhook signed with it.
6. **Web UI.** Delivers: the settings section and the source icon/label/URL
   recognition. Depends on: (5). Verifiable by: `pnpm lint`; adding and removing
   a webhook on the dev stack, and seeing a PagerDuty event in a task timeline
   with its icon.
7. **Docs.** Delivers: `integrations/pagerduty` and the edits listed under
   [Docs](#docs), and the `CLAUDE.md` changes. Depends on: (6). Verifiable by:
   `cd docs && pnpm build`.

Layers 1 and 3 are independent and can land in either order. After layer 2,
PagerDuty agents can already be configured and exercised with test events.

## Trade-offs

- **First-class source vs. custom events.** Covered in
  [Why not a custom event type?](#why-not-a-custom-event-type). The custom route
  stays the escape hatch for event types this proposal leaves out.
- **A list of pasted secrets vs. one generated secret.** Jira lets gritz
  generate the secret. PagerDuty generates its own, one per subscription, so
  gritz has to accept several. An alternative is to authenticate with a
  gritz-generated token in a custom header and skip the signature. It was
  rejected because custom header values sit in PagerDuty's config, while the
  signature is PagerDuty's own mechanism and rotates within PagerDuty.
- **gritz creates the subscription vs. the admin does.** gritz could take a
  PagerDuty API key and call `POST /webhook_subscriptions` itself, getting the
  secret back with no copy-paste. That means storing an API key with write
  access to the PagerDuty account for the sake of setup, so the manual flow
  wins for v1.
- **All public vs. account linking.** See [Actors and public](#actors-and-public).
  The cost is that every PagerDuty trigger and link-kind entry has to say
  `public: true`, which the agent form already does for public types.
- **IDs vs. names in attrs.** IDs survive renames, but you have to look them
  up. Display names go in `Details`, so the agent and UI still read well.

## Open Questions

1. **Is the event-type list right?** In particular `incident.delegated`
   (reassigned to another escalation policy), `incident.responder.added` /
   `replied` (useful if an agent is ever added as a responder) and
   `incident.status_update_published`. Should any of these be in v1?
2. **Should PagerDuty accounts be linkable**, making member-only PagerDuty rules
   possible? If so, the event should probably still route only to the webhook's
   org, unlike Jira's fan-out to all of the actor's orgs. That would be a new
   routing mode in `ListAgentsForEvent`.
3. **Deduplicate on `X-Webhook-Id`?** Retries after a timeout can repeat an event.
   The documented `yield_to` pattern covers task creation, but a repeated
   `incident_annotated` would be delivered twice. A small
   `(source, delivery_id)` table with a TTL would fix it for every source. Is
   that worth doing here, or separately for all integrations?
4. **Asynchronous routing.** PagerDuty's 5-second timeout is tighter than GitHub's
   10. Should webhook routing move onto the durable outbox, answering `202` at
   once, now or only if timeouts show up in practice?
5. **Server-side write-back**, the counterpart of GitHub reactions: a note on the
   incident when a task is created ("gritz task 123 is investigating"). Useful
   to responders, but it needs a stored per-org PagerDuty API key. Wanted?
6. **Alert details.** The `custom_details` a monitoring tool attaches are on the
   incident's alerts, not in the webhook. Should gritz fetch them server-side
   (again needing an API key) and put them in `Details`, or leave it to the task?
7. **IDs or names** for `service`, `team` and `escalation_policy`: IDs are
   proposed. Would names be friendlier enough to accept rename fragility, or
   should both be offered (`service` and `service_name`)?
8. **Hosts.** Are there PagerDuty incident URLs beyond `<sub>.pagerduty.com` and
   `<sub>.eu.pagerduty.com` that `CanonicalIncident` must accept?
