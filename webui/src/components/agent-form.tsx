import { useMemo, useState } from 'react'
import { AgentMonogramPicker } from '@/components/agent-monogram-picker'
import { Link, useNavigate } from '@tanstack/react-router'
import { createQueryOptions, useMutation, useQuery, useTransport } from '@connectrpc/connect-query'
import { useQueries } from '@tanstack/react-query'
import {
  fireSchedule,
  getTask,
  getEventTypes,
  listAgents,
  listWorkspaces,
} from '@/gen/gritz/v1/gritz-GritzService_connectquery'
import type {
  Agent,
  AgentSchedule,
  AttrDef,
  EventTypeDef,
  FeatureDecl,
  LinkTypeDef,
} from '@/gen/gritz/v1/gritz_pb'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { Switch } from '@/components/ui/switch'
import { Tooltip, TooltipContent, TooltipTrigger } from '@/components/ui/tooltip'
import { Textarea } from '@/components/ui/textarea'
import { VariableFields } from '@/components/variable-fields'
import { Badge } from '@/components/ui/badge'
import { Combobox } from '@/components/combobox'
import { EventTypePicker, SOURCE_LABELS } from '@/components/event-type-picker'
import { FieldLabel, SaveBar, SectionHeading } from '@/components/form-layout'
import {
  AgentMonogram,
  CloneAgentMenuItem,
  LinkKindItem,
  LinkTypeIcon,
  linkTypeName,
  TriggerItem,
} from '@/components/agent-overview'
import { agentOption } from '@/components/agent-select'
import { DeleteAgentDialog } from '@/components/delete-agent-dialog'
import { TaskSwitcherDialog } from '@/components/task-switcher'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { RelativeTime } from '@/components/relative-time'
import { CopyButton } from '@/components/copy-button'
import { agentCardUrl } from '@/lib/a2a'
import { useOrgId } from '@/hooks/use-org-id'
import { cn } from '@/lib/utils'
import {
  ArrowDown,
  ArrowUp,
  CalendarClock,
  ChevronLeft,
  ChevronRight,
  Ellipsis,
  FlaskConical,
  Link2,
  Play,
  Plus,
  Trash2,
  Zap,
} from 'lucide-react'
import type { LucideIcon } from 'lucide-react'
import {
  agentFormError,
  agentMonogram,
  autolinkPlaceholder,
  CONDITION_OPS,
  emptyLinkKind,
  emptySchedule,
  emptyTrigger,
  GRITZ_SOURCE,
  isScheduleTrigger,
  linkEventTypes,
  linkKindName,
  SCHEDULE_LINK_TYPE,
  scheduleName,
  scheduleTrigger,
  scheduleUrl,
  splitClaims,
  triggerLinkKinds,
  type AgentFormValues,
  type ConditionDraft,
  type LinkEventDraft,
  type LinkKindDraft,
  type ScheduleDraft,
  type TriggerDraft,
  withoutAutolink,
} from '@/lib/agents'
import { AUTO_ARCHIVE_PRESETS } from '@/lib/duration'
import { attrName, eventTypeId, findEventType } from '@/lib/event-types'
import { variablesToSet } from '@/lib/variables'
import { describeCron, nextRunLabel, timezoneOptions } from '@/lib/schedule'
import { timestampDate } from '@bufbuild/protobuf/wkt'

// Radix Select can't hold an empty value, so "no link" gets a sentinel.
const NO_LINK = '__none__'
// Prefixes a link type in the trigger's link select: picking it adds a link
// kind of that type.
const CREATE_LINK = '__create__:'

// Keys for the trigger, schedule and link kind cards, so a card's open state follows it
// when the list is reordered or an entry is removed.
let keySeq = 0
const newKey = () => keySeq++

function moveItem<T>(items: T[], index: number, by: number): T[] {
  const next = [...items]
  const [moved] = next.splice(index, 1)
  next.splice(index + by, 0, moved)
  return next
}

interface AgentFormProps {
  // The saved agent being edited; unset while creating one.
  agentId?: bigint
  // The saved agent's schedules as last loaded, for their run state: they
  // follow fires without reseeding the form.
  savedSchedules?: AgentSchedule[]
  initialValues: AgentFormValues
  submitLabel: string
  isSubmitting?: boolean
  error?: string | null
  onSubmit: (values: AgentFormValues) => void | Promise<void>
}

