import { Link } from '@tanstack/react-router'
import { useMutation } from '@connectrpc/connect-query'
import { archiveTask, unarchiveTask } from '@/gen/gritz/v1/gritz-GritzService_connectquery'
import type { Task } from '@/gen/gritz/v1/gritz_pb'
import { timestampDate } from '@bufbuild/protobuf/wkt'
import { canArchiveTask, canUnarchiveTask } from '@/lib/task'
import { TableCell, TableRow } from '@/components/ui/table'
import { ListHead } from '@/components/list-table'
import { StatusBadge } from '@/components/status-badge'
import { ArchivedBadge } from '@/components/archived-badge'
import { ArchiveButton } from '@/components/archive-button'
import { RelativeTime } from '@/components/relative-time'
import { CommandBadge } from '@/components/command-badge'
import { AgentMonogramLink, AgentRef } from '@/components/agent-select'
import { useOrgId } from '@/hooks/use-org-id'
import { cn } from '@/lib/utils'

// TaskHeads is the ListTable header that goes with TaskRow. Pass archive to
// both or neither.
export function TaskHeads({ archive = false }: { archive?: boolean }) {
  return (
    <>
      <ListHead>Task</ListHead>
      <ListHead>Status</ListHead>
      <ListHead className="hidden md:table-cell">Created</ListHead>
      {archive && <ListHead className="hidden md:table-cell" />}
    </>
  )
}

// TaskRow is a task as a ListTable row, under TaskHeads. The whole row opens
// the task: the task name's link is stretched over it, and the row's other
// controls sit above that. With onArchive it ends
// with the archive button, and onArchive runs after the task is archived or
// unarchived.
export function TaskRow({ task, onArchive }: { task: Task; onArchive?: () => void }) {
  const orgId = useOrgId()

  return (
    <TableRow className={cn('relative', task.archived && 'opacity-60')}>
      <TableCell className="w-2/3 max-w-0 py-2.5 pl-4 md:w-3/5">
        <div className="flex min-w-0 items-center gap-3">
          <AgentMonogramLink agentId={task.agentId} className="relative z-10" />
          <div className="min-w-0">
            <Link
              to="/tasks/$id"
              search={{ org: orgId }}
              params={{ id: String(task.id) }}
              className="flex min-h-5 min-w-0 items-baseline gap-2 after:absolute after:inset-0 hover:underline"
            >
              <TaskName task={task} />
            </Link>
            <AgentRef
              agentId={task.agentId}
              className="text-muted-foreground relative z-10 block w-fit max-w-full truncate text-xs hover:underline"
            />
          </div>
        </div>
      </TableCell>
      <TableCell className="py-2.5">
        <TaskBadges task={task} />
      </TableCell>
      <TableCell className="text-muted-foreground hidden py-2.5 md:table-cell">
        {task.createdAt ? (
          <span className="relative z-10">
            <RelativeTime date={timestampDate(task.createdAt)} />
          </span>
        ) : (
          '-'
        )}
      </TableCell>
      {onArchive && <ArchiveCell task={task} onArchive={onArchive} />}
    </TableRow>
  )
}

// TaskName is a task's name, when it has one, followed by its #id. Put it in
// a flex container with items-baseline.
export function TaskName({ task }: { task: Task }) {
  return (
    <>
      {task.name && <span className="truncate font-medium">{task.name}</span>}
      <span className="text-muted-foreground shrink-0 font-mono text-xs">#{String(task.id)}</span>
    </>
  )
}

// TaskBadges are a task's status, command and archived badges.
export function TaskBadges({ task, className }: { task: Task; className?: string }) {
  return (
    <span className={cn('flex flex-wrap items-center gap-x-2.5 gap-y-1', className)}>
      <StatusBadge task={task} />
      <CommandBadge task={task} />
      <ArchivedBadge task={task} />
    </span>
  )
}

function ArchiveCell({ task, onArchive }: { task: Task; onArchive: () => void }) {
  const archiveMutation = useMutation(archiveTask, { onSuccess: () => onArchive() })
  const unarchiveMutation = useMutation(unarchiveTask, { onSuccess: () => onArchive() })

  return (
    <TableCell className="hidden py-2.5 pr-3 text-right md:table-cell">
      {(canArchiveTask(task) || canUnarchiveTask(task)) && (
        <span className="relative z-10 inline-block">
          <ArchiveButton
            task={task}
            onArchive={() => archiveMutation.mutate({ id: task.id })}
            onUnarchive={() => unarchiveMutation.mutate({ id: task.id })}
            pending={archiveMutation.isPending || unarchiveMutation.isPending}
            compact
          />
        </span>
      )}
    </TableCell>
  )
}
