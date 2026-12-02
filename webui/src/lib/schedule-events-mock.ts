// MOCK(schedule-events): frontend-only stand-ins for the schedule-events
// proposal (docs/src/content/docs/proposals/draft/schedule-events.md, PR
// #2535). The server knows none of this: the gritz link type and event type
// are merged into GetEventTypes' answer in the agent editor when it is given
// scheduleEvents, and the agents below only exist on /agents/schedule-mock.
import { create } from '@bufbuild/protobuf'
import { timestampFromDate } from '@bufbuild/protobuf/wkt'
import {
  type AgentSchedule,
  AgentScheduleSchema,
  type EventTypeDef,
  EventTypeDefSchema,
  type LinkTypeDef,
  LinkTypeDefSchema,
} from '@/gen/gritz/v1/gritz_pb'
import {
  type AgentFormValues,
  type ConditionDraft,
  emptyAgentValues,
  emptySchedule,
  type LinkKindDraft,
  type ScheduleDraft,
  type TriggerDraft,
} from '@/lib/agents'

export const GRITZ_SOURCE = 'gritz'
export const GRITZ_SCHEDULE = 'gritz.schedule'
export const SCHEDULE_FIRED = 'schedule.fired'
// The attribute of schedule.fired a trigger tells its agent's schedules apart by.
export const SCHEDULE_ATTR = 'schedule'

export const MOCK_LINK_TYPES: LinkTypeDef[] = [
  create(LinkTypeDefSchema, {
    name: GRITZ_SCHEDULE,
    source: GRITZ_SOURCE,
    label: 'gritz: Schedule',
  }),
]

// mockEventTypes is schedule.fired. schedules are the names of the edited
// agent's schedules, offered as the values of its schedule attribute: a
// trigger only matches the schedules of its own agent.
export function mockEventTypes(schedules: string[]): EventTypeDef[] {
  return [
    create(EventTypeDefSchema, {
      source: GRITZ_SOURCE,
      type: SCHEDULE_FIRED,
      label: 'gritz: Schedule fired',
      linkTypes: [GRITZ_SCHEDULE],
      attrs: [{ key: SCHEDULE_ATTR, label: 'Schedule', values: schedules }],
    }),
  ]
}

function isScheduleFired(t: { source: string; type: string }): boolean {
  return t.source === GRITZ_SOURCE && t.type === SCHEDULE_FIRED
}

const onSchedule = (name: string): ConditionDraft => ({
  attr: SCHEDULE_ATTR,
  op: 'equals',
  value: name,
  negate: false,
})

// scheduleTrigger is a trigger on schedule.fired. With no name it has no
// condition and creates a task on every occurrence of every schedule of the
// agent, which is what the editor adds with a schedule. With a name it is
// conditioned on that schedule, as the migration writes them.
export function scheduleTrigger(name?: string, prompt = ''): TriggerDraft {
  return {
    source: GRITZ_SOURCE,
    type: SCHEDULE_FIRED,
    conditions: name === undefined ? [] : [onSchedule(name)],
    public: false,
    yieldTo: '',
    link: '',
    prompt,
  }
}

// newSchedule is a schedule under a name no schedule of the agent has, since
// every schedule needs a name that is unique within its agent.
export function newSchedule(schedules: ScheduleDraft[]): ScheduleDraft {
  const taken = new Set(schedules.map((s) => s.name.trim()))
  let name = 'schedule'
  for (let n = 2; taken.has(name); n++) name = `schedule-${n}`
  return { ...emptySchedule(), name }
}

// holds reports whether a condition on the schedule attribute holds for the
// schedule named name. A glob is assumed to match.
function holds(c: ConditionDraft, name: string): boolean {
  if (c.attr !== SCHEDULE_ATTR) return false
  let ok = true
  if (c.op === 'equals') ok = name === c.value
  else if (c.op === 'prefix') ok = name.startsWith(c.value)
  else if (c.op === 'contains') ok = name.includes(c.value)
  return ok !== c.negate
}

// matchesSchedule reports whether trigger fires on an occurrence of the
// schedule named name.
function matchesSchedule(trigger: TriggerDraft, name: string): boolean {
  return isScheduleFired(trigger) && trigger.conditions.every((c) => holds(c, name))
}

// hasScheduleTrigger reports whether some trigger already creates a task on
// the schedule named name, so adding the schedule needs no new one.
export function hasScheduleTrigger(triggers: TriggerDraft[], name: string): boolean {
  return triggers.some((t) => matchesSchedule(t, name))
}