// AgentForm is the agent page: a header with the agent's name and actions,
// and a column that edits its task template, its link kinds, its triggers and
// its schedules. The trigger and link kind editors are driven by
// GetEventTypes.
export function AgentForm({
  agentId,
  savedSchedules,
  initialValues,
  submitLabel,
  isSubmitting,
  error,
  onSubmit,
}: AgentFormProps) {
  const orgId = useOrgId()
  const navigate = useNavigate()
  const [values, setValues] = useState<AgentFormValues>(initialValues)
  const [triggerKeys, setTriggerKeys] = useState(() => initialValues.triggers.map(newKey))
  const [scheduleKeys, setScheduleKeys] = useState(() => initialValues.schedules.map(newKey))
  const [linkKeys, setLinkKeys] = useState(() => initialValues.links.map(newKey))
  const timezones = useMemo(() => timezoneOptions(), [])

  const { data: eventTypesData } = useQuery(getEventTypes, {})
  const eventTypes = useMemo(() => eventTypesData?.eventTypes ?? [], [eventTypesData])
  const linkTypes = useMemo(() => eventTypesData?.linkTypes ?? [], [eventTypesData])

  const { data: workspacesData } = useQuery(listWorkspaces, {})
  const runners = useMemo(
    () => [...new Set(workspacesData?.workspaces.map((ws) => ws.runnerId) ?? [])],
    [workspacesData],
  )
  const workspaces = useMemo(
    () => workspacesData?.workspaces.filter((ws) => ws.runnerId === values.runner) ?? [],
    [workspacesData, values.runner],
  )
  const workspace = workspaces.find((ws) => ws.name === values.workspace)

  // Every claim some agent's link kinds stamp, offered as a hint for yield_to:
  // a misspelled claim yields to nothing.
  const { data: agentsData } = useQuery(listAgents, {})
  const knownClaims = useMemo(() => {
    const claims = new Set<string>()
    for (const agent of agentsData?.agents ?? []) {
      for (const link of agent.links) if (link.claim) claims.add(link.claim)
    }
    for (const link of values.links) if (link.claim.trim()) claims.add(link.claim.trim())
    return [...claims].sort()
  }, [agentsData, values.links])

  const formError = agentFormError(values)
  // An agent not yet created is unsaved as it stands, so a clone can be
  // created without first being edited.
  const dirty = useMemo(
    () => agentId === undefined || JSON.stringify(values) !== JSON.stringify(initialValues),
    [agentId, values, initialValues],
  )

  // Discarding a draft agent abandons it; discarding edits to a saved one
  // resets the form.
  const discard = () => {
    if (agentId === undefined) {
      navigate({ to: '/agents', search: { org: orgId } })
      return
    }
    setValues(initialValues)
    setTriggerKeys(initialValues.triggers.map(newKey))
    setScheduleKeys(initialValues.schedules.map(newKey))
    setLinkKeys(initialValues.links.map(newKey))
  }

  const setTrigger = (index: number, trigger: TriggerDraft) =>
    setValues((prev) => ({
      ...prev,
      triggers: prev.triggers.map((t, i) => (i === index ? trigger : t)),
    }))
  const addTrigger = () => {
    setValues((prev) => ({ ...prev, triggers: [...prev.triggers, emptyTrigger] }))
    setTriggerKeys((prev) => [...prev, newKey()])
  }
  const moveTrigger = (index: number, by: number) => {
    setValues((prev) => ({ ...prev, triggers: moveItem(prev.triggers, index, by) }))
    setTriggerKeys((prev) => moveItem(prev, index, by))
  }
  const removeTrigger = (index: number) => {
    setValues((prev) => ({ ...prev, triggers: prev.triggers.filter((_, i) => i !== index) }))
    setTriggerKeys((prev) => prev.filter((_, i) => i !== index))
  }

  const setSchedule = (index: number, schedule: ScheduleDraft) =>
    setValues((prev) => ({
      ...prev,
      schedules: prev.schedules.map((s, i) => (i === index ? schedule : s)),
    }))
  // Adding a schedule adds a trigger on every schedule.fired of the agent,
  // unless it already has a trigger on schedule.fired.
  const addSchedule = () => {
    const add = !values.triggers.some(isScheduleTrigger)
    setValues({
      ...values,
      schedules: [...values.schedules, emptySchedule()],
      triggers: add ? [...values.triggers, scheduleTrigger] : values.triggers,
    })
    setScheduleKeys((prev) => [...prev, newKey()])
    if (add) setTriggerKeys((prev) => [...prev, newKey()])
  }
  const moveSchedule = (index: number, by: number) => {
    setValues((prev) => ({ ...prev, schedules: moveItem(prev.schedules, index, by) }))
    setScheduleKeys((prev) => moveItem(prev, index, by))
  }
  // Removing the last schedule removes the triggers on schedule.fired.
  // Removing a schedule removes the autolink entries that name it.
  const removeSchedule = (index: number) => {
    const schedules = values.schedules.filter((_, i) => i !== index)
    const keep = values.triggers.map((t) => schedules.length > 0 || !isScheduleTrigger(t))
    setValues({
      ...values,
      schedules,
      triggers: values.triggers.filter((_, i) => keep[i]),
      links: withoutAutolink(values.links, scheduleUrl(values.schedules[index])),
    })
    setScheduleKeys((prev) => prev.filter((_, i) => i !== index))
    setTriggerKeys((prev) => prev.filter((_, i) => keep[i]))
  }

  const setLink = (index: number, link: LinkKindDraft) =>
    setValues((prev) => ({ ...prev, links: prev.links.map((l, i) => (i === index ? link : l)) }))
  const addLink = () => {
    setValues((prev) => ({ ...prev, links: [...prev.links, emptyLinkKind] }))
    setLinkKeys((prev) => [...prev, newKey()])
  }
  // Adds a link kind of type under its default name, and points the trigger at
  // it, so a trigger can be given a link before the agent follows anything.
  const createTriggerLink = (index: number, type: string) => {
    setValues((prev) => ({
      ...prev,
      links: [...prev.links, { ...emptyLinkKind, type }],
      triggers: prev.triggers.map((t, i) => (i === index ? { ...t, link: type } : t)),
    }))
    setLinkKeys((prev) => [...prev, newKey()])
  }
  const removeLink = (index: number) => {
    // Triggers that gave their task a link of the removed kind give it none.
    setValues((prev) => {
      const kind = linkKindName(prev.links[index])
      return {
        ...prev,
        links: prev.links.filter((_, i) => i !== index),
        triggers: prev.triggers.map((t) => (t.link === kind ? { ...t, link: '' } : t)),
      }
    })
    setLinkKeys((prev) => prev.filter((_, i) => i !== index))
  }

  const handleSubmit = (e: React.FormEvent) => {
    e.preventDefault()
    if (formError) return
    // Send only the variables the workspace declares, leaving blank ones unset
    // so the workspace's defaults apply. Keep them as saved when the workspace
    // isn't registered right now.
    const variables = workspace
      ? variablesToSet(
          Object.fromEntries(
            workspace.variables.map((decl) => [decl.name, values.variables[decl.name] ?? '']),
          ),
        )
      : values.variables
    void onSubmit({ ...values, variables })
  }

  const title = values.name.trim() || 'New agent'
  return (
    <form onSubmit={handleSubmit} className="flex h-full min-h-0">
      <div className="flex min-w-0 flex-1 flex-col">
        <div className="relative min-h-0 flex-1 overflow-y-auto">
          <div className="mx-auto max-w-3xl space-y-12 px-6 py-8">
            <header className="space-y-3">
              <Link
                to="/agents"
                search={{ org: orgId }}
                className="inline-flex items-center gap-1 text-sm text-muted-foreground transition-colors hover:text-foreground"
              >
                <ChevronLeft className="h-4 w-4" />
                Agents
              </Link>
              <div className="flex flex-wrap items-center gap-3">
                <AgentMonogramPicker
                  name={title}
                  value={values.monogram}
                  onChange={(monogram) => setValues((prev) => ({ ...prev, monogram }))}
                />
                <div className="min-w-0 flex-1">
                  <h1 className="truncate text-2xl font-semibold tracking-tight">{title}</h1>
                  {values.runner && values.workspace && (
                    <div className="truncate font-mono text-xs text-muted-foreground">
                      {values.runner}/{values.workspace}
                    </div>
                  )}
                </div>
                {agentId !== undefined && (
                  <Button asChild variant="outline" size="sm">
                    <Link to="/tasks/new" search={{ org: orgId, agent: String(agentId) }}>
                      <Play className="size-3.5" />
                      Run
                    </Link>
                  </Button>
                )}
                <Button asChild variant="outline" size="sm">
                  <Link to="/agents/test-event" search={{ org: orgId }}>
                    <FlaskConical className="h-4 w-4" />
                    Test event
                  </Link>
                </Button>
                {agentId !== undefined && <AgentMenu agentId={agentId} name={initialValues.name} />}
              </div>
            </header>

            <section id="agent-template" className="scroll-mt-8 space-y-5">
              <SectionHeading
                title="Template"
                description="What every task of this agent starts from."
              />

              <div className="space-y-2">
                <Label htmlFor="agent-name">Name</Label>
                <Input
                  id="agent-name"
                  className="max-w-sm"
                  placeholder="implementer"
                  value={values.name}
                  onChange={(e) => setValues({ ...values, name: e.target.value })}
                  required
                />
              </div>

              <div className="space-y-2">
                <Label htmlFor="agent-description">Description</Label>
                <Textarea
                  id="agent-description"
                  rows={2}
                  placeholder="What this agent does, for the agents and A2A clients that hand it work."
                  value={values.description}
                  onChange={(e) => setValues({ ...values, description: e.target.value })}
                />
                <p className="text-xs text-muted-foreground">
                  Optional. Tasks of agents that can send this agent work over A2A choose it by
                  this. If the agent is published over A2A, this is also the description on its
                  agent card, which anyone with the card URL can read without signing in.
                </p>
              </div>

              <div className="grid gap-4 md:grid-cols-2">
                <div className="space-y-2">
                  <FieldLabel
                    htmlFor="agent-runner"
                    hint="Tasks already created keep the runner, workspace and variables they were created with."
                  >
                    Runner
                  </FieldLabel>
                  <Select
                    value={values.runner}
                    onValueChange={(runner) =>
                      // Workspaces are per runner, so the previous one likely doesn't apply.
                      setValues({ ...values, runner, workspace: '', variables: {}, features: [] })
                    }
                  >
                    <SelectTrigger id="agent-runner" className="w-full">
                      <SelectValue placeholder="Select a runner" />
                    </SelectTrigger>
                    <SelectContent>
                      {withCurrent(runners, values.runner).map((r) => (
                        <SelectItem key={r} value={r}>
                          {r}
                        </SelectItem>
                      ))}
                    </SelectContent>
                  </Select>
                </div>

                <div className="space-y-2">
                  <Label htmlFor="agent-workspace">Workspace</Label>
                  <Combobox
                    id="agent-workspace"
                    value={values.workspace}
                    onChange={(ws) =>
                      setValues({ ...values, workspace: ws, variables: {}, features: [] })
                    }
                    disabled={!values.runner}
                    placeholder={values.runner ? 'Select a workspace' : 'Select a runner first'}
                    searchPlaceholder="Search workspaces..."
                    emptyText="No workspace found."
                    options={withCurrent(
                      workspaces.map((ws) => ws.name),
                      values.workspace,
                    ).map((name) => ({
                      value: name,
                      label: name,
                      description: workspaces.find((ws) => ws.name === name)?.description,
                    }))}
                  />
                </div>
              </div>

              <VariableFields
                decls={workspace?.variables ?? []}
                values={values.variables}
                onChange={(variables) => setValues({ ...values, variables })}
              />

              <FeatureFields
                decls={workspace?.features ?? []}
                selected={values.features}
                onChange={(features) => setValues({ ...values, features })}
              />

              <div className="space-y-2">
                <FieldLabel
                  htmlFor="agent-prompt"
                  hint="The first message of every task its triggers create. Tasks created by hand start with their own messages."
                >
                  Prompt
                </FieldLabel>
                <Textarea
                  id="agent-prompt"
                  className="min-h-40 font-mono leading-relaxed md:text-[13px]"
                  placeholder="Implement the issue and open a pull request."
                  value={values.prompt}
                  onChange={(e) => setValues({ ...values, prompt: e.target.value })}
                />
              </div>

              <div className="space-y-2">
                <FieldLabel
                  htmlFor="agent-auto-archive"
                  hint="How long its tasks stay finished before they are archived and their sandbox reclaimed."
                >
                  Auto-archive
                </FieldLabel>
                <Select
                  value={values.autoArchive}
                  onValueChange={(autoArchive) => setValues({ ...values, autoArchive })}
                >
                  <SelectTrigger id="agent-auto-archive" className="w-full md:w-60">
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    {AUTO_ARCHIVE_PRESETS.map((p) => (
                      <SelectItem key={p.value} value={p.value}>
                        {p.label}
                      </SelectItem>
                    ))}
                    {!AUTO_ARCHIVE_PRESETS.some((p) => p.value === values.autoArchive) && (
                      <SelectItem value={values.autoArchive}>{values.autoArchive}s</SelectItem>
                    )}
                  </SelectContent>
                </Select>
              </div>
            </section>

            <section id="agent-schedules" className="scroll-mt-8 space-y-5">
              <SectionHeading
                title="Schedules"
                description="Clocks that emit a schedule.fired event whenever their cron expression matches. Triggers on it create tasks; link kinds deliver it to linked tasks."
                hint="Renaming or reordering a schedule keeps its next run. Changing its cron expression, timezone or enabled switch counts the next run from the save."
                action={
                  <Button type="button" variant="outline" size="sm" onClick={addSchedule}>
                    <Plus className="h-4 w-4" />
                    Add schedule
                  </Button>
                }
              />
              {values.schedules.length === 0 ? (
                <EmptyState icon={CalendarClock}>None.</EmptyState>
              ) : (
                <div className="space-y-3">
                  {values.schedules.map((schedule, index) => (
                    <ScheduleEditor
                      key={scheduleKeys[index]}
                      index={index}
                      count={values.schedules.length}
                      schedule={schedule}
                      saved={savedSchedules?.find((s) => String(s.id) === schedule.id)}
                      autolinkedBy={values.links
                        .filter((l) => l.autolink.includes(scheduleUrl(schedule)))
                        .map(linkKindName)}
                      timezones={timezones}
                      onChange={(s) => setSchedule(index, s)}
                      onMove={(by) => moveSchedule(index, by)}
                      onRemove={() => removeSchedule(index)}
                    />
                  ))}
                </div>
              )}
            </section>

            <section id="agent-starts" className="scroll-mt-8 space-y-5">
              <SectionHeading
                title="Starts on"
                description="Triggers that create a task when a matching event arrives. Checked top to bottom; the first match wins."
                hint="A trigger never wakes an existing task. Other agents' triggers are evaluated independently."
                action={
                  <Button type="button" variant="outline" size="sm" onClick={addTrigger}>
                    <Plus className="h-4 w-4" />
                    Add trigger
                  </Button>
                }
              />
              {values.triggers.length === 0 ? (
                <EmptyState icon={Zap}>
                  Manual only. Tasks of this agent are only created by hand.
                </EmptyState>
              ) : (
                <ol className="relative ml-3 space-y-3 border-l pl-7">
                  {values.triggers.map((trigger, index) => (
                    <li key={triggerKeys[index]} className="relative">
                      <span className="absolute -left-10 top-3.5 flex size-6 items-center justify-center rounded-full border bg-background text-xs font-semibold tabular-nums text-muted-foreground">
                        {index + 1}
                      </span>
                      <TriggerEditor
                        index={index}
                        count={values.triggers.length}
                        trigger={trigger}
                        eventTypes={eventTypes}
                        links={values.links}
                        knownClaims={knownClaims}
                        onCreateLink={(type) => createTriggerLink(index, type)}
                        onChange={(t) => setTrigger(index, t)}
                        onMove={(by) => moveTrigger(index, by)}
                        onRemove={() => removeTrigger(index)}
                      />
                    </li>
                  ))}
                </ol>
              )}
            </section>

            <section id="agent-links" className="scroll-mt-8 space-y-5">
              <SectionHeading
                title="Follows"
                description="The link kinds this agent's tasks may subscribe with, and the events each one delivers."
                hint="An event on a subscribed link's resource wakes the task when the link's kind lists the event's type and the event satisfies that type's conditions."
                action={
                  <Button type="button" variant="outline" size="sm" onClick={addLink}>
                    <Plus className="h-4 w-4" />
                    Add link kind
                  </Button>
                }
              />
              {values.links.length === 0 ? (
                <EmptyState icon={Link2}>
                  Nothing. Every link needs a kind, so this agent&apos;s tasks cannot create links.
                </EmptyState>
              ) : (
                <div className="space-y-3">
                  {values.links.map((link, index) => (
                    <LinkKindEditor
                      key={linkKeys[index]}
                      index={index}
                      link={link}
                      eventTypes={eventTypes}
                      linkTypes={linkTypes}
                      schedules={values.schedules}
                      onChange={(l) => setLink(index, l)}
                      onRemove={() => removeLink(index)}
                    />
                  ))}
                </div>
              )}
            </section>

            <section id="agent-a2a" className="scroll-mt-8 space-y-5">
              <SectionHeading
                title="A2A"
                description="The work this agent takes from outside A2A clients, and the agents its own tasks can send work to."
                hint="An A2A client's message creates a task of this agent with its prompt, or wakes the task already handling that A2A task or context."
              />
              <FlagSwitch
                id="agent-a2a-enabled"
                label="Publish over A2A"
                checked={values.a2a}
                onChange={(a2a) => setValues((prev) => ({ ...prev, a2a }))}
                description="Outside A2A clients can send this agent work, using its agent card."
              />
              {values.a2a &&
                (agentId !== undefined && initialValues.a2a ? (
                  <AgentCardUrl url={agentCardUrl(orgId, agentId)} />
                ) : (
                  <p className="text-sm text-muted-foreground">
                    The agent card URL appears here once the agent is saved.
                  </p>
                ))}
              <A2AAgentsEditor
                agents={agentsData?.agents}
                selected={values.a2aAgents}
                onChange={(a2aAgents) => setValues((prev) => ({ ...prev, a2aAgents }))}
              />
            </section>
          </div>
        </div>

        <SaveBar
          error={error}
          invalid={formError}
          dirty={dirty}
          isSubmitting={isSubmitting}
          submitLabel={submitLabel}
          onDiscard={discard}
        />
      </div>
    </form>
  )
}

