import { Fragment, useState } from 'react'
import Markdown from 'react-markdown'
import remarkGfm from 'remark-gfm'
import {
  ArrowRight,
  Bot,
  MessageSquare,
  Play,
  RotateCcw,
  CheckCircle2,
  XCircle,
  Ban,
  Clock,
  Info,
  Archive,
  Trash2,
  Zap,
  Unlink,
} from 'lucide-react'
import { Link } from '@tanstack/react-router'
import { cn } from '@/lib/utils'
import { Button } from '@/components/ui/button'
import { RelativeTime } from '@/components/relative-time'
import { externalSourceStyle } from '@/components/external-source'
import { LinkKindMark } from '@/components/task-links'
import { LinkTypeIcon } from '@/components/agent-overview'
import { ResourceLink } from '@/components/resource-link'
import { useAgent, useAgentName } from '@/components/agent-select'
import { A2AStateBadge } from '@/components/a2a-state-badge'
import { A2AIcon } from '@/components/a2a-icon'
import { useOrgId } from '@/hooks/use-org-id'
import { a2aEventTitle, a2aStatus, linkTypeFromUrl, sourceFromUrl } from '@/lib/timeline'
import type { A2APeer, TimelineItem, LifecycleCategory } from '@/lib/timeline'

// ----- top-level component ---------------------------------------------------

// TaskTimeline is the task's activity in order: messages, agent output, events and links as cards, and the task's lifecycle as slim lines on
// the rail between them.
export function TaskTimeline({ items, agentId }: { items: TimelineItem[]; agentId: bigint }) {
  // The agent may be deleted, for an archived task.
  const agentName = useAgent(agentId)?.name ?? 'Agent'

  if (items.length === 0) {
    return <div className="text-muted-foreground">No activity yet.</div>
  }

  return (
    <ol className="relative space-y-3">
      {/* the rail, through the centre of the card icons and lifecycle marks */}
      <div className="absolute top-2 bottom-2 left-[24.5px] w-px bg-border" aria-hidden />
      {items.map((item) => (
        <TimelineRow key={item.id} item={item} agentName={agentName} />
      ))}
    </ol>
  )
}

// ----- row scaffolding ------------------------------------------------------

// The box a lifecycle mark sits in. LifecycleRow insets it so its centre is on
// the rail, where the card icons are.
const MARK = 'flex size-7 shrink-0 items-center justify-center'

// Card is an entry that says something: it spans the width, on top of the
// rail, under a header naming what it is and when. Each kind tints it its own
// way.
function Card({
  icon,
  label,
  meta,
  at,
  className,
  link,
  children,
}: {
  icon: React.ReactNode
  label: React.ReactNode
  meta?: React.ReactNode
  at: Date
  className?: string
  // Shown under the text: where the entry leads.
  link?: React.ReactNode
  children: React.ReactNode
}) {
  return (
    <li className={cn('relative z-10 min-w-0 rounded-lg border bg-card', className)}>
      <div className="flex items-center gap-2 px-4 pt-2.5 text-xs">
        <span className="flex shrink-0 text-foreground">{icon}</span>
        <span className="truncate font-medium text-foreground">{label}</span>
        {meta}
        <span className="ml-auto shrink-0 text-muted-foreground">
          <RelativeTime date={at} />
        </span>
      </div>
      <div className="px-4 pt-1.5 pb-3">
        {children}
        {link}
      </div>
    </li>
  )
}

function TimelineRow({ item, agentName }: { item: TimelineItem; agentName: string }) {
  switch (item.kind) {
    case 'message':
      return <MessageRow item={item} agentName={agentName} />
    case 'external':
      return <ExternalRow item={item} />
    case 'lifecycle':
      return <LifecycleRow item={item} />
    case 'link':
      return <LinkRow item={item} />
  }
}

// ----- per-kind rows ---------------------------------------------------------

