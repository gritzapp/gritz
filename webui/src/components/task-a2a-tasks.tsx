import { Link } from '@tanstack/react-router'
import { useQuery } from '@connectrpc/connect-query'
import { getTask, listA2ATasks } from '@/gen/gritz/v1/gritz-GritzService_connectquery'
import type { A2ATask } from '@/gen/gritz/v1/gritz_pb'
import { A2AStateBadge } from '@/components/a2a-state-badge'
import { SectionLabel } from '@/components/agent-overview'
import { AgentBadge } from '@/components/agent-select'
import { useOrgId } from '@/hooks/use-org-id'
import { A2A_REFETCH_INTERVAL, a2aRelation, a2aTaskTitle } from '@/lib/a2a'
import type { A2ARelation } from '@/lib/a2a'
import { cn } from '@/lib/utils'

// The most A2A tasks ListA2ATasks returns in a page. The section shows one
// page: a gritz task is rarely on a side of more.
const PAGE_SIZE = 100

// TaskA2ATasks is the task sidebar's section of the A2A tasks the task is on
// either side of, newest first: those it sent to other agents and those it is
// serving, with their current states, each opening its page. A pill says what
// the other side is to this task, and the card names it (see A2ATaskOtherSide).
// It renders nothing, divider included, while the task has none. A2A tasks
// have no change notifications, so it polls, as the A2A pages do.
export function TaskA2ATasks({ taskId }: { taskId: bigint }) {
  const { data } = useQuery(
    listA2ATasks,
    { relatedTaskId: taskId, pageSize: PAGE_SIZE },
    { refetchInterval: A2A_REFETCH_INTERVAL },
  )
  return (
    <A2ATaskSection title="A2A">
      {data?.a2aTasks.map((a2aTask) => (
        <A2ATaskCard key={a2aTask.id} a2aTask={a2aTask}>
          <A2ATaskOtherSide a2aTask={a2aTask} relation={a2aRelation(a2aTask, taskId)} />
        </A2ATaskCard>
      ))}
    </A2ATaskSection>
  )
}

const relationTitles: Record<A2ARelation, string> = {
  child: 'This task sent it to another task',
  parent: 'This task is serving it for another task',
  client: 'This task is serving it for an outside A2A client',
}

// A2ATaskOtherSide is the pill of what the other side of an A2A task is to the
// task whose sidebar this is, then that side's agent and task: the task doing
// the work of a child, and the task that sent a parent's. A client is outside
// gritz, and has neither.
function A2ATaskOtherSide({ a2aTask, relation }: { a2aTask: A2ATask; relation: A2ARelation }) {
  return (
    <>
      <span
        title={relationTitles[relation]}
        className="rounded border bg-background px-1.5 py-px text-[11px] leading-tight font-medium text-foreground"
      >
        {relation}
      </span>
      {relation === 'child' && (
        <>
          <AgentBadge agentId={a2aTask.agentId} className="relative z-10 gap-1.5" />
          <TaskLink taskId={a2aTask.taskId} />
        </>
      )}
      {relation === 'parent' && (
        <>
          <TaskAgentBadge taskId={a2aTask.callerTaskId} />
          <TaskLink taskId={a2aTask.callerTaskId} />
        </>
      )}
    </>
  )
}

// TaskAgentBadge is the agent of a gritz task, once the task is read: an A2A
// task carries its caller task, but not that task's agent.
function TaskAgentBadge({ taskId }: { taskId: bigint }) {
  const { data } = useQuery(getTask, { id: taskId })
  if (!data?.task) return null
  return <AgentBadge agentId={data.task.agentId} className="relative z-10 gap-1.5" />
}

// A2ATaskSection is a titled list of A2A task cards under a divider, or nothing
// while it has no cards.
function A2ATaskSection({
  title,
  children,
}: {
  title: string
  children: React.ReactNode[] | undefined
}) {
  if (!children || children.length === 0) return null
  return (
    <>
      <div className="my-4 h-px bg-border" />
      <div className="mb-2.5">
        <SectionLabel>{title}</SectionLabel>
      </div>
      <ul className="flex flex-col gap-2">{children}</ul>
    </>
  )
}

// A2ATaskCard is an A2A task as an entry of a section: its title and state,
// then its latest status message, then children, the links to what it is
// related to. The whole card opens the A2A task: the title's link is stretched
// over it, and the links in children sit above that.
function A2ATaskCard({ a2aTask, children }: { a2aTask: A2ATask; children?: React.ReactNode }) {
  const orgId = useOrgId()
  const title = a2aTaskTitle(a2aTask)
  return (
    <li className="relative flex flex-col gap-1.5 rounded-lg border bg-card p-2.5 transition-colors hover:border-muted-foreground/40 hover:bg-accent/50">
      <span className="flex min-w-0 items-start justify-between gap-2">
        <Link
          to="/a2a/tasks/$id"
          params={{ id: a2aTask.id }}
          search={{ org: orgId }}
          className={cn(
            'min-w-0 text-[13px] leading-snug after:absolute after:inset-0',
            title
              ? 'line-clamp-2 break-words font-medium text-foreground'
              : 'truncate text-muted-foreground italic',
          )}
        >
          {title || 'Untitled A2A task'}
        </Link>
        <span className="shrink-0">
          <A2AStateBadge task={a2aTask} />
        </span>
      </span>
      {a2aTask.statusMessage && (
        <span className="line-clamp-2 break-words text-xs leading-snug text-muted-foreground">
          {a2aTask.statusMessage}
        </span>
      )}
      {children && (
        <span className="flex min-w-0 flex-wrap items-center gap-x-3 gap-y-1 text-xs text-muted-foreground">
          {children}
        </span>
      )}
    </li>
  )
}

// TaskLink links to a gritz task, by its number, from an A2A task card, above
// the card's own link.
function TaskLink({ taskId }: { taskId: bigint }) {
  const orgId = useOrgId()
  return (
    <Link
      to="/tasks/$id"
      params={{ id: String(taskId) }}
      search={{ org: orgId }}
      className="relative z-10 font-mono hover:text-foreground hover:underline"
    >
      #{String(taskId)}
    </Link>
  )
}
