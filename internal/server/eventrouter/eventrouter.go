package eventrouter

import (
	"cmp"
	"context"
	"errors"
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
	// and when the task was deleted since the plan.
	EventID int64
}

// TriggerMatch is an agent whose trigger matched an event, and whether it
// creates a task or yields.
type TriggerMatch struct {
	OrgID        int64
	Agent        *model.Agent
	TriggerIndex int
	// YieldedTo are the unarchived tasks holding a claim the trigger yields to
	// on the event's resource. The trigger creates no task when any do.
	YieldedTo []int64
	// TaskID is the task Apply created; zero in a Plan, for a trigger that
	// yielded, and when the agent was deleted since the plan.
	TaskID int64
}

// Trigger returns the trigger that matched.
func (m TriggerMatch) Trigger() model.AgentTrigger {
	return m.Agent.Triggers[m.TriggerIndex]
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
	// Tasks opens the transaction Route applies its plan in.
	Tasks *taskservice.Service
	// Registry holds the built-in event and link types; an org's custom event
	// types are read from the store.
	Registry *SchemaRegistry

	// OnRouteOutcome, if set, is called synchronously once per org with a
	// delivery or a trigger match, after Route's transaction commits, with
	// the request context. The Router imposes no concurrency or lifetime
	// policy — the callback owns that (e.g. spawning its own goroutine).
	// Optional — nil disables it (e.g. the Atlassian router leaves it unset).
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
//     resource. With input.AgentID set, only that agent's triggers are
//     considered; deliveries are not restricted.
//
// An internal event (input.Internal) is routed as a member's in every org.
//
// Deliveries are sorted by org and task ID, the order Apply locks their tasks
// in, so two plans that reach the same tasks can't deadlock on them.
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
		// The server produced an internal event, so every org routes it as
		// a member's.
		member[ea.Agent.OrgID] = ea.IsMember || input.Internal
	}
	defs, err := r.eventTypes(ctx, input, orgIDs)
	if err != nil {
		return nil, err
	}

	// The event's resource per org: an org's custom event type can differ from
	// another's. Orgs sharing a resource share a link lookup.
	var urls []string
	orgsByURL := map[string][]int64{}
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
		if input.AgentID != 0 && agent.ID != input.AgentID {
			continue
		}
		i, ok := agent.MatchTrigger(input, member[agent.OrgID])
		if !ok {
			continue
		}
		plan.Triggers = append(plan.Triggers, TriggerMatch{
			OrgID:        agent.OrgID,
			Agent:        agent,
			TriggerIndex: i,
			YieldedTo:    agent.Triggers[i].YieldedTo(linksByOrg[agent.OrgID]),
		})
	}
	// Orgs that canonicalize the URL differently group deliveries by URL
	// first, which isn't one total order across plans.
	slices.SortFunc(plan.Deliveries, func(a, b Delivery) int {
		return cmp.Or(cmp.Compare(a.OrgID, b.OrgID), cmp.Compare(a.TaskID, b.TaskID))
	})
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

// Apply applies plan in a transaction of its own (see ApplyTx), and returns
// the outcomes once it commits. An error rolls the whole plan back.
func (r *Router) Apply(ctx context.Context, input model.InputEvent, plan *Plan) ([]RouteOutcome, error) {
	return r.Tasks.InTxValue(ctx, func(tx *taskservice.Tx) ([]RouteOutcome, error) {
		return r.ApplyTx(ctx, tx, input, plan)
	})
}

// ApplyTx is the write half of routing: in the caller's tx, it adds the event to
// every planned delivery's task, waking it when the delivery wakes, and creates
// a task for every trigger match that didn't yield. It never commits or rolls
// back tx, and the notifications it queues on tx publish when the caller
// commits; the IDs it sets are real only then.
//
// Plan reads without locks, so a delivery to a task or a creation for an agent
// deleted since the plan is logged and left without IDs; neither aborts tx.
// Any other error is returned at once, and the caller must roll tx back.
//
// It returns one RouteOutcome per org of the plan, in the plan's order. It
// never invokes OnRouteOutcome; Route layers that on top of the returned
// outcomes, and TestEvent's fire mode calls Apply directly to route a
// synthetic event as an ordinary event without any outbound side effects.
func (r *Router) ApplyTx(ctx context.Context, tx *taskservice.Tx, input model.InputEvent, plan *Plan) ([]RouteOutcome, error) {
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
	// Deliveries take task locks before creations take agent locks, in every
	// plan.
	for _, d := range plan.Deliveries {
		event, err := tx.Attach(ctx, taskservice.Ref{ID: d.TaskID, OrgID: d.OrgID}, input.ExternalPayload(), d.Wake)
		switch {
		case errors.Is(err, taskservice.ErrNotFound):
			r.Log.WarnContext(ctx, "task deleted before delivery", "org_id", d.OrgID, "task_id", d.TaskID)
		case err != nil:
			return nil, fmt.Errorf("deliver event to task %d: %w", d.TaskID, err)
		default:
			d.EventID = event.ID
		}
		o := outcome(d.OrgID)
		o.Deliveries = append(o.Deliveries, d)
	}
	for _, m := range plan.Triggers {
		if len(m.YieldedTo) == 0 {
			task, err := r.create(ctx, tx, input, m)
			switch {
			case errors.Is(err, taskservice.ErrAgentDeleted):
				r.Log.WarnContext(ctx, "agent deleted before its trigger created a task", "org_id", m.OrgID, "agent_id", m.Agent.ID)
			case err != nil:
				return nil, fmt.Errorf("create task of agent %d: %w", m.Agent.ID, err)
			default:
				m.TaskID = task.ID
			}
		}
		o := outcome(m.OrgID)
		o.Triggers = append(o.Triggers, m)
	}
	return outcomes, nil
}

// Route plans the event and applies the plan in a transaction of its own (see
// Plan and Apply), then, once it commits, hands each org's outcome to
// OnRouteOutcome. An error from Apply rolls the whole plan back. Returns the
// tasks the event was added to or created.
func (r *Router) Route(ctx context.Context, input model.InputEvent) ([]int64, error) {
	// The URL names the event's resource, which subscribed links and claims
	// are keyed on.
	if input.URL == "" {
		return nil, nil
	}
	plan, err := r.Plan(ctx, input)
	if err != nil {
		return nil, err
	}
	outcomes, err := r.Apply(ctx, input, plan)
	if err != nil {
		return nil, err
	}
	var taskIDs []int64
	for _, outcome := range outcomes {
		for _, d := range outcome.Deliveries {
			if d.EventID != 0 {
				taskIDs = append(taskIDs, d.TaskID)
			}
		}
		for _, m := range outcome.Triggers {
			if m.TaskID != 0 {
				taskIDs = append(taskIDs, m.TaskID)
			}
		}
		if r.OnRouteOutcome != nil {
			r.OnRouteOutcome(ctx, outcome)
		}
	}
	return taskIDs, nil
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
