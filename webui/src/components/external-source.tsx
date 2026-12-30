import { Bell, CalendarClock } from 'lucide-react'
import { GithubIcon } from '@/components/github-icon'
import { AtlassianIcon } from '@/components/atlassian-icon'
import { DynatraceIcon } from '@/components/dynatrace-icon'
import { PagerDutyIcon } from '@/components/pagerduty-icon'
import { A2AIcon } from '@/components/a2a-icon'

// externalSourceStyle maps a source string — the persisted ExternalPayload.source
// for external events, or the URL-inferred source (sourceFromUrl) for links —
// onto the icon and label shown in the timeline and links list.
// github/jira/dynatrace/pagerduty/a2a/gritz are recognized; anything else (including empty) falls through to a
// generic "External" style.
export function externalSourceStyle(source: string): {
  icon: React.ReactNode
  label: string
} {
  switch (source.toLowerCase()) {
    case 'github':
      return {
        icon: <GithubIcon className="h-4 w-4" />,
        label: 'GitHub',
      }
    // Jira events arrive with the persisted source "jira"; the Jira event and
    // link types belong to the source "atlassian".
    case 'jira':
    case 'atlassian':
      return {
        icon: <AtlassianIcon className="h-4 w-4" />,
        label: 'Jira',
      }
    case 'dynatrace':
      return {
        icon: <DynatraceIcon className="h-4 w-4" />,
        label: 'Dynatrace',
      }
    case 'pagerduty':
      return {
        icon: <PagerDutyIcon className="h-4 w-4" />,
        label: 'PagerDuty',
      }
    case 'a2a':
      return {
        icon: <A2AIcon className="h-4 w-4" />,
        label: 'A2A',
      }
    case 'gritz':
      return {
        icon: <CalendarClock className="h-4 w-4" />,
        label: 'gritz',
      }
    default:
      return {
        icon: <Bell className="h-4 w-4" />,
        label: 'External',
      }
  }
}
