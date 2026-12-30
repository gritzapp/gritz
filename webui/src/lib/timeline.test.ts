import { describe, it, expect } from 'vitest'
import { create } from '@bufbuild/protobuf'
import {
  EventSchema,
  ExternalPayloadSchema,
  LifecycleKind,
  LifecyclePayloadSchema,
  LinkPayloadSchema,
  MessagePayloadSchema,
} from '@/gen/gritz/v1/gritz_pb'
import {
  a2aEventTitle,
  a2aStatus,
  eventsToTimeline,
  linkTypeFromUrl,
  scheduleIdFromUrl,
  sourceFromUrl,
} from './timeline'

describe('sourceFromUrl', () => {
  it('recognizes Dynatrace hosts', () => {
    expect(sourceFromUrl('https://abc12345.live.dynatrace.com/#problems')).toBe('dynatrace')
    expect(sourceFromUrl('https://abc12345.apps.dynatrace.com/ui/apps/problems')).toBe('dynatrace')
    expect(sourceFromUrl('https://abc12345.sprint.dynatracelabs.com/')).toBe('dynatrace')
    expect(sourceFromUrl('https://acme.dynatrace-managed.com/e/env-id/')).toBe('dynatrace')
  })

  it('matches the hostname, not a substring of the URL', () => {
    expect(sourceFromUrl('https://dynatrace.com.evil.example/')).toBe('other')
    expect(sourceFromUrl('https://abc.live.dynatrace.com.evil.example/')).toBe('other')
    expect(sourceFromUrl('https://example.com/?next=https://abc.live.dynatrace.com/')).toBe('other')
  })

  it('leaves non-Dynatrace URLs alone', () => {
    expect(sourceFromUrl('https://example.com/alerts/1')).toBe('other')
    expect(sourceFromUrl('not a url')).toBe('other')
  })
})

describe('PagerDuty URLs', () => {
  it('recognizes incidents in US and EU accounts', () => {
    for (const url of [
      'https://acme.pagerduty.com/incidents/Q1ABCD2EFGH3IJ',
      'https://acme.eu.pagerduty.com/incidents/Q1ABCD2EFGH3IJ/timeline',
    ]) {
      expect(sourceFromUrl(url)).toBe('pagerduty')
      expect(linkTypeFromUrl(url)).toBe('pagerduty.incident')
    }
  })

  it('rejects PagerDuty API and non-incident URLs', () => {
    expect(sourceFromUrl('https://api.pagerduty.com/incidents/Q1ABCD2EFGH3IJ')).toBe('other')
    expect(linkTypeFromUrl('https://api.pagerduty.com/incidents/Q1ABCD2EFGH3IJ')).toBe('')
    expect(linkTypeFromUrl('https://acme.pagerduty.com/service-directory/PF9KMXH')).toBe('')
    expect(sourceFromUrl('https://acme.pagerduty.com.evil.example/incidents/Q1')).toBe('other')
  })
})

describe('gritz URLs', () => {
  it('recognizes schedules', () => {
    expect(sourceFromUrl('gritz://schedule/42')).toBe('gritz')
    expect(linkTypeFromUrl('gritz://schedule/42')).toBe('gritz.schedule')
    expect(scheduleIdFromUrl('gritz://schedule/42')).toBe(42n)
  })

  it('rejects other URLs', () => {
    for (const url of ['gritz://schedule/', 'gritz://schedule/0', 'gritz://task/42']) {
      expect(linkTypeFromUrl(url)).toBe('')
      expect(scheduleIdFromUrl(url)).toBeUndefined()
    }
    expect(scheduleIdFromUrl('https://example.com/gritz://schedule/42')).toBeUndefined()
  })
})

