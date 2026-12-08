import { formatDistanceToNow } from 'date-fns'
import { Tooltip, TooltipContent, TooltipTrigger } from '@/components/ui/tooltip'

// absoluteTime renders a date the way RelativeTime's tooltip shows it.
export function absoluteTime(date: Date): string {
  return date.toLocaleDateString('en-US', {
    month: 'short',
    day: 'numeric',
    year: 'numeric',
    hour: '2-digit',
    minute: '2-digit',
    hour12: false,
  })
}

export function RelativeTime({ date }: { date: Date }) {
  const absoluteText = absoluteTime(date)

  return (
    <Tooltip>
      <TooltipTrigger className="cursor-default">
        {formatDistanceToNow(date, { addSuffix: true })}
      </TooltipTrigger>
      <TooltipContent>{absoluteText}</TooltipContent>
    </Tooltip>
  )
}
