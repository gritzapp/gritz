import { useState } from 'react'
import { createFileRoute, Link } from '@tanstack/react-router'
import { useQuery } from '@connectrpc/connect-query'
import { keepPreviousData } from '@tanstack/react-query'
import { timestampDate } from '@bufbuild/protobuf/wkt'
import { listA2ATasks } from '@/gen/gritz/v1/gritz-GritzService_connectquery'
import type { A2ATask } from '@/gen/gritz/v1/gritz_pb'
import { A2AStateBadge } from '@/components/a2a-state-badge'
import { AgentBadge, useAgent } from '@/components/agent-select'
import { ListHead, ListTable } from '@/components/list-table'
import { RelativeTime } from '@/components/relative-time'
import { Button } from '@/components/ui/button'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { TableBody, TableCell, TableRow } from '@/components/ui/table'
import { useOrgId } from '@/hooks/use-org-id'
import { useOrgLocalStorage } from '@/hooks/use-org-local-storage'
import { A2A_REFETCH_INTERVAL, a2aTaskTitle } from '@/lib/a2a'

const PAGE_SIZE_OPTIONS = ['10', '20', '50', '100']

export const Route = createFileRoute('/a2a/tasks/')({
  staticData: { orgSwitchRedirect: '/a2a/tasks' },
  component: A2ATasksPage,
})

