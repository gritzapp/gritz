import { describe, it, expect } from 'vitest'
import { create } from '@bufbuild/protobuf'
import {
  EventSchema,
  LifecycleKind,
  LifecyclePayloadSchema,
  LinkPayloadSchema,
  MessagePayloadSchema,
} from '@/gen/gritz/v1/gritz_pb'
import { eventsToTimeline, linkTypeFromUrl, scheduleIdFromUrl, sourceFromUrl } from './timeline'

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
})
