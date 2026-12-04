package eventrouter

import (
	"context"
	"fmt"
	"log/slog"
	"slices"

	"github.com/gritzapp/gritz/internal/model"
	"github.com/gritzapp/gritz/internal/server/taskservice"
	"github.com/gritzapp/gritz/internal/store"
)

// Delivery is a task an event is delivered to through one of its subscribed
// links, and the link kind that matched.
type Delivery struct {
	OrgID   int64
	AgentID int64 // the task's agent
	TaskID  int64
	Kind    string
	// Wake is whether the matched event entry starts the task; without it,
	// the event is only added to the task.
	Wake bool
	// EventID is the external event Apply added to the task; zero in a Plan,
	// and when Apply failed to add it.
	EventID int64
}

// TriggerMatch is an agent whose trigger matched an event, and whether it
// creates a task or yields.
type TriggerMatch struct {
	OrgID        int64
	Agent        *model.Agent
	TriggerIndex int
	// URL is the event's resource in the org: the canonical URL its event
	// type's link types give it. Empty when they give it none.
	URL string
	// YieldedTo are the unarchived tasks holding a claim the trigger yields to
	// on the event's resource. The trigger creates no task when any do: in a
	// Plan, and in Apply, which reads them again under the resource's lock.
	YieldedTo []int64
	// TaskID is the task Apply created; zero in a Plan, for a trigger that
	// yielded, and when Apply failed to create it.
	TaskID int64
}

// Trigger returns the trigger that matched.
func (m TriggerMatch) Trigger() model.AgentTrigger {
	return m.Agent.Triggers[m.TriggerIndex]
}

// claims reports whether the trigger involves a claim: it yields to one, or
// the link kind it links with stamps one.
func (m TriggerMatch) claims() bool {
	trigger := m.Trigger()
	if len(trigger.YieldTo) > 0 {
		return true
	}
	if trigger.Link == "" {
		return false
	}
	kind, ok := m.Agent.Link(trigger.Link)
	return ok && kind.Claim != ""
}

// Plan is the side-effect-free result of routing an event: the tasks it is
// delivered to, and the agents whose trigger matched it. Deliveries and
// triggers are independent: an event can be delivered to a task and create
// another through a trigger.
type Plan struct {
	Deliveries []Delivery
	Triggers   []TriggerMatch
}

// RouteOutcome is what Apply did with an event in one org: its planned
// deliveries and trigger matches, with the IDs of the tasks and events it
// wrote set. It is what Route hands the OnRouteOutcome callback.
type RouteOutcome struct {
	Input      model.InputEvent // the routed event, including its Meta
	OrgID      int64
	Deliveries []Delivery
	Triggers   []TriggerMatch
}

// Created reports whether a trigger created a task.
func (o RouteOutcome) Created() bool {
	return slices.ContainsFunc(o.Triggers, func(m TriggerMatch) bool { return m.TaskID != 0 })
}

// Woke reports whether the event was added to a subscribed task it wakes.
func (o RouteOutcome) Woke() bool {
	return slices.ContainsFunc(o.Deliveries, func(d Delivery) bool { return d.EventID != 0 && d.Wake })
}

// Router routes events to the agents of the orgs they belong to: it delivers
// them to subscribed tasks and creates tasks from triggers.
type Router struct {
	Log *slog.Logger
	// Store serves Plan's reads.
	Store *store.Store
	// Tasks writes Apply's deliveries and creations.
	Tasks *taskservice.Service
	// Registry holds the built-in event and link types; an org's custom event
	// types are read from the store.
	Registry *SchemaRegistry

	// OnRouteOutcome, if set, is called synchronously once per org with a
	// delivery or a trigger match, after Apply handles it, with the request
	// context. The Router imposes no concurrency or lifetime policy — the
	// callback owns that (e.g. spawning its own goroutine). Optional — nil
	// disables it (e.g. the Atlassian router leaves it unset).
	OnRouteOutcome func(ctx context.Context, outcome RouteOutcome)
}

