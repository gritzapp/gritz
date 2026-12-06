import { Link } from '@tanstack/react-router'
import { useQuery } from '@connectrpc/connect-query'
import { listAgents } from '@/gen/gritz/v1/gritz-GritzService_connectquery'
import { useOrgId } from '@/hooks/use-org-id'
import { scheduleIdFromUrl } from '@/lib/timeline'

// ResourceLink links to the resource an event or link URL names: an external
// one in a new tab, and a gritz://schedule/<id> one to the agent the schedule
// belongs to. A schedule the org's agents don't have renders as plain text.
export function ResourceLink({
  url,
  className,
  title,
  children,
}: {
  url: string
  className?: string
  title?: string
  children: React.ReactNode
}) {
  const scheduleId = scheduleIdFromUrl(url)
  if (scheduleId !== undefined) {
    return (
      <ScheduleLink scheduleId={scheduleId} className={className} title={title}>
        {children}
      </ScheduleLink>
    )
  }
  return (
    <a href={url} target="_blank" rel="noopener noreferrer" title={title} className={className}>
      {children}
    </a>
  )
}

function ScheduleLink({
  scheduleId,
  className,
  title,
  children,
}: {
  scheduleId: bigint
  className?: string
  title?: string
  children: React.ReactNode
}) {
  const orgId = useOrgId()
  const { data } = useQuery(listAgents, {})
  const agent = data?.agents.find((a) => a.schedules.some((s) => s.id === scheduleId))
  if (!agent) {
    return (
      <span title={title} className={className}>
        {children}
      </span>
    )
  }
  return (
    <Link
      to="/agents/$id"
      params={{ id: String(agent.id) }}
      search={{ org: orgId }}
      title={title}
      className={className}
    >
      {children}
    </Link>
  )
}
