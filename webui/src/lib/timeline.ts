// Maps the task event stream (the `ListEventsByTask` RPC) into the flat
// `TimelineItem` shape the unified activity timeline renders. This replaces the
// throwaway mock-timeline data the prototype used (#918 / #947): the timeline is
// now wired to live events.
//
// Every event is a typed union over the `payload` oneof — the set arm IS the
// event type. The lane mapping is:
//   message     -> Messages (inbound to the agent, or outbound from it)
//   external    -> Events (an A2A "status" event is a line, like System)
//   lifecycle   -> System
//   link        -> Links
import { LifecycleKind } from '@/gen/gritz/v1/gritz_pb'
import type { Actor, Event, LifecyclePayload } from '@/gen/gritz/v1/gritz_pb'
import { timestampDate } from '@bufbuild/protobuf/wkt'

// A coarse category for a lifecycle event, used only to pick an icon and tone.
// The precise wording lives in the event's `summary` string.
export type LifecycleCategory =
  | 'created'
  | 'started'
  | 'restarted'
  | 'completed'
  | 'failed'
  | 'cancelled'
  | 'archived'
  | 'reset'
  | 'updated'

// A2APeer is the other side of an A2A task: a task of an agent of the org, or
// an outside A2A client, which has agent 0 and task 0.
export type A2APeer = { agentId: bigint; taskId: bigint }

// A single entry in the unified task timeline. The discriminated `kind` decides
// the visual treatment.
export type TimelineItem =
  | {
      kind: 'message'
      id: string
      at: Date
      text: string
      // False for the task's own messages (actor kind "task"), which render
      // under the agent's name.
      inbound: boolean
      // Who wrote an inbound message: the user's name or "Trigger"; empty for
      // the unspecified actor, and for the other side of an A2A task, which
      // peer names.
      author: string
      // The other side of the A2A task the message belongs to: who wrote an
      // inbound one, or who the task's own is addressed to.
      peer?: A2APeer
      // Writer-defined key/value context copied from MessagePayload.details,
      // e.g. the a2a_task_id of a message of an A2A task.
      details?: Record<string, string>
      wakes?: boolean
    }
  | {
      kind: 'external'
      id: string
      at: Date
      // The raw ExternalPayload.source string (e.g. "github", "jira"). Empty for
      // pre-existing events; the icon/label picker maps it, defaulting to a
      // generic "External" style.
      source: string
      description: string
      data?: string
      url?: string
      // Source-defined key/value context copied from ExternalPayload.details.
      // The map is opaque to the UI: it is rendered as raw key/value pairs, with
      // no knowledge of any particular key.
      details?: Record<string, string>
      // The event's type within its source, e.g. "issue_comment" or "cancel".
      type: string
      wakes?: boolean
    }
  | {
      kind: 'lifecycle'
      id: string
      at: Date
      category: LifecycleCategory
      summary: string
    }
  | {
      kind: 'link'
      id: string
      at: Date
      title: string
      url: string
      // Links carry no persisted source (LinkPayload has none), so it is
      // inferred from the URL via sourceFromUrl.
      source: string
      relevance?: string
      // The link's kind and claim; empty for a link stored without a kind.
      linkKind: string
      claim: string
      // Set on the event that disabled the link rather than created it.
      disabled: boolean
    }

// a2aEventTitle is the short title, for people, of an external event of source
// "a2a" with the given type: the server writes their descriptions for the
// agent. Unknown types keep their description. A "status" event has no title:
// it is a line (see a2aStatus).
export function a2aEventTitle(type: string, description: string): string {
  switch (type) {
    case 'cancel':
      return 'A2A task canceled'
    case 'unreported':
      return 'Agent reminded to report'
    case 'failed':
      return 'A2A task failed'
    default:
      return description
  }
}

// a2aStatus reads an A2A "status" event: an A2A task the task started ended
// with nobody's message, because the server failed it or a user canceled it.
// The details name the agent and task that had the work and the state it
// ended in, and the data is the server's reason, if it has one. Details are
// free-form strings, so a missing or malformed one is left out.
export function a2aStatus(
  details: Record<string, string> | undefined,
  data: string | undefined,
): { peer?: A2APeer; state: string; reason?: string; a2aTaskId?: string } {
  const id = /^[1-9]\d*$/
  const agentId = details?.agent_id ?? ''
  const taskId = details?.task_id ?? ''
  return {
    peer:
      id.test(agentId) && id.test(taskId)
        ? { agentId: BigInt(agentId), taskId: BigInt(taskId) }
        : undefined,
    state: details?.state || 'ended',
    reason: data || undefined,
    a2aTaskId: details?.a2a_task_id || undefined,
  }
}