// FeatureFields offers the workspace's features as switches. Turning one on
// appends it to selected, so the order is the order they were turned on in, and
// each one that is on shows its position: later ones win where two define the
// same thing. A selected feature the workspace doesn't declare is listed after
// the declared ones, flagged, so it can be turned off.
function FeatureFields({
  decls,
  selected,
  onChange,
}: {
  decls: FeatureDecl[]
  selected: string[]
  onChange: (features: string[]) => void
}) {
  const undeclared = selected.filter((name) => !decls.some((d) => d.name === name))
  const rows = [
    ...decls.map((d) => ({ name: d.name, description: d.description, declared: true })),
    ...undeclared.map((name) => ({ name, description: '', declared: false })),
  ]
  if (rows.length === 0) return null

  const toggle = (name: string, on: boolean) =>
    onChange(on ? [...selected, name] : selected.filter((n) => n !== name))

  return (
    <fieldset className="space-y-2">
      <legend className="mb-2">
        <FieldLabel hint="Each feature that is on adds its environment, secrets, MCP servers and setup commands to the workspace's. They apply in the order they were turned on: where two define the same name, the later one wins. To move a feature to the end, turn it off and on again.">
          Features
        </FieldLabel>
      </legend>
      <div className="divide-y rounded-md border">
        {rows.map((row) => {
          const id = `feature-${row.name}`
          const position = selected.indexOf(row.name)
          return (
            <div key={row.name} className="flex items-start gap-3 px-3 py-2.5">
              <Switch
                id={id}
                className="mt-0.5"
                checked={position >= 0}
                onCheckedChange={(on) => toggle(row.name, on)}
                aria-describedby={`${id}-description`}
              />
              <div className="min-w-0 flex-1 space-y-0.5">
                <Label htmlFor={id} className="font-mono">
                  {row.name}
                </Label>
                <p
                  id={`${id}-description`}
                  className={cn(
                    'text-xs',
                    row.declared ? 'text-muted-foreground' : 'text-destructive',
                  )}
                >
                  {row.declared
                    ? row.description
                    : 'Not declared by the workspace. Turn it off to save the agent.'}
                </p>
              </div>
              {position >= 0 && (
                <Badge
                  variant="secondary"
                  className="tabular-nums"
                  aria-label={`Position ${position + 1}`}
                >
                  {position + 1}
                </Badge>
              )}
            </div>
          )
        })}
      </div>
    </fieldset>
  )
}

