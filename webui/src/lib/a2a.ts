import { A2ATaskState, type A2ATask } from '@/gen/gritz/v1/gritz_pb'

// How often the A2A pages poll: A2A tasks have no change notifications, so
// polling is what keeps them live.
export const A2A_REFETCH_INTERVAL = 6000

// isA2ATaskOpen reports whether an A2A task's state can still change, and so
// whether it can be canceled: WORKING (waiting or not) and INPUT_REQUIRED.
export function isA2ATaskOpen(task: A2ATask): boolean {
  return (
    task.state === A2ATaskState.A2A_TASK_STATE_WORKING ||
    task.state === A2ATaskState.A2A_TASK_STATE_INPUT_REQUIRED
  )
}

// agentCardUrl is where A2A clients fetch the card of an agent with A2A on.
// The web UI is served by the server, so the page's origin is its public URL.
export function agentCardUrl(orgId: string, agentId: bigint): string {
  return `${window.location.origin}/a2a/${orgId}/${agentId}/.well-known/agent-card.json`
}

// A2A_TITLE_MAX_LENGTH is the most characters a2aTaskTitle keeps.
const A2A_TITLE_MAX_LENGTH = 100

// a2aTaskTitle is an A2A task's title: the first non-blank line of its
// client's first message, cut to A2A_TITLE_MAX_LENGTH characters with an
// ellipsis. It is empty when the message is, as for some older A2A tasks.
export function a2aTaskTitle(task: A2ATask): string {
  const line =
    task.firstMessage
      .split('\n')
      .map((l) => l.trim())
      .find((l) => l !== '') ?? ''
  const chars = Array.from(line)
  if (chars.length <= A2A_TITLE_MAX_LENGTH) return line
  return (
    chars
      .slice(0, A2A_TITLE_MAX_LENGTH - 1)
      .join('')
      .trimEnd() + '…'
  )
}

// A2ARelation is what the task on the other side of an A2A task is to a gritz
// task on one side of it: its child, which does work the task sent; its
// parent, which sent the work the task is serving; or an outside A2A client,
// which is no gritz task.
export type A2ARelation = 'child' | 'parent' | 'client'

// a2aRelation is the relation of the other side of a2aTask to the gritz task
// taskId, which started it or is responsible for it.
export function a2aRelation(a2aTask: A2ATask, taskId: bigint): A2ARelation {
  if (a2aTask.callerTaskId === taskId) return 'child'
  return a2aTask.callerTaskId !== 0n ? 'parent' : 'client'
}