// Plan routes the event without side effects, in every org it belongs to that
// has a live agent (see store.ListAgentsForEvent):
//
//   - Delivery: the subscribed links on the event's resource — the canonical
//     URL its event type's link types give it — whose kind, on the task's
//     agent, lists the event's type with conditions that all hold, and admits
//     the actor: a member, or anyone when that event entry is public. Each
//     task gets the event once, through its first matching link, and is
//     woken by it only when that entry wakes.
//   - Triggers: each agent's first trigger that matches the event and admits
//     the actor (a public trigger, for a non-member). A trigger with YieldTo
//     yields while an unarchived task holds one of those claims on the
//     resource.
//
// Scoping the result to a single org (e.g. the test path's caller.OrgID) is
// the caller's job, done by filtering the returned plan.
func (r *Router) Plan(ctx context.Context, input model.InputEvent) (*Plan, error) {
	// An org with no live agent has no unarchived task either, so nothing
	// routes there.
	eventAgents, err := r.Store.ListAgentsForEvent(ctx, nil, input.UserID, input.Orgs)
	if err != nil {
		return nil, err
	}
	plan := &Plan{}
	if len(eventAgents) == 0 {
		return plan, nil
	}
	var agents []*model.Agent
	var orgIDs []int64
	member := map[int64]bool{}
	agentByID := map[int64]*model.Agent{}
	for _, ea := range eventAgents {
		agents = append(agents, ea.Agent)
		agentByID[ea.Agent.ID] = ea.Agent
		if _, seen := member[ea.Agent.OrgID]; !seen {
			orgIDs = append(orgIDs, ea.Agent.OrgID)
		}
		member[ea.Agent.OrgID] = ea.IsMember
	}
	defs, err := r.eventTypes(ctx, input, orgIDs)
	if err != nil {
		return nil, err
	}

	// The event's resource per org: an org's custom event type can differ from
	// another's. Orgs sharing a resource share a link lookup.
	var urls []string
	orgsByURL := map[string][]int64{}
	urlByOrg := map[int64]string{}
	for _, orgID := range orgIDs {
		def, ok := defs[orgID]
		if !ok {
			continue
		}
		url, ok := r.Registry.CanonicalURL(def, input.URL)
		if !ok {
			continue
		}
		if _, seen := orgsByURL[url]; !seen {
			urls = append(urls, url)
		}
		orgsByURL[url] = append(orgsByURL[url], orgID)
		urlByOrg[orgID] = url
	}

	// Every subscribed link on the resource, by org. They hold the claims
	// triggers yield to, whether or not they deliver this event.
	linksByOrg := map[int64][]*model.Link{}
	for _, url := range urls {
		links, err := r.Store.FindSubscribedLinks(ctx, nil, url, orgsByURL[url])
		if err != nil {
			return nil, err
		}
		delivered := map[int64]bool{}
		for _, link := range links {
			linksByOrg[link.OrgID] = append(linksByOrg[link.OrgID], link.Link)
			if delivered[link.Link.TaskID] {
				continue
			}
			// An unarchived task's agent is live, but an agent and its task
			// can be created between the agents read and the links read.
			agent, ok := agentByID[link.AgentID]
			if !ok {
				continue
			}
			// The kind is gone when its agent dropped it since.
			kind, ok := agent.Link(link.Link.Kind)
			if !ok {
				continue
			}
			if !slices.Contains(defs[link.OrgID].LinkTypes, kind.Type) {
				continue
			}
			entry, ok := kind.Event(input.Type)
			if !ok || !entry.Match(input) {
				continue
			}
			if !entry.Admits(member[link.OrgID]) {
				continue
			}
			delivered[link.Link.TaskID] = true
			plan.Deliveries = append(plan.Deliveries, Delivery{
				OrgID:   link.OrgID,
				AgentID: agent.ID,
				TaskID:  link.Link.TaskID,
				Kind:    link.Link.Kind,
				Wake:    entry.Wake,
			})
		}
	}

	for _, agent := range agents {
		i, ok := agent.MatchTrigger(input, member[agent.OrgID])
		if !ok {
			continue
		}
		plan.Triggers = append(plan.Triggers, TriggerMatch{
			OrgID:        agent.OrgID,
			Agent:        agent,
			TriggerIndex: i,
			URL:          urlByOrg[agent.OrgID],
			YieldedTo:    agent.Triggers[i].YieldedTo(linksByOrg[agent.OrgID]),
		})
	}
	return plan, nil
}