function A2ATasksPage() {
  const [pageSize, setPageSize] = useOrgLocalStorage('a2a-tasks-page-size', '20')

  // Stack of page tokens for the pages navigated past the first. The current
  // page's token is the top of the stack; an empty stack is the first page.
  const [tokens, setTokens] = useState<string[]>([])
  const pageToken = tokens.at(-1) ?? ''

  const { data, isLoading, error, isPlaceholderData } = useQuery(
    listA2ATasks,
    { pageSize: Number(pageSize), pageToken },
    { placeholderData: keepPreviousData, refetchInterval: A2A_REFETCH_INTERVAL },
  )

  // Changing the page size invalidates the cursor stack, so start over from
  // the first page.
  const handlePageSizeChange = (value: string) => {
    setPageSize(value)
    setTokens([])
  }

  const nextPageToken = data?.nextPageToken ?? ''
  const goFirst = () => setTokens([])
  const goNext = () => {
    if (nextPageToken) setTokens((t) => [...t, nextPageToken])
  }
  const goPrev = () => setTokens((t) => t.slice(0, -1))

  if (isLoading) {
    return (
      <div className="flex min-h-screen items-center justify-center">
        <div className="text-muted-foreground">Loading A2A tasks...</div>
      </div>
    )
  }

  if (error) {
    return (
      <div className="flex min-h-screen items-center justify-center">
        <div className="text-destructive">Error: {error.message}</div>
      </div>
    )
  }

  const a2aTasks = data?.a2aTasks ?? []

  return (
    <div className="px-4 py-6 md:px-8">
      <div className="mb-6 flex flex-wrap items-center justify-between gap-4">
        <h1 className="text-2xl font-bold">A2A tasks</h1>
        <Select value={pageSize} onValueChange={handlePageSizeChange}>
          <SelectTrigger className="w-32">
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            {PAGE_SIZE_OPTIONS.map((size) => (
              <SelectItem key={size} value={size}>
                {size} / page
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
      </div>
      {a2aTasks.length === 0 ? (
        <div className="text-muted-foreground py-8 text-center">No A2A tasks found</div>
      ) : (
        <ListTable
          header={
            <>
              <ListHead>A2A task</ListHead>
              <ListHead>State</ListHead>
              <ListHead className="hidden md:table-cell">From</ListHead>
              <ListHead className="hidden md:table-cell">Agent</ListHead>
              <ListHead className="hidden md:table-cell">Task</ListHead>
              <ListHead className="hidden md:table-cell">Updated</ListHead>
            </>
          }
        >
          <TableBody>
            {a2aTasks.map((a2aTask) => (
              <A2ATaskRow key={a2aTask.id} a2aTask={a2aTask} />
            ))}
          </TableBody>
        </ListTable>
      )}
      {(tokens.length > 0 || nextPageToken) && (
        <div className="flex items-center justify-center gap-2 py-6">
          <Button variant="outline" onClick={goFirst} disabled={tokens.length === 0}>
            First
          </Button>
          <Button variant="outline" onClick={goPrev} disabled={tokens.length === 0}>
            Previous
          </Button>
          <span className="text-muted-foreground px-2 text-sm">Page {tokens.length + 1}</span>
          <Button variant="outline" onClick={goNext} disabled={!nextPageToken || isPlaceholderData}>
            Next
          </Button>
        </div>
      )}
    </div>
  )
}

// A2ATaskRow is an A2A task as a ListTable row: its title, then its latest
// status message, or its ID while it has none. As with TaskRow, the whole row
// opens the A2A task: the title's link is stretched over the row, and the
// caller, agent and task links sit above it.
function A2ATaskRow({ a2aTask }: { a2aTask: A2ATask }) {
  const orgId = useOrgId()
  const title = a2aTaskTitle(a2aTask)

  return (
    <TableRow className="relative">
      <TableCell className="w-1/2 max-w-0 py-2.5 pl-4">
        <Link
          to="/a2a/tasks/$id"
          params={{ id: a2aTask.id }}
          search={{ org: orgId }}
          className="block min-w-0 after:absolute after:inset-0 hover:underline"
        >
          <span
            className={
              title ? 'block truncate font-medium' : 'text-muted-foreground block truncate italic'
            }
          >
            {title || 'Untitled A2A task'}
          </span>
          {a2aTask.statusMessage ? (
            <span className="text-muted-foreground block truncate text-xs">
              {a2aTask.statusMessage}
            </span>
          ) : (
            <span className="text-muted-foreground block truncate font-mono text-xs">
              {a2aTask.id}
            </span>
          )}
        </Link>
      </TableCell>
      <TableCell className="py-2.5">
        <A2AStateBadge task={a2aTask} />
      </TableCell>
      <TableCell className="hidden max-w-56 py-2.5 md:table-cell">
        {a2aTask.callerTaskId !== 0n ? (
          <span className="flex min-w-0 items-center gap-2">
            <CallerAgent agentId={a2aTask.callerAgentId} />
            <Link
              to="/tasks/$id"
              params={{ id: String(a2aTask.callerTaskId) }}
              search={{ org: orgId }}
              className="text-muted-foreground relative z-10 shrink-0 font-mono text-xs hover:underline"
            >
              #{String(a2aTask.callerTaskId)}
            </Link>
          </span>
        ) : (
          <span className="text-muted-foreground text-xs whitespace-nowrap">A2A client</span>
        )}
      </TableCell>
      <TableCell className="hidden max-w-48 py-2.5 md:table-cell">
        <AgentBadge agentId={a2aTask.agentId} className="relative z-10" />
      </TableCell>
      <TableCell className="hidden py-2.5 md:table-cell">
        {a2aTask.taskId ? (
          <Link
            to="/tasks/$id"
            params={{ id: String(a2aTask.taskId) }}
            search={{ org: orgId }}
            className="text-muted-foreground relative z-10 font-mono text-xs hover:underline"
          >
            #{String(a2aTask.taskId)}
          </Link>
        ) : (
          <span className="text-muted-foreground">-</span>
        )}
      </TableCell>
      <TableCell className="text-muted-foreground hidden w-px py-2.5 pr-4 whitespace-nowrap md:table-cell">
        {a2aTask.updatedAt ? (
          <span className="relative z-10">
            <RelativeTime date={timestampDate(a2aTask.updatedAt)} />
          </span>
        ) : (
          '-'
        )}
      </TableCell>
    </TableRow>
  )
}

// CallerAgent is the agent of the task that sent an A2A task: its badge, or
// "Agent #7" for an agent that isn't found, so the ID doesn't read as the
// task's beside it.
function CallerAgent({ agentId }: { agentId: bigint }) {
  const agent = useAgent(agentId)
  if (!agent) {
    return <span className="text-muted-foreground truncate text-xs">Agent #{String(agentId)}</span>
  }
  return <AgentBadge agentId={agentId} className="relative z-10" />
}
