import { create } from '@bufbuild/protobuf'
import { createConnectQueryKey } from '@connectrpc/connect-query'
import { useQueryClient } from '@tanstack/react-query'
import { getAgent, listAgents } from '@/gen/gritz/v1/gritz-GritzService_connectquery'
import { type Agent, type AgentLink, AgentSchema, type EventTypeDef } from '@/gen/gritz/v1/gritz_pb'
import { autoArchiveSelectValue, durationFromAutoArchiveSelect } from '@/lib/duration'
import { browserTimezone, DEFAULT_CRON } from '@/lib/schedule'

// CONDITION_OPS are the operator choices for a condition, one row per choice:
// the ops the backend understands, then each negated. Comparisons are exact and
// case-sensitive; "glob" matches a path-style pattern against the whole value,
// and a negated condition holds exactly when the same condition without negate
// does not, including on an event that lacks the attribute — see RuleCondition
// in the proto. label is the choice in the editor's operator select, phrase
// the wording in a sentence such as "label is bug". This table is the only
// place operator wording lives.
export const CONDITION_OPS: readonly ConditionOp[] = [
  { op: 'equals', negate: false, label: 'equals', phrase: 'is' },
  { op: 'prefix', negate: false, label: 'starts with', phrase: 'starts with' },
  { op: 'contains', negate: false, label: 'contains', phrase: 'contains' },
  { op: 'glob', negate: false, label: 'matches glob', phrase: 'matches' },
  { op: 'equals', negate: true, label: 'does not equal', phrase: 'is not' },
  { op: 'prefix', negate: true, label: 'does not start with', phrase: 'does not start with' },
  { op: 'contains', negate: true, label: 'does not contain', phrase: 'does not contain' },
  { op: 'glob', negate: true, label: 'does not match glob', phrase: 'does not match' },
]

export interface ConditionOp {
  op: string
  negate: boolean
  label: string
  phrase: string
}

// findConditionOp returns the CONDITION_OPS row for a condition's op and
// negate, or undefined for an op the table doesn't list.
export function findConditionOp(c: { op: string; negate: boolean }): ConditionOp | undefined {
  return CONDITION_OPS.find((row) => row.op === c.op && row.negate === c.negate)
}

export interface ConditionDraft {
  attr: string
  op: string
  value: string
  negate: boolean
}

export interface TriggerDraft {
  source: string
  type: string
  conditions: ConditionDraft[]
  public: boolean
  // Claim names, comma-separated as typed.
  yieldTo: string
  // A link kind of the agent, or '' for none.
  link: string
  // An instruction after the agent's prompt, or '' for none.
  prompt: string
}

// LinkEventDraft is an event type a link kind delivers, with the conditions
// its events must meet, whether it delivers them from non-members, and whether
// delivering one starts the task.
export interface LinkEventDraft {
  type: string
  conditions: ConditionDraft[]
  public: boolean
  wake: boolean
}

export interface LinkKindDraft {
  type: string
  kind: string
  claim: string
  // Free text telling the agent's tasks what the kind is for.
  description: string
  // Event types of the link type's source; with none, the kind delivers
  // nothing.
  events: LinkEventDraft[]
}

// ScheduleDraft is a schedule as the agent editor edits it. id is the saved
// schedule's decimal ID, or '' for one the save adds; it is a string so the
// draft stays JSON-comparable.
export interface ScheduleDraft {
  id: string
  name: string
  cronExpr: string
  timezone: string
  enabled: boolean
}

// MonogramStyle is how an agent's monogram is customised. An undefined hue is
// the colour derived from the agent's name, and an empty emoji its initials.
export interface MonogramStyle {
  hue: number | undefined
  emoji: string
}

// agentMonogram is the AgentMonogram props that draw agent's monogram.
export function agentMonogram(agent: Pick<Agent, 'name' | 'monogramHue' | 'monogramText'>) {
  return { name: agent.name, hue: agent.monogramHue, emoji: agent.monogramText }
}

