import { Fragment, useState } from 'react'
import Markdown from 'react-markdown'
import remarkGfm from 'remark-gfm'
import {
  Bot,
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
} from 'lucide-react'
import { cn } from '@/lib/utils'
import { Button } from '@/components/ui/button'
import { RelativeTime } from '@/components/relative-time'
import { externalSourceStyle } from '@/components/external-source'
import { LinkKindMark } from '@/components/task-links'
import { AgentMonogram, LinkTypeIcon, nameHue } from '@/components/agent-overview'
import { ResourceLink } from '@/components/resource-link'
import { useAgent } from '@/components/agent-select'
import { agentMonogram } from '@/lib/agents'
import { linkTypeFromUrl, sameActor, sourceFromUrl } from '@/lib/timeline'
import type { TimelineItem, LifecycleCategory } from '@/lib/timeline'

// ----- top-level component ---------------------------------------------------

// TaskTimeline is the task's activity in order: messages as a conversation,
// events and links as cards, and the task's lifecycle as slim lines on the
// rail between them.
export function TaskTimeline({ items, agentId }: { items: TimelineItem[]; agentId: bigint }) {
  if (items.length === 0) {
    return <div className="text-muted-foreground">No activity yet.</div>
  }

  return (
    <ol className="@container relative space-y-3">
      {/* the rail, through the centre of the avatars, card icons and lifecycle marks */}
      <div className="absolute top-2 bottom-2 left-[24.5px] w-px bg-border" aria-hidden />
      {items.map((item, i) =>
        item.kind === 'message' ? (
          <MessageRow
            key={item.id}
            item={item}
            agentId={agentId}
            continues={continuesMessage(items[i - 1], item)}
            continued={continuesMessage(item, items[i + 1])}
          />
        ) : (
          <TimelineRow key={item.id} item={item} />
        ),
      )}
    </ol>
  )
}

type MessageItem = Extract<TimelineItem, { kind: 'message' }>

// Messages one sender adds in a row, minutes apart, read as one turn.
const TURN_MS = 5 * 60_000

// continuesMessage reports whether next carries on prev's turn: both are
// messages from the same sender, with nothing between them.
function continuesMessage(prev: TimelineItem | undefined, next: TimelineItem | undefined) {
  return (
    prev?.kind === 'message' &&
    next?.kind === 'message' &&
    sameActor(prev.actor, next.actor) &&
    next.at.getTime() - prev.at.getTime() < TURN_MS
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
  children,
}: {
  icon: React.ReactNode
  label: React.ReactNode
  meta?: React.ReactNode
  at: Date
  className?: string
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
      <div className="px-4 pt-1.5 pb-3">{children}</div>
    </li>
  )
}

function TimelineRow({ item }: { item: Exclude<TimelineItem, MessageItem> }) {
  switch (item.kind) {
    case 'external':
      return <ExternalRow item={item} />
    case 'lifecycle':
      return <LifecycleRow item={item} />
    case 'link':
      return <LinkRow item={item} />
  }
}

// ----- messages --------------------------------------------------------------