// A message is text written to the task. An inbound one is tinted, so the asks
// stand out from what came back, and headed by its author, if it has one; the
// task's own renders under the agent's name. A message of an A2A task is one
// side of a conversation: it has the A2A icon and names the other side, as
// the author of an inbound one and the recipient of the task's own. A report
// has a badge of the state it reported, and the message links to the A2A task
// (its details have an a2a_task_id).
function MessageRow({
  item,
  agentName,
}: {
  item: Extract<TimelineItem, { kind: 'message' }>
  agentName: string
}) {
  const a2aTaskId = item.details?.a2a_task_id
  const link = a2aTaskId ? <A2ATaskLink id={a2aTaskId} /> : undefined
  // Details are free-form: a message without a state gets no badge, and one
  // with a state the badge doesn't know shows as unknown.
  const state = item.details?.state
  const badge = a2aTaskId && state ? <A2AReportBadge id={a2aTaskId} state={state} /> : undefined
  if (!item.inbound) {
    return (
      <AgentCard
        agentName={agentName}
        at={item.at}
        text={item.text}
        recipient={
          item.peer && (
            <>
              <A2AIcon className="relative -top-px mr-1.5 inline size-4" />
              <A2APeerName peer={item.peer} a2aTaskId={a2aTaskId} />
            </>
          )
        }
        badge={badge}
        link={link}
      />
    )
  }
  return (
    <Card
      icon={item.peer ? <A2AIcon className="size-4" /> : <MessageSquare className="size-4" />}
      label={item.peer ? <A2APeerName peer={item.peer} a2aTaskId={a2aTaskId} /> : item.author}
      meta={
        <>
          {badge}
          {item.wakes && <WakeMark />}
        </>
      }
      at={item.at}
      className="border-foreground/15 bg-secondary"
      link={link}
    >
      <Prose text={item.text} />
    </Card>
  )
}

// The tint is a flat gradient over the card's own opaque background, so the
// rail behind the card doesn't show through it. The second pixel of the amber
// edge is an inset shadow, not border width, so the icon stays on the rail.
const EXTERNAL_TINT =
  'border-l-amber-500 bg-linear-to-r from-amber-50/50 to-amber-50/50 shadow-[inset_1px_0_0_var(--color-amber-500)] dark:border-l-amber-400 dark:from-amber-950/15 dark:to-amber-950/15 dark:shadow-[inset_1px_0_0_var(--color-amber-400)]'

// An external event is a notice from outside: an amber edge and a faint amber
// tint. One about an A2A task (its details have an a2a_task_id) links to it in
// place of its raw details and URL, an A2A context URN no browser opens. The
// server writes its own A2A events' descriptions for the agent, so a short
// title heads them, and the description follows as other events' data does.
// An A2A "status" event is a line instead (see A2AStatusRow).
function ExternalRow({ item }: { item: Extract<TimelineItem, { kind: 'external' }> }) {
  if (item.source === 'a2a' && item.type === 'status') return <A2AStatusRow item={item} />
  return <ExternalCard item={item} />
}

function ExternalCard({ item }: { item: Extract<TimelineItem, { kind: 'external' }> }) {
  // Custom events all persist source "custom", so their style comes from the
  // URL they point at; unrecognized URLs keep the generic "External" style.
  const src = externalSourceStyle(
    item.source === 'custom' && item.url ? sourceFromUrl(item.url) : item.source,
  )
  const a2aTaskId = item.details?.a2a_task_id
  const title =
    item.source === 'a2a' ? a2aEventTitle(item.type, item.description) : item.description
  return (
    <Card
      icon={src.icon}
      label={`${src.label} event`}
      meta={item.wakes && <WakeMark />}
      at={item.at}
      className={EXTERNAL_TINT}
      link={a2aTaskId ? <A2ATaskLink id={a2aTaskId} /> : undefined}
    >
      <p className="text-sm font-medium text-foreground">{title}</p>
      {title !== item.description && (
        <p className="mt-1 text-sm text-muted-foreground whitespace-pre-wrap">{item.description}</p>
      )}
      {item.data && (
        <p className="mt-1 text-sm text-muted-foreground whitespace-pre-wrap">{item.data}</p>
      )}
      {!a2aTaskId && item.url && <SourceLink url={item.url} />}
      {!a2aTaskId && item.details && <EventDetails details={item.details} />}
    </Card>
  )
}

// An A2A status event says that an A2A task the task started ended with
// nobody's message: the server failed it, or a user canceled it. It is one
// line, like a lifecycle event: the agent that had the work, linking to its
// task, the state, linking to the A2A task, and the reason.
function A2AStatusRow({ item }: { item: Extract<TimelineItem, { kind: 'external' }> }) {
  const orgId = useOrgId()
  const { peer, state, reason, a2aTaskId } = a2aStatus(item.details, item.data)
  return (
    <li className="relative flex items-center gap-0.5 pl-[11px] text-xs text-muted-foreground">
      <span className={cn(MARK, 'z-10 rounded-full bg-background')}>
        <A2AIcon className="size-3.5" />
      </span>
      <span className="min-w-0 truncate" title={reason}>
        {peer ? <A2APeerName peer={peer} a2aTaskId={a2aTaskId} /> : 'A2A task'}{' '}
        {a2aTaskId ? (
          <Link
            to="/a2a/tasks/$id"
            params={{ id: a2aTaskId }}
            search={{ org: orgId }}
            className="hover:text-primary hover:underline"
          >
            {state}
          </Link>
        ) : (
          state
        )}
        {reason && `: ${reason}`}
      </span>
      {item.wakes && (
        <span className="mx-2 shrink-0">
          <WakeMark />
        </span>
      )}
      <span className="ml-auto shrink-0 pr-4">
        <RelativeTime date={item.at} />
      </span>
    </li>
  )
}