// orphanedTriggerIndexes are the positions of the schedule.fired triggers that
// match none of the schedules named names: the ones removed with the last
// schedule they fire on.
export function orphanedTriggerIndexes(triggers: TriggerDraft[], names: string[]): number[] {
  return triggers.flatMap((t, i) =>
    isScheduleFired(t) && !names.some((n) => matchesSchedule(t, n)) ? [i] : [],
  )
}

const renameIn = (conditions: ConditionDraft[], from: string, to: string) =>
  conditions.map((c) =>
    c.attr === SCHEDULE_ATTR && c.op === 'equals' && c.value === from ? { ...c, value: to } : c,
  )

// renameSchedule follows a schedule's rename in the conditions that name it
// exactly, on triggers and on link kind entries.
export function renameSchedule(values: AgentFormValues, from: string, to: string): AgentFormValues {
  return {
    ...values,
    triggers: values.triggers.map((t) =>
      isScheduleFired(t) ? { ...t, conditions: renameIn(t.conditions, from, to) } : t,
    ),
    links: values.links.map((l) =>
      l.type === GRITZ_SCHEDULE
        ? {
            ...l,
            autoLinks: l.autoLinks?.map((t) => (t === from ? to : t)),
            events: l.events.map((e) =>
              e.type === SCHEDULE_FIRED
                ? { ...e, conditions: renameIn(e.conditions, from, to) }
                : e,
            ),
          }
        : l,
    ),
  }
}

// unlinkSchedule drops the links on create that pointed at the
// schedule named name, for when the schedule is removed.
export function unlinkSchedule(links: LinkKindDraft[], name: string): LinkKindDraft[] {
  return links.map((l) =>
    l.type === GRITZ_SCHEDULE ? { ...l, autoLinks: l.autoLinks?.filter((t) => t !== name) } : l,
  )
}

// ScheduleRouting is what an occurrence of one schedule reaches.
export interface ScheduleRouting {
  // The position of the first trigger that matches it, the one that creates
  // the task; undefined when none does.
  trigger: number | undefined
  // The claims that trigger yields to.
  yieldTo: string
  // The agent's link kinds that deliver it to linked tasks.
  // auto is set when the kind links every task of the agent to the schedule
  // on create.
  kinds: { name: string; wake: boolean; auto: boolean }[]
}

// scheduleRouting works out what an occurrence of the schedule named name
// reaches in the draft.
export function scheduleRouting(values: AgentFormValues, name: string): ScheduleRouting {
  const trigger = values.triggers.findIndex((t) => matchesSchedule(t, name))
  const kinds = values.links.flatMap((l: LinkKindDraft) => {
    if (l.type !== GRITZ_SCHEDULE) return []
    const entry = l.events.find(
      (e) => e.type === SCHEDULE_FIRED && e.conditions.every((c) => holds(c, name)),
    )
    return entry
      ? [
          {
            name: l.kind.trim() || l.type,
            wake: entry.wake,
            auto: l.autoLinks?.includes(name) ?? false,
          },
        ]
      : []
  })
  return {
    trigger: trigger === -1 ? undefined : trigger,
    yieldTo: trigger === -1 ? '' : values.triggers[trigger].yieldTo.trim(),
    kinds,
  }
}

// scheduleNamesError returns why the draft's schedule names can't be saved,
// or null.
export function scheduleNamesError(schedules: ScheduleDraft[]): string | null {
  const names = schedules.map((s) => s.name.trim())
  if (names.some((n) => n === '')) return 'Every schedule needs a name.'
  const dup = names.find((n, i) => names.indexOf(n) !== i)
  if (dup) return `Schedule "${dup}" is defined twice; schedule names are unique within an agent.`
  return null
}

// at is the time of day hour:00, days from today, so the run state agrees
// with the mock schedules' cron expressions.
const at = (days: number, hour: number) => {
  const d = new Date()
  d.setDate(d.getDate() + days)
  d.setHours(hour, 0, 0, 0)
  return timestampFromDate(d)
}
// The nightly schedule's last and next occurrence, at 03:00.
const lastNight = () => at(new Date().getHours() >= 3 ? 0 : -1, 3)
const nextNight = () => at(new Date().getHours() >= 3 ? 1 : 0, 3)

const schedule = (id: string, name: string, cronExpr: string, enabled = true): ScheduleDraft => ({
  id,
  name,
  cronExpr,
  timezone: 'America/Toronto',
  enabled,
  prompt: '',
})

const githubTrigger: TriggerDraft = {
  source: 'github',
  type: 'issue_assigned',
  conditions: [{ attr: 'assignee', op: 'equals', value: 'icholy-bot', negate: false }],
  public: false,
  yieldTo: '',
  link: '',
  prompt: '',
}