// eventTypes returns the event's type in each of orgIDs: the registry's for a
// built-in source, and each org's own for a custom one. An org with no such
// type is left out.
func (r *Router) eventTypes(ctx context.Context, input model.InputEvent, orgIDs []int64) (map[int64]model.EventTypeDef, error) {
	defs := map[int64]model.EventTypeDef{}
	if input.Source != SourceCustom {
		if def, ok := r.Registry.EventTypeFor(input.Source, input.Type); ok {
			for _, orgID := range orgIDs {
				defs[orgID] = def
			}
		}
		return defs, nil
	}
	for _, orgID := range orgIDs {
		custom, err := r.Store.GetOrgCustomEventTypes(ctx, nil, orgID)
		if err != nil {
			return nil, err
		}
		if i := slices.IndexFunc(custom, func(def model.EventTypeDef) bool { return def.Type == input.Type }); i >= 0 {
			defs[orgID] = custom[i]
		}
	}
	return defs, nil
}

// Apply is the write half of routing: it adds the event to every planned
// delivery's task, waking it when the delivery wakes, and creates a task for
// every trigger match that didn't yield. A trigger involving a claim also
// yields when a claim holder has appeared since the plan (see recheckYield);
// its outcome then reports the holders as a plan's yield does. A task it fails
// to deliver to or create is logged and left without IDs, so one bad task
// doesn't stop the rest. It returns one RouteOutcome per org of the plan, in
// the plan's order. It never invokes OnRouteOutcome; Route
// layers that on top of the returned outcomes, and TestEvent's fire mode calls
// Apply directly to route a synthetic event as an ordinary event without any
// outbound side effects.
func (r *Router) Apply(ctx context.Context, input model.InputEvent, plan *Plan) []RouteOutcome {
	var outcomes []RouteOutcome
	index := map[int64]int{}
	outcome := func(orgID int64) *RouteOutcome {
		i, ok := index[orgID]
		if !ok {
			i = len(outcomes)
			index[orgID] = i
			outcomes = append(outcomes, RouteOutcome{Input: input, OrgID: orgID})
		}
		return &outcomes[i]
	}
	for _, d := range plan.Deliveries {
		event, err := r.Tasks.InTxValue(ctx, func(tx *taskservice.Tx) (*model.Event, error) {
			return tx.Attach(ctx, taskservice.Ref{ID: d.TaskID, OrgID: d.OrgID}, input.ExternalPayload(), d.Wake)
		})
		if err != nil {
			r.Log.Error("failed to deliver event to task", "task_id", d.TaskID, "err", err)
		} else {
			d.EventID = event.ID
		}
		o := outcome(d.OrgID)
		o.Deliveries = append(o.Deliveries, d)
	}
	for _, m := range plan.Triggers {
		if len(m.YieldedTo) == 0 {
			var holders []int64
			task, err := r.Tasks.InTxValue(ctx, func(tx *taskservice.Tx) (*model.Task, error) {
				var err error
				holders, err = r.recheckYield(ctx, tx, m)
				if err != nil || len(holders) > 0 {
					return nil, err
				}
				return r.create(ctx, tx, input, m)
			})
			switch {
			case err != nil:
				r.Log.Error("failed to create task from trigger", "org_id", m.OrgID, "agent_id", m.Agent.ID, "err", err)
			case len(holders) > 0:
				m.YieldedTo = holders
			default:
				m.TaskID = task.ID
			}
		}
		o := outcome(m.OrgID)
		o.Triggers = append(o.Triggers, m)
	}
	return outcomes
}