// AgentMenu is the agent page's overflow menu, which holds Clone and Delete.
// Deleting returns to the agents list.
function AgentMenu({ agentId, name }: { agentId: bigint; name: string }) {
  const orgId = useOrgId()
  const navigate = useNavigate()
  const [confirmOpen, setConfirmOpen] = useState(false)
  return (
    <>
      <DropdownMenu>
        <DropdownMenuTrigger asChild>
          <Button type="button" variant="ghost" size="sm" aria-label="More actions">
            <Ellipsis className="size-4" />
          </Button>
        </DropdownMenuTrigger>
        <DropdownMenuContent align="end">
          <CloneAgentMenuItem agentId={agentId} />
          <DropdownMenuItem variant="destructive" onSelect={() => setConfirmOpen(true)}>
            <Trash2 />
            Delete
          </DropdownMenuItem>
        </DropdownMenuContent>
      </DropdownMenu>
      <DeleteAgentDialog
        agentId={agentId}
        name={name}
        open={confirmOpen}
        onOpenChange={setConfirmOpen}
        onDeleted={() => navigate({ to: '/agents', search: { org: orgId } })}
      />
    </>
  )
}

function EmptyState({ icon: Icon, children }: { icon: LucideIcon; children: React.ReactNode }) {
  return (
    <div className="flex items-center gap-3 rounded-lg border border-dashed px-4 py-5 text-sm text-muted-foreground">
      <Icon className="h-4 w-4 shrink-0" />
      <p>{children}</p>
    </div>
  )
}

// RuleCard is the collapsible shell the trigger, schedule and link kind
// editors share: a summary row that toggles the editor below it, with the
// row's actions on the right. footer stays shown under the summary, outside
// its toggle button, so it can hold links.
function RuleCard({
  open,
  onToggle,
  summary,
  actions,
  footer,
  children,
}: {
  open: boolean
  onToggle: () => void
  summary: React.ReactNode
  actions: React.ReactNode
  footer?: React.ReactNode
  children: React.ReactNode
}) {
  return (
    <div className={cn('rounded-lg border bg-card transition-shadow', open && 'shadow-sm')}>
      <div className="flex items-start gap-1 p-2">
        <button
          type="button"
          onClick={onToggle}
          aria-expanded={open}
          className="flex min-w-0 flex-1 cursor-pointer items-start gap-2 rounded-md p-1.5 text-left"
        >
          <ChevronRight
            className={cn(
              'mt-0.5 h-4 w-4 shrink-0 text-muted-foreground transition-transform',
              open && 'rotate-90',
            )}
          />
          <div className="min-w-0 flex-1 space-y-2">{summary}</div>
        </button>
        <div className="flex shrink-0 items-center gap-0.5 text-muted-foreground">{actions}</div>
      </div>
      {footer && <div className="-mt-1 pb-3 pl-10 pr-4">{footer}</div>}
      {open && <div className="space-y-5 border-t p-4">{children}</div>}
    </div>
  )
}

// withCurrent returns options with current appended when it's set but not
// among them, so a saved value stays selectable.
function withCurrent(options: string[], current: string): string[] {
  return current && !options.includes(current) ? [...options, current] : options
}