// AgentFormValues is the agent editor's draft. autoArchive is the auto-archive
// Select value (see autoArchiveSelectValue).
export interface AgentFormValues {
  name: string
  runner: string
  workspace: string
  prompt: string
  autoArchive: string
  variables: Record<string, string>
  // Feature names in the order they were checked, which is the order they
  // merge in: later wins.
  features: string[]
  monogram: MonogramStyle
  triggers: TriggerDraft[]
  schedules: ScheduleDraft[]
  links: LinkKindDraft[]
}

export function emptyAgentValues(): AgentFormValues {
  return {
    name: '',
    runner: '',
    workspace: '',
    prompt: '',
    autoArchive: autoArchiveSelectValue(undefined),
    variables: {},
    features: [],
    monogram: { hue: undefined, emoji: '' },
    triggers: [],
    schedules: [],
    links: [],
  }
}

export const emptyTrigger: TriggerDraft = {
  source: '',
  type: '',
  conditions: [],
  public: false,
  yieldTo: '',
  link: '',
  prompt: '',
}

// emptySchedule is a new schedule: a daily cron in the viewer's timezone,
// enabled, since a schedule is added to run.
export function emptySchedule(): ScheduleDraft {
  return {
    id: '',
    name: '',
    cronExpr: DEFAULT_CRON,
    timezone: browserTimezone(),
    enabled: true,
  }
}

export const emptyLinkKind: LinkKindDraft = {
  type: '',
  kind: '',
  claim: '',
  description: '',
  events: [],
}

export function agentFormValues(agent: Agent): AgentFormValues {
  return {
    name: agent.name,
    runner: agent.runner,
    workspace: agent.workspace,
    prompt: agent.prompt,
    autoArchive: autoArchiveSelectValue(agent.autoArchive),
    variables: { ...agent.variables },
    features: [...agent.features],
    monogram: { hue: agent.monogramHue, emoji: agent.monogramText },
    triggers: agent.triggers.map((t) => ({
      source: t.source,
      type: t.type,
      conditions: t.conditions.map((c) => ({
        attr: c.attr,
        op: c.op,
        value: c.value,
        negate: c.negate,
      })),
      public: t.public,
      yieldTo: t.yieldTo.join(', '),
      link: t.link,
      prompt: t.prompt,
    })),
    schedules: agent.schedules.map((s) => ({
      id: String(s.id),
      name: s.name,
      cronExpr: s.cronExpr,
      timezone: s.timezone,
      enabled: s.enabled,
    })),
    links: agent.links.map((l) => ({
      type: l.type,
      kind: l.kind,
      claim: l.claim,
      description: l.description,
      events: l.events.map((e) => ({
        type: e.type,
        conditions: e.conditions.map((c) => ({
          attr: c.attr,
          op: c.op,
          value: c.value,
          negate: c.negate,
        })),
        public: e.public,
        wake: e.wake,
      })),
    })),
  }
}

// agentCloneValues is the new-agent draft that copies agent: everything the
// editor edits, named "<name> (copy)". Its schedules lose their ids, so saving
// adds new ones rather than taking over the original's, and with them their
// run state.
export function agentCloneValues(agent: Agent): AgentFormValues {
  const values = agentFormValues(agent)
  return {
    ...values,
    name: `${agent.name} (copy)`,
    schedules: values.schedules.map((s) => ({ ...s, id: '' })),
  }
}

// buildAgent turns the draft into the Agent sent to CreateAgent (id 0) or
// UpdateAgent.
export function buildAgent(values: AgentFormValues, id: bigint): Agent {
  return create(AgentSchema, {
    id,
    name: values.name.trim(),
    runner: values.runner,
    workspace: values.workspace,
    prompt: values.prompt,
    autoArchive: durationFromAutoArchiveSelect(values.autoArchive),
    variables: values.variables,
    features: values.features,
    monogramHue: values.monogram.hue,
    monogramText: values.monogram.emoji,
    triggers: values.triggers.map((t) => ({
      source: t.source,
      type: t.type,
      conditions: t.conditions.map((c) => ({
        attr: c.attr,
        op: c.op,
        value: c.value,
        negate: c.negate,
      })),
      public: t.public,
      yieldTo: splitClaims(t.yieldTo),
      link: t.link,
      prompt: t.prompt,
    })),
    schedules: values.schedules.map((s) => ({
      id: s.id ? BigInt(s.id) : 0n,
      name: s.name.trim(),
      cronExpr: s.cronExpr.trim(),
      timezone: s.timezone,
      enabled: s.enabled,
    })),
    links: values.links.map((l) => ({
      type: l.type,
      kind: l.kind.trim(),
      claim: l.claim.trim(),
      description: l.description.trim(),
      events: l.events.map((e) => ({
        type: e.type,
        conditions: e.conditions.map((c) => ({
          attr: c.attr,
          op: c.op,
          value: c.value,
          negate: c.negate,
        })),
        public: e.public,
        wake: e.wake,
      })),
    })),
  })
}

