import { Link } from '@tanstack/react-router'
import { useQuery } from '@connectrpc/connect-query'
import { listA2ATasks } from '@/gen/gritz/v1/gritz-GritzService_connectquery'
import type { A2ATask } from '@/gen/gritz/v1/gritz_pb'
import { A2AStateBadge } from '@/components/a2a-state-badge'
import { SectionLabel } from '@/components/agent-overview'
import { useOrgId } from '@/hooks/use-org-id'
import { A2A_REFETCH_INTERVAL, a2aTaskTitle } from '@/lib/a2a'

// The most A2A tasks ListA2ATasks returns in a page. The section shows one
// page: a gritz task rarely serves more.
const PAGE_SIZE = 100

// TaskA2ATasks is the task sidebar's section of the A2A tasks the task is
// responsible for, with their current states, each opening its page. It renders
// nothing, divider included, while the task has none. A2A tasks have no change
// notifications, so it polls, as the A2A pages do.
export function TaskA2ATasks({ taskId }: { taskId: bigint }) {
  const { data } = useQuery(
    listA2ATasks,
    { taskId, pageSize: PAGE_SIZE },
    { refetchInterval: A2A_REFETCH_INTERVAL },
  )
  const a2aTasks = data?.a2aTasks ?? []
  if (a2aTasks.length === 0) return null

  return (
    <>
      <div className="my-4 h-px bg-border" />
      <div className="mb-2.5">
        <SectionLabel>A2A tasks</SectionLabel>
      </div>
      <ul className="flex flex-col gap-2">
        {a2aTasks.map((a2aTask) => (
          <A2ATaskCard key={a2aTask.id} a2aTask={a2aTask} />
        ))}
      </ul>
    </>
  )
}

// A2ATaskCard is an A2A task as an entry of the section: its title and state,
// then its latest status message.
function A2ATaskCard({ a2aTask }: { a2aTask: A2ATask }) {
  const orgId = useOrgId()
  const title = a2aTaskTitle(a2aTask)
  return (
    <li>
      <Link
        to="/a2a/tasks/$id"
        params={{ id: a2aTask.id }}
        search={{ org: orgId }}
        className="flex flex-col gap-1.5 rounded-lg border bg-card p-2.5 transition-colors hover:border-muted-foreground/40 hover:bg-accent/50"
      >
        <span className="flex min-w-0 items-start justify-between gap-2">
          <span
            className={
              title
                ? 'line-clamp-2 min-w-0 break-words text-[13px] leading-snug font-medium text-foreground'
                : 'min-w-0 truncate text-[13px] leading-snug text-muted-foreground italic'
            }
          >
            {title || 'Untitled A2A task'}
          </span>
          <span className="shrink-0">
            <A2AStateBadge task={a2aTask} />
          </span>
        </span>
        {a2aTask.statusMessage && (
          <span className="line-clamp-2 break-words text-xs leading-snug text-muted-foreground">
            {a2aTask.statusMessage}
          </span>
        )}
      </Link>
    </li>
  )
}