// ConditionsEditor edits conditions on an event type's attrs: a trigger's, or
// those of an event type a link kind delivers.
function ConditionsEditor({
  conditions,
  attrs,
  onChange,
}: {
  conditions: ConditionDraft[]
  attrs: AttrDef[]
  onChange: (conditions: ConditionDraft[]) => void
}) {
  const setCondition = (i: number, patch: Partial<ConditionDraft>) =>
    onChange(conditions.map((c, j) => (j === i ? { ...c, ...patch } : c)))

  return (
    <>
      {conditions.map((condition, i) => {
        // Fall back to the bare key when the type no longer offers the attr.
        const attr = attrs.find((a) => a.key === condition.attr)
        return (
          <div key={i} className="space-y-1">
            <div className="flex flex-wrap items-start gap-2">
              <Select value={condition.attr} onValueChange={(a) => setCondition(i, { attr: a })}>
                <SelectTrigger className="w-40" aria-label="Attribute">
                  <SelectValue placeholder="Attribute" />
                </SelectTrigger>
                <SelectContent>
                  {attrs.map((a) => (
                    <SelectItem key={a.key} value={a.key}>
                      {attrName(a)}
                    </SelectItem>
                  ))}
                  {condition.attr && !attr && (
                    <SelectItem value={condition.attr}>{condition.attr}</SelectItem>
                  )}
                </SelectContent>
              </Select>
              <Select
                value={String(
                  CONDITION_OPS.findIndex(
                    (row) => row.op === condition.op && row.negate === condition.negate,
                  ),
                )}
                onValueChange={(v) => {
                  const { op, negate } = CONDITION_OPS[Number(v)]
                  setCondition(i, { op, negate })
                }}
              >
                <SelectTrigger className="w-44" aria-label="Operator">
                  <SelectValue placeholder="Operator" />
                </SelectTrigger>
                <SelectContent>
                  {CONDITION_OPS.map((row, j) => (
                    <SelectItem key={j} value={String(j)}>
                      {row.label}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
              {condition.op === 'equals' && attr?.values.length ? (
                <Select
                  value={condition.value}
                  onValueChange={(value) => setCondition(i, { value })}
                >
                  <SelectTrigger className="min-w-40 flex-1 font-mono" aria-label="Value">
                    <SelectValue placeholder="Select a value" />
                  </SelectTrigger>
                  <SelectContent>
                    {attr.values.map((v) => (
                      <SelectItem key={v} value={v} className="font-mono">
                        {v}
                      </SelectItem>
                    ))}
                    {/* Keep a value the attr doesn't list, so it saves unchanged. */}
                    {condition.value && !attr.values.includes(condition.value) && (
                      <SelectItem value={condition.value} className="font-mono">
                        {condition.value}
                      </SelectItem>
                    )}
                  </SelectContent>
                </Select>
              ) : (
                <Input
                  className="min-w-40 flex-1 font-mono"
                  placeholder={attr?.placeholder ?? ''}
                  value={condition.value}
                  onChange={(e) => setCondition(i, { value: e.target.value })}
                  aria-label="Value"
                />
              )}
              <Button
                type="button"
                variant="ghost"
                size="icon"
                className="text-muted-foreground hover:text-destructive"
                onClick={() => onChange(conditions.filter((_, j) => j !== i))}
                aria-label="Remove condition"
              >
                <Trash2 className="h-4 w-4" />
              </Button>
            </div>
            {attr?.help && <p className="text-muted-foreground text-xs">{attr.help}</p>}
          </div>
        )
      })}
      <Button
        type="button"
        variant="ghost"
        size="sm"
        className="-ml-2 text-muted-foreground"
        disabled={attrs.length === 0}
        onClick={() =>
          onChange([...conditions, { attr: attrs[0].key, op: 'equals', value: '', negate: false }])
        }
      >
        <Plus className="h-4 w-4" />
        Add condition
      </Button>
    </>
  )
}

function TriggerEditor({
  index,
  count,
  trigger,
  eventTypes,
  links,
  knownClaims,
  onCreateLink,
  onChange,
  onMove,
  onRemove,
}: {
  index: number
  count: number
  trigger: TriggerDraft
  eventTypes: EventTypeDef[]
  links: LinkKindDraft[]
  knownClaims: string[]
  // Adds a link kind of the given link type and selects it for this trigger.
  onCreateLink: (type: string) => void
  onChange: (trigger: TriggerDraft) => void
  onMove: (by: number) => void
  onRemove: () => void
}) {
  // A trigger that was just added opens ready to be filled in.
  const [open, setOpen] = useState(!trigger.type)
  const eventType = findEventType(eventTypes, trigger.source, trigger.type)
  const attrs = eventType?.attrs ?? []
  const linkKinds = withCurrent(triggerLinkKinds(links, eventType), trigger.link)
  // The event's link types no kind is named after yet: each can be added
  // under its default name from the link select.
  const creatable = (eventType?.linkTypes ?? []).filter(
    (type) => !links.some((l) => linkKindName(l) === type),
  )
  const yieldTo = splitClaims(trigger.yieldTo)
  const id = `trigger-${index}`

  return (
    <RuleCard
      open={open}
      onToggle={() => setOpen(!open)}
      summary={
        trigger.type ? (
          <TriggerItem trigger={{ ...trigger, yieldTo }} eventTypes={eventTypes} detail />
        ) : (
          <div className="flex items-center gap-2 text-sm text-muted-foreground">
            <Zap className="h-4 w-4 shrink-0" />
            New trigger
          </div>
        )
      }
      actions={
        <>
          <Button
            type="button"
            variant="ghost"
            size="icon-sm"
            disabled={index === 0}
            onClick={() => onMove(-1)}
            aria-label="Move trigger up"
          >
            <ArrowUp className="h-4 w-4" />
          </Button>
          <Button
            type="button"
            variant="ghost"
            size="icon-sm"
            disabled={index === count - 1}
            onClick={() => onMove(1)}
            aria-label="Move trigger down"
          >
            <ArrowDown className="h-4 w-4" />
          </Button>
          <Button
            type="button"
            variant="ghost"
            size="icon-sm"
            className="hover:text-destructive"
            onClick={onRemove}
            aria-label="Remove trigger"
          >
            <Trash2 className="h-4 w-4" />
          </Button>
        </>
      }
    >
      <div className="space-y-2">
        <Label htmlFor={`${id}-type`}>Event type</Label>
        <EventTypePicker
          id={`${id}-type`}
          eventTypes={eventTypes}
          value={eventType ? eventTypeId(eventType.source, eventType.type) : ''}
          onChange={(target) =>
            onChange({
              ...trigger,
              source: target.source,
              type: target.type,
              public: trigger.public || target.public,
              // Drop conditions on attrs the new type doesn't have, so the
              // trigger can't carry a condition that never matches.
              conditions: trigger.conditions.filter((c) =>
                target.attrs.some((a) => a.key === c.attr),
              ),
            })
          }
        />
      </div>

      <div className="space-y-2">
        <FieldLabel hint="The trigger matches when the event satisfies every condition. Leave the list empty to match any event of this type.">
          Conditions
        </FieldLabel>
        <ConditionsEditor
          conditions={trigger.conditions}
          attrs={attrs}
          onChange={(conditions) => onChange({ ...trigger, conditions })}
        />
      </div>

      <div className="grid gap-4 md:grid-cols-2">
        <div className="space-y-2">
          <FieldLabel
            htmlFor={`${id}-link`}
            hint="The created task gets a subscribed link of this kind to the event's resource, carrying the kind's claim. Only kinds whose link type the event can name are offered, and a new kind can be added for each of those types."
          >
            Link
          </FieldLabel>
          <Select
            value={trigger.link || NO_LINK}
            onValueChange={(v) => {
              // Radix reports '' when the value it holds has no item, as it
              // does for a moment after a kind is added.
              if (!v) return
              if (v.startsWith(CREATE_LINK)) onCreateLink(v.slice(CREATE_LINK.length))
              else onChange({ ...trigger, link: v === NO_LINK ? '' : v })
            }}
            disabled={!eventType}
          >
            <SelectTrigger id={`${id}-link`} className="w-full">
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value={NO_LINK}>None</SelectItem>
              {linkKinds.map((kind) => (
                <SelectItem key={kind} value={kind}>
                  <span className="font-mono">{kind}</span>
                </SelectItem>
              ))}
              {creatable.map((type) => (
                <SelectItem key={type} value={CREATE_LINK + type}>
                  <span className="font-mono">{type}</span>
                  <Plus className="absolute right-2 top-1/2 h-4 w-4 -translate-y-1/2 text-muted-foreground" />
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
        </div>

        <div className="space-y-2">
          <FieldLabel
            htmlFor={`${id}-yield`}
            hint="Comma-separated. The trigger creates nothing while an unarchived task holds one of these claims on the event's resource."
          >
            Yield to claims
          </FieldLabel>
          <Input
            id={`${id}-yield`}
            className="font-mono"
            placeholder="pr-owner"
            value={trigger.yieldTo}
            onChange={(e) => onChange({ ...trigger, yieldTo: e.target.value })}
          />
          {knownClaims.length > 0 && (
            <p className="text-muted-foreground text-xs">
              Claims in this org: <span className="font-mono">{knownClaims.join(', ')}</span>
            </p>
          )}
        </div>
      </div>

      <div className="space-y-2">
        <FieldLabel
          htmlFor={`${id}-prompt`}
          hint="A message the created task gets after the agent's prompt. Leave it empty to start with the agent's prompt alone."
        >
          Prompt
        </FieldLabel>
        <Textarea
          id={`${id}-prompt`}
          className="min-h-24 font-mono leading-relaxed md:text-[13px]"
          placeholder="Review the pull request and leave comments."
          value={trigger.prompt}
          onChange={(e) => onChange({ ...trigger, prompt: e.target.value })}
        />
      </div>

      {/* gritz's own events are internal: they match as a member's. */}
      {eventType?.source !== GRITZ_SOURCE && (
        <PublicSwitch
          id={`${id}-public`}
          checked={trigger.public}
          required={eventType?.public ?? false}
          onChange={(checked) => onChange({ ...trigger, public: checked })}
          description="Also match events from people who aren't members of the org."
        />
      )}
    </RuleCard>
  )
}

function ScheduleEditor({
  index,
  count,
  schedule,
  saved,
  autolinkedBy,
  timezones,
  onChange,
  onMove,
  onRemove,
}: {
  index: number
  count: number
  schedule: ScheduleDraft
  // The schedule as last loaded, for its run state; unset for a new one.
  saved: AgentSchedule | undefined
  // The link kinds that autolink every task of the agent to the schedule.
  autolinkedBy: string[]
  timezones: string[]
  onChange: (schedule: ScheduleDraft) => void
  onMove: (by: number) => void
  onRemove: () => void
}) {
  // A schedule that was just added opens ready to be filled in.
  const [open, setOpen] = useState(!schedule.id)
  const id = `schedule-${index}`
  const description = describeCron(schedule.cronExpr)

  return (
    <RuleCard
      open={open}
      onToggle={() => setOpen(!open)}
      summary={
        <>
          <div className="flex items-center gap-2 text-sm">
            <CalendarClock className="h-4 w-4 shrink-0 text-muted-foreground" />
            {schedule.name.trim() ? (
              <span className="truncate">{schedule.name.trim()}</span>
            ) : (
              <span className="text-muted-foreground">
                {schedule.id ? 'Unnamed schedule' : 'New schedule'}
              </span>
            )}
          </div>
          <div className="flex flex-wrap items-center gap-1.5 text-xs text-muted-foreground">
            {description ? (
              <Tooltip>
                <TooltipTrigger asChild>
                  <span>{description}</span>
                </TooltipTrigger>
                <TooltipContent className="font-mono">{schedule.cronExpr.trim()}</TooltipContent>
              </Tooltip>
            ) : (
              <Badge variant="secondary" className="font-mono font-normal">
                {schedule.cronExpr.trim() || '""'}
              </Badge>
            )}
            <span>{schedule.timezone || 'UTC'}</span>
            {!schedule.enabled && <Badge variant="outline">Disabled</Badge>}
          </div>
          {autolinkedBy.length > 0 && (
            <div className="text-xs text-muted-foreground">
              Reaches every task, autolinked as{' '}
              <code className="font-mono text-foreground">{autolinkedBy.join(', ')}</code>
            </div>
          )}
        </>
      }
      actions={
        <>
          <Switch
            className="mr-1.5"
            checked={schedule.enabled}
            onCheckedChange={(enabled) => onChange({ ...schedule, enabled })}
            aria-label={schedule.enabled ? 'Disable schedule' : 'Enable schedule'}
          />
          <Button
            type="button"
            variant="ghost"
            size="icon-sm"
            disabled={index === 0}
            onClick={() => onMove(-1)}
            aria-label="Move schedule up"
          >
            <ArrowUp className="h-4 w-4" />
          </Button>
          <Button
            type="button"
            variant="ghost"
            size="icon-sm"
            disabled={index === count - 1}
            onClick={() => onMove(1)}
            aria-label="Move schedule down"
          >
            <ArrowDown className="h-4 w-4" />
          </Button>
          <Button
            type="button"
            variant="ghost"
            size="icon-sm"
            className="hover:text-destructive"
            onClick={onRemove}
            aria-label="Remove schedule"
          >
            <Trash2 className="h-4 w-4" />
          </Button>
        </>
      }
      footer={saved && <ScheduleRunState schedule={saved} />}
    >
      <div className="space-y-2">
        <FieldLabel
          htmlFor={`${id}-name`}
          hint="Optional. Its events carry it as the name attribute, which a trigger's conditions can match to give this schedule its own prompt."
        >
          Name
        </FieldLabel>
        <Input
          id={`${id}-name`}
          className="max-w-sm"
          placeholder="nightly"
          value={schedule.name}
          onChange={(e) => onChange({ ...schedule, name: e.target.value })}
        />
      </div>

      <div className="grid gap-4 md:grid-cols-2">
        <div className="space-y-2">
          <Label htmlFor={`${id}-cron`}>Cron expression</Label>
          <Input
            id={`${id}-cron`}
            className="font-mono"
            placeholder="0 9 * * *"
            value={schedule.cronExpr}
            onChange={(e) => onChange({ ...schedule, cronExpr: e.target.value })}
          />
          <p className="text-muted-foreground text-xs">
            Standard 5-field cron (minute hour day-of-month month day-of-week) or a macro like
            @daily, @hourly, @weekly.
          </p>
        </div>

        <div className="space-y-2">
          <Label htmlFor={`${id}-timezone`}>Timezone</Label>
          <Combobox
            id={`${id}-timezone`}
            value={schedule.timezone}
            onChange={(timezone) => onChange({ ...schedule, timezone })}
            placeholder="Select a timezone"
            searchPlaceholder="Search timezones..."
            emptyText="No timezone found."
            options={withCurrent(timezones, schedule.timezone).map((tz) => ({
              value: tz,
              label: tz,
              // The region before the slash; UTC and the like stand alone.
              group: tz.includes('/') ? tz.slice(0, tz.indexOf('/')) : undefined,
            }))}
          />
          <p className="text-muted-foreground text-xs">
            Cron fields are interpreted in this IANA timezone, correct across DST.
          </p>
        </div>
      </div>
    </RuleCard>
  )
}

// ScheduleRunState is a saved schedule's next run and last run, with a link
// to the last task, and its Fire now button.
function ScheduleRunState({ schedule }: { schedule: AgentSchedule }) {
  const orgId = useOrgId()
  const navigate = useNavigate()
  const transport = useTransport()
  // The tasks of the last fire that didn't reach exactly one, for the switcher.
  const [firedIds, setFiredIds] = useState<bigint[]>([])
  const [switcherOpen, setSwitcherOpen] = useState(false)
  const fired = useQueries({
    queries: firedIds.map((id) => createQueryOptions(getTask, { id }, { transport })),
  })
  // One task opens; otherwise the task switcher lists the tasks to pick from,
  // or shows its empty state when the fire reached none.
  const fire = useMutation(fireSchedule, {
    onSuccess: ({ taskIds }) => {
      if (taskIds.length === 1) {
        void navigate({
          to: '/tasks/$id',
          params: { id: String(taskIds[0]) },
          search: { org: orgId },
        })
      } else {
        setFiredIds(taskIds)
        setSwitcherOpen(true)
      }
    },
  })
  const taskLink = (id: bigint) => (
    <Link
      key={String(id)}
      to="/tasks/$id"
      params={{ id: String(id) }}
      search={{ org: orgId }}
      className="text-primary hover:underline"
    >
      task #{String(id)}
    </Link>
  )
  return (
    <div className="flex flex-wrap items-center gap-x-4 gap-y-1 text-xs text-muted-foreground">
      <span>
        Next run:{' '}
        <span className="text-foreground">
          {schedule.nextRunAt ? nextRunLabel(schedule.nextRunAt) : 'none while disabled'}
        </span>
      </span>
      <span>
        Last run:{' '}
        {schedule.lastRunAt ? (
          <span className="text-foreground">
            <RelativeTime date={timestampDate(schedule.lastRunAt)} />,{' '}
            {schedule.lastTaskId > 0n ? taskLink(schedule.lastTaskId) : 'no task created'}
          </span>
        ) : (
          <span className="text-foreground">never</span>
        )}
      </span>
      <Button
        type="button"
        variant="outline"
        size="sm"
        className="h-7"
        disabled={fire.isPending}
        onClick={() => fire.mutate({ scheduleId: schedule.id })}
      >
        <Play />
        Fire now
      </Button>
      {fire.error && <span className="text-destructive">{fire.error.message}</span>}
      <TaskSwitcherDialog
        open={switcherOpen}
        onOpenChange={setSwitcherOpen}
        tasks={fired.flatMap((q) => (q.data?.task ? [q.data.task] : []))}
        loading={fired.some((q) => q.isLoading)}
        placeholder="Tasks this fire reached..."
        empty="The fire reached no task."
      />
    </div>
  )
}

function LinkKindEditor({
  index,
  link,
  eventTypes,
  linkTypes,
  schedules,
  onChange,
  onRemove,
}: {
  index: number
  link: LinkKindDraft
  eventTypes: EventTypeDef[]
  linkTypes: LinkTypeDef[]
  // The agent's schedules, saved and unsaved, which a gritz.schedule kind
  // autolinks.
  schedules: ScheduleDraft[]
  onChange: (link: LinkKindDraft) => void
  onRemove: () => void
}) {
  const [open, setOpen] = useState(!link.type)
  const deliverable = linkEventTypes(eventTypes, link.type)
  const id = `link-${index}`

  const toggleEvent = (t: EventTypeDef, on: boolean) =>
    onChange({
      ...link,
      events: on
        ? [...link.events, { type: t.type, conditions: [], public: t.public, wake: true }]
        : link.events.filter((e) => e.type !== t.type),
    })
  const setEvent = (type: string, update: Partial<LinkEventDraft>) =>
    onChange({
      ...link,
      events: link.events.map((e) => (e.type === type ? { ...e, ...update } : e)),
    })

  return (
    <RuleCard
      open={open}
      onToggle={() => setOpen(!open)}
      summary={
        link.type ? (
          <LinkKindItem
            link={link}
            eventTypes={eventTypes}
            linkTypes={linkTypes}
            schedules={schedules}
          />
        ) : (
          <div className="flex items-center gap-2 text-sm text-muted-foreground">
            <Link2 className="h-4 w-4 shrink-0" />
            New link kind
          </div>
        )
      }
      actions={
        <Button
          type="button"
          variant="ghost"
          size="icon-sm"
          className="hover:text-destructive"
          onClick={onRemove}
          aria-label="Remove link kind"
        >
          <Trash2 className="h-4 w-4" />
        </Button>
      }
    >
      <div className="grid gap-4 md:grid-cols-[1.5fr_1fr_1fr]">
        <div className="space-y-2">
          <Label htmlFor={`${id}-type`}>Link type</Label>
          <Combobox
            id={`${id}-type`}
            value={link.type}
            // The listed events belong to the old type's source, and the
            // autolinked URLs to the old type.
            onChange={(type) => onChange({ ...link, type, events: [], autolink: [] })}
            placeholder="Select a link type"
            searchPlaceholder="Search link types..."
            emptyText="No link type found."
            options={linkTypes.map((t) => ({
              value: t.name,
              label: linkTypeName(linkTypes, t.name),
              group: SOURCE_LABELS[t.source] ?? t.source,
              icon: <LinkTypeIcon type={t.name} />,
              description: t.name,
              keywords: [t.label],
            }))}
          />
        </div>

        <div className="space-y-2">
          <FieldLabel
            htmlFor={`${id}-kind`}
            hint="Defaults to the link type. Needed when two kinds share a type."
          >
            Kind
          </FieldLabel>
          <Input
            id={`${id}-kind`}
            className="font-mono"
            placeholder={link.type || 'owned-pr'}
            value={link.kind}
            onChange={(e) => onChange({ ...link, kind: e.target.value })}
          />
        </div>

        <div className="space-y-2">
          <FieldLabel
            htmlFor={`${id}-claim`}
            hint="Held on the resource while the task is unarchived; triggers that yield to it create nothing."
          >
            Claim
          </FieldLabel>
          <Input
            id={`${id}-claim`}
            className="font-mono"
            placeholder="None"
            value={link.claim}
            onChange={(e) => onChange({ ...link, claim: e.target.value })}
          />
        </div>
      </div>

      <div className="space-y-2">
        <FieldLabel
          htmlFor={`${id}-description`}
          hint="Shown to the agent's tasks with their link kinds: what the kind is for and when to create a link of it."
        >
          Description
        </FieldLabel>
        <Input
          id={`${id}-description`}
          placeholder="None"
          value={link.description}
          onChange={(e) => onChange({ ...link, description: e.target.value })}
        />
      </div>

      <div className="space-y-2">
        <FieldLabel hint="The event types a link of this kind delivers to its task, each only when its events satisfy every condition added to it. With none on, links of this kind deliver nothing, though they still hold the claim.">
          Events
        </FieldLabel>
        {!link.type ? (
          <p className="text-muted-foreground text-sm">Select a link type first.</p>
        ) : deliverable.length === 0 ? (
          <p className="text-muted-foreground text-sm">No event type names this link type.</p>
        ) : (
          <div className="divide-y rounded-md border">
            {deliverable.map((t) => {
              const cid = `${id}-event-${t.type}`
              const event = link.events.find((e) => e.type === t.type)
              return (
                <div key={t.type} className="px-3 py-2.5">
                  <div className="flex items-center gap-3">
                    <Switch
                      id={cid}
                      checked={event !== undefined}
                      onCheckedChange={(on) => toggleEvent(t, on)}
                    />
                    <Label
                      htmlFor={cid}
                      className={cn('flex-1 font-normal', !event && 'text-muted-foreground')}
                    >
                      {t.label}
                    </Label>
                    {event && event.conditions.length === 0 && (
                      <span className="text-muted-foreground text-xs">Every event</span>
                    )}
                  </div>
                  {event && (
                    <div className="mt-2 space-y-2 pl-11">
                      <ConditionsEditor
                        conditions={event.conditions}
                        attrs={t.attrs}
                        onChange={(conditions) => setEvent(t.type, { conditions })}
                      />
                      {t.source !== GRITZ_SOURCE && (
                        <PublicSwitch
                          id={`${cid}-public`}
                          checked={event.public}
                          required={t.public}
                          onChange={(checked) => setEvent(t.type, { public: checked })}
                          description="Also deliver events of this type from people who aren't members of the org."
                        />
                      )}
                      <FlagSwitch
                        id={`${cid}-wake`}
                        label="Wake"
                        checked={event.wake}
                        onChange={(checked) => setEvent(t.type, { wake: checked })}
                        description="Start the task when an event of this type is delivered. Off, the event is only added to the task, which sees it the next time something else wakes it."
                      />
                    </div>
                  )}
                </div>
              )
            })}
          </div>
        )}
      </div>

      <AutolinkEditor
        id={`${id}-autolink`}
        linkType={link.type}
        autolink={link.autolink}
        schedules={schedules}
        onChange={(autolink) => onChange({ ...link, autolink })}
      />
    </RuleCard>
  )
}

// AutolinkEditor edits a link kind's autolink list, one row per URL. A
// gritz.schedule kind picks each row from the agent's schedules, saved or not,
// leaving out those already listed; a row holds the schedule's URL, or an
// unsaved one's reference URL.
function AutolinkEditor({
  id,
  linkType,
  autolink,
  schedules,
  onChange,
}: {
  id: string
  linkType: string
  autolink: string[]
  schedules: ScheduleDraft[]
  onChange: (autolink: string[]) => void
}) {
  const isSchedule = linkType === SCHEDULE_LINK_TYPE
  const unlisted = schedules.filter((s) => !autolink.includes(scheduleUrl(s)))
  const setEntry = (i: number, url: string) => onChange(autolink.map((u, j) => (j === i ? url : u)))

  return (
    <div className="space-y-2">
      <FieldLabel hint="Every task of this agent is linked to each of these with this kind when it is created, whatever creates it: a trigger, a person or the API. Editing the list changes what new tasks get; existing tasks keep their links.">
        Autolink
      </FieldLabel>
      {!linkType ? (
        <p className="text-muted-foreground text-sm">Select a link type first.</p>
      ) : (
        <>
          {autolink.map((url, i) => (
            <div key={i} className="flex items-center gap-2">
              {isSchedule ? (
                <Select value={url} onValueChange={(v) => setEntry(i, v)}>
                  <SelectTrigger id={`${id}-${i}`} className="flex-1" aria-label="Schedule">
                    <SelectValue placeholder="Select a schedule" />
                  </SelectTrigger>
                  <SelectContent>
                    {schedules
                      .filter((s) => scheduleUrl(s) === url || unlisted.includes(s))
                      .map((s) => (
                        <SelectItem key={scheduleUrl(s)} value={scheduleUrl(s)}>
                          {scheduleName(s)}
                          <span className="ml-2 font-mono text-muted-foreground">
                            {s.cronExpr.trim()}
                          </span>
                        </SelectItem>
                      ))}
                    {/* Keep an entry that names none of the schedules, so it shows. */}
                    {url && !schedules.some((s) => scheduleUrl(s) === url) && (
                      <SelectItem value={url} className="font-mono">
                        {url}
                      </SelectItem>
                    )}
                  </SelectContent>
                </Select>
              ) : (
                <Input
                  id={`${id}-${i}`}
                  className="flex-1 font-mono"
                  placeholder={autolinkPlaceholder(linkType)}
                  value={url}
                  onChange={(e) => setEntry(i, e.target.value)}
                  aria-label="URL"
                />
              )}
              <Button
                type="button"
                variant="ghost"
                size="icon"
                className="text-muted-foreground hover:text-destructive"
                onClick={() => onChange(autolink.filter((_, j) => j !== i))}
                aria-label="Remove autolink"
              >
                <Trash2 className="h-4 w-4" />
              </Button>
            </div>
          ))}
          {isSchedule && schedules.length === 0 ? (
            <p className="text-muted-foreground text-sm">Add a schedule to autolink it.</p>
          ) : (
            <Button
              type="button"
              variant="ghost"
              size="sm"
              className="-ml-2 text-muted-foreground"
              disabled={isSchedule && unlisted.length === 0}
              onClick={() => onChange([...autolink, isSchedule ? scheduleUrl(unlisted[0]) : ''])}
            >
              <Plus className="h-4 w-4" />
              {isSchedule ? 'Add schedule' : 'Add URL'}
            </Button>
          )}
        </>
      )}
    </div>
  )
}

// A2AAgentsEditor edits the agents this agent's tasks may call: a row per
// agent, in the order they were added, and a picker of the org's agents not yet
// listed. The agent being edited is among them: its tasks may call it. An ID
// that names no live agent keeps its row, so it can be removed.
function A2AAgentsEditor({
  agents,
  selected,
  onChange,
}: {
  // The org's agents; undefined while they load.
  agents: Agent[] | undefined
  selected: string[]
  onChange: (selected: string[]) => void
}) {
  const unlisted = (agents ?? []).filter((a) => !selected.includes(String(a.id)))
  return (
    <div className="space-y-2">
      <FieldLabel
        htmlFor="agent-a2a-agents-add"
        hint="Tasks of this agent can send work to these agents with send_a2a_message, and are woken when it needs input or ends. The agents don't need to be published over A2A."
      >
        Agents it can call
      </FieldLabel>
      {selected.length > 0 && (
        <ul className="divide-y rounded-md border">
          {selected.map((id) => {
            const agent = agents?.find((a) => String(a.id) === id)
            return (
              <li key={id} className="flex items-center gap-2 py-1 pl-3 pr-1 text-sm">
                {agent ? (
                  <>
                    <AgentMonogram
                      {...agentMonogram(agent)}
                      className="size-5 rounded text-[9px]"
                    />
                    <span className="truncate">{agent.name}</span>
                    <span className="min-w-0 flex-1 truncate font-mono text-xs text-muted-foreground">
                      {agent.runner}/{agent.workspace}
                    </span>
                  </>
                ) : (
                  <span className="min-w-0 flex-1 truncate text-muted-foreground">
                    {agents ? `Deleted agent #${id}` : `Agent #${id}`}
                  </span>
                )}
                <Button
                  type="button"
                  variant="ghost"
                  size="icon-sm"
                  className="shrink-0 text-muted-foreground hover:text-destructive"
                  onClick={() => onChange(selected.filter((s) => s !== id))}
                  aria-label={agent ? `Remove ${agent.name}` : `Remove agent #${id}`}
                >
                  <Trash2 className="h-4 w-4" />
                </Button>
              </li>
            )
          })}
        </ul>
      )}
      <Combobox
        id="agent-a2a-agents-add"
        className="md:w-80"
        value=""
        onChange={(id) => onChange([...selected, id])}
        disabled={unlisted.length === 0}
        placeholder={
          !agents
            ? 'Loading agents…'
            : unlisted.length > 0
              ? 'Add an agent'
              : selected.length > 0
                ? 'Every agent is listed'
                : 'No agents yet'
        }
        searchPlaceholder="Search agents..."
        emptyText="No agent found."
        options={unlisted.map(agentOption)}
      />
    </div>
  )
}

// AgentCardUrl shows where A2A clients find a published agent's card.
function AgentCardUrl({ url }: { url: string }) {
  return (
    <div className="space-y-2">
      <FieldLabel
        htmlFor="agent-a2a-card-url"
        hint="Give this URL to an A2A client. It authenticates with an API key of this org."
      >
        Agent card URL
      </FieldLabel>
      <div className="flex items-center gap-2">
        <Input id="agent-a2a-card-url" readOnly value={url} className="font-mono text-xs" />
        <CopyButton text={url} label="Copy agent card URL" />
      </div>
    </div>
  )
}

function FlagSwitch({
  id,
  label,
  checked,
  disabled,
  onChange,
  description,
}: {
  id: string
  label: string
  checked: boolean
  disabled?: boolean
  onChange: (checked: boolean) => void
  description: string
}) {
  return (
    <div className="flex items-center justify-between gap-4 rounded-md bg-muted/50 px-3 py-2.5">
      <FieldLabel htmlFor={id} hint={description}>
        {label}
      </FieldLabel>
      <Switch id={id} checked={checked} disabled={disabled} onCheckedChange={onChange} />
    </div>
  )
}

// PublicSwitch is the Public flag of a trigger or link kind event entry. When
// the selected event type requires public (its events have no actor), it is
// locked on, and its description says why.
function PublicSwitch({
  id,
  checked,
  required,
  onChange,
  description,
}: {
  id: string
  checked: boolean
  required: boolean
  onChange: (checked: boolean) => void
  description: string
}) {
  return (
    <FlagSwitch
      id={id}
      label="Public"
      checked={checked}
      disabled={required}
      onChange={onChange}
      description={
        required
          ? "Required for this event type: its events have no actor, so they only match when it's on."
          : description
      }
    />
  )
}