// Turn is the scaffolding of something an actor said: a bubble the width of
// the timeline, over the rail as the cards are, that opens with the actor's avatar and name. The
// avatar sits on the rail, where the cards have their icon.
function Turn({
  avatar,
  name,
  chip,
  wakes,
  at,
  hue,
  continues = false,
  continued = false,
  className,
  children,
}: {
  avatar: React.ReactNode
  name: string
  chip?: React.ReactNode
  wakes?: boolean
  at: Date
  // The actor's colour, for the classes that read --h.
  hue?: number
  // The turn carries on the one above it: no avatar, no name.
  continues?: boolean
  // The row below carries on this turn.
  continued?: boolean
  // The bubble's.
  className?: string
  children: React.ReactNode
}) {
  return (
    <li
      style={{ '--h': hue } as React.CSSProperties}
      className={cn(
        'group relative z-10 min-w-0 rounded-lg border px-4 py-2.5',
        continued && 'mb-1',
        className,
      )}
    >
      {continues ? (
        // A follow-up has no header: its time shows over the corner on hover.
        <span className="absolute top-2.5 right-4 z-10 flex items-center gap-2 rounded bg-inherit pl-2 text-xs text-muted-foreground opacity-0 transition-opacity group-hover:opacity-100">
          {wakes && <WakeMark />}
          <RelativeTime date={at} />
        </span>
      ) : (
        // The outdent centres the avatar on the rail.
        <div className="mb-1.5 -ml-0.5 flex items-center gap-2 text-xs">
          <span className="flex shrink-0">{avatar}</span>
          <span className="min-w-0 truncate font-semibold text-foreground">{name}</span>
          {chip}
          {wakes && <WakeMark />}
          <span className="ml-auto shrink-0 text-muted-foreground">
            <RelativeTime date={at} />
          </span>
        </div>
      )}
      {children}
    </li>
  )
}

// What a trigger says is set apart from what people say: dashed, untinted.
const TRIGGER_BUBBLE = 'border-dashed border-foreground/25 bg-secondary'

// The classes of a chip in the actor's colour.
const HUE_CHIP =
  'bg-[oklch(0.94_0.05_var(--h))] text-[oklch(0.42_0.13_var(--h))] dark:bg-[oklch(0.38_0.07_var(--h))] dark:text-[oklch(0.9_0.08_var(--h))]'

// A message is something said in the task: an instruction from a person or a
// trigger, or the agent's report. A person's bubble is tinted their own colour,
// so the asks stand out from what came back; the agent's is a plain card.
function MessageRow({
  item,
  agentId,
  continues,
  continued,
}: {
  item: MessageItem
  agentId: bigint
  continues: boolean
  continued: boolean
}) {
  // The agent may be deleted, for an archived task.
  const agent = useAgent(agentId)
  const { actor } = item
  const name =
    actor.kind === 'user'
      ? actor.name
      : actor.kind === 'agent'
        ? (agent?.name ?? 'Agent')
        : actor.kind === 'trigger'
          ? 'Trigger'
          : 'Unknown'
  const hue =
    actor.kind === 'user'
      ? nameHue(actor.name)
      : actor.kind === 'agent' && agent
        ? (agent.monogramHue ?? nameHue(agent.name))
        : undefined
  return (
    <Turn
      avatar={<MessageAvatar actor={actor} agentId={agentId} />}
      name={name}
      chip={
        actor.kind === 'agent' && (
          <span
            className={cn(
              'inline-flex min-w-0 shrink-[999] items-center gap-1 overflow-hidden rounded-full px-1.5 py-px text-[10px] font-medium [&_svg]:shrink-0',
              HUE_CHIP,
            )}
          >
            <Bot className="size-3" />
            agent
          </span>
        )
      }
      wakes={item.wakes}
      at={item.at}
      hue={hue}
      continues={continues}
      continued={continued}
      className={cn(
        actor.kind === 'agent' && 'bg-card shadow-sm',
        actor.kind === 'user' &&
          'border-[oklch(0.9_0.04_var(--h))] bg-[oklch(0.975_0.016_var(--h))] dark:border-[oklch(0.38_0.05_var(--h))] dark:bg-[oklch(0.27_0.03_var(--h))]',
        (actor.kind === 'trigger' || actor.kind === 'unknown') && TRIGGER_BUBBLE,
      )}
    >
      {actor.kind === 'agent' ? <CollapsibleProse text={item.text} /> : <Prose text={item.text} />}
      {item.url && <SourceLink url={item.url} />}
    </Turn>
  )
}