const base: AgentFormValues = {
  ...emptyAgentValues(),
  name: 'Nightly Deps',
  runner: 'mock',
  workspace: 'gritz',
  prompt: 'Keep the dependencies of this repository current.',
}

const nightlyPrompt = 'Check for outdated dependencies and open one PR.'

export interface MockAgent {
  label: string
  note: string
  values: AgentFormValues
  saved: AgentSchedule[]
}

// MOCK_AGENTS are one agent in the three states the proposal describes, by
// search-param name.
export const MOCK_AGENTS: Record<string, MockAgent> = {
  migrated: {
    label: 'As migrated',
    note: 'What the migration leaves: one prepended trigger per schedule, no link and no yield_to, so occurrences run side by side.',
    values: {
      ...base,
      schedules: [
        schedule('7', 'nightly', '0 3 * * *'),
        schedule('8', 'weekly-audit', '0 9 * * 1'),
      ],
      triggers: [
        scheduleTrigger('nightly', nightlyPrompt),
        scheduleTrigger('weekly-audit', 'Audit the lockfiles for known vulnerabilities.'),
        githubTrigger,
      ],
    },
    saved: [
      create(AgentScheduleSchema, {
        id: 7n,
        nextRunAt: nextNight(),
        lastRunAt: lastNight(),
        lastTaskId: 42n,
      }),
      create(AgentScheduleSchema, {
        id: 8n,
        nextRunAt: at(5, 9),
        lastRunAt: at(-2, 9),
        lastTaskId: 37n,
      }),
    ],
  },
  skip: {
    label: 'Skip while running',
    note: 'The trigger links its task to the schedule with claim owner and yields to it: no task is created while the last one is unarchived.',
    values: {
      ...base,
      schedules: [schedule('7', 'nightly', '0 3 * * *')],
      triggers: [
        {
          ...scheduleTrigger('nightly', nightlyPrompt),
          link: 'schedule',
          yieldTo: 'owner',
        },
      ],
      links: [
        {
          type: GRITZ_SCHEDULE,
          kind: 'schedule',
          claim: 'owner',
          description: 'The schedule that started this task.',
          events: [],
        },
      ],
    },
    saved: [
      // The last occurrence yielded: it ran, and created no task.
      create(AgentScheduleSchema, { id: 7n, nextRunAt: nextNight(), lastRunAt: lastNight() }),
    ],
  },
  wake: {
    label: 'Wake one task',
    note: 'The kind also delivers schedule.fired with wake: the task that holds the claim is woken on every occurrence instead.',
    values: {
      ...base,
      schedules: [schedule('7', 'nightly', '0 3 * * *')],
      triggers: [
        {
          ...scheduleTrigger('nightly', nightlyPrompt),
          link: 'schedule',
          yieldTo: 'owner',
        },
      ],
      links: [
        {
          type: GRITZ_SCHEDULE,
          kind: 'schedule',
          claim: 'owner',
          description: 'The schedule that started this task.',
          events: [{ type: SCHEDULE_FIRED, conditions: [], public: false, wake: true }],
        },
      ],
    },
    saved: [
      // The last occurrence woke the linked task: the trigger created none.
      create(AgentScheduleSchema, { id: 7n, nextRunAt: nextNight(), lastRunAt: lastNight() }),
    ],
  },
  linked: {
    label: 'Woken, not created',
    note: 'A GitHub trigger creates the tasks. The schedule link kind links each one to the schedule on create, so every occurrence wakes them. No trigger fires on the schedule.',
    values: {
      ...base,
      name: 'Issue Implementer',
      prompt: 'Implement the issue and open a pull request.',
      schedules: [schedule('7', 'nightly', '0 3 * * *')],
      triggers: [
        {
          ...githubTrigger,
          link: 'github.issue',
          prompt: 'On each nightly wake, rebase the pull request and fix what CI reports.',
        },
      ],
      links: [
        {
          type: 'github.issue',
          kind: '',
          claim: 'owner',
          description: '',
          events: [{ type: 'issue_comment', conditions: [], public: false, wake: true }],
        },
        {
          type: GRITZ_SCHEDULE,
          kind: 'schedule',
          claim: '',
          description: 'The nightly clock every task of this agent is woken by.',
          events: [{ type: SCHEDULE_FIRED, conditions: [], public: false, wake: true }],
          autoLinks: ['nightly'],
        },
      ],
    },
    saved: [
      // Occurrences only wake linked tasks: no trigger creates one.
      create(AgentScheduleSchema, { id: 7n, nextRunAt: nextNight(), lastRunAt: lastNight() }),
    ],
  },
}