// Hostname suffixes of Dynatrace SaaS and Managed environments. Self-hosted
// Managed instances on custom domains can't be recognized and stay 'other'.
const dynatraceHostSuffixes = [
  '.live.dynatrace.com',
  '.apps.dynatrace.com',
  '.dynatracelabs.com',
  '.dynatrace-managed.com',
]

// Infer the external service from a URL, returning a source string keyed the
// same way as the persisted ExternalPayload.source. Used for links, which carry
// no source field (LinkPayload has none), and for custom external events, whose
// persisted source is always "custom".
export function sourceFromUrl(url: string): string {
  if (url.startsWith('gritz://')) return 'gritz'
  if (/github\.com/i.test(url)) return 'github'
  if (/atlassian\.net|jira/i.test(url)) return 'jira'
  if (dynatraceHostSuffixes.some((suffix) => hostname(url).endsWith(suffix))) return 'dynatrace'
  if (isPagerDutyAccountHost(hostname(url))) return 'pagerduty'
  return 'other'
}

// linkTypeFromUrl infers the link type a URL would be linked as (github.pr,
// github.issue, github.workflow_run, jira.issue, pagerduty.incident,
// gritz.schedule), or '' when it isn't recognized. Links don't carry their type, only their kind, which an agent may
// name anything.
export function linkTypeFromUrl(url: string): string {
  switch (sourceFromUrl(url)) {
    case 'github':
      if (/\/pull\/\d+/.test(url)) return 'github.pr'
      if (/\/issues\/\d+/.test(url)) return 'github.issue'
      if (/\/actions\/runs\/\d+/.test(url)) return 'github.workflow_run'
      return ''
    case 'jira':
      return 'jira.issue'
    case 'pagerduty':
      return /^\/incidents\/[A-Z0-9]+(\/|$)/.test(pathname(url)) ? 'pagerduty.incident' : ''
    case 'gritz':
      return scheduleIdFromUrl(url) === undefined ? '' : 'gritz.schedule'
    default:
      return ''
  }
}

// scheduleIdFromUrl returns the ID of the schedule a gritz://schedule/<id> URL
// names, or undefined for any other URL.
export function scheduleIdFromUrl(url: string): bigint | undefined {
  const m = /^gritz:\/\/schedule\/([1-9]\d*)$/.exec(url)
  return m ? BigInt(m[1]) : undefined
}

// isPagerDutyAccountHost reports whether host is a PagerDuty account's web app,
// <subdomain>.pagerduty.com or <subdomain>.eu.pagerduty.com, rather than one of
// PagerDuty's own hosts (api., app., events.).
function isPagerDutyAccountHost(host: string): boolean {
  const m = /^([a-z0-9-]+)\.(?:eu\.)?pagerduty\.com$/.exec(host)
  return m !== null && !['api', 'app', 'events', 'eu', 'www'].includes(m[1])
}

// pathname returns the URL's path, or '' if it doesn't parse.
function pathname(url: string): string {
  try {
    return new URL(url).pathname
  } catch {
    return ''
  }
}

// hostname returns the URL's lowercased hostname, or '' if it doesn't parse.
function hostname(url: string): string {
  try {
    return new URL(url).hostname.toLowerCase()
  } catch {
    return ''
  }
}

// lifecycleSummary turns a lifecycle event into a readable activity line, e.g.
// "Created by icholy", "Created by trigger", "Cancelled", "Sandbox exited",
// "Sandbox failed: <message>". It mirrors the Go-side LifecyclePayload.Summary,
// minus the status transition the Go side appends to "Sandbox exited".
export function lifecycleSummary(p: LifecyclePayload): string {
  let s: string
  switch (p.kind) {
    case LifecycleKind.CREATED:
      s = 'Created'
      break
    case LifecycleKind.UPDATED:
      s = 'Updated'
      if (p.fields.length > 0) s += ` ${p.fields.join(', ')}`
      break
    case LifecycleKind.CANCELLED:
      s = 'Cancelled'
      break
    case LifecycleKind.RESTARTED:
      s = 'Restarted'
      break
    case LifecycleKind.ARCHIVED:
      s = 'Archived'
      break
    case LifecycleKind.UNARCHIVED:
      s = 'Unarchived'
      break
    case LifecycleKind.AUTO_ARCHIVED:
      s = 'Auto-archived'
      break
    case LifecycleKind.SANDBOX_STARTED:
      s = 'Sandbox started'
      break
    case LifecycleKind.SANDBOX_EXITED:
      s = 'Sandbox exited'
      break
    case LifecycleKind.SANDBOX_FAILED:
      s = 'Sandbox failed'
      if (p.message) s += `: ${p.message}`
      break
    case LifecycleKind.RESET_REQUESTED:
      s = 'Sandbox reset requested'
      break
    case LifecycleKind.SANDBOX_RESET:
      s = 'Sandbox reset'
      if (p.message) s += `: ${p.message}`
      break
    default:
      s = 'Lifecycle event'
  }
  if (p.actor?.kind === 'user' && p.actor.name) s += ` by ${p.actor.name}`
  else if (p.actor?.kind === 'router') s += ' by trigger'
  else if (p.actor?.kind === 'task') s += ' by task'
  return s
}