// Route plans the event and applies the plan (see Plan and Apply), then hands
// each org's outcome to OnRouteOutcome. Returns the number of tasks the event
// was added to or created.
func (r *Router) Route(ctx context.Context, input model.InputEvent) (int, error) {
	// The URL names the event's resource, which subscribed links and claims
	// are keyed on.
	if input.URL == "" {
		return 0, nil
	}
	plan, err := r.Plan(ctx, input)
	if err != nil {
		return 0, err
	}
	var n int
	for _, outcome := range r.Apply(ctx, input, plan) {
		for _, d := range outcome.Deliveries {
			if d.EventID != 0 {
				n++
			}
		}
		for _, m := range outcome.Triggers {
			if m.TaskID != 0 {
				n++
			}
		}
		if r.OnRouteOutcome != nil {
			r.OnRouteOutcome(ctx, outcome)
		}
	}
	return n, nil
}

// recheckYield locks the event's resource in tx when the trigger involves a
// claim, then reads again, under the lock, the tasks holding a claim the
// trigger yields to. Plan's read and the task's creation are otherwise
// separate, so two events on one resource could both see no holder and both
// create a task; whoever stamps a claim on the resource (a trigger's link, or
// CreateLink) holds the same lock until its transaction commits. A trigger
// without a claim, or an event without a resource, takes no lock.
func (r *Router) recheckYield(ctx context.Context, tx *taskservice.Tx, m TriggerMatch) ([]int64, error) {
	if m.URL == "" || !m.claims() {
		return nil, nil
	}
	if err := r.Store.LockResource(ctx, tx.SQL(), m.OrgID, m.URL); err != nil {
		return nil, err
	}
	trigger := m.Trigger()
	if len(trigger.YieldTo) == 0 {
		return nil, nil
	}
	subscribed, err := r.Store.FindSubscribedLinks(ctx, tx.SQL(), m.URL, []int64{m.OrgID})
	if err != nil {
		return nil, err
	}
	var links []*model.Link
	for _, link := range subscribed {
		links = append(links, link.Link)
	}
	return trigger.YieldedTo(links), nil
}

// create creates a task of the matched trigger's agent in tx: the event as its
// first event, the trigger's link, and the agent's and the trigger's prompts as
// its instructions. The task gets the trigger's link only when the link kind's
// type accepts the event's URL.
func (r *Router) create(ctx context.Context, tx *taskservice.Tx, input model.InputEvent, match TriggerMatch) (*model.Task, error) {
	agent := match.Agent
	trigger := match.Trigger()
	var link *model.Link
	if trigger.Link != "" {
		kind, ok := agent.Link(trigger.Link)
		if !ok {
			panic(fmt.Sprintf("eventrouter: agent %d trigger %d names unknown link kind %q", agent.ID, match.TriggerIndex, trigger.Link))
		}
		lt, ok := r.Registry.LinkType(kind.Type)
		if !ok {
			panic(fmt.Sprintf("eventrouter: agent %d link kind %q names unregistered link type %q", agent.ID, trigger.Link, kind.Type))
		}
		if url, ok := lt.Canonical(input.URL); ok {
			// Leave the title empty: the triggering event's description lives
			// on the external event.
			link = kind.NewLink(url, "trigger")
		}
	}
	// The agent's prompt, then the trigger's, as separate instructions. With
	// neither, the task starts from the triggering event alone.
	var instructions []model.InstructionPayload
	for _, text := range []string{agent.Prompt, trigger.Prompt} {
		if text != "" {
			instructions = append(instructions, model.InstructionPayload{Text: text})
		}
	}
	// The task gets the agent's variables and features as saved; the runner
	// resolves and applies them when it starts it. An agent deleted since the
	// plan creates nothing.
	return tx.Create(ctx, taskservice.RouterActor, taskservice.CreateParams{
		Agent:        agent,
		Trigger:      input.ExternalPayload(),
		Link:         link,
		Instructions: instructions,
		ChannelMessage: func(task *model.Task) string {
			return fmt.Sprintf("Task %d created by agent %q for event: %s (%s)", task.ID, agent.Name, input.Description, input.URL)
		},
	})
}
