import { create } from '@bufbuild/protobuf'
import { describe, it, expect } from 'vitest'
import { A2ATaskSchema } from '@/gen/gritz/v1/gritz_pb'
import { a2aRelation, a2aTaskTitle } from './a2a'

describe('a2aTaskTitle', () => {
  const title = (firstMessage: string) => a2aTaskTitle(create(A2ATaskSchema, { firstMessage }))

  it('is the message when it is one short line', () => {
    expect(title('Fix the bug.')).toBe('Fix the bug.')
  })

  it('is the first non-blank line, trimmed', () => {
    expect(title('\n  \n  Fix the bug.  \nIt is in main.go.')).toBe('Fix the bug.')
  })

  it('cuts a long line with an ellipsis', () => {
    expect(title('x'.repeat(150))).toBe('x'.repeat(99) + '…')
  })

  it('is empty for an empty or blank message', () => {
    expect(title('')).toBe('')
    expect(title(' \n\t')).toBe('')
  })
})

describe('a2aRelation', () => {
  it('is child for an A2A task the task sent', () => {
    const sent = create(A2ATaskSchema, { taskId: 8n, callerTaskId: 7n })
    expect(a2aRelation(sent, 7n)).toBe('child')
  })

  it('is parent for an A2A task the task serves for another task', () => {
    const served = create(A2ATaskSchema, { taskId: 8n, callerTaskId: 7n })
    expect(a2aRelation(served, 8n)).toBe('parent')
  })

  it('is client for an A2A task the task serves for an outside A2A client', () => {
    const served = create(A2ATaskSchema, { taskId: 8n })
    expect(a2aRelation(served, 8n)).toBe('client')
  })
})
