// MOCK(schedule-events): the agent editor on the schedule-events proposal's
// example agent, in the three states the proposal describes. Nothing here is
// saved.
import { createFileRoute, Link } from '@tanstack/react-router'
import { AgentForm } from '@/components/agent-form'
import { useOrgId } from '@/hooks/use-org-id'
import { MOCK_AGENTS } from '@/lib/schedule-events-mock'
import { cn } from '@/lib/utils'

type MockAgentSearch = { agent?: string }

export const Route = createFileRoute('/agents/schedule-mock')({
  validateSearch: (search: Record<string, unknown>): MockAgentSearch => ({
    agent: typeof search.agent === 'string' ? search.agent : undefined,
  }),
  component: MockAgentPage,
})

function MockAgentPage() {
  const { agent } = Route.useSearch()
  const orgId = useOrgId()
  const name = agent && agent in MOCK_AGENTS ? agent : 'migrated'
  const mock = MOCK_AGENTS[name]
  return (
    <div className="flex h-full min-h-0 flex-col">
      <div className="flex flex-wrap items-center gap-x-4 gap-y-1 border-b bg-muted/40 px-6 py-2 text-xs">
        <span className="font-medium">Mock: schedules as an event source</span>
        <div className="flex gap-1">
          {Object.entries(MOCK_AGENTS).map(([key, m]) => (
            <Link
              key={key}
              to="/agents/schedule-mock"
              search={{ org: orgId, agent: key }}
              className={cn(
                'rounded-md px-2 py-1 text-muted-foreground hover:text-foreground',
                key === name && 'bg-background text-foreground shadow-sm',
              )}
            >
              {m.label}
            </Link>
          ))}
        </div>
        <span className="text-muted-foreground">{mock.note}</span>
      </div>
      <div className="min-h-0 flex-1">
        <AgentForm
          key={name}
          initialValues={mock.values}
          savedSchedules={mock.saved}
          submitLabel="Save (mock)"
          onSubmit={() => {}}
          scheduleEvents
        />
      </div>
    </div>
  )
}
