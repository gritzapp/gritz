import { useEffect, useState } from 'react'
import { useNavigate } from '@tanstack/react-router'
import { useQuery } from '@connectrpc/connect-query'
import { timestampDate } from '@bufbuild/protobuf/wkt'
import { listTasks } from '@/gen/gritz/v1/gritz-GritzService_connectquery'
import type { Task } from '@/gen/gritz/v1/gritz_pb'
import {
  CommandDialog,
  CommandEmpty,
  CommandInput,
  CommandItem,
  CommandList,
} from '@/components/ui/command'
import { TaskBadges, TaskName } from '@/components/task-row'
import { RelativeTime } from '@/components/relative-time'
import { AgentMonogram } from '@/components/agent-overview'
import { useAgent } from '@/components/agent-select'
import { agentMonogram } from '@/lib/agents'
import { taskSearchValue } from '@/lib/task'
import { useOrgId } from '@/hooks/use-org-id'

// The switcher fuzzy-matches client side over a single page of the newest
// tasks: ListTasks has no server-side search and caps a page at 100, which
// covers the recent work a quick-switch is for.
const PAGE_SIZE = 100

// TaskSwitcher is the ctrl/cmd-K quick-switch palette. It is mounted once by the
// root route so the shortcut works from any page.
export function TaskSwitcher() {
  const [open, setOpen] = useState(false)

  useEffect(() => {
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key.toLowerCase() !== 'k' || !(event.metaKey || event.ctrlKey)) {
        return
      }
      // Ctrl/Cmd-K is the browser's "focus the search bar" binding; claim it.
      event.preventDefault()
      setOpen((prev) => !prev)
    }
    document.addEventListener('keydown', onKeyDown)
    return () => document.removeEventListener('keydown', onKeyDown)
  }, [])

  // Only fetch once the palette has been opened. React Query keeps the page
  // cached afterwards, so reopening renders instantly and refetches behind the
  // already-visible list.
  const { data, isLoading } = useQuery(
    listTasks,
    { pageSize: PAGE_SIZE, pageToken: '', archived: false },
    { enabled: open },
  )

  return (
    <TaskSwitcherDialog
      open={open}
      onOpenChange={setOpen}
      tasks={data?.tasks ?? []}
      loading={isLoading}
      placeholder="Go to recent task..."
      empty="No tasks found."
    />
  )
}

// TaskSwitcherDialog is the switcher palette over the given tasks: it fuzzy
// matches them and navigates to the one selected.
export function TaskSwitcherDialog({
  open,
  onOpenChange,
  tasks,
  loading,
  placeholder,
  empty,
}: {
  open: boolean
  onOpenChange: (open: boolean) => void
  tasks: Task[]
  loading: boolean
  placeholder: string
  empty: string
}) {
  const navigate = useNavigate()
  const orgId = useOrgId()

  const handleSelect = (task: Task) => {
    onOpenChange(false)
    void navigate({
      to: '/tasks/$id',
      params: { id: String(task.id) },
      search: { org: orgId },
    })
  }

  return (
    <CommandDialog
      open={open}
      onOpenChange={onOpenChange}
      title="Go to recent task"
      description="Search your recent tasks by name, id, or workspace."
      className="sm:max-w-2xl"
    >
      <CommandInput placeholder={placeholder} />
      <CommandList className="max-h-[60vh]">
        <CommandEmpty>{loading ? 'Loading tasks...' : empty}</CommandEmpty>
        {tasks.map((task) => (
          <CommandItem
            key={String(task.id)}
            value={taskSearchValue(task)}
            keywords={[task.workspace]}
            onSelect={() => handleSelect(task)}
            className="gap-3"
          >
            <TaskSwitcherItem task={task} />
          </CommandItem>
        ))}
      </CommandList>
    </CommandDialog>
  )
}

// TaskSwitcherItem is a task as TaskRow shows it, laid out for a palette item.
// The item itself opens the task, so the agent is plain text, not TaskRow's
// links to it.
function TaskSwitcherItem({ task }: { task: Task }) {
  const agent = useAgent(task.agentId)

  return (
    <>
      <AgentMonogram {...(agent ? agentMonogram(agent) : { name: '' })} />
      <div className="min-w-0 flex-1">
        <div className="flex min-h-5 min-w-0 items-baseline gap-2">
          <TaskName task={task} />
        </div>
        <span className="text-muted-foreground block truncate text-xs">
          {agent ? agent.name : `#${String(task.agentId)}`}
        </span>
      </div>
      <TaskBadges task={task} className="shrink-0 justify-end" />
      {task.createdAt && (
        <span className="text-muted-foreground hidden w-28 shrink-0 text-right text-xs sm:inline">
          <RelativeTime date={timestampDate(task.createdAt)} />
        </span>
      )}
    </>
  )
}