// EventDetails renders the ExternalPayload.details map as raw key/value pairs,
// collapsed by default. The map is source-defined and opaque to the UI: it makes
// no assumptions about which keys are present (a GitHub review comment sets
// path/line/diff_hunk; other sources set their own or none). Values may be
// multi-line (e.g. a diff hunk), so they wrap and preserve whitespace.
function EventDetails({ details }: { details: Record<string, string> }) {
  const entries = Object.entries(details)
  if (entries.length === 0) return null
  return (
    <details className="mt-1.5">
      <summary className="cursor-pointer text-xs text-muted-foreground hover:text-primary">
        Details
      </summary>
      <dl className="mt-1 grid grid-cols-[auto_1fr] gap-x-3 gap-y-1 text-xs">
        {entries.map(([key, value]) => (
          <Fragment key={key}>
            <dt className="font-mono text-muted-foreground">{key}</dt>
            <dd className="font-mono whitespace-pre-wrap break-words text-foreground">{value}</dd>
          </Fragment>
        ))}
      </dl>
    </details>
  )
}

const lifecycleConfig: Record<LifecycleCategory, { icon: React.ReactNode; tone: string }> = {
  created: { icon: <Clock className="h-3.5 w-3.5" />, tone: 'text-amber-600 dark:text-amber-400' },
  started: { icon: <Play className="h-3.5 w-3.5" />, tone: 'text-blue-600 dark:text-blue-400' },
  restarted: {
    icon: <RotateCcw className="h-3.5 w-3.5" />,
    tone: 'text-pink-600 dark:text-pink-400',
  },
  completed: {
    icon: <CheckCircle2 className="h-3.5 w-3.5" />,
    tone: 'text-green-600 dark:text-green-400',
  },
  failed: { icon: <XCircle className="h-3.5 w-3.5" />, tone: 'text-red-600 dark:text-red-400' },
  cancelled: { icon: <Ban className="h-3.5 w-3.5" />, tone: 'text-amber-600 dark:text-amber-400' },
  reset: { icon: <Trash2 className="h-3.5 w-3.5" />, tone: 'text-orange-600 dark:text-orange-400' },
  archived: { icon: <Archive className="h-3.5 w-3.5" />, tone: 'text-muted-foreground' },
  updated: { icon: <Info className="h-3.5 w-3.5" />, tone: 'text-muted-foreground' },
}

// Lifecycle entries are deliberately understated: a small mark on the rail and
// one muted line, with only the icon carrying the colour of what happened.
function LifecycleRow({ item }: { item: Extract<TimelineItem, { kind: 'lifecycle' }> }) {
  const cfg = lifecycleConfig[item.category]
  return (
    // The inset centres the mark on the rail, and the gap starts the summary
    // where the card labels start.
    <li className="relative flex items-center gap-0.5 pl-[11px] text-xs text-muted-foreground">
      <span className={cn(MARK, 'z-10 rounded-full bg-background', cfg.tone)}>{cfg.icon}</span>
      <span className="min-w-0 truncate" title={item.summary}>
        {item.summary}
      </span>
      <span className="ml-auto shrink-0 pr-4">
        <RelativeTime date={item.at} />
      </span>
    </li>
  )
}

// A created link is a card too, a slim one: links are often what a task is
// for. Disabling one is a single muted line, like a lifecycle event.
function LinkRow({ item }: { item: Extract<TimelineItem, { kind: 'link' }> }) {
  if (item.disabled) {
    return (
      <li className="relative flex items-center gap-0.5 pl-[11px] text-xs text-muted-foreground">
        <span className={cn(MARK, 'z-10 rounded-full bg-background')}>
          <Unlink className="size-3.5" />
        </span>
        <span className="min-w-0 truncate">
          Link disabled:{' '}
          <ResourceLink url={item.url} title={item.url} className="hover:underline">
            {item.title}
          </ResourceLink>
        </span>
        <span className="ml-auto shrink-0 pr-4">
          <RelativeTime date={item.at} />
        </span>
      </li>
    )
  }
  return (
    <Card
      icon={<LinkTypeIcon type={linkTypeFromUrl(item.url)} />}
      label="Link created"
      meta={<LinkKindMark kind={item.linkKind} claim={item.claim} />}
      at={item.at}
    >
      <ResourceLink
        url={item.url}
        className="block text-sm font-medium break-words hover:underline"
      >
        {item.title}
      </ResourceLink>
      {item.relevance && <p className="mt-0.5 text-xs text-muted-foreground">{item.relevance}</p>}
    </Card>
  )
}