// splitClaims parses a comma- or space-separated list of claim names.
export function splitClaims(s: string): string[] {
  return s.split(/[\s,]+/).filter((c) => c !== '')
}

// linkKindName is the name a link kind is referred to by: its kind, or its
// type when the kind is empty.
export function linkKindName(link: Pick<AgentLink, 'type' | 'kind'>): string {
  return link.kind.trim() || link.type
}

// linkEventTypes returns the event types that can be delivered through a link
// of linkType: those that declare it.
export function linkEventTypes(eventTypes: EventTypeDef[], linkType: string): EventTypeDef[] {
  return eventTypes.filter((t) => t.linkTypes.includes(linkType))
}

// triggerLinkKinds returns the agent's link kinds a trigger on eventType can
// give the task it creates: those whose type the event type declares.
export function triggerLinkKinds(
  links: LinkKindDraft[],
  eventType: EventTypeDef | undefined,
): string[] {
  if (!eventType) return []
  return links
    .filter((l) => l.type !== '' && eventType.linkTypes.includes(l.type))
    .map(linkKindName)
}

// The gritz source's schedule link type and the event a schedule emits on
// each occurrence.
export const GRITZ_SOURCE = 'gritz'
export const SCHEDULE_LINK_TYPE = 'gritz.schedule'
export const SCHEDULE_FIRED = 'schedule.fired'

// scheduleTrigger is the trigger adding a schedule adds: every schedule.fired
// of the agent, with no condition.
export const scheduleTrigger: TriggerDraft = {
  ...emptyTrigger,
  source: GRITZ_SOURCE,
  type: SCHEDULE_FIRED,
}

// scheduleAttr returns the values a schedule.fired of schedule carries for
// attr. A schedule the save hasn't added yet has no URL.
function scheduleAttr(schedule: ScheduleDraft, attr: string): string[] {
  switch (attr) {
    case 'schedule':
      return [schedule.name.trim()]
    case 'url':
      return [schedule.id ? `gritz://schedule/${schedule.id}` : '']
    default:
      return []
  }
}

// conditionsHold reports whether a schedule.fired of schedule satisfies every
// condition, as the server matches them.
function conditionsHold(conditions: ConditionDraft[], schedule: ScheduleDraft): boolean {
  return conditions.every((c) => {
    const matched = scheduleAttr(schedule, c.attr).some((v) => {
      switch (c.op) {
        case 'equals':
          return v === c.value
        case 'prefix':
          return v.startsWith(c.value)
        case 'contains':
          return v.includes(c.value)
        case 'glob':
          return globRegExp(c.value)?.test(v) ?? false
      }
      return false
    })
    return matched !== c.negate
  })
}

// globRegExp compiles a glob the way the server matches it: * and ? don't
// cross /, ** spans path segments, and [a-z] and {a,b} work as in a shell. It
// returns undefined for a pattern it can't compile.
function globRegExp(pattern: string): RegExp | undefined {
  const escape = (ch: string) => ch.replace(/[.*+?^${}()|[\]\\/]/g, '\\$&')
  let re = ''
  let braces = 0
  for (let i = 0; i < pattern.length; i++) {
    const ch = pattern[i]
    if (pattern.startsWith('**', i)) {
      re += '.*'
      i++
    } else if (ch === '*') re += '[^/]*'
    else if (ch === '?') re += '[^/]'
    else if (ch === '{') {
      re += '(?:'
      braces++
    } else if (ch === '}' && braces > 0) {
      re += ')'
      braces--
    } else if (ch === ',' && braces > 0) re += '|'
    else if (ch === '[') {
      const end = pattern.indexOf(']', i + 2)
      if (end === -1) return undefined
      re += `[${pattern.slice(i + 1, end).replace(/^!/, '^')}]`
      i = end
    } else if (ch === '\\' && i + 1 < pattern.length) re += escape(pattern[++i])
    else re += escape(ch)
  }
  try {
    return new RegExp(`^${re}$`)
  } catch {
    return undefined
  }
}