// MessageAvatar is who sent a message: a person's monogram is round, the
// agent's is its own square one, and a trigger's is a bolt.
function MessageAvatar({ actor, agentId }: { actor: MessageItem['actor']; agentId: bigint }) {
  const agent = useAgent(agentId)
  const base = 'size-5 text-[8px]'
  switch (actor.kind) {
    case 'user':
      return <AgentMonogram name={actor.name} className={cn('rounded-full', base)} />
    case 'agent':
      return (
        <AgentMonogram
          {...(agent ? agentMonogram(agent) : { name: '' })}
          className={cn('rounded', base)}
        />
      )
    case 'trigger':
      return (
        <span
          aria-hidden="true"
          className={cn(
            'flex items-center justify-center rounded-full border border-dashed border-foreground/25 bg-background text-orange-700 dark:text-orange-400',
            base,
          )}
        >
          <Zap className="size-3" />
        </span>
      )
    case 'unknown':
      return (
        <span
          aria-hidden="true"
          className={cn(
            'flex items-center justify-center rounded-full bg-background font-semibold text-muted-foreground',
            base,
          )}
        >
          ?
        </span>
      )
  }
}

// ----- per-kind rows ---------------------------------------------------------

// An external event is a notice from outside: an amber edge and a faint amber
// tint.
function ExternalRow({ item }: { item: Extract<TimelineItem, { kind: 'external' }> }) {
  // Custom events all persist source "custom", so their style comes from the
  // URL they point at; unrecognized URLs keep the generic "External" style.
  const src = externalSourceStyle(
    item.source === 'custom' && item.url ? sourceFromUrl(item.url) : item.source,
  )
  const body = (
    <>
      <p className="text-sm font-medium text-foreground">{item.description}</p>
      {item.data && (
        <p className="mt-1 text-sm text-muted-foreground whitespace-pre-wrap">{item.data}</p>
      )}
      {item.url && <SourceLink url={item.url} />}
      {item.details && <EventDetails details={item.details} />}
    </>
  )
  // MOCK: the event a trigger made the task from is the trigger speaking.
  if (item.triggered) {
    return (
      <Turn
        avatar={<MessageAvatar actor={{ kind: 'trigger' }} agentId={0n} />}
        name="Trigger"
        chip={
          <span className="inline-flex min-w-0 shrink-[999] items-center gap-1 text-muted-foreground [&_svg]:size-3.5 [&_svg]:shrink-0">
            {src.icon}
            <span className="truncate">{src.label} event</span>
          </span>
        }
        wakes={item.wakes}
        at={item.at}
        className={TRIGGER_BUBBLE}
      >
        {body}
      </Turn>
    )
  }
  return (
    <Card
      icon={src.icon}
      label={`${src.label} event`}
      meta={item.wakes && <WakeMark />}
      at={item.at}
      // The tint is a flat gradient over the card's own opaque background, so
      // the rail behind the card doesn't show through it.
      // The second pixel of the amber edge is an inset shadow, not border width,
      // so the icon stays on the rail.
      className="border-l-amber-500 bg-linear-to-r from-amber-50/50 to-amber-50/50 shadow-[inset_1px_0_0_var(--color-amber-500)] dark:border-l-amber-400 dark:from-amber-950/15 dark:to-amber-950/15 dark:shadow-[inset_1px_0_0_var(--color-amber-400)]"
    >
      {body}
    </Card>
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
// for.
function LinkRow({ item }: { item: Extract<TimelineItem, { kind: 'link' }> }) {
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

// ----- small shared bits -----------------------------------------------------

function WakeMark() {
  return (
    <span
      title="Woke the task"
      className="inline-flex shrink-0 items-center gap-1 text-orange-700 dark:text-orange-400"
    >
      <Zap className="size-3" />
      {/* Where the timeline is narrow the bolt says it alone. */}
      <span className="hidden @2xl:inline">woke task</span>
    </span>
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
      <Markdown
        remarkPlugins={[remarkGfm]}
        components={{
          // A table wider than the bubble scrolls inside it instead of
          // widening the timeline.
          table: ({ children }) => (
            <div className="overflow-x-auto">
              <table>{children}</table>
            </div>
          ),
        }}
      >
        {text}
      </Markdown>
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
