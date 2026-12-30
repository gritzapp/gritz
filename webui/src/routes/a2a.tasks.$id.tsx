import { useState } from 'react'
import { createFileRoute, Link } from '@tanstack/react-router'
import { createConnectQueryKey, useMutation, useQuery } from '@connectrpc/connect-query'
import { useQueryClient } from '@tanstack/react-query'
import { timestampDate } from '@bufbuild/protobuf/wkt'
import {
  cancelA2ATask,
  getA2ATask,
  getTask,
  listA2ATasks,
} from '@/gen/gritz/v1/gritz-GritzService_connectquery'
import type { A2ATask, Task } from '@/gen/gritz/v1/gritz_pb'
import { ChevronLeft, CircleStop, Loader2 } from 'lucide-react'
import { A2AStateBadge } from '@/components/a2a-state-badge'
import { SectionLabel } from '@/components/agent-overview'
import { AgentBadge } from '@/components/agent-select'
import { CopyButton } from '@/components/copy-button'
import { ListTable } from '@/components/list-table'
import { RelativeTime } from '@/components/relative-time'
import { TaskHeads, TaskRow } from '@/components/task-row'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { TableBody } from '@/components/ui/table'
import { useOrgId } from '@/hooks/use-org-id'
import { A2A_REFETCH_INTERVAL, a2aTaskTitle, isA2ATaskOpen } from '@/lib/a2a'

export const Route = createFileRoute('/a2a/tasks/$id')({
  staticData: { orgSwitchRedirect: '/a2a/tasks' },
  component: A2ATaskDetail,
})

function A2ATaskDetail() {
  const orgId = useOrgId()
  const { id } = Route.useParams()
  const [cancelOpen, setCancelOpen] = useState(false)

  const { data, isLoading, error } = useQuery(
    getA2ATask,
    { id },
    { refetchInterval: A2A_REFETCH_INTERVAL },
  )

  // task_id is 0 while no gritz task is responsible for the A2A task.
  const taskId = data?.a2aTask?.taskId ?? 0n
  const { data: taskData } = useQuery(
    getTask,
    { id: taskId },
    { enabled: taskId !== 0n, refetchInterval: A2A_REFETCH_INTERVAL },
  )

  // caller_task_id is 0 when an outside A2A client started the A2A task.
  const callerTaskId = data?.a2aTask?.callerTaskId ?? 0n
  const { data: callerData } = useQuery(
    getTask,
    { id: callerTaskId },
    { enabled: callerTaskId !== 0n, refetchInterval: A2A_REFETCH_INTERVAL },
  )

  if (isLoading) {
    return (
      <div className="flex h-full items-center justify-center">
        <div className="text-muted-foreground">Loading A2A task...</div>
      </div>
    )
  }

  if (error) {
    return (
      <div className="flex h-full items-center justify-center">
        <div className="text-destructive">Error: {error.message}</div>
      </div>
    )
  }

  const a2aTask = data?.a2aTask
  if (!a2aTask) {
    return (
      <div className="flex h-full items-center justify-center">
        <div className="text-muted-foreground">A2A task not found</div>
      </div>
    )
  }

  const task = taskData?.task
  const callerTask = callerData?.task
  const open = isA2ATaskOpen(a2aTask)
  const title = a2aTaskTitle(a2aTask)
  // The title is the message's first line, maybe cut: show the whole message
  // when it says more.
  const message = a2aTask.firstMessage.trim()
  const showMessage = message !== title

  return (
    <div className="mx-auto max-w-3xl space-y-8 px-6 py-8">
      <header className="space-y-3">
        <Link
          to="/a2a/tasks"
          search={{ org: orgId }}
          className="text-muted-foreground hover:text-foreground inline-flex items-center gap-1 text-sm transition-colors"
        >
          <ChevronLeft className="h-4 w-4" />
          A2A tasks
        </Link>
        <div className="flex flex-wrap items-center gap-3">
          <div className="min-w-0 flex-1">
            <h1
              className={
                title
                  ? 'text-2xl font-semibold tracking-tight break-words'
                  : 'text-muted-foreground text-2xl font-semibold tracking-tight italic'
              }
            >
              {title || 'Untitled A2A task'}
            </h1>
            <div className="text-muted-foreground truncate font-mono text-xs">{a2aTask.id}</div>
          </div>
          <A2AStateBadge task={a2aTask} />
          {open && (
            <Button variant="outline" size="sm" onClick={() => setCancelOpen(true)}>
              <CircleStop className="size-3.5" />
              Cancel
            </Button>
          )}
        </div>
      </header>

      {showMessage && (
        <section className="space-y-2">
          <SectionLabel>Message</SectionLabel>
          <p className="bg-muted/40 max-h-96 overflow-y-auto rounded-md border px-4 py-3 text-sm break-words whitespace-pre-wrap">
            {message}
          </p>
        </section>
      )}

      <section className="space-y-2">
        <SectionLabel>{a2aTask.waiting ? 'Waiting for' : 'Status message'}</SectionLabel>
        {a2aTask.statusMessage ? (
          <p className="bg-muted/40 rounded-md border px-4 py-3 text-sm whitespace-pre-wrap">
            {a2aTask.statusMessage}
          </p>
        ) : (
          <p className="text-muted-foreground text-sm">No status message</p>
        )}
      </section>

      <dl className="grid gap-x-8 gap-y-5 sm:grid-cols-2">
        <Field label="Agent">
          <AgentBadge agentId={a2aTask.agentId} />
        </Field>
        <Field label="Reminders">{a2aTask.stopChecks}</Field>
        <Field label="Context ID">
          <span className="flex min-w-0 items-center gap-2">
            <span className="truncate font-mono text-xs">{a2aTask.contextId}</span>
            <CopyButton text={a2aTask.contextId} label="Copy context ID" />
          </span>
        </Field>
        <Field label="Created">
          {a2aTask.createdAt ? <RelativeTime date={timestampDate(a2aTask.createdAt)} /> : '-'}
        </Field>
        <Field label="Updated">
          {a2aTask.updatedAt ? <RelativeTime date={timestampDate(a2aTask.updatedAt)} /> : '-'}
        </Field>
      </dl>

      <section className="space-y-2">
        <SectionLabel>Sent by</SectionLabel>
        {a2aTask.callerTaskId !== 0n ? (
          <TaskRef task={callerTask} taskId={a2aTask.callerTaskId} />
        ) : (
          <p className="text-muted-foreground text-sm">An outside A2A client</p>
        )}
      </section>

      <section className="space-y-2">
        <SectionLabel>Gritz task</SectionLabel>
        {a2aTask.taskId !== 0n ? (
          <TaskRef task={task} taskId={a2aTask.taskId} />
        ) : (
          <p className="text-muted-foreground text-sm">No gritz task is working on it</p>
        )}
      </section>

      <CancelA2ATaskDialog a2aTask={a2aTask} open={cancelOpen} onOpenChange={setCancelOpen} />
    </div>
  )
}

