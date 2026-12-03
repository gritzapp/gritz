---
title: Jira issue fields and the PagerDuty incident's Jira issue
description: Triggers can't condition on a Jira issue's priority or reporter, and a task started by a PagerDuty incident can't learn which Jira issue PagerDuty created for it.
---

Issue: https://github.com/gritzapp/gritz/issues/2542

## Problem

Two gaps keep an agent from acting on high-priority or particular reporters'
Jira issues:

1. **Jira events carry no issue fields beyond labels and assignee.** The
   conditions on Jira events can match `body`, `url`, `label`, `assignee`,
   `user`, `status`, `from` and `mention`, depending on the type
   ([Event types → Jira](/reference/event-types/#jira)). `user` is whoever
   caused the event, not the issue's reporter. There is nothing for priority,
   and no event when the priority changes. Scoping to a project takes a `url
   prefix` condition.
2. **PagerDuty incident events don't say which Jira issue belongs to the
   incident.** The workaround for (1) is to trigger on `incident_triggered`
   (`priority`, `service`, `team`) and work from the Jira issue PagerDuty's Jira
   integration creates. But the task doesn't learn that issue's URL, so it can't
   create a `jira.issue` link to it and receive its comments and status
   changes.

## Findings

What the two webhooks carry today decides most of the design, so this section
comes first.

### Jira

gritz receives Jira Cloud **admin webhooks** (**Settings → System → WebHooks**),
parsed by
[`atlassian.ParseWebhook`](https://github.com/gritzapp/gritz/blob/master/internal/x/atlassian/webhook.go).
Atlassian documents the `issue` object of `jira:issue_created` and
`jira:issue_updated` as "the same shape returned from the Jira REST API when an
issue is retrieved with NO expand parameters"
([Jira webhooks](https://developer.atlassian.com/cloud/jira/platform/webhooks/)).
That shape contains every navigable field, so `fields.priority`
(`{id, name}`), `fields.reporter` (`{accountId, displayName}`),
`fields.issuetype` (`{id, name}`), `fields.project` (`{id, key, name}`),
`fields.components` and every `customfield_NNNNN` are on every issue event.
gritz only decodes `summary`, `description`, `labels` and `assignee`
(`atlassian.IssueFields`); the rest is in the body and thrown away. **No API
call is needed.**

A priority change on `jira:issue_updated` comes with a changelog item with
`field: "priority"` and `fromString`/`toString` holding the old and new names,
the same way the status change that `StatusChange` reads does.

`comment_created` is the likely exception. Comment webhooks are commonly
reported to carry a **reduced issue** whose `fields` hold only `summary`,
`status`, `priority`, `assignee`, `issuetype` and `project`: **no `reporter`**,
components or custom fields. Atlassian's page doesn't list the set, and gritz's
test fixtures are hand-written, so this is unverified; layer 1 settles it with a
captured delivery. The rule below handles
whatever it turns out to be: an event type declares an attr only if the
payload always carries it.

### PagerDuty

Checked against PagerDuty's published OpenAPI specs
([`PagerDuty/api-schema`](https://github.com/PagerDuty/api-schema), `reference/REST`,
`reference/integration-jira-cloud`, `reference/integration-jira-service`) and
the Jira integration guides:

- **The v3 webhook payload has no Jira link.** An `incident.*` event's `data`
  is the incident reference that `pagerduty.Incident` decodes: number, title,
  status, urgency, service, escalation policy, teams, assignees, priority,
  `incident_key`, conference bridge. Nothing refers to a Jira issue or to
  "external references".
- **The documented REST API has no Jira link either.** The `Incident` schema
  of `GET /incidents/{id}` has no such field, and its `include[]` enum
  (`acknowledgers`, `agents`, `assignees`, `conference_bridge`, `custom_fields`,
  `escalation_policies`, `first_trigger_log_entries`, `priorities`, `services`,
  `teams`, `users`) has no `external_references`. A
  [community forum answer](https://db_f1b8b24d_2c79_4c4a_919d_685188a12f3c.influitive.com/forum/t/accessing-associated-jira-issue-through-api/3938)
  says `GET /incidents/{id}?include[]=external_references` returns it. That
  parameter is undocumented, the answer isn't from PagerDuty, and nothing
  describes the response shape.
- **The Jira integration APIs only manage rules.** The Jira Cloud integration
  API (`/integration-jira-cloud/accounts_mappings/{id}/rules`) and the Jira
  Server one (`/integration-jira-service/rules`) create and list configuration
  rules (service → project and issue type). Neither has a per-incident
  endpoint.
- **Cloud vs. Server/Data Center.** In PagerDuty, the Jira Cloud integration
  shows the issue in the incident's **Jira Issue** field (issues created by a
  configuration rule) or **Linked Records** (issues created by an incident
  workflow action). The Jira Server/Data Center add-on (v4; v3 is legacy) syncs
  over webhooks in both directions. Neither exposes the link through a
  documented PagerDuty API. Either way, gritz's Jira integration only accepts
  Jira Cloud (`atlassian.CanonicalIssue` requires `*.atlassian.net`), so a
  Server/Data Center issue couldn't be a `jira.issue` link anyway.
- **Credentials.** The PagerDuty integration stores only webhook signing
  secrets (`pagerduty_webhooks`). A REST follow-up would need gritz to store a
  PagerDuty REST API key per org (a read-only account key, or a scoped OAuth
  app with `incidents.read`; which scope covers the undocumented include is
  unknown), something the
  [PagerDuty integration proposal](/proposals/implemented/pagerduty-integration/#acting-on-pagerduty)
  ruled out.
- **Timing.** Whether PagerDuty creates the issue automatically ("Automatically
  create issues when an incident triggers"), manually (**Create Jira Issue** on
  the incident) or from a workflow action, it does so **after** the incident
  exists, and without any stated delay. A follow-up call made when
  `incident.triggered` arrives may find no issue yet.

The incident side has no documented way to give gritz the link. **The Jira side
does**, because the issue PagerDuty creates is a Jira issue like any other:

- Jira sends gritz a `jira:issue_created` webhook for it, if the site's webhook
  is connected to the org and its JQL filter covers the project.
- PagerDuty's Jira field mapping can write the incident's URL into a Jira URL
  field ("PagerDuty URL → Jira URL"), and issue descriptions built from a
  template often contain it. Either way, the incident URL is in `issue.fields`.

So gritz reads the incident from the Jira issue rather than the Jira issue from
the incident.

## Design

### 1. New Jira attributes

Every Jira event type gets the issue's fields as attributes, read from
`issue.fields` of the payload it already parses:

| Attr | Value | Source | Identified by |
| --- | --- | --- | --- |
| `priority` | The issue's priority name, e.g. `Highest` | `fields.priority.name` | Name |
| `reporter` | The reporter's account ID | `fields.reporter.accountId` | Account ID |
| `project` | The project key, e.g. `PROJ` | `fields.project.key` | Key |
| `issue_type` | The issue type name, e.g. `Bug` | `fields.issuetype.name` | Name |

The attrs hold the issue's values **after** the change the event reports, so
`priority` on `issue_status_changed` is the issue's current priority.

Identity choices follow the existing attributes:

- **`reporter` is an account ID**, like `user`, `assignee` and `mention`, with
  the same help text ("Enter the bare id"). A reporter who renames themselves
  doesn't break a trigger.
- **`priority` and `issue_type` are names**, like `status` and `from`. Their IDs
  (`3`, `10001`) are opaque numbers nobody configures against, and PagerDuty's
  `priority` is a name for the same reason. The cost: renaming a priority in
  Jira silently stops triggers that name it. That is already true of `status`.
- **`project` is the key**, the `PROJ` in `PROJ-123`. It is what people see and
  what `url prefix …/browse/PROJ-` matches today; the docs switch to
  `project equals PROJ`. A project key change in Jira is rare, and Jira keeps
  the old key working in URLs but not in the webhook, so a renamed project needs
  its triggers updated.

All four are absent when the field is empty (an issue with no priority scheme,
or a deleted reporter). An absent attr fails every condition except
`not_equals`, as for `assignee` today.

**Which types declare which attrs.** A schema lists exactly the attrs its type
can carry. Every issue event (`issue_created`, `label_added`,
`issue_assigned`, `issue_status_changed`, and the new `issue_priority_changed`)
declares all four. `comment_created` declares the ones its reduced issue
carries: `priority`, `project` and `issue_type`, but not `reporter`, unless the
layer 1 capture shows otherwise. If a trigger needs the reporter of a
commented-on issue, that is an open question, not a silently-absent attr.

**Details.** Jira events set no `Details` today. They gain, for the agent and
the timeline: `key`, `summary`, `project` (name), `issue_type`, `priority`,
`reporter` (display name) and `assignee` (display name), with empty ones
dropped as in `pagerdutyserver`.

**Out of scope:**

- **Components.** They only exist in company-managed projects, and teams that
  route by component are rare compared with project, type and priority. Adding
  them later is one more `[]string` attr from `fields.components[].name`.
- **Custom fields.** Their keys are per-site (`customfield_10050`), their
  values come in a dozen shapes (option, user, array of options, number), and
  their names aren't in the payload. Supporting them means a per-org mapping
  from a field ID to an attr key and a value extractor, configured in settings
  the way custom event types are. That is a proposal of its own.
- **Fix versions, sprint, due date, resolution.** No one has asked.

### 2. `issue_priority_changed`

A priority change becomes its own type, as PagerDuty's
`incident_priority_updated` and Jira's own `issue_status_changed` are. A
trigger on `issue_status_changed` with `priority equals Highest` would only see
priority when the status moves, so without the new type "start a task when an
issue is raised to Highest" can't be written.

| | |
| --- | --- |
| Type | `issue_priority_changed` |
| Label | Jira: Issue Priority Changed |
| Emitted from | `jira:issue_updated` whose changelog has a `priority` item |
| Attrs | `body`, `url`, `priority` (new name), `from` (old name), `reporter`, `project`, `issue_type`, `user` |
| Description | `Ada Lovelace changed the priority of PROJ-123 from "Medium" to "Highest"` |

`from` mirrors `issue_status_changed`. Like the other issue-updated types, it
is emitted alongside any label, assignee or status events of the same update.

### 3. Incident ↔ Jira issue: `incident_jira_issue_linked`

A new event type about the **incident**, emitted when a Jira issue starts
carrying a PagerDuty incident URL:

| | |
| --- | --- |
| Source / type | `pagerduty` / `incident_jira_issue_linked` |
| Label | PagerDuty: Jira Issue Linked |
| URL | The incident's canonical URL (`pagerduty.CanonicalIncident`) |
| Link types | `pagerduty.incident` |
| Public | `true`, like every PagerDuty type |
| Data | The Jira issue's description |
| Description | `PROJ-123 linked to incident Q2X5ZR0JHSP1KR: Checkout latency above SLO` (issue summary) |

Attrs:

| Attr | Value |
| --- | --- |
| `body` | The issue's description |
| `url` | The incident URL |
| `issue` | The Jira issue's canonical URL, `https://site.atlassian.net/browse/PROJ-123` |
| `project` | The Jira project key |
| `issue_type` | The Jira issue type name |
| `priority` | The Jira issue's priority name |

Details: `issue` (the Jira issue URL), `key`, `summary`, `project`,
`issue_type`, `priority`.

**When it is emitted.** `atlassianserver.toInputEvents` scans the issue's
fields for PagerDuty incident URLs: every string value in `issue.fields`,
including the description and custom URL fields, matched with
`pagerduty.CanonicalIncident` (`https://<subdomain>[.eu].pagerduty.com/incidents/<ID>`).
It emits one `incident_jira_issue_linked` per distinct incident URL:

- on `jira:issue_created`, for every incident URL the new issue carries;
- on `jira:issue_updated`, for every incident URL in a changelog item's
  `toString` that isn't in its `fromString`. An unrelated later edit doesn't
  repeat the event, and adding the URL to an existing issue does emit it.

`comment_created` never emits it, as its reduced issue has no description or
custom fields.

**Why the `pagerduty` source.** `SchemaRegistry.MustRegister` requires an event
type's link types to belong to its own source, and the resource this event is
about, what a task subscribes to, is the incident. Registering it under
`pagerduty` keeps that invariant: the schema lives in
`pagerdutyserver.RegisterSchemas`, and `atlassianserver` produces it, importing
the type constant. Routing is unchanged: the event's canonical URL is the
incident's, so it reaches every link to the incident whose kind lists it, by
the existing URL-equality rule. `Orgs` is the Jira webhook's org; `UserID` is
empty, as for every PagerDuty event.

**How a task uses it.** An agent triggered by `incident_triggered` adds the
type to its incident link kind:

```yaml
links:
  - type: pagerduty.incident
    kind: incident
    claim: owner
    events:
      - { type: incident_jira_issue_linked, public: true, wake: true }
      - { type: incident_resolved, public: true, wake: true }
  - type: jira.issue
    kind: jira
    description: The Jira issue PagerDuty created for the incident.
    events:
      - { type: comment_created, public: true, wake: true }
      - { type: issue_status_changed, public: true, wake: true }
triggers:
  - source: pagerduty
    type: incident_triggered
    public: true
    conditions:
      - { attr: priority, op: equals, value: P1 }
    link: incident
    yield_to: [owner]
```

When PagerDuty's issue appears, the task wakes with the event, reads the issue
URL from its details in `get_my_task`, and calls
`create_link(kind: "jira", url: <issue>)`.

**Timing.** The event arrives whenever Jira reports the issue, before or after
the task's first run, so a late issue is just a later event and no polling
or retry is needed. One race remains: if the Jira webhook beats PagerDuty's
`incident.triggered` delivery (for example, PagerDuty is retrying a timed-out
delivery), no task links the incident yet and the event reaches nobody. An
agent that must not miss it adds a second trigger on
`incident_jira_issue_linked` with `link: incident` and `yield_to: [owner]`.
Whichever event comes first creates the task and stamps the claim, and the
other yields. That second trigger is also how an agent **conditions on the Jira
project**: `incident_jira_issue_linked` with `project equals OPS` starts work
only on incidents whose issue PagerDuty filed in `OPS`. A condition on
`incident_triggered` itself can't do that, because the issue doesn't exist yet
when that event is sent.

**No automatic `jira.issue` link.** The task creates it with `create_link`, as
it does for every resource it decides to follow. An automatic link would need
gritz to pick the kind: an agent may have several `jira.issue` kinds with
different claims and events, or want none. Every link today comes from a
trigger's `link:` (the event's own URL) or from `create_link`. An "also link
the event's `issue`" option on link kinds is an open question.

**Setup the docs ask for.** The Jira webhook must cover the project PagerDuty
files issues in, and PagerDuty must write the incident URL into the issue:
either map **PagerDuty URL** to a Jira URL field in the integration's field
mapping, or keep the incident link in the issue description. The Jira issue's
**Linked Records** / **Jira Issue** field on the PagerDuty side alone isn't
visible to gritz.

### Incident events stay as they are

`incident_triggered` and the other incident types gain no Jira attr or detail:
PagerDuty doesn't send one, and the design doesn't fetch it. A task that
missed `incident_jira_issue_linked` can still look the issue up itself, with
its own Jira credentials (JQL on the mapped URL field) or PagerDuty credentials
from workspace `secrets:`.

### API

No proto, store or migration changes: attrs and event types reach the web UI
and the agent through the schema registry and `ExternalPayload.details`, as
today.

```go
package atlassian // github.com/gritzapp/gritz/internal/x/atlassian

// IssueFields represents the fields of a Jira issue.
type IssueFields struct {
	Summary     string
	Description string
	Labels      []string
	Assignee    *User
	Priority    *Named   // new; nil when the issue has none
	Reporter    *User    // new; nil when the issue has none
	IssueType   *Named   // new
	Project     *Project // new
	// Raw holds every field as sent, for scanning custom fields. // new
	Raw map[string]json.RawMessage
}

// Named is a Jira object identified to users by its name: a priority or an issue type. // new
type Named struct {
	ID   string
	Name string
}

// Project is the project an issue belongs to. // new
type Project struct {
	ID   string
	Key  string
	Name string
}

// PriorityChange returns the issue's previous and new priority names when this
// webhook event changed its priority. // new
func (p *WebhookPayload) PriorityChange() (from, to string, ok bool)

// Strings returns every string value in the issue's fields, nested ones included. // new
func (f *IssueFields) Strings() []string

// AddedStrings returns every changelog item's new string value, with the
// substrings already present in its old value removed. // new
func (p *WebhookPayload) AddedStrings() []string
```

```go
package pagerduty // github.com/gritzapp/gritz/internal/x/pagerduty

// IncidentURLs returns the canonical URL of every PagerDuty incident linked
// from s, deduplicated, in order of first appearance. // new
func IncidentURLs(s string) []string
```

```go
package atlassianserver // github.com/gritzapp/gritz/internal/server/atlassianserver

const (
	EventTypeIssuePriorityChanged = "issue_priority_changed" // new
)
```

```go
package pagerdutyserver // github.com/gritzapp/gritz/internal/server/pagerdutyserver

const (
	EventTypeIncidentJiraIssueLinked = "incident_jira_issue_linked" // new
)
```

**How it fits:** `atlassian.ParseWebhook` fills the new `IssueFields`.
`atlassianserver.toInputEvents` adds the four attrs and the details to every
event it builds, emits `issue_priority_changed` from `PriorityChange`, and
emits one `incident_jira_issue_linked` per URL that `pagerduty.IncidentURLs`
finds in `Strings()` (created) or `AddedStrings()` (updated).
`pagerdutyserver.RegisterSchemas` registers the new incident type, and
`atlassianserver.RegisterSchemas` registers the new attrs and the priority type.
`WebhookHandler` routes the extra events like the others.

### Web UI

Nothing source-specific changes:

- **Condition editors** are built from the registry's `AttrDef`s, so the new
  attrs appear in the trigger and link-kind editors with their labels, help and
  placeholders, and the two new types appear in `event-type-picker.tsx` under
  Jira and PagerDuty.
- **Event rendering**: Jira events now have details, which `EventDetails` in
  `task-timeline.tsx` already shows. One small change: render a detail value
  that is an `https` URL as a link, so `issue` on
  `incident_jira_issue_linked` opens the Jira issue.

### Docs

- `reference/event-types`: the four attrs on each Jira type (and `comment_created`'s
  reduced set), `issue_priority_changed`, and `incident_jira_issue_linked`
  under PagerDuty; the link-types table lists it for `pagerduty.incident`;
  "URLs and resources" uses `project equals` instead of `url prefix`.
- `integrations/jira`: the events table gains Issue Priority Changed; the
  project example uses `project`; a reporter example.
- `integrations/pagerduty`: a "Jira issues" section with the field-mapping
  setup, the example agent above, and the race-safe second trigger.
- `concepts/agents`: no change; the trigger and link-kind semantics are the
  same.

## Implementation Plan

1. **Jira issue fields in `x/atlassian`** — Delivers: `IssueFields` gains
   `Priority`, `Reporter`, `IssueType`, `Project`, `Raw`; `PriorityChange`,
   `Strings`, `AddedStrings`. Test fixtures replaced by captured real
   `jira:issue_created`, `jira:issue_updated` and `comment_created` deliveries,
   which settle the reduced comment issue's field set. Depends on: nothing.
   Verifiable by: unit tests on the fixtures.
2. **Jira attrs and details** — Delivers: `priority`, `reporter`, `project`,
   `issue_type` on every Jira type (per the declared sets), Jira event details,
   schema updates. Depends on: (1). Verifiable by: `webhook_test.go` and
   `schema_test.go` cases; a trigger with `priority equals Highest` against the
   dev stack.
3. **`issue_priority_changed`** — Delivers: the type, its schema and its
   extraction. Depends on: (2). Verifiable by: an update fixture with a priority
   changelog item.
4. **`incident_jira_issue_linked`** — Delivers: `pagerduty.IncidentURLs`, the
   schema in `pagerdutyserver`, emission from `atlassianserver` on created and
   updated. Depends on: (1). Verifiable by: unit tests for URL scanning (EU
   hosts, `/timeline` suffixes, duplicates, URL present before and after an
   update), and an e2e test where a task linked to an incident receives the
   event from a Jira webhook.
5. **Web UI** — Delivers: URL details render as links. Depends on: (2).
   Verifiable by: the timeline of a task with the event; `pnpm lint`.
6. **Docs** — Delivers: the pages listed above. Depends on: (2)–(4).
   Verifiable by: `cd docs && pnpm build`.

## Trade-offs

- **Reading the link from Jira vs. from PagerDuty.** Fetching it from PagerDuty
  would put the issue on every incident event. It needs an undocumented
  `include[]=external_references`, a stored per-org PagerDuty REST key, and a
  retry loop for an issue that doesn't exist yet when `incident.triggered`
  arrives. The Jira route uses data gritz already receives and a documented
  integration setting, and the timing problem becomes an ordinary later event.
  Its cost is a setup step (mapping the URL field) and needing the Jira
  webhook connected.
- **A new event vs. an attr on Jira events.** An `incident` attr on
  `issue_created` would let a trigger match it, but it wouldn't reach the task
  linked to the incident: routing matches the event's own URL, the Jira issue.
  Giving the event the incident's URL is what makes delivery work without
  touching the router. "Related URLs" routing, where one event reaches links to
  several resources, would be a general router change for one use.
- **`pagerduty` source vs. relaxing the registry invariant.** Registering the
  type under `atlassian` with link type `pagerduty.incident` would need
  `MustRegister` to allow cross-source link types. Keeping the invariant costs
  one cross-package import.
- **Names for priority and issue type.** IDs survive renames but are unusable
  in an editor without a lookup gritz doesn't have (no Jira API access on the
  server for webhook orgs). Names match `status`.
- **Scanning every field vs. a configured field.** A per-org setting naming the
  Jira field that holds the incident URL would be exact, but it's one more
  setting, and descriptions would be missed. A PagerDuty incident URL is
  unambiguous enough that scanning has no realistic false positives. A human
  pasting an incident URL into an issue also "links" it, which is the intended
  meaning.

## Open Questions

- **Reporter on comments.** If layer 1 confirms that `comment_created` has no
  reporter, is a reporter condition on comments wanted enough to justify a Jira
  API call (the server holds no Jira credentials for webhook orgs today)?
- **Automatic linking.** Should a link kind be able to say "when this event
  arrives, also link its `issue` with kind X", so the `jira.issue` link doesn't
  depend on the agent calling `create_link`?
- **Holding early events.** Should an `incident_jira_issue_linked` that reaches
  no task be kept for a short time and replayed when a link to the incident is
  created, instead of documenting the second trigger?
- **Components.** Worth adding now as a fifth attr, given how cheap it is?