// messageAuthor names the writer of an inbound message for its timeline
// header: the user's name or "Trigger"; empty for the unspecified actor, and
// for an a2a actor, which a2aPeer reads.
function messageAuthor(actor: Actor | undefined): string {
  switch (actor?.kind) {
    case 'user':
      return actor.name
    case 'router':
      return 'Trigger'
    default:
      return ''
  }
}

// a2aPeer is the other side of an A2A task an a2a actor names; undefined for
// any other actor.
function a2aPeer(actor: Actor | undefined): A2APeer | undefined {
  return actor?.kind === 'a2a' ? { agentId: actor.agentId, taskId: actor.taskId } : undefined
}

// Pick a coarse category for icon/tone selection.
function lifecycleCategory(p: LifecyclePayload): LifecycleCategory {
  switch (p.kind) {
    case LifecycleKind.CREATED:
      return 'created'
    case LifecycleKind.SANDBOX_STARTED:
      return 'started'
    case LifecycleKind.RESTARTED:
      return 'restarted'
    case LifecycleKind.SANDBOX_EXITED:
      return p.toStatus === 'failed' ? 'failed' : 'completed'
    case LifecycleKind.SANDBOX_FAILED:
      return 'failed'
    case LifecycleKind.CANCELLED:
      return 'cancelled'
    case LifecycleKind.ARCHIVED:
    case LifecycleKind.UNARCHIVED:
    case LifecycleKind.AUTO_ARCHIVED:
      return 'archived'
    case LifecycleKind.SANDBOX_RESET:
      return 'reset'
    default:
      return 'updated'
  }
}

// eventsToTimeline projects the task's event stream into timeline items. Events
// arrive in chronological stream order (ORDER BY id), which is preserved.
// Command events, the deprecated instruction and report arms (never served:
// the server converts them) and an event with no arm set are skipped.
export function eventsToTimeline(events: Event[]): TimelineItem[] {
  const items: TimelineItem[] = []
  for (const e of events) {
    const id = String(e.id)
    const at = e.createdAt ? timestampDate(e.createdAt) : new Date(0)
    switch (e.payload.case) {
      case 'message': {
        const v = e.payload.value
        const inbound = v.actor?.kind !== 'task'
        items.push({
          kind: 'message',
          id,
          at,
          text: v.text,
          inbound,
          author: messageAuthor(v.actor),
          peer: a2aPeer(inbound ? v.actor : v.to),
          details: Object.keys(v.details).length > 0 ? v.details : undefined,
          wakes: e.wake,
        })
        break
      }
      case 'external': {
        const v = e.payload.value
        items.push({
          kind: 'external',
          id,
          at,
          // Keep the persisted source as is; ExternalRow styles "custom" events by
          // their URL instead. Empty (for pre-existing events) maps to the
          // generic "External" style.
          source: v.source,
          description: v.description,
          data: v.data || undefined,
          url: v.url || undefined,
          details: Object.keys(v.details).length > 0 ? v.details : undefined,
          type: v.type,
          wakes: e.wake,
        })
        break
      }
      case 'lifecycle': {
        const v = e.payload.value
        items.push({
          kind: 'lifecycle',
          id,
          at,
          category: lifecycleCategory(v),
          summary: lifecycleSummary(v),
        })
        break
      }
      case 'link': {
        const v = e.payload.value
        items.push({
          kind: 'link',
          id,
          at,
          title: v.title || v.url,
          url: v.url,
          source: sourceFromUrl(v.url),
          relevance: v.relevance || undefined,
          linkKind: v.kind,
          claim: v.claim,
          disabled: v.disabled,
        })
        break
      }
      // Command events drive the runner; they are not history.
      case 'command':
        break
    }
  }
  return items
}
