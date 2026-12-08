import { useQuery } from '@connectrpc/connect-query'
import { getProfile } from '@/gen/gritz/v1/gritz-GritzService_connectquery'
import { AgentMonogram } from '@/components/agent-overview'
import type { TimelineItem } from '@/lib/timeline'
import { Scrollback } from '@/components/scrollback'
import { TaskTimeline } from '@/components/task-timeline'

// A chat-style task timeline — the message list is an infinite scroll (older
// pages load as you scroll up, the tail follows new events) and the composer is
// locked to the bottom. Wraps the existing TaskTimeline renderer; the
// scroll/stick/prepend behavior lives in Scrollback.
export function TaskTimelineChat({
  items,
  agentId,
  hasOlder,
  loadOlder,
  isLoadingOlder,
  composer,
}: {
  items: TimelineItem[]
  // The task's agent, which its output is shown under.
  agentId: bigint
  hasOlder: boolean
  loadOlder: () => void
  isLoadingOlder: boolean
  composer?: React.ReactNode
}) {
  const { data } = useQuery(getProfile, {})
  const me = data?.profile?.name || data?.profile?.email || ''
  return (
    <div className="flex min-h-0 flex-1 flex-col">
      <Scrollback
        contentLength={items.length}
        hasOlder={hasOlder}
        loadOlder={loadOlder}
        isLoadingOlder={isLoadingOlder}
        className="p-6"
      >
        <TaskTimeline items={items} agentId={agentId} />
      </Scrollback>
      {composer && (
        // The inset puts your avatar under the rail: what you send lands there.
        <div className="flex shrink-0 items-end gap-3 border-t p-4 sm:pl-[37px]">
          <AgentMonogram
            name={me}
            className="mb-2 hidden size-6 rounded-full text-[9px] sm:inline-flex"
          />
          <div className="min-w-0 flex-1">{composer}</div>
        </div>
      )}
    </div>
  )
}
