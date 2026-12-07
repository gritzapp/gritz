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
	"github.com/jackc/pgx/v5"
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
	// EventID is the external event Route added to the task; zero in a Plan,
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
	// TaskID is the task Route created; zero in a Plan, for a trigger that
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

// RouteOutcome is what Route did with an event in one org: its planned
// deliveries and trigger matches, with the IDs of the tasks and events it
// wrote set.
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

// Router routes events in one org: it delivers them to subscribed tasks and
// creates tasks from triggers.
type Router struct {
	Log *slog.Logger
	// Store serves Plan's reads.
	Store *store.Store
	// Registry holds the built-in event and link types; an org's custom event
	// types are read from the store.
	Registry *SchemaRegistry
}

// resource returns the event's resource, the key Route locks with
// store.LockResource: the canonical URL its event type def (when ok) gives it,
// which subscribed links and claims are keyed on, or its URL as sent when the
// org has no such event type or no link type accepts the URL.
func (r *Router) resource(def model.EventTypeDef, ok bool, input model.InputEvent) string {
	if ok {
		if url, ok := r.Registry.CanonicalURL(def, input.URL); ok {
			return url
		}
	}
	return input.URL
}

// Plan routes the event in orgID without side effects, reading in tx (nil for
// none). The caller picks orgID among the orgs the event reaches (see
// store.ListEventOrgs); the actor is a member there or not.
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
// An internal event (input.Internal) is routed as a member's.
//
// Deliveries are sorted by task ID, the order Route locks their tasks in, so
// two routes that reach the same tasks can't deadlock on them.
func (r *Router) Plan(ctx context.Context, tx pgx.Tx, orgID int64, input model.InputEvent) (*Plan, error) {
	def, ok, err := r.eventType(ctx, tx, orgID, input)
	if err != nil {
		return nil, err
	}
	return r.plan(ctx, tx, orgID, input, def, ok)
}

