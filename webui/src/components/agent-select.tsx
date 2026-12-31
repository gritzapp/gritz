import { Link } from '@tanstack/react-router'
import { useQuery } from '@connectrpc/connect-query'
import { listAgents } from '@/gen/gritz/v1/gritz-GritzService_connectquery'
import type { Agent } from '@/gen/gritz/v1/gritz_pb'
import { AgentMonogram } from '@/components/agent-overview'
import { useOrgId } from '@/hooks/use-org-id'
import { agentMonogram } from '@/lib/agents'
import { cn } from '@/lib/utils'
import { Combobox, type ComboboxOption } from '@/components/combobox'

// AgentSelect picks one of the org's agents. value is the agent's decimal ID,
// or '' for none.
export function AgentSelect({
  id,
  value,
  onChange,
}: {
  id?: string
  value: string
  onChange: (agentId: string) => void
}) {
  const { data, isLoading } = useQuery(listAgents, {})
  const agents = data?.agents ?? []
  // A remembered or saved ID whose agent is gone shows as unselected.
  const selected = agents.some((a) => String(a.id) === value) ? value : ''

  return (
    <Combobox
      id={id}
      value={selected}
      onChange={onChange}
      disabled={isLoading}
      placeholder={
        isLoading
          ? 'Loading agents…'
          : agents.length === 0
            ? 'No agents yet — create one first'
            : 'Select an agent'
      }
      searchPlaceholder="Search agents..."
      emptyText="No agent found."
      options={agents.map(agentOption)}
    />
  )
}

// agentOption is an agent as a Combobox option: its monogram and name, with
// where its tasks run.
export function agentOption(agent: Agent): ComboboxOption {
  return {
    value: String(agent.id),
    label: agent.name,
    icon: <AgentMonogram {...agentMonogram(agent)} className="size-5 rounded text-[9px]" />,
    description: `${agent.runner}/${agent.workspace}`,
  }
}

// useAgent returns the org's live agent with the given ID, from ListAgents.
// It's undefined while loading and for a deleted agent.
export function useAgent(agentId: bigint): Agent | undefined {
  const { data } = useQuery(listAgents, {})
  return data?.agents.find((a) => a.id === agentId)
}

// useAgentName returns the agent's current name, or "Agent #7" while the
// agents load and for a deleted agent.
export function useAgentName(agentId: bigint): string {
  return useAgent(agentId)?.name ?? `Agent #${agentId}`
}

// AgentRef links to an agent's page by name. A deleted agent, which only
// archived tasks can still belong to, renders as its ID.
export function AgentRef({ agentId, className }: { agentId: bigint; className?: string }) {
  const orgId = useOrgId()
  const agent = useAgent(agentId)
  if (!agent) return <span className={className}>#{String(agentId)}</span>
  return (
    <Link
      to="/agents/$id"
      params={{ id: String(agentId) }}
      search={{ org: orgId }}
      className={className ?? 'text-primary hover:underline'}
    >
      {agent.name}
    </Link>
  )
}

// AgentMonogramLink is the agent's monogram, linking to its page. A deleted
// agent's is blank and links nowhere.
export function AgentMonogramLink({ agentId, className }: { agentId: bigint; className?: string }) {
  const orgId = useOrgId()
  const agent = useAgent(agentId)
  if (!agent) return <AgentMonogram name="" />
  return (
    <Link
      to="/agents/$id"
      params={{ id: String(agentId) }}
      search={{ org: orgId }}
      aria-label={agent.name}
      title={agent.name}
      className={cn('shrink-0', className)}
    >
      <AgentMonogram {...agentMonogram(agent)} />
    </Link>
  )
}

// AgentBadge is AgentRef with the agent's monogram before its name.
export function AgentBadge({ agentId, className }: { agentId: bigint; className?: string }) {
  const orgId = useOrgId()
  const agent = useAgent(agentId)
  if (!agent) {
    return <span className={cn('text-muted-foreground', className)}>#{String(agentId)}</span>
  }
  return (
    <Link
      to="/agents/$id"
      params={{ id: String(agentId) }}
      search={{ org: orgId }}
      className={cn('group inline-flex max-w-full min-w-0 items-center gap-2', className)}
    >
      <AgentMonogram {...agentMonogram(agent)} className="size-5 rounded text-[9px]" />
      <span className="truncate group-hover:underline">{agent.name}</span>
    </Link>
  )
}
