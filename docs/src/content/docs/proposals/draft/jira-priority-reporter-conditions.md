---
title: Jira priority and reporter conditions
description: Triggers and link kinds can't condition on a Jira issue's priority or reporter, so an agent can't start work only on high-priority issues or on issues filed by a particular person.
---

Issue: https://github.com/gritzapp/gritz/issues/2542

## Problem

The conditions on Jira events can match `body`, `url`, `label`, `assignee`,
`user`, `status`, `from` and `mention`, depending on the type
([Event types → Jira](/reference/event-types/#jira)). Two things an agent
commonly needs are missing:

- **Priority.** There is no attribute for the issue's priority, so "start a task
  for `Highest` issues" can't be written.
- **Reporter.** `user` is whoever caused the event, which is not the issue's
  reporter on `issue_assigned`, `issue_status_changed`, `label_added`,
  `comment_created`, or on an `issue_created` filed on someone's behalf. A
  trigger can't select the issues a particular person or integration reported.

## Findings

gritz receives Jira Cloud **admin webhooks** (**Settings → System → WebHooks**),
parsed by
[`atlassian.ParseWebhook`](https://github.com/gritzapp/gritz/blob/master/internal/x/atlassian/webhook.go).
Atlassian documents the `issue` object of `jira:issue_created` and
`jira:issue_updated` as "the same shape returned from the Jira REST API when an
issue is retrieved with NO expand parameters"
([Jira webhooks](https://developer.atlassian.com/cloud/jira/platform/webhooks/)).
That shape includes `fields.priority` (`{id, name, …}`) and `fields.reporter`
(`{accountId, displayName, …}`). gritz decodes only `summary`, `description`,
`labels` and `assignee` into `atlassian.IssueFields` and throws the rest away.
**No API call is needed**: priority and reporter are already in every issue
event gritz receives.

`comment_created` is the likely exception. Comment webhooks are commonly
reported to carry a **reduced issue** whose `fields` hold only `summary`,
`status`, `priority`, `assignee`, `issuetype` and `project`, with **no
`reporter`**. Atlassian's page doesn't list that set, and gritz's test fixtures
are hand-written, so this is unverified. Layer 1 of the implementation settles
it with captured deliveries.

## Design

### Attributes

| Attr | Label | Value | Source |
| --- | --- | --- | --- |
| `priority` | Priority | The issue's priority name, e.g. `Highest` | `issue.fields.priority.name` |
| `reporter` | Reporter | The reporter's Atlassian account ID | `issue.fields.reporter.accountId` |

The attrs hold the issue's values **after** the change the event reports. On
`issue_status_changed`, `priority` is the issue's current priority.

Each attr is absent when its field is empty: no priority on the issue (a
project whose scheme has none), or no reporter (a deleted or anonymous
reporter). An absent attr fails every condition except `not_equals`, as
`assignee` does today.

**Identity.**

- **`reporter` is an account ID**, like `user`, `assignee` and `mention`, with
  the same help text ("Enter the bare id (no [~accountid:…] wrapper)"), so a
  reporter who changes their display name doesn't break a trigger.
- **`priority` is the name**, like `status` and `from`, and like PagerDuty's
  `priority`. Priority IDs (`1`…`5`, or `10000`+ for custom priorities) are
  opaque numbers nobody configures against, and gritz has no Jira API access
  on the server to offer a picker that would map names to IDs. The cost: renaming a
  priority in Jira silently stops triggers that name it. `status` already has
  that cost.

### Which event types carry them

A schema lists exactly the attrs its type can carry, so an attr is declared only
on the types whose payload always includes its field:

| Event type | `priority` | `reporter` |
| --- | --- | --- |
| `issue_created` | ✓ | ✓ |
| `label_added` | ✓ | ✓ |
| `issue_assigned` | ✓ | ✓ |
| `issue_status_changed` | ✓ | ✓ |
| `comment_created` | if the captured payload has it (expected) | if the captured payload has it (expected not) |

If the captured `comment_created` delivery lacks `reporter`, the comment schema
doesn't declare it, and the docs say so. It isn't declared and then left
silently absent. A reporter condition on comments is then an
[open question](#open-questions).

### Extraction

`toInputEvents` already has `payload.Issue` in hand for every event it builds.
One helper adds the two attrs to each event's `Attrs`, with empty values
omitted:

```go
// issueAttrs returns the attrs every event about issue carries.
func issueAttrs(issue *atlassian.Issue) eventrouter.Attrs
```

The `user`, `label`, `assignee`, `status`, `from` and `mention` attrs and the
event descriptions are unchanged.

### API

No proto, store or migration changes. Attrs reach the trigger and link-kind
editors through the schema registry, as today.

```go
package atlassian // github.com/gritzapp/gritz/internal/x/atlassian

// IssueFields represents the fields of a Jira issue.
type IssueFields struct {
	Summary     string
	Description string
	Labels      []string
	Assignee    *User
	Priority    *Priority // new; nil when the issue has none
	Reporter    *User     // new; nil when the issue has none
}

// Priority is a Jira issue's priority. // new
type Priority struct {
	ID   string
	Name string
}
```

```go
package atlassianserver // github.com/gritzapp/gritz/internal/server/atlassianserver

// RegisterSchemas gains AttrDefs for priority and reporter on the types listed
// above. No exported names change.
func RegisterSchemas(reg *eventrouter.SchemaRegistry)
```

**How it fits:** `atlassian.ParseWebhook` fills `Priority` and `Reporter`.
`atlassianserver.toInputEvents` adds them to every event's attrs through
`issueAttrs`. `RegisterSchemas` declares them, so the router validates
conditions on them and the web UI's condition editors list them, with no
web UI code change.

### Docs

- `reference/event-types`: a `priority` and a `reporter` row in each Jira
  type's table that carries them, and the `comment_created` exception if layer 1
  confirms it.
- `integrations/jira`: the account ID paragraph lists `reporter` alongside
  `user`, `mention` and `assignee`; two examples: a trigger on
  `issue_created` with `priority equals Highest`, and one with
  `reporter equals <account ID>` and **Public** on, for issues an integration
  or non-member files.

## Implementation Plan

1. **Captured fixtures and parsing** — Delivers: real `jira:issue_created`,
   `jira:issue_updated` and `comment_created` deliveries captured from a test
   site, stored as fixtures in `internal/x/atlassian`; `IssueFields.Priority`
   and `IssueFields.Reporter`. Settles whether the comment payload carries
   `reporter`. Depends on: nothing. Verifiable by: unit tests decoding the
   fixtures.
2. **Attributes** — Delivers: `issueAttrs`, the two attrs on every event
   `toInputEvents` builds, and the `AttrDef`s in `RegisterSchemas` per the table
   above. Depends on: (1). Verifiable by: `webhook_test.go` and
   `schema_test.go` cases, and a trigger with `priority equals Highest` on the
   dev stack.
3. **Docs** — Delivers: the page changes above. Depends on: (2). Verifiable by:
   `cd docs && pnpm build`.

## Trade-offs

- **Payload vs. API call.** Reading the fields from the webhook needs no
  credentials and no latency, and is exact at the time of the event. A Jira API
  call would cover `reporter` on comments if their payload lacks it, but the
  server holds no Jira credentials for webhook orgs.
- **Priority name vs. ID.** IDs survive renames but can't be entered without a
  lookup gritz can't do. Names match `status` and PagerDuty's `priority`.
- **Attrs on every type vs. a new event type.** The attrs ride on the existing
  types. A priority-changed event type, issue type, project, components and
  custom fields are left out of this change. Each can be added later as one more
  attr or `MustRegister`, without changing these two.

## Open Questions

- **Reporter on comments.** If layer 1 confirms that `comment_created` has no
  reporter, is a reporter condition on comments wanted enough to justify a
  server-side Jira API call, and the credentials it needs?