// plan is Plan with the event's type in orgID already looked up: def, when ok.
func (r *Router) plan(ctx context.Context, tx pgx.Tx, orgID int64, input model.InputEvent, def model.EventTypeDef, ok bool) (*Plan, error) {
	plan := &Plan{}
	agents, err := r.Store.ListAgents(ctx, tx, orgID)
	if err != nil {
		return nil, err
	}
	// An org with no live agent has no unarchived task either, so nothing
	// routes there.
	if len(agents) == 0 {
		return plan, nil
	}
	// The server produced an internal event, so it routes as a member's.
	member := input.Internal
	if !member && input.UserID != "" {
		if member, err = r.Store.IsOrgMember(ctx, tx, orgID, input.UserID); err != nil {
			return nil, err
		}
	}
	agentByID := map[int64]*model.Agent{}
	for _, agent := range agents {
		agentByID[agent.ID] = agent
	}

	// Every subscribed link on the resource. They hold the claims triggers
	// yield to, whether or not they deliver this event.
	var links []*model.Link
	var url string
	if ok {
		url, ok = r.Registry.CanonicalURL(def, input.URL)
	}
	if ok {
		subscribed, err := r.Store.FindSubscribedLinks(ctx, tx, url, []int64{orgID})
		if err != nil {
			return nil, err
		}
		delivered := map[int64]bool{}
		for _, link := range subscribed {
			links = append(links, link.Link)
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
			if !slices.Contains(def.LinkTypes, kind.Type) {
				continue
			}
			entry, ok := kind.Event(input.Type)
			if !ok || !entry.Match(input) {
				continue
			}
			if !entry.Admits(member) {
				continue
			}
			delivered[link.Link.TaskID] = true
			plan.Deliveries = append(plan.Deliveries, Delivery{
				OrgID:   orgID,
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
		i, ok := agent.MatchTrigger(input, member)
		if !ok {
			continue
		}
		plan.Triggers = append(plan.Triggers, TriggerMatch{
			OrgID:        orgID,
			Agent:        agent,
			TriggerIndex: i,
			YieldedTo:    agent.Triggers[i].YieldedTo(links),
		})
	}
	slices.SortFunc(plan.Deliveries, func(a, b Delivery) int {
		return cmp.Compare(a.TaskID, b.TaskID)
	})
	return plan, nil
}

// eventType returns the event's type in orgID: the registry's for a built-in
// source, and the org's own for a custom one. It is false when there is no
// such type.
func (r *Router) eventType(ctx context.Context, tx pgx.Tx, orgID int64, input model.InputEvent) (model.EventTypeDef, bool, error) {
	if input.Source != SourceCustom {
		def, ok := r.Registry.EventTypeFor(input.Source, input.Type)
		return def, ok, nil
	}
	custom, err := r.Store.GetOrgCustomEventTypes(ctx, tx, orgID)
	if err != nil {
		return model.EventTypeDef{}, false, err
	}
	i := slices.IndexFunc(custom, func(def model.EventTypeDef) bool { return def.Type == input.Type })
	if i < 0 {
		return model.EventTypeDef{}, false, nil
	}
	return custom[i], true, nil
}

// Route routes each event in orgID inside tx, in order, and returns one
// outcome per event. Each event is planned in tx, so it sees what routing the
// previous ones wrote, and then applied: the event is added to every planned
// delivery's task, waking it when the delivery wakes, and a task is created
// for every trigger match that didn't yield. Route never commits or rolls
// back tx, and the notifications it queues on tx publish when the caller
// commits; the IDs it sets are real only then.
//
// Route first takes the lock of the events' resource in orgID (see
// store.LockResource), held until tx ends, so no other routing on the
// resource interleaves with the plans and their writes. The events are one
// producer call's, about one resource: they share their URL. Every event has
// a URL: one without names no resource, and routes nowhere.
//
// A task or an agent deleted since the plan is a deterministic skip: the
// delivery or the trigger match is logged and left without IDs, and tx is
// still usable. Any other error is returned at once, and the caller must roll
// tx back.
func (r *Router) Route(ctx context.Context, tx *taskservice.Tx, orgID int64, events []model.InputEvent) ([]RouteOutcome, error) {
	if events[0].URL == "" {
		panic("eventrouter: Route of an event with no URL")
	}
	type eventType struct {
		def model.EventTypeDef
		ok  bool
	}
	var types []eventType
	for _, input := range events {
		if input.URL != events[0].URL {
			panic("eventrouter: Route of events on different resources")
		}
		def, ok, err := r.eventType(ctx, tx.SQL(), orgID, input)
		if err != nil {
			return nil, err
		}
		types = append(types, eventType{def, ok})
	}
	if err := r.Store.LockResource(ctx, tx.SQL(), orgID, r.resource(types[0].def, types[0].ok, events[0])); err != nil {
		return nil, fmt.Errorf("lock resource: %w", err)
	}
	var outcomes []RouteOutcome
	for i, input := range events {
		plan, err := r.plan(ctx, tx.SQL(), orgID, input, types[i].def, types[i].ok)
		if err != nil {
			return nil, fmt.Errorf("plan: %w", err)
		}
		outcome, err := r.apply(ctx, tx, orgID, input, plan)
		if err != nil {
			return nil, err
		}
		outcomes = append(outcomes, outcome)
	}
	return outcomes, nil
}

// apply writes plan in tx (see Route).
func (r *Router) apply(ctx context.Context, tx *taskservice.Tx, orgID int64, input model.InputEvent, plan *Plan) (RouteOutcome, error) {
	outcome := RouteOutcome{Input: input, OrgID: orgID}
	// Deliveries take task locks before creations take agent locks, in every
	// plan. A deleted task is found missing when Attach loads it, before
	// anything is written, so skipping it leaves tx usable.
	for _, d := range plan.Deliveries {
		event, err := tx.Attach(ctx, taskservice.Ref{ID: d.TaskID, OrgID: d.OrgID}, input.ExternalPayload(), d.Wake)
		switch {
		case errors.Is(err, taskservice.ErrNotFound):
			r.Log.WarnContext(ctx, "task deleted before delivery", "org_id", d.OrgID, "task_id", d.TaskID)
		case err != nil:
			return RouteOutcome{}, fmt.Errorf("deliver event to task %d: %w", d.TaskID, err)
		default:
			d.EventID = event.ID
		}
		outcome.Deliveries = append(outcome.Deliveries, d)
	}
	for _, m := range plan.Triggers {
		if len(m.YieldedTo) == 0 {
			task, err := r.create(ctx, tx, input, m)
			switch {
			case errors.Is(err, taskservice.ErrAgentDeleted):
				r.Log.WarnContext(ctx, "agent deleted before its trigger created a task", "org_id", m.OrgID, "agent_id", m.Agent.ID)
			case err != nil:
				return RouteOutcome{}, fmt.Errorf("create task of agent %d: %w", m.Agent.ID, err)
			default:
				m.TaskID = task.ID
			}
		}
		outcome.Triggers = append(outcome.Triggers, m)
	}
	return outcome, nil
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
