import { timestampDate } from '@bufbuild/protobuf/wkt'
import { cn } from '@/lib/utils'
import type { TaskLink } from '@/gen/gritz/v1/gritz_pb'
import { linkTypeFromUrl } from '@/lib/timeline'
import { LinkTypeIcon } from '@/components/agent-overview'
import { ResourceLink } from '@/components/resource-link'
import { absoluteTime } from '@/components/relative-time'
import { Tooltip, TooltipContent, TooltipTrigger } from '@/components/ui/tooltip'

// TaskLinks is the read-only links section of the task sidebar: a stack of
// compact cards for the task's links (PRs, issues, tickets), each with an icon
// for what it points at and, for a subscribed link, its kind and claim. A
// disabled link is greyed out. It binds directly to listLinks.links — no
// mutations.
export function TaskLinks({ links }: { links: TaskLink[] }) {
  if (links.length === 0) {
    return (
      <p className="text-xs leading-relaxed text-muted-foreground">
        Nothing yet. The agent adds links (PRs, issues, tickets) as it works.
      </p>
    )
  }

  // Newest first — mirrors the timeline's mental model.
  const ordered = [...links].sort((a, b) => sortKey(b) - sortKey(a))

  return (
    <ul className="flex flex-col gap-2">
      {ordered.map((link) => (
        <LinkCard key={String(link.id)} link={link} />
      ))}
    </ul>
  )
}

function sortKey(link: TaskLink): number {
  return link.createdAt ? timestampDate(link.createdAt).getTime() : 0
}

function LinkCard({ link }: { link: TaskLink }) {
  const disabledAt = link.disabledAt ? timestampDate(link.disabledAt) : undefined
  return (
    <li>
      <ResourceLink
        url={link.url}
        title={link.url}
        className={cn(
          'flex items-start gap-2.5 rounded-lg border bg-card p-2.5 transition-colors hover:border-muted-foreground/40 hover:bg-accent/50',
          disabledAt && 'opacity-60',
        )}
      >
        <LinkTypeIcon type={linkTypeFromUrl(link.url)} className="mt-0.5" />
        <span className="flex min-w-0 flex-col gap-0.5">
          <span className="break-words text-[13px] font-medium leading-snug text-foreground">
            {link.title || link.url}
          </span>
          {link.relevance && (
            <span className="text-xs leading-snug text-muted-foreground">{link.relevance}</span>
          )}
          <LinkKindMark kind={link.kind} claim={link.claim} disabledAt={disabledAt} />
        </span>
      </ResourceLink>
    </li>
  )
}

// LinkKindMark says how a link is subscribed: its kind, and the claim it holds
// ("github.pr as owner"), or "disabled" once it no longer is. A link stored
// without a kind shows nothing.
export function LinkKindMark({
  kind,
  claim,
  disabledAt,
}: {
  kind: string
  claim: string
  disabledAt?: Date
}) {
  if (disabledAt) {
    return (
      <Tooltip>
        <TooltipTrigger asChild>
          <span className="w-fit text-xs text-muted-foreground">disabled</span>
        </TooltipTrigger>
        <TooltipContent className="max-w-xs">
          Disabled {absoluteTime(disabledAt)}: the link receives no events and holds no claim.
        </TooltipContent>
      </Tooltip>
    )
  }
  if (kind === '') return null
  return (
    <Tooltip>
      <TooltipTrigger asChild>
        <span className="w-fit text-xs text-muted-foreground">
          <code className="font-mono">{kind}</code>
          {claim && (
            <>
              {' '}
              as <code className="font-mono">{claim}</code>
            </>
          )}
        </span>
      </TooltipTrigger>
      <TooltipContent className="max-w-xs space-y-1">
        <div>Subscribed: the events link kind {kind} lists wake the task.</div>
        {claim && (
          <div>
            Holds the claim {claim} while the task is unarchived: triggers that yield to it create
            no task for this resource.
          </div>
        )}
      </TooltipContent>
    </Tooltip>
  )
}