describe('eventsToTimeline', () => {
  function lifecycleCategory(kind: LifecycleKind) {
    const event = create(EventSchema, {
      payload: { case: 'lifecycle', value: create(LifecyclePayloadSchema, { kind }) },
    })
    const [item] = eventsToTimeline([event])
    return item.kind === 'lifecycle' ? item.category : undefined
  }

  it('gives sandbox resets their own category', () => {
    expect(lifecycleCategory(LifecycleKind.SANDBOX_RESET)).toBe('reset')
    expect(lifecycleCategory(LifecycleKind.RESET_REQUESTED)).toBe('updated')
  })

  it('tells a disabled link from a created one', () => {
    const link = (disabled: boolean) =>
      create(EventSchema, {
        payload: {
          case: 'link',
          value: create(LinkPayloadSchema, { url: 'https://example.com/pr/1', disabled }),
        },
      })
    const items = eventsToTimeline([link(false), link(true)])
    expect(items.map((i) => i.kind === 'link' && i.disabled)).toEqual([false, true])
  })

  it('tells inbound messages by their author from outbound ones', () => {
    const message = (text: string, kind: string, name = '') =>
      create(EventSchema, {
        payload: {
          case: 'message',
          value: create(MessagePayloadSchema, { text, actor: { kind, name } }),
        },
      })
    const items = eventsToTimeline([
      message('Cover the wake path', 'user', 'alice'),
      message('Review this PR', 'router'),
      message('keep going', ''),
      message('Opened the PR', 'task'),
    ])
    expect(
      items.map(
        (i) => i.kind === 'message' && { inbound: i.inbound, author: i.author, text: i.text },
      ),
    ).toEqual([
      { inbound: true, author: 'alice', text: 'Cover the wake path' },
      { inbound: true, author: 'Trigger', text: 'Review this PR' },
      { inbound: true, author: '', text: 'keep going' },
      { inbound: false, author: '', text: 'Opened the PR' },
    ])
  })

  describe('A2A', () => {
    const id = '0193f1a2-7c4e-7b1a-9f3e-2d5c8a6b4e10'
    const message = (kind: string, details: Record<string, string>) =>
      create(EventSchema, {
        payload: {
          case: 'message',
          value: create(MessagePayloadSchema, { text: 'hi', actor: { kind }, details }),
        },
      })
    const external = (source: string, type: string, details: Record<string, string>) =>
      create(EventSchema, {
        payload: {
          case: 'external',
          value: create(ExternalPayloadSchema, {
            source,
            type,
            description: 'Your run ended without reporting on this A2A task (reminder 1 of 3)',
            data: 'Call update_a2a_task',
            url: 'urn:gritz:a2a:context:abc',
            details,
          }),
        },
      })

    it("names the A2A client as a message's author", () => {
      const [item] = eventsToTimeline([message('a2a', { a2a_task_id: id, context_id: 'abc' })])
      expect(item).toMatchObject({
        kind: 'message',
        inbound: true,
        author: 'A2A client',
        peer: { agent: '', taskId: 0n },
      })
    })

    it('names the agent and task on the other side of a call between tasks', () => {
      const peer = { kind: 'a2a', name: 'a2a-claude', taskId: 37849n }
      const items = eventsToTimeline([
        // What the other task wrote: its message, or its report.
        create(EventSchema, {
          wake: true,
          payload: {
            case: 'message',
            value: create(MessagePayloadSchema, {
              text: '1 + 1 = 2',
              actor: peer,
              details: { a2a_task_id: id, state: 'completed' },
            }),
          },
        }),
        // What this task wrote to it.
        create(EventSchema, {
          payload: {
            case: 'message',
            value: create(MessagePayloadSchema, {
              text: 'Please compute 1 + 1.',
              actor: { kind: 'task' },
              to: peer,
              details: { a2a_task_id: id },
            }),
          },
        }),
      ])
      expect(items).toMatchObject([
        {
          inbound: true,
          author: 'a2a-claude',
          peer: { agent: 'a2a-claude', taskId: 37849n },
          wakes: true,
        },
        { inbound: false, author: '', peer: { agent: 'a2a-claude', taskId: 37849n }, wakes: false },
      ])
    })

    it('has no peer for messages outside an A2A task', () => {
      const items = eventsToTimeline([message('user', {}), message('task', {})])
      expect(items.map((i) => i.kind === 'message' && i.peer)).toEqual([undefined, undefined])
    })

    it("keeps a message's details as they are", () => {
      const items = eventsToTimeline([
        message('task', { a2a_task_id: id, state: 'waiting' }),
        message('task', { a2a_task_id: id, state: 'no-such-state' }),
        message('task', { a2a_task_id: id }),
        message('user', {}),
      ])
      expect(items.map((i) => i.kind === 'message' && i.details)).toEqual([
        { a2a_task_id: id, state: 'waiting' },
        { a2a_task_id: id, state: 'no-such-state' },
        { a2a_task_id: id },
        undefined,
      ])
    })

    it("keeps an external event's type, text and details", () => {
      const [item] = eventsToTimeline([external('a2a', 'unreported', { a2a_task_id: id })])
      expect(item).toMatchObject({
        kind: 'external',
        source: 'a2a',
        type: 'unreported',
        description: 'Your run ended without reporting on this A2A task (reminder 1 of 3)',
        data: 'Call update_a2a_task',
        details: { a2a_task_id: id },
      })
    })

    it('titles the server events for people, keeping unknown ones as described', () => {
      expect(a2aEventTitle('cancel', 'A2A cancel')).toBe('A2A task canceled')
      expect(a2aEventTitle('unreported', 'Your run ended')).toBe('Agent reminded to report')
      expect(a2aEventTitle('failed', 'A2A task failed')).toBe('A2A task failed')
      expect(a2aEventTitle('', 'Something new')).toBe('Something new')
    })

    it('reads a status event as the agent and task whose work ended, and why', () => {
      expect(
        a2aStatus(
          { a2a_task_id: id, agent_name: 'a2a-claude', task_id: '37850', state: 'failed' },
          'the gritz task working on this failed',
        ),
      ).toEqual({
        peer: { agent: 'a2a-claude', taskId: 37850n },
        state: 'failed',
        reason: 'the gritz task working on this failed',
        a2aTaskId: id,
      })
      // A cancel has no reason.
      expect(a2aStatus({ agent_name: 'w', task_id: '7', state: 'canceled' }, undefined)).toEqual({
        peer: { agent: 'w', taskId: 7n },
        state: 'canceled',
        reason: undefined,
        a2aTaskId: undefined,
      })
    })

    it('reads a status event without the task, or with a malformed one, as it can', () => {
      expect(a2aStatus({ a2a_task_id: id, state: 'completed' }, 'Done.')).toEqual({
        peer: undefined,
        state: 'completed',
        reason: 'Done.',
        a2aTaskId: id,
      })
      expect(a2aStatus({ task_id: 'seven' }, undefined).peer).toBeUndefined()
      expect(a2aStatus(undefined, undefined)).toEqual({
        peer: undefined,
        state: 'ended',
        reason: undefined,
        a2aTaskId: undefined,
      })
    })
  })
})