// triggerMatchesSchedule reports whether trigger matches a schedule.fired of
// schedule. An empty source or type is a wildcard, as on the server.
export function triggerMatchesSchedule(trigger: TriggerDraft, schedule: ScheduleDraft): boolean {
  if (trigger.source && trigger.source !== GRITZ_SOURCE) return false
  if (trigger.type && trigger.type !== SCHEDULE_FIRED) return false
  return conditionsHold(trigger.conditions, schedule)
}

// isScheduleTrigger reports whether trigger is on schedule.fired by name,
// rather than a wildcard that also matches it.
export function isScheduleTrigger(trigger: TriggerDraft): boolean {
  return trigger.source === GRITZ_SOURCE && trigger.type === SCHEDULE_FIRED
}

// ScheduleReach is what an occurrence of a schedule reaches: the index of the
// trigger that creates a task, -1 for none, and the link kinds that deliver
// the event to the tasks linked to the schedule.
export interface ScheduleReach {
  trigger: number
  links: { kind: string; wake: boolean }[]
}

// scheduleReach returns what an occurrence of schedule reaches under the
// draft: the first trigger that matches it, since the first match wins, and
// every link kind of the schedule's link type whose schedule.fired entry it
// satisfies.
export function scheduleReach(values: AgentFormValues, schedule: ScheduleDraft): ScheduleReach {
  const links: ScheduleReach['links'] = []
  for (const link of values.links) {
    if (link.type !== SCHEDULE_LINK_TYPE) continue
    const entry = link.events.find((e) => e.type === SCHEDULE_FIRED)
    if (entry && conditionsHold(entry.conditions, schedule)) {
      links.push({ kind: linkKindName(link), wake: entry.wake })
    }
  }
  return {
    trigger: values.triggers.findIndex((t) => triggerMatchesSchedule(t, schedule)),
    links,
  }
}

// agentFormError returns why the draft can't be saved, or null. The server
// validates the agent fully; this only catches incomplete rows and duplicate
// kinds before sending.
export function agentFormError(values: AgentFormValues): string | null {
  if (!values.name.trim()) return 'Name the agent.'
  if (!values.runner || !values.workspace) return 'Pick a runner and a workspace.'
  if (values.triggers.some((t) => !t.type)) return 'Every trigger needs an event type.'
  if (
    values.triggers.some((t) => t.conditions.some((c) => !c.attr)) ||
    values.links.some((l) => l.events.some((e) => e.conditions.some((c) => !c.attr)))
  ) {
    return 'Every condition needs an attribute.'
  }
  if (values.schedules.some((s) => !s.cronExpr.trim())) {
    return 'Every schedule needs a cron expression.'
  }
  if (values.links.some((l) => !l.type)) return 'Every link kind needs a link type.'
  const kinds = values.links.map(linkKindName)
  const dup = kinds.find((k, i) => kinds.indexOf(k) !== i)
  if (dup) return `Link kind "${dup}" is defined twice; give one of them a kind name.`
  return null
}

// useInvalidateAgents returns a function that refetches the cached agents. The
// server notifies agent changes too, but a page that navigates right after
// saving awaits this so the next page doesn't render the pre-save copy.
export function useInvalidateAgents(): () => Promise<void> {
  const qc = useQueryClient()
  return async () => {
    await Promise.all([
      qc.invalidateQueries({
        queryKey: createConnectQueryKey({ schema: listAgents, cardinality: 'finite' }),
      }),
      qc.invalidateQueries({
        queryKey: createConnectQueryKey({ schema: getAgent, cardinality: 'finite' }),
      }),
    ])
  }
}
