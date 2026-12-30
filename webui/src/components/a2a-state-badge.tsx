import { Badge } from '@/components/ui/badge'
import { cn } from '@/lib/utils'
import { A2ATaskState, type A2ATask } from '@/gen/gritz/v1/gritz_pb'

type A2ABadgeKind =
  | 'unknown'
  | 'working'
  | 'waiting'
  | 'input-required'
  | 'completed'
  | 'failed'
  | 'canceled'
  | 'rejected'

// The palette follows StatusBadge's: blue for work in progress, amber for
// needing someone, green for done, red for failed.
const styles: Record<A2ABadgeKind, string> = {
  unknown:
    'bg-gray-100 text-gray-600 border-gray-200 dark:bg-gray-800/60 dark:text-gray-300 dark:border-gray-700',
  working:
    'bg-blue-100 text-blue-800 border-blue-200 dark:bg-blue-950/50 dark:text-blue-300 dark:border-blue-900',
  waiting:
    'bg-purple-100 text-purple-800 border-purple-200 dark:bg-purple-950/50 dark:text-purple-300 dark:border-purple-900',
  'input-required':
    'bg-amber-100 text-amber-800 border-amber-200 dark:bg-amber-950/50 dark:text-amber-300 dark:border-amber-900',
  completed:
    'bg-green-100 text-green-800 border-green-200 dark:bg-green-950/50 dark:text-green-300 dark:border-green-900',
  failed:
    'bg-red-100 text-red-800 border-red-200 dark:bg-red-950/50 dark:text-red-300 dark:border-red-900',
  canceled:
    'bg-gray-100 text-gray-600 border-gray-200 dark:bg-gray-800/60 dark:text-gray-300 dark:border-gray-700',
  rejected:
    'bg-orange-100 text-orange-800 border-orange-200 dark:bg-orange-950/50 dark:text-orange-300 dark:border-orange-900',
}

const labels: Record<A2ABadgeKind, string> = {
  unknown: 'unknown',
  working: 'working',
  waiting: 'waiting',
  'input-required': 'input required',
  completed: 'completed',
  failed: 'failed',
  canceled: 'canceled',
  rejected: 'rejected',
}

// badgeKind is what an A2A task's badge shows. A waiting A2A task is WORKING
// with waiting set, and shows as waiting.
function badgeKind(task: A2ATask): A2ABadgeKind {
  switch (task.state) {
    case A2ATaskState.A2A_TASK_STATE_WORKING:
      return task.waiting ? 'waiting' : 'working'
    case A2ATaskState.A2A_TASK_STATE_INPUT_REQUIRED:
      return 'input-required'
    case A2ATaskState.A2A_TASK_STATE_COMPLETED:
      return 'completed'
    case A2ATaskState.A2A_TASK_STATE_FAILED:
      return 'failed'
    case A2ATaskState.A2A_TASK_STATE_CANCELED:
      return 'canceled'
    case A2ATaskState.A2A_TASK_STATE_REJECTED:
      return 'rejected'
    default:
      return 'unknown'
  }
}

// reportedBadgeKind is what a reported state shows: the state string of an
// agent's report ("waiting" for a wait). The string is free-form, so one that
// isn't a known state shows as unknown.
function reportedBadgeKind(state: string): A2ABadgeKind {
  return Object.hasOwn(labels, state) ? (state as A2ABadgeKind) : 'unknown'
}

// A2AStateBadge is an A2A task's state, as StatusBadge is a gritz task's: a
// task's current state, or a state as it was reported at some point. Only a
// task's working state pulses, like a running task; a reported one is history.
export function A2AStateBadge(props: { task: A2ATask } | { state: string }) {
  const live = 'task' in props
  const kind = live ? badgeKind(props.task) : reportedBadgeKind(props.state)
  return (
    <Badge variant="outline" className={cn(styles[kind])}>
      {live && kind === 'working' && (
        <span className="relative mr-1 flex h-2 w-2">
          <span className="absolute inline-flex h-full w-full animate-ping rounded-full bg-current opacity-75"></span>
          <span className="relative inline-flex h-2 w-2 rounded-full bg-current"></span>
        </span>
      )}
      {labels[kind]}
    </Badge>
  )
}
