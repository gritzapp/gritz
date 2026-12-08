// Maps the task event stream (the `ListEventsByTask` RPC) into the flat
// `TimelineItem` shape the unified activity timeline renders. This replaces the
// throwaway mock-timeline data the prototype used (#918 / #947): the timeline is
// now wired to live events.
//
// Every event is a typed union over the `payload` oneof — the set arm IS the
// event type. The lane mapping is:
//   instruction -> Messages, from whoever added it
//   report      -> Messages, from the task's agent
//   external    -> Events
//   lifecycle   -> System
//   link        -> Links
import { LifecycleKind } from '@/gen/gritz/v1/gritz_pb'
import type { Event, LifecyclePayload } from '@/gen/gritz/v1/gritz_pb'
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

// MOCK: who sent a message. The event stream doesn't carry this yet, so
// eventsToTimeline infers it (see there).
export type MessageActor =
  | { kind: 'user'; name: string }
  // The task's own agent.
  | { kind: 'agent' }
  // A trigger's prompt, for a task an event created.
  | { kind: 'trigger' }
  | { kind: 'unknown' }

// sameActor reports whether two messages come from the same sender.
export function sameActor(a: MessageActor, b: MessageActor): boolean {
  return a.kind === b.kind && (a.kind !== 'user' || a.name === (b as typeof a).name)
}

// A single entry in the unified task timeline. The discriminated `kind` decides
// the visual treatment.
export type TimelineItem =
  | {
      // MOCK: an instruction or a report. Both are one event type in the new
      // model, told apart only by who sent them.
      kind: 'message'
      id: string
      at: Date
      actor: MessageActor
      text: string
      url?: string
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
      wakes?: boolean
      // MOCK: the event is the one a trigger created the task from.
      triggered?: boolean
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
  return s
}

// messageActor is the lifecycle event's actor as a message sender, or undefined
// when it names none.
function messageActor(p: LifecyclePayload): MessageActor | undefined {
  if (p.actor?.kind === 'user' && p.actor.name) return { kind: 'user', name: p.actor.name }
  if (p.actor?.kind === 'router') return { kind: 'trigger' }
  return undefined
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
// arrive in chronological stream order (ORDER BY id), which is preserved. Every
// arm of the `payload` oneof is handled; command events and an event with no
// arm set are skipped.
export function eventsToTimeline(events: Event[]): TimelineItem[] {
  const items: TimelineItem[] = []
  // MOCK: instructions whose sender isn't known yet. The server writes an
  // instruction before the lifecycle event that names who added it ("Created
  // by X", "Updated instructions by X"), so the next lifecycle event with an
  // actor claims them.
  let unclaimed: Extract<TimelineItem, { kind: 'message' }>[] = []
  // MOCK: the event a trigger creates a task from comes right before the
  // task's "Created by trigger".
  let lastExternal: Extract<TimelineItem, { kind: 'external' }> | undefined
  for (const e of events) {
    const id = String(e.id)
    const at = e.createdAt ? timestampDate(e.createdAt) : new Date(0)
    switch (e.payload.case) {
      case 'instruction': {
        const v = e.payload.value
        const item: TimelineItem = {
          kind: 'message',
          id,
          at,
          actor: { kind: 'unknown' },
          text: v.text,
          url: v.url || undefined,
          wakes: e.wake,
        }
        unclaimed.push(item)
        items.push(item)
        break
      }
      case 'external': {
        const v = e.payload.value
        lastExternal = {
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
          wakes: e.wake,
        }
        items.push(lastExternal)
        break
      }
      case 'report': {
        items.push({
          kind: 'message',
          id,
          at,
          actor: { kind: 'agent' },
          text: e.payload.value.content,
        })
        break
      }
      case 'lifecycle': {
        const v = e.payload.value
        const actor = messageActor(v)
        if (v.kind === LifecycleKind.CREATED && actor?.kind === 'trigger' && lastExternal) {
          lastExternal.triggered = true
        }
        if (actor) {
          for (const m of unclaimed) m.actor = actor
          const claimed = unclaimed.length > 0
          unclaimed = []
          // MOCK: an update that only added instructions (and so started the
          // task) says nothing the message doesn't: no "Updated" line.
          if (
            claimed &&
            v.kind === LifecycleKind.UPDATED &&
            v.fields.every((f) => f === 'instructions' || f === 'status')
          ) {
            break
          }
        }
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