// TaskRef is a gritz task as its row of the tasks list, or as a link by ID
// while the task hasn't loaded or can't be.
function TaskRef({ task, taskId }: { task: Task | undefined; taskId: bigint }) {
  const orgId = useOrgId()
  if (!task) {
    return (
      <Link
        to="/tasks/$id"
        params={{ id: String(taskId) }}
        search={{ org: orgId }}
        className="text-sm hover:underline"
      >
        Task #{String(taskId)}
      </Link>
    )
  }
  return (
    <ListTable header={<TaskHeads />}>
      <TableBody>
        <TaskRow task={task} />
      </TableBody>
    </ListTable>
  )
}

// CancelA2ATaskDialog confirms canceling an A2A task and cancels it. The
// gritz task working on it carries on: it may be serving other A2A tasks.
function CancelA2ATaskDialog({
  a2aTask,
  open,
  onOpenChange,
}: {
  a2aTask: A2ATask
  open: boolean
  onOpenChange: (open: boolean) => void
}) {
  const queryClient = useQueryClient()
  const mutation = useMutation(cancelA2ATask, {
    onSuccess: async () => {
      onOpenChange(false)
      await Promise.all([
        queryClient.invalidateQueries({
          queryKey: createConnectQueryKey({ schema: getA2ATask, cardinality: 'finite' }),
        }),
        queryClient.invalidateQueries({
          queryKey: createConnectQueryKey({ schema: listA2ATasks, cardinality: 'finite' }),
        }),
      ])
    },
  })

  // A failed cancel's error is cleared on close, so reopening starts clean.
  const setOpen = (next: boolean) => {
    if (!next) mutation.reset()
    onOpenChange(next)
  }

  return (
    <Dialog open={open} onOpenChange={setOpen}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>Cancel A2A task?</DialogTitle>
          <DialogDescription>
            {a2aTask.callerTaskId !== 0n
              ? 'The A2A task is canceled, and the task that sent it is woken and told so.'
              : 'The A2A task is canceled for its A2A client.'}{' '}
            The gritz task working on it keeps running, and learns of the cancel when its next run
            starts.
          </DialogDescription>
        </DialogHeader>
        {mutation.error && <div className="text-destructive text-sm">{mutation.error.message}</div>}
        <DialogFooter>
          <Button type="button" variant="outline" onClick={() => setOpen(false)}>
            Keep it
          </Button>
          <Button
            type="button"
            variant="destructive"
            onClick={() => mutation.mutate({ id: a2aTask.id })}
            disabled={mutation.isPending}
          >
            {mutation.isPending ? (
              <Loader2 className="h-4 w-4 animate-spin" />
            ) : (
              <CircleStop className="h-4 w-4" />
            )}
            Cancel A2A task
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}

function Field({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <div className="min-w-0 space-y-1">
      <dt>
        <SectionLabel>{label}</SectionLabel>
      </dt>
      <dd className="text-sm">{children}</dd>
    </div>
  )
}
