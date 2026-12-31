import { Link } from '@tanstack/react-router'
import { useQuery } from '@connectrpc/connect-query'
import { getTask, listA2ATasks } from '@/gen/gritz/v1/gritz-GritzService_connectquery'
import { A2ATaskState, type A2ATask } from '@/gen/gritz/v1/gritz_pb'
import { A2AIcon } from '@/components/a2a-icon'
import { A2AStateBadge } from '@/components/a2a-state-badge'
import { AgentMonogram, SectionLabel } from '@/components/agent-overview'
import { useAgent } from '@/components/agent-select'
import { useOrgId } from '@/hooks/use-org-id'
import { A2A_REFETCH_INTERVAL, a2aRelation, a2aTaskTitle } from '@/lib/a2a'
import type { A2ARelation } from '@/lib/a2a'
import { agentMonogram } from '@/lib/agents'
import { cn } from '@/lib/utils'

// The most A2A tasks ListA2ATasks returns in a page. The section shows one
// page: a gritz task is rarely on a side of more.
const PAGE_SIZE = 100

// TaskA2ATasks is the task sidebar's section of the A2A tasks the task is on
// either side of, newest first: those it sent to other agents and those it
// serves. It renders nothing, divider included, while the task has none. A2A
// tasks have no change notifications, so it polls, as the A2A pages do.
export function TaskA2ATasks({ taskId }: { taskId: bigint }) {
  const { data } = useQuery(
    listA2ATasks,
    { relatedTaskId: taskId, pageSize: PAGE_SIZE },
    { refetchInterval: A2A_REFETCH_INTERVAL },
  )
  const a2aTasks = data?.a2aTasks ?? []
  if (a2aTasks.length === 0) return null

  return (
    <>
      <div className="my-4 h-px bg-border" />
      <div className="mb-2.5">
        <SectionLabel>A2A</SectionLabel>
      </div>
      <ul className="flex flex-col gap-2">
        {a2aTasks.map((a2aTask) => (
          <A2ATaskCard key={a2aTask.id} a2aTask={a2aTask} relation={a2aRelation(a2aTask, taskId)} />
        ))}
      </ul>
    </>
  )
}

// A2ATaskCard is an A2A task as an entry of the section, and one link. For a
// call it is titled with the other gritz task's name, or with the first
// message while that task has no name, and links to that task; the line below
// has the other side's agent, what it is to this task, and the state. For an
// outside client's it is titled with the client's first message and links to
// the A2A task, since there is no other gritz task. What the A2A
// task says is on the timeline, so only a question waiting for an answer is
// repeated.
function A2ATaskCard({ a2aTask, relation }: { a2aTask: A2ATask; relation: A2ARelation }) {
  const orgId = useOrgId()
  const other =
    relation === 'child'
      ? { taskId: a2aTask.taskId, agentId: a2aTask.agentId }
      : { taskId: a2aTask.callerTaskId, agentId: a2aTask.callerAgentId }
  const { data } = useQuery(getTask, { id: other.taskId }, { enabled: relation !== 'client' })
  const title = data?.task?.name || a2aTaskTitle(a2aTask)
  const titleClassName = cn(
    'truncate text-[13px] leading-snug after:absolute after:inset-0',
    title ? 'font-medium text-foreground' : 'text-muted-foreground italic',
  )
  return (
    <li className="relative flex flex-col gap-1.5 rounded-lg border bg-card p-2.5 transition-colors hover:border-muted-foreground/40 hover:bg-accent/50">
      {relation === 'client' ? (
        <Link
          to="/a2a/tasks/$id"
          params={{ id: a2aTask.id }}
          search={{ org: orgId }}
          title={`A2A task ${a2aTask.id}`}
          className={titleClassName}
        >
          {title || 'Untitled A2A task'}
        </Link>
      ) : (
        <Link
          to="/tasks/$id"
          params={{ id: String(other.taskId) }}
          search={{ org: orgId }}
          title={`Task #${other.taskId}`}
          className={titleClassName}
        >
          {title || `Task #${other.taskId}`}
        </Link>
      )}
      {a2aTask.state === A2ATaskState.A2A_TASK_STATE_INPUT_REQUIRED && a2aTask.statusMessage && (
        <span className="line-clamp-2 break-words text-xs leading-snug text-muted-foreground">
          {a2aTask.statusMessage}
        </span>
      )}
      <span className="flex min-w-0 items-center gap-1.5 text-xs text-muted-foreground">
        {relation === 'client' ? (
          <>
            <A2AIcon className="size-4 shrink-0" />
            <span className="truncate">A2A client</span>
          </>
        ) : (
          <>
            <AgentLabel agentId={other.agentId} />
            <span className="shrink-0">· {relation}</span>
          </>
        )}
        <span className="ml-auto shrink-0">
          <A2AStateBadge task={a2aTask} />
        </span>
      </span>
    </li>
  )
}

// AgentLabel is an agent's monogram and name, without a link of its own: the
// card is the link. An agent that isn't found, as a deleted one, is "Agent #7".
function AgentLabel({ agentId }: { agentId: bigint }) {
  const agent = useAgent(agentId)
  if (!agent) return <span className="truncate">Agent #{String(agentId)}</span>
  return (
    <span className="inline-flex min-w-0 items-center gap-1.5">
      <AgentMonogram {...agentMonogram(agent)} className="size-5 rounded text-[9px]" />
      <span className="truncate">{agent.name}</span>
    </span>
  )
}