// AgentCard is what the agent wrote, under its name, or "<agent> → <recipient>"
// for one addressed to someone, with an optional badge beside the heading and
// link under the text.
function AgentCard({
  agentName,
  at,
  text,
  recipient,
  badge,
  link,
}: {
  agentName: string
  at: Date
  text: string
  recipient?: React.ReactNode
  badge?: React.ReactNode
  link?: React.ReactNode
}) {
  return (
    <Card
      icon={<Bot className="size-4 text-violet-700 dark:text-violet-400" />}
      label={
        recipient ? (
          <>
            {agentName}
            <ArrowRight
              className="relative -top-px mx-1.5 inline size-3 text-muted-foreground"
              aria-hidden
            />
            <span className="sr-only"> to </span>
            {recipient}
          </>
        ) : (
          agentName
        )
      }
      meta={badge}
      at={at}
      className="shadow-sm"
      link={link}
    >
      <CollapsibleProse text={text} />
    </Card>
  )
}

// ----- small shared bits -----------------------------------------------------

// WakeMark says the entry woke the task. A narrow header has room for the
// icon only, beside who wrote the entry and a state badge.
function WakeMark() {
  return (
    <span
      title="woke task"
      className="inline-flex shrink-0 items-center gap-1 text-orange-700 dark:text-orange-400"
    >
      <Zap className="size-3" />
      <span className="sr-only sm:not-sr-only">woke task</span>
    </span>
  )
}

// A2APeerName names the other side of an A2A task: the agent, linking to its
// task, or the outside A2A client, which has no gritz task, linking to the A2A
// task.
function A2APeerName({ peer, a2aTaskId }: { peer: A2APeer; a2aTaskId?: string }) {
  const orgId = useOrgId()
  const className = 'hover:text-primary hover:underline'
  if (peer.taskId !== 0n) {
    return (
      <Link
        to="/tasks/$id"
        params={{ id: String(peer.taskId) }}
        search={{ org: orgId }}
        title={`Task #${peer.taskId}`}
        className={className}
      >
        <AgentName agentId={peer.agentId} />
      </Link>
    )
  }
  if (!a2aTaskId) return 'A2A client'
  return (
    <Link
      to="/a2a/tasks/$id"
      params={{ id: a2aTaskId }}
      search={{ org: orgId }}
      title={`A2A task ${a2aTaskId}`}
      className={className}
    >
      A2A client
    </Link>
  )
}

function AgentName({ agentId }: { agentId: bigint }) {
  return useAgentName(agentId)
}

// A2AReportBadge is the state a message reported on an A2A task, linking to
// the A2A task.
function A2AReportBadge({ id, state }: { id: string; state: string }) {
  const orgId = useOrgId()
  return (
    <Link
      to="/a2a/tasks/$id"
      params={{ id }}
      search={{ org: orgId }}
      title={`A2A task ${id}`}
      className="flex shrink-0"
    >
      <A2AStateBadge state={state} />
    </Link>
  )
}

// A2ATaskLink opens the A2A task an entry is about.
function A2ATaskLink({ id }: { id: string }) {
  const orgId = useOrgId()
  return (
    <Link
      to="/a2a/tasks/$id"
      params={{ id }}
      search={{ org: orgId }}
      className="mt-2 inline-block break-all text-xs text-muted-foreground hover:text-primary"
    >
      A2A task <span className="font-mono">{id}</span>
    </Link>
  )
}

function SourceLink({ url }: { url: string }) {
  return (
    <ResourceLink
      url={url}
      className="mt-2 inline-block break-all text-xs text-muted-foreground hover:text-primary"
    >
      {url}
    </ResourceLink>
  )
}

function Prose({ text }: { text: string }) {
  return (
    <div className="prose prose-sm dark:prose-invert max-w-none break-words text-foreground">
      <Markdown remarkPlugins={[remarkGfm]}>{text}</Markdown>
    </div>
  )
}

// Agent output is expanded by default; tall entries can be collapsed behind a "Show less".
function CollapsibleProse({ text }: { text: string }) {
  const long = text.length > 320 || text.split('\n').length > 4
  const [open, setOpen] = useState(true)
  if (!long) return <Prose text={text} />
  return (
    <div>
      <div className={cn(!open && 'relative max-h-24 overflow-hidden')}>
        <Prose text={text} />
        {!open && (
          <div className="pointer-events-none absolute inset-x-0 bottom-0 h-10 bg-gradient-to-t from-card to-transparent" />
        )}
      </div>
      <Button
        variant="ghost"
        size="sm"
        className="mt-1 h-6 px-2 text-xs text-muted-foreground"
        onClick={() => setOpen((o) => !o)}
      >
        {open ? 'Show less' : 'Show more'}
      </Button>
    </div>
  )
}
