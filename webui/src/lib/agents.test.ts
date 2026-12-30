import { create } from '@bufbuild/protobuf'
import { describe, it, expect } from 'vitest'
import { AgentSchema } from '@/gen/gritz/v1/gritz_pb'
import {
  agentCloneValues,
  agentFormError,
  agentFormValues,
  buildAgent,
  emptyAgentValues,
  emptyLinkKind,
  emptySchedule,
  scheduleUrl,
  withoutAutolink,
} from './agents'

const agent = create(AgentSchema, {
  id: 42n,
  name: 'implementer',
  runner: 'local',
  workspace: 'gritz',
  prompt: 'Do the thing.',
  autoArchive: { seconds: 3600n },
  variables: { BRANCH: 'main' },
  features: ['github', 'jira'],
  monogramHue: 205,
  monogramText: '🦊',
  a2a: true,
  a2aAgents: [42n, 7n],
  triggers: [
    {
      source: 'github',
      type: 'issue_comment',
      conditions: [{ attr: 'body', op: 'contains', value: '/gritz' }],
      yieldTo: ['owner'],
      link: 'github.pr',
    },
  ],
  links: [
    {
      type: 'github.pr',
      kind: 'github.pr',
      claim: 'owner',
      events: [{ type: 'pull_request_review', wake: true }],
      autolink: ['https://github.com/acme/app/pull/1'],
    },
    {
      type: 'gritz.schedule',
      kind: 'schedule',
      events: [{ type: 'schedule.fired', wake: true }],
      autolink: ['gritz://schedule/7', 'gritz://schedule/8'],
    },
  ],
  schedules: [
    {
      id: 7n,
      name: 'nightly',
      cronExpr: '0 3 * * *',
      timezone: 'UTC',
      enabled: true,
      lastTaskId: 99n,
    },
    { id: 8n, name: '', cronExpr: '@hourly', timezone: 'UTC', enabled: true },
  ],
})

describe('agentFormValues', () => {
  it('round-trips through buildAgent', () => {
    const built = buildAgent(agentFormValues(agent), agent.id)
    expect(built.links).toEqual(agent.links)
    expect(built.a2a).toBe(true)
    expect(built.a2aAgents).toEqual([42n, 7n])
    expect(built.schedules.map((s) => [s.id, s.ref])).toEqual([
      [7n, ''],
      [8n, ''],
    ])
  })
})

describe('a2aAgents', () => {
  it('is empty for a new agent', () => {
    expect(emptyAgentValues().a2aAgents).toEqual([])
    expect(buildAgent(emptyAgentValues(), 0n).a2aAgents).toEqual([])
  })

  it('is held as decimal IDs, so the draft compares as JSON', () => {
    const values = agentFormValues(agent)
    expect(values.a2aAgents).toEqual(['42', '7'])
    const edited = { ...values, a2aAgents: ['42'] }
    expect(JSON.stringify(edited)).not.toBe(JSON.stringify(values))
    expect(buildAgent(edited, agent.id).a2aAgents).toEqual([42n])
  })
})

describe('agentCloneValues', () => {
  it('copies the agent under a new name, with new schedules', () => {
    const original = agentFormValues(agent)
    const clone = agentCloneValues(agent)
    const [a, b] = clone.schedules
    expect(a.ref).not.toBe('')
    expect(b.ref).not.toBe('')
    expect(a.ref).not.toBe(b.ref)
    expect(clone).toEqual({
      ...original,
      name: 'implementer (copy)',
      schedules: [
        { ...original.schedules[0], id: '', ref: a.ref },
        { ...original.schedules[1], id: '', ref: b.ref },
      ],
      links: [
        original.links[0],
        {
          ...original.links[1],
          autolink: [`gritz://reference/${a.ref}`, `gritz://reference/${b.ref}`],
        },
      ],
    })
  })

  it('builds an agent that CreateAgent adds anew', () => {
    const built = buildAgent(agentCloneValues(agent), 0n)
    expect(built.id).toBe(0n)
    expect(built.name).toBe('implementer (copy)')
    expect(built.schedules).toHaveLength(2)
    expect(built.schedules[0].id).toBe(0n)
    expect(built.schedules[0].lastTaskId).toBe(0n)
    expect(built.schedules[0].cronExpr).toBe('0 3 * * *')
    // Each copied schedule is sent with its ref, and the kind autolinks the
    // copies by reference.
    const refs = built.schedules.map((s) => s.ref)
    expect(built.links[1].autolink).toEqual(refs.map((r) => `gritz://reference/${r}`))
    expect(built.triggers).toEqual(agent.triggers)
    expect(built.links[0]).toEqual(agent.links[0])
    expect(built.features).toEqual(agent.features)
    expect(built.variables).toEqual(agent.variables)
    expect(built.autoArchive?.seconds).toBe(3600n)
    expect(built.monogramHue).toBe(205)
    expect(built.monogramText).toBe('🦊')
  })
})

describe('buildAgent', () => {
  it('leaves an uncustomised monogram unset', () => {
    const values = agentFormValues(create(AgentSchema, { name: 'plain' }))
    expect(values.monogram).toEqual({ hue: undefined, emoji: '' })
    const built = buildAgent(values, 1n)
    expect(built.monogramHue).toBeUndefined()
    expect(built.monogramText).toBe('')
  })
})

describe('new schedules', () => {
  it('are autolinked by reference in the save that adds them', () => {
    const values = agentFormValues(agent)
    const added = emptySchedule()
    const built = buildAgent(
      {
        ...values,
        schedules: [...values.schedules, added],
        links: [
          ...values.links,
          {
            ...emptyLinkKind,
            type: 'gritz.schedule',
            kind: 'clock',
            autolink: [scheduleUrl(added)],
          },
        ],
      },
      agent.id,
    )
    expect(added.ref).not.toBe('')
    expect(emptySchedule().ref).not.toBe(added.ref)
    expect(built.schedules[2].id).toBe(0n)
    expect(built.schedules[2].ref).toBe(added.ref)
    expect(built.links[2].autolink).toEqual([`gritz://reference/${added.ref}`])
  })
})

describe('withoutAutolink', () => {
  it('drops a removed schedule from every kind', () => {
    const { links, schedules } = agentFormValues(agent)
    expect(withoutAutolink(links, scheduleUrl(schedules[0]))).toEqual([
      links[0],
      { ...links[1], autolink: ['gritz://schedule/8'] },
    ])
  })
})

describe('agentFormError', () => {
  it('rejects an empty autolink row', () => {
    const values = agentFormValues(agent)
    values.links[0].autolink.push(' ')
    expect(agentFormError(values)).toBe('Every autolink entry needs a URL.')
  })
})
