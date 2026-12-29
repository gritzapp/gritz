---
title: Event types
description: Every built-in GitHub, Jira, PagerDuty, A2A and gritz event type, with its source and type, its label in the Web UI, and the attributes trigger conditions can match, and the link types each can deliver to.
sidebar:
  order: 2
---

Every event has a source and a type, such as `github` and `issue_comment`. An
agent's [trigger](/concepts/agents/#triggers) matches one `(source, type)` pair,
which the trigger form's **Event type** list shows by its label, such as
**GitHub: Issue Comment**. Its conditions then test the event's attributes.
A [link kind](/concepts/agents/#link-kinds) delivers the event types that can
name its link type; see [Link types](#link-types).

This page lists the built-in types, from the [GitHub](/integrations/github/),
[Jira](/integrations/jira/), [PagerDuty](/integrations/pagerduty/) and
[A2A](/integrations/a2a/) integrations, and from gritz itself. An organisation's own types have the
source `custom` and the attributes their schema defines; see
[Custom events](/integrations/custom-events/).

## Attributes

Every type except `schedule.fired` and A2A's `cancel`, which have no `body`, has
two attributes:

- `body`: the event's text. For a comment or a review it is that text; for a
  push it is the newest commit's message; for a check run it is the check's
  output; for a PagerDuty incident it is the incident's title; for an A2A
  message it is the message's text; for the other
  types it is the description of the issue or pull request.
- `url`: the event's own URL. For a comment or a review it is the comment's or
  review's URL; for a push it is the newest commit's URL; for a check run it is
  the check run's or the pull request's URL; for a PagerDuty event it is the
  incident's URL; for an A2A event it is the context's URN; for
  `schedule.fired` it is the schedule's URL; for the other
  types it is the issue's or pull request's URL.

Each type adds others. An attribute can hold several values, such as every user
mentioned in a comment, and a condition holds if any of them satisfies it.
A [negated](/concepts/agents/#matching) condition holds if none of them does.
Conditions compare exactly and are case-sensitive; see
[Matching](/concepts/agents/#matching).

The **Label** column is what the trigger form shows for the attribute.

## GitHub

Source `github`. GitHub usernames are given without the leading `@`.

### `issue_comment`

**GitHub: Issue Comment.** A comment on an issue is created or edited.

| Attribute | Label | Value |
| --- | --- | --- |
| `body` | Comment Body | The comment's text. |
| `url` | Comment URL | The comment's URL, such as `https://github.com/owner/repo/issues/123#issuecomment-456`. |
| `repo` | Repository | The repository of the commented issue, such as `owner/repo`. |
| `mention` | Mention | Each username @-mentioned in the comment, lowercased, such as `octocat` for `@Octocat`. |
| `user` | User | The username of the commenter. |

### `pull_request_comment`

**GitHub: PR Comment.** A comment on a pull request's conversation is created or
edited. Inline comments on the diff are `pull_request_review_comment`.

| Attribute | Label | Value |
| --- | --- | --- |
| `body` | Comment Body | The comment's text. |
| `url` | Comment URL | The comment's URL, such as `https://github.com/owner/repo/pull/123#issuecomment-456`. |
| `repo` | Repository | The repository of the commented pull request, such as `owner/repo`. |
| `mention` | Mention | Each username @-mentioned in the comment, lowercased, such as `octocat` for `@Octocat`. |
| `user` | User | The username of the commenter. |

### `pull_request_review_comment`

**GitHub: PR Review Comment.** An inline review comment on a pull request is
created or edited.

| Attribute | Label | Value |
| --- | --- | --- |
| `body` | Review Comment Body | The review comment's text. |
| `url` | Review Comment URL | The review comment's URL, such as `https://github.com/owner/repo/pull/123#discussion_r456`. |
| `repo` | Repository | The repository of the reviewed pull request, such as `owner/repo`. |
| `mention` | Mention | Each username @-mentioned in the review comment, lowercased, such as `octocat` for `@Octocat`. |
| `user` | User | The username of the reviewer. |

The event also carries, for the agent but not for conditions, the file and line
the comment is on (`path`, `line`, `start_line`, `side`) and its `diff_hunk`.

### `pull_request_review`

**GitHub: PR Review.** A review with a summary is submitted on a pull request.

| Attribute | Label | Value |
| --- | --- | --- |
| `body` | Review Body | The review's summary. |
| `url` | Review URL | The review's URL, such as `https://github.com/owner/repo/pull/123#pullrequestreview-456`. |
| `repo` | Repository | The repository of the reviewed pull request, such as `owner/repo`. |
| `mention` | Mention | Each username @-mentioned in the summary, lowercased, such as `octocat` for `@Octocat`. |
| `user` | User | The username of the reviewer. |

### `issue_opened`

**GitHub: Issue Opened.** An issue is opened.

| Attribute | Label | Value |
| --- | --- | --- |
| `body` | Issue Body | The issue's description. |
| `url` | Issue URL | The issue's URL, such as `https://github.com/owner/repo/issues/123`. |
| `repo` | Repository | The repository the issue was opened in, such as `owner/repo`. |
| `user` | User | The username of who opened it. |

### `issue_closed`

**GitHub: Issue Closed.** An issue is closed.

| Attribute | Label | Value |
| --- | --- | --- |
| `body` | Issue Body | The issue's description. |
| `url` | Issue URL | The issue's URL. |
| `repo` | Repository | The repository of the closed issue, such as `owner/repo`. |
| `state` | Close Reason | Why it was closed, as GitHub reports it: `completed`, `not_planned` or `duplicate`. Absent when GitHub gives no reason. |
| `user` | User | The username of who closed it. |

### `issue_assigned`

**GitHub: Issue Assigned.** An issue is assigned to someone.

| Attribute | Label | Value |
| --- | --- | --- |
| `body` | Issue Body | The issue's description. |
| `url` | Issue URL | The issue's URL, such as `https://github.com/owner/repo/issues/123`. |
| `repo` | Repository | The repository of the assigned issue, such as `owner/repo`. |
| `assignee` | Assignee | The username newly assigned. |
| `user` | User | The username of who assigned it. |

### `pull_request_assigned`

**GitHub: PR Assigned.** A pull request is assigned to someone.

| Attribute | Label | Value |
| --- | --- | --- |
| `body` | PR Body | The pull request's description. |
| `url` | PR URL | The pull request's URL, such as `https://github.com/owner/repo/pull/123`. |
| `repo` | Repository | The repository of the assigned pull request, such as `owner/repo`. |
| `assignee` | Assignee | The username newly assigned. |
| `user` | User | The username of who assigned it. |

### `pull_request_review_requested`

**GitHub: PR Review Requested.** Someone is asked to review a pull request.
Requesting several reviewers sends one event per reviewer. A review requested
from a team sends no event.

| Attribute | Label | Value |
| --- | --- | --- |
| `body` | PR Body | The pull request's description. |
| `url` | PR URL | The pull request's URL, such as `https://github.com/owner/repo/pull/123`. |
| `repo` | Repository | The repository of the pull request, such as `owner/repo`. |
| `reviewer` | Reviewer | The username whose review is requested. |
| `user` | User | The username of who requested it. |

### `pull_request_opened`

**GitHub: PR Opened.** A pull request is opened.

| Attribute | Label | Value |
| --- | --- | --- |
| `body` | PR Description | The pull request's description. |
| `url` | PR URL | The pull request's URL. |
| `repo` | Repository | The repository the pull request was opened in, such as `owner/repo`. |
| `user` | User | The username of who opened it. |

### `pull_request_closed`

**GitHub: PR Closed.** A pull request is closed, with or without merging.

| Attribute | Label | Value |
| --- | --- | --- |
| `body` | PR Description | The pull request's description. |
| `url` | PR URL | The pull request's URL. |
| `repo` | Repository | The repository of the closed pull request, such as `owner/repo`. |
| `state` | Merged or Closed | `merged` if it was merged, otherwise `closed`. |
| `user` | User | The username of who closed or merged it. |

### `pull_request_push`

**GitHub: PR Push.** Commits are pushed to an open pull request's head branch,
including a force push.

| Attribute | Label | Value |
| --- | --- | --- |
| `body` | PR Description | The pull request's description. |
| `url` | PR URL | The pull request's URL. |
| `repo` | Repository | The repository of the pull request, such as `owner/repo`. |
| `branch` | Branch | The pull request's head branch, which the commits were pushed to. |
| `user` | User | The username of who pushed. |

The event also carries, for the agent but not for conditions, the commit SHAs
of the head branch before and after the push (`before`, `after`).

### `issue_label_added`

**GitHub: Issue Label Added.** A label is added to an issue. Adding several
labels sends one event per label.

| Attribute | Label | Value |
| --- | --- | --- |
| `body` | Issue Body | The issue's description. |
| `url` | Issue URL | The issue's URL, such as `https://github.com/owner/repo/issues/123`. |
| `repo` | Repository | The repository of the labelled issue, such as `owner/repo`. |
| `label` | Label | The label added. |
| `user` | User | The username of who added it. |

### `pull_request_label_added`

**GitHub: PR Label Added.** A label is added to a pull request. Adding several
labels sends one event per label.

| Attribute | Label | Value |
| --- | --- | --- |
| `body` | PR Body | The pull request's description. |
| `url` | PR URL | The pull request's URL, such as `https://github.com/owner/repo/pull/123`. |
| `repo` | Repository | The repository of the labelled pull request, such as `owner/repo`. |
| `label` | Label | The label added. |
| `user` | User | The username of who added it. |

### `push`

**GitHub: Push.** Commits are pushed to a branch, including a push that creates
the branch. Pushing a tag and deleting a branch send no event.

| Attribute | Label | Value |
| --- | --- | --- |
| `body` | Head Commit Message | The message of the push's newest commit. |
| `url` | Head Commit URL | The newest commit's URL, such as `https://github.com/owner/repo/commit/<sha>`. |
| `repo` | Repository | The repository pushed to, such as `owner/repo`. |
| `branch` | Branch | The branch pushed to, such as `master`, without `refs/heads/`. |
| `path` | Changed Path | Each file added, modified or removed by the push's commits. |
| `user` | User | The username of who pushed. |

Use `glob` to match `path`, such as `path glob internal/store/**`; the condition
holds when any changed file matches. `path` comes from the commits GitHub lists
in the delivery: a force push lists only the new commits, and a very large push
may list only some of them.

The event also carries, for the agent but not for conditions, the commit SHAs
before and after the push (`before`, `after`), the compare URL (`compare`),
whether it was a force push (`forced`) and the number of commits (`commits`).
The agent can diff `before` and `after` for the complete list of changed files.

### `check_run_completed`

**GitHub: Check Run Completed.** A check run finishes, whatever its conclusion.
A check run is one check reported through GitHub's Checks API: for GitHub
Actions, one job of a workflow run; other CI systems, such as CircleCI or
Buildkite, report theirs the same way.

| Attribute | Label | Value |
| --- | --- | --- |
| `body` | Check Output | The title and summary of the check's output, often empty for GitHub Actions. |
| `url` | Check Run URL | The check run's URL; for GitHub Actions, the job's, such as `https://github.com/owner/repo/actions/runs/123/job/456`. |
| `repo` | Repository | The repository the check ran in, such as `owner/repo`. |
| `branch` | Branch | The branch the check ran on, such as `master`. Absent for a commit pushed to a fork. |
| `conclusion` | Conclusion | How the check finished: `success`, `failure`, `cancelled`, `timed_out`, `action_required`, `neutral`, `skipped`, `stale` or `startup_failure`. |
| `check` | Check Name | The check's name; for GitHub Actions, the job's name, such as `test` or `build (linux, 1.26)`. |
| `app` | App | The GitHub App that reported the check, such as `github-actions` or `circleci-checks`. |
| `user` | User | The username GitHub attributes the run to. |

Every completed check sends this event, including the checks of a pull request
and the successful ones, so a trigger usually has a `conclusion` condition. To
match any failure, use `conclusion glob {failure,timed_out,startup_failure}`.
A matrix job's name carries its axes, so match `check` with `prefix` or `glob`,
such as `check glob build*`.

A condition on an absent attribute never holds, so a trigger with a `branch`
condition never matches a check of a commit pushed to a fork. A negated one,
such as `branch` does not equal `master`, always holds on such a check.

`user` is usually whoever pushed, but it is the bot when a bot pushed, including
an agent pushing as the GitHub App, and none of these are gritz members. A
trigger for this type, or a link kind's entry for it, must therefore be
[public](/concepts/agents/#members-and-public);
a `branch` condition keeps it to branches only people with push access to the
repository can update.

The event also carries, for the agent but not for conditions, the commit SHA
the check ran on (`head_sha`), the check run's page on GitHub
(`check_run_url`) and the page the CI system links for its details
(`details_url`).

### `pull_request_check_run_completed`

**GitHub: PR Check Run Completed.** A check run of an open pull request
finishes. It is sent alongside `check_run_completed`, once for each open pull
request in the same repository whose head is the commit the check ran on, with
the pull request's URL, so it reaches the tasks subscribed to that pull request.
A pull request opened from a fork gets none.

| Attribute | Label | Value |
| --- | --- | --- |
| `body` | Check Output | The title and summary of the check's output, often empty for GitHub Actions. |
| `url` | PR URL | The pull request's URL, such as `https://github.com/owner/repo/pull/123`. |
| `repo` | Repository | The repository the check ran in, such as `owner/repo`. |
| `branch` | Branch | The pull request's head branch. |
| `conclusion` | Conclusion | How the check finished, as for `check_run_completed`. |
| `check` | Check Name | The check's name, as for `check_run_completed`. |
| `app` | App | The GitHub App that reported the check. |
| `user` | User | The username GitHub attributes the run to. |

As with `check_run_completed`, use a `conclusion` condition to act only on
failures, and the trigger or the link kind's entry for it must be public. Its URL is the pull request's, so a trigger for it can link the created
task to the pull request.

The event carries the same extra details as `check_run_completed`, and the pull
request's number (`pull_request`).

## Jira

Source `atlassian`. People are identified by their Atlassian account ID, such as
`5b10ac8d82e05b22cc7d4ef5`. Enter the bare ID, not the `[~accountid:…]` form
Jira uses in comment text.

### `comment_created`

**Jira: Issue Comment.** A comment is added to an issue.

| Attribute | Label | Value |
| --- | --- | --- |
| `body` | Comment Body | The comment's text. |
| `url` | Comment URL | The comment's URL, such as `https://your-domain.atlassian.net/browse/PROJ-123?focusedCommentId=10001`. |
| `mention` | Mention | The account ID of each person @-mentioned in the comment. |
| `user` | User | The account ID of the commenter. |

### `issue_created`

**Jira: Issue Created.** An issue is created. Labels and an assignee set at
creation are on this event, not on `label_added` or `issue_assigned`.

| Attribute | Label | Value |
| --- | --- | --- |
| `body` | Issue Description | The issue's description. |
| `url` | Issue URL | The issue's URL. |
| `label` | Label | Each label the issue was created with. |
| `assignee` | Assignee | The account ID of the assignee it was created with. |
| `priority` | Priority | The name of the issue's priority, as Jira shows it, such as `Highest`. Absent when the issue has none. |
| `reporter` | Reporter | The account ID of the issue's reporter. Absent when the issue has none. |
| `user` | User | The account ID of who created it. |

### `label_added`

**Jira: Label Added.** One or more labels are added to an issue. Adding several
at once sends one event with all of them.

| Attribute | Label | Value |
| --- | --- | --- |
| `body` | Issue Description | The issue's description. |
| `url` | Issue URL | The issue's URL, such as `https://your-domain.atlassian.net/browse/PROJ-123`. |
| `label` | Label | Each label added. |
| `priority` | Priority | The name of the issue's priority, as Jira shows it, such as `Highest`. Absent when the issue has none. |
| `reporter` | Reporter | The account ID of the issue's reporter. Absent when the issue has none. |
| `user` | User | The account ID of who added them. |

### `issue_assigned`

**Jira: Issue Assigned.** An issue is assigned to someone.

| Attribute | Label | Value |
| --- | --- | --- |
| `body` | Issue Description | The issue's description. |
| `url` | Issue URL | The issue's URL. |
| `assignee` | Assignee | The account ID of the new assignee. |
| `priority` | Priority | The name of the issue's priority, as Jira shows it, such as `Highest`. Absent when the issue has none. |
| `reporter` | Reporter | The account ID of the issue's reporter. Absent when the issue has none. |
| `user` | User | The account ID of who assigned it. |

### `issue_status_changed`

**Jira: Issue Status Changed.** An issue moves from one status to another, such
as from **To Do** to **In Progress**.

| Attribute | Label | Value |
| --- | --- | --- |
| `body` | Issue Description | The issue's description. |
| `url` | Issue URL | The issue's URL. |
| `status` | Status | The name of the status it moved to, as Jira shows it, such as `In Progress`. |
| `from` | Previous Status | The name of the status it moved from. |
| `priority` | Priority | The name of the issue's priority, as Jira shows it, such as `Highest`. Absent when the issue has none. |
| `reporter` | Reporter | The account ID of the issue's reporter. Absent when the issue has none. |
| `user` | User | The account ID of who changed the status. |

## PagerDuty

Source `pagerduty`. Every PagerDuty type is
[public](/concepts/agents/#members-and-public). Services, teams, escalation
policies and people are identified by their PagerDuty ID, such as `PF9KMXH`: the
last segment of the object's URL in PagerDuty.

### Incident events

Eight types are about a change to an incident, and share their attributes:

| Type | Label | Sent when |
| --- | --- | --- |
| `incident_triggered` | PagerDuty: Incident Triggered | An incident is triggered. |
| `incident_acknowledged` | PagerDuty: Incident Acknowledged | An incident is acknowledged. |
| `incident_unacknowledged` | PagerDuty: Incident Unacknowledged | An acknowledged incident returns to triggered, such as when its acknowledgement times out. |
| `incident_escalated` | PagerDuty: Incident Escalated | An incident is escalated, by a user or by its escalation policy. |
| `incident_reassigned` | PagerDuty: Incident Reassigned | An incident is reassigned. |
| `incident_priority_updated` | PagerDuty: Incident Priority Changed | An incident's priority changes. |
| `incident_resolved` | PagerDuty: Incident Resolved | An incident is resolved. |
| `incident_reopened` | PagerDuty: Incident Reopened | A resolved incident is reopened. |

| Attribute | Label | Value |
| --- | --- | --- |
| `body` | Incident Title | The incident's title. |
| `url` | Incident URL | The incident's URL, such as `https://your-subdomain.pagerduty.com/incidents/Q2X5ZR0JHSP1KR`. |
| `service` | Service | The ID of the incident's service. |
| `team` | Team | The ID of each team the incident belongs to. |
| `escalation_policy` | Escalation Policy | The ID of the incident's escalation policy. |
| `urgency` | Urgency | `high` or `low`. |
| `priority` | Priority | The name of the incident's priority, such as `P1`. Absent when it has none. |
| `assignee` | Assignee | The ID of each user the incident is assigned to. |
| `user` | User | The ID of the user who caused the event. Absent when no user did, such as for an incident triggered by a monitoring integration or escalated by its escalation policy. |

The status is in the type, so there is no attribute for it. The event also
carries, for the agent but not for conditions, the incident's `number`, `title`,
`status`, `service` name, `urgency`, `priority`, `assignees` names and
`incident_key`.

### `incident_annotated`

**PagerDuty: Incident Note.** A note is added to an incident.

| Attribute | Label | Value |
| --- | --- | --- |
| `body` | Note | The note's text. |
| `url` | Incident URL | The URL of the incident the note was added to. |
| `user` | User | The ID of the user who added the note. Absent when no user did. |

A note doesn't carry its incident's service, team or urgency. The event also
carries the incident's `title`, for the agent.

## A2A

Source `a2a`: messages and cancels from clients of an agent published over
[A2A](/integrations/a2a/). They have no author, so both types are
[public](/concepts/agents/#members-and-public): a trigger or a link kind's event
type on them must be public. Only the triggers of the agent the client called
match them; any task with a link to the context can receive them. Their
details carry the A2A task's `a2a_task_id` and the `context_id`, for the agent.

### `message`

**A2A: Message.** A client sent a message, starting a new A2A task or
continuing one. Its description is `A2A message`.

| Attribute | Label | Value |
| --- | --- | --- |
| `body` | Message | The message's text, its text parts joined with blank lines. |
| `url` | Context URN | The context's URN, `urn:gritz:a2a:context:<contextId>`. |

### `cancel`

**A2A: Cancel.** A client cancelled an A2A task. Its description is
`A2A cancel`, and its text tells the agent to stop working on the A2A task.
Don't put a trigger on it: see [Publish an agent](/integrations/a2a/#1-publish-an-agent).

| Attribute | Label | Value |
| --- | --- | --- |
| `url` | Context URN | The URN of the cancelled A2A task's context, `urn:gritz:a2a:context:<contextId>`. |

gritz also writes `unreported` events to a task whose run ended without
reporting on an A2A task; see
[When the agent stops without reporting](/integrations/a2a/#when-the-agent-stops-without-reporting).
No trigger or link kind can select them.

## gritz

Source `gritz`: events gritz emits about its own resources. They come from gritz
itself, so they always count as a member's, and triggers and link kinds on them
have no **Public** switch.

### `schedule.fired`

**gritz: Schedule Fired.** One of the agent's
[schedules](/concepts/schedules/) fired, on its cron schedule or with **Fire
now**. Only the triggers of the schedule's own agent match it; any task with a
link to the schedule can receive it. Its description is `Schedule "<name>"
fired`, or `Schedule fired` for a schedule without a name.

| Attribute | Label | Value |
| --- | --- | --- |
| `url` | Schedule URL | The schedule's URL, `gritz://schedule/<id>`. |
| `name` | Name | The schedule's name. Empty for a schedule without one. |

## Link types

A link type is a kind of resource that a [link kind](/concepts/agents/#link-kinds)
subscribes to. An event type can be delivered through the link types its URL can
name, and only those: `push` names none, so it can create tasks through a trigger
but is never delivered to a subscribed task.

| Link type | Resource | Event types that can name it |
| --- | --- | --- |
| `github.issue` | A GitHub issue, `https://github.com/{owner}/{repo}/issues/{n}` | `issue_comment`, `issue_opened`, `issue_closed`, `issue_assigned`, `issue_label_added` |
| `github.pr` | A GitHub pull request, `https://github.com/{owner}/{repo}/pull/{n}` | `pull_request_comment`, `pull_request_review_comment`, `pull_request_review`, `pull_request_assigned`, `pull_request_review_requested`, `pull_request_opened`, `pull_request_closed`, `pull_request_push`, `pull_request_label_added`, `pull_request_check_run_completed` |
| `github.workflow_run` | A GitHub Actions workflow run, `https://github.com/{owner}/{repo}/actions/runs/{id}` | `check_run_completed` |
| `jira.issue` | A Jira issue, `https://{site}.atlassian.net/browse/{KEY}` | every Jira type |
| `pagerduty.incident` | A PagerDuty incident, `https://{subdomain}.pagerduty.com/incidents/{ID}` or `https://{subdomain}.eu.pagerduty.com/incidents/{ID}` | every PagerDuty type |
| `a2a.context` | An A2A context, `urn:gritz:a2a:context:{contextId}`, where the context ID is 1 to 128 letters, digits, `.`, `_` or `-` | `message`, `cancel` |
| `gritz.schedule` | One of the organisation's [schedules](/concepts/schedules/), `gritz://schedule/{id}` | `schedule.fired` |
| `custom.url` | A custom event's URL, exactly as sent | the [custom types](/integrations/custom-events/) that declare it |

## URLs and resources

The `url` attribute is the event's own URL, as listed above, so a `url`
condition sees the comment's or review's URL, with its fragment or query string.
Every GitHub event has `repo`, so `repo equals owner/repo` scopes a trigger to
one repository. Use `prefix` to scope one to a Jira project:
`url prefix https://your-domain.atlassian.net/browse/PROJ-`. To scope a
PagerDuty trigger, use its `service` or `team` attribute.

To find subscribed tasks, gritz reduces the URL to the resource it belongs to,
in the forms above, so an event about a comment reaches the tasks subscribed to
its issue or pull request. A GitHub Actions job's URL reduces to its workflow
run, so every job and re-run of one workflow run reaches the tasks subscribed to
the run. A check run reported by another CI system names no workflow run, so it
reaches no subscribed task. A PagerDuty incident URL reduces to the incident,
without its query or any page after its ID, such as `/timeline`. The API's
incident URLs, on `api.pagerduty.com`, don't name the account, so they can't be
linked. See
[Subscriptions](/concepts/events-and-links/#subscriptions).
