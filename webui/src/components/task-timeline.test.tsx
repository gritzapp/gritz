// @vitest-environment happy-dom
import { afterEach, describe, expect, it, vi } from 'vitest'
import { act } from 'react'
import { createRoot, type Root } from 'react-dom/client'
import { create } from '@bufbuild/protobuf'
import { createRouterTransport } from '@connectrpc/connect'
import { TransportProvider } from '@connectrpc/connect-query'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import {
  ActorSchema,
  AgentSchema,
  EventSchema,
  GritzService,
  InstructionPayloadSchema,
  ListAgentsResponseSchema,
  MessagePayloadSchema,
  ReportPayloadSchema,
} from '@/gen/gritz/v1/gritz_pb'
import type { Event } from '@/gen/gritz/v1/gritz_pb'
import { eventsToTimeline } from '@/lib/timeline'
import { TaskTimeline } from './task-timeline'

let root: Root | undefined

afterEach(async () => {
  await act(async () => root?.unmount())
  root = undefined
})

async function render(events: Event[]): Promise<HTMLElement> {
  const transport = createRouterTransport(({ service }) => {
    service(GritzService, {
      listAgents: () =>
        create(ListAgentsResponseSchema, {
          agents: [create(AgentSchema, { id: 7n, name: 'reviewer' })],
        }),
    })
  })
  const container = document.createElement('div')
  await act(async () => {
    root = createRoot(container)
    root.render(
      <TransportProvider transport={transport}>
        <QueryClientProvider client={new QueryClient()}>
          <TaskTimeline items={eventsToTimeline(events)} agentId={7n} />
        </QueryClientProvider>
      </TransportProvider>,
    )
  })
  // Outbound messages and reports are headed by the agent's name, once the
  // agents have loaded.
  await vi.waitFor(() => act(async () => expect(container.textContent).toContain('reviewer')))
  return container
}

function message(text: string, kind: string, name = ''): Event {
  return create(EventSchema, {
    payload: {
      case: 'message',
      value: create(MessagePayloadSchema, { text, actor: create(ActorSchema, { kind, name }) }),
    },
  })
}

describe('TaskTimeline', () => {
  it('heads each message by its actor, beside instructions and reports', async () => {
    const events = [
      create(EventSchema, {
        payload: {
          case: 'instruction',
          value: create(InstructionPayloadSchema, { text: 'Fix it' }),
        },
      }),
      message('Review this PR', 'router'),
      message('Cover the wake path', 'user', 'alice'),
      message('keep going', ''),
      message('Opened the PR', 'task'),
      create(EventSchema, {
        payload: { case: 'report', value: create(ReportPayloadSchema, { content: 'Done' }) },
      }),
    ].map((e, i) => {
      e.id = BigInt(i + 1)
      return e
    })
    const container = await render(events)
    const rows = [...container.querySelectorAll('li')].map((li) => ({
      label: li.querySelector('.font-medium')?.textContent,
      text: li.querySelector('.prose')?.textContent,
      tinted: li.classList.contains('bg-secondary'),
    }))
    expect(rows).toEqual([
      { label: 'Instruction', text: 'Fix it', tinted: true },
      { label: 'Trigger', text: 'Review this PR', tinted: true },
      { label: 'alice', text: 'Cover the wake path', tinted: true },
      { label: '', text: 'keep going', tinted: true },
      { label: 'reviewer', text: 'Opened the PR', tinted: false },
      { label: 'reviewer', text: 'Done', tinted: false },
    ])
  })
})
