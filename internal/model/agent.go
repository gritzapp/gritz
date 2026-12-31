package model

import (
	"fmt"
	"slices"
	"strings"
	"time"
)

// Agent is a named task template with the triggers and link kinds that create
// and wake its tasks.
type Agent struct {
	ID        int64
	OrgID     int64
	Name      string
	Workspace string
	Runner    string
	Prompt    string
	// AutoArchive is applied to the auto-archive timeout of the agent's tasks.
	// See Task.AutoArchive for the value semantics.
	AutoArchive time.Duration
	// Variables are the variables of the agent's tasks, by name, as saved.
	Variables map[string]string
	// Features are the features of the agent's tasks, by name, in the order
	// they merge, as saved.
	Features []string
	// Triggers create tasks of the agent; the first one matching an event wins.
	Triggers []AgentTrigger
	// Links are the kinds of subscribed link the agent's tasks may create.
	Links []AgentLink
	// Schedules emit schedule.fired events on a cron, in order. Nil
	// on agents loaded for routing.
	Schedules []*Schedule
	// MonogramHue is the hue of the agent's monogram in degrees; nil derives
	// it from the name.
	MonogramHue *int32
	// MonogramText is what the monogram shows in place of the agent's
	// initials; empty shows the initials.
	MonogramText string
	// A2A publishes the agent over A2A: its card and endpoint are served, a
	// client's messages create and wake its tasks, and its tasks can report
	// on their A2A tasks.
	A2A bool
	// A2AAgents are the agents of the org the agent's tasks may send A2A
	// messages to, by ID, in the order they were added. An agent listed here
	// needn't have A2A on. One deleted since stays listed until the agent is
	// next saved.
	A2AAgents []int64
	// Description says what the agent does, for whoever is offered it over
	// A2A: the tasks of the agents that list it in A2AAgents, and, with A2A
	// on, anyone who reads its card, which is served without authentication.
	// Empty by default.
	Description string
}

// Link returns the entry whose kind is kind, and false if the agent has none.
func (a *Agent) Link(kind string) (AgentLink, bool) {
	for _, l := range a.Links {
		if l.Name() == kind {
			return l, true
		}
	}
	return AgentLink{}, false
}

// MatchTrigger returns the index of the agent's first trigger that admits the
// event's actor and matches the event, and false if none does. The first
// matching trigger wins: later ones are not considered, even if they match.
// member reports whether the actor is a member of the agent's org.
func (a *Agent) MatchTrigger(event InputEvent, member bool) (int, bool) {
	for i, t := range a.Triggers {
		if t.Admits(member) && t.Match(event) {
			return i, true
		}
	}
	return 0, false
}

// Task builds a pending task of the agent named name, as a schedule or a run
// creates it: the agent's runner, workspace, auto-archive, variables and
// features, as saved; the runner resolves the variables and applies the
// features when it starts it.
func (a *Agent) Task(name string) *Task {
	return &Task{
		Name:        name,
		Runner:      a.Runner,
		Workspace:   a.Workspace,
		AgentID:     a.ID,
		Status:      TaskStatusPending,
		Command:     TaskCommandStart,
		Version:     1,
		OrgID:       a.OrgID,
		AutoArchive: a.AutoArchive,
		Variables:   a.Variables,
		Features:    a.Features,
	}
}

// AgentTrigger creates a task of its agent when a matching event arrives. Source
// and Type select an event type (empty is a wildcard), every Condition must hold,
// and Public admits events from actors who aren't members of the org.
type AgentTrigger struct {
	Source     string      `json:"source,omitempty"`
	Type       string      `json:"type,omitempty"`
	Conditions []Condition `json:"conditions,omitempty"`
	Public     bool        `json:"public,omitempty"`
	// YieldTo are claim names: the trigger creates no task while a task
	// holds one of them on the event's resource, through a link that is
	// enabled and whose task is unarchived.
	YieldTo []string `json:"yield_to,omitempty"`
	// Link is a kind of the same agent: the created task gets a subscribed
	// link of that kind to the event's resource. Empty creates no link.
	Link string `json:"link,omitempty"`
	// Prompt is static text the created task gets as a router message after
	// the agent's prompt. Empty adds none.
	Prompt string `json:"prompt,omitempty"`
}

// Admits reports whether the trigger admits the event's actor: a member of the
// trigger's org, or anyone when the trigger is public.
func (t AgentTrigger) Admits(member bool) bool {
	return member || t.Public
}

// Match reports whether the trigger's selector matches the event. The matcher
// is generic: it never switches on the event source and does no
// source-specific parsing. Empty Source/Type are wildcards. Each condition
// holds when any value the event carries for cond.Attr satisfies (op, value);
// a condition on an attr the event does not carry fails. A negated condition
// holds exactly when it would not without Negate: when no value satisfies (op,
// value), including when the event lacks the attr. Conditions AND
// together. Public is admission, not matching: see Admits.
func (t AgentTrigger) Match(event InputEvent) bool {
	if t.Source != "" && t.Source != event.Source {
		return false
	}
	if t.Type != "" && t.Type != event.Type {
		return false
	}
	return event.Satisfies(t.Conditions)
}

// YieldedTo returns the distinct tasks, in ascending order, holding a claim
// the trigger yields to: those of links, the subscribed links on the event's
// resource in the trigger's org, whose claim is one of YieldTo.
func (t AgentTrigger) YieldedTo(links []*Link) []int64 {
	var holders []int64
	for _, link := range links {
		if slices.Contains(t.YieldTo, link.Claim) {
			holders = append(holders, link.TaskID)
		}
	}
	slices.Sort(holders)
	return slices.Compact(holders)
}

// AgentLink is an entry of an agent's links: a kind of link its tasks may
// create, and what it delivers.
type AgentLink struct {
	// Type is a registered link type, e.g. "github.pr".
	Type string `json:"type"`
	// Kind names the entry within the agent; empty means Type (see Name).
	Kind string `json:"kind,omitempty"`
	// Claim is stamped on every link of this kind.
	Claim string `json:"claim,omitempty"`
	// Description is free text on what the kind is for, shown to the agent's
	// tasks with their link kinds.
	Description string `json:"description,omitempty"`
	// Events are the event types a link of this kind delivers, each with
	// the conditions its events must meet. With none, it delivers nothing.
	Events []AgentLinkEvent `json:"events,omitempty"`
	// Autolink are the canonical URLs every task of the agent is linked to
	// with this kind when it is created. Before a save resolves them, an
	// entry of a gritz.schedule kind may be a reference URL (see
	// ParseReference).
	Autolink []string `json:"autolink,omitempty"`
}

const referencePrefix = "gritz://reference/"

// ParseReference returns the ref of an Autolink entry that is exactly
// "gritz://reference/<ref>", and false for any other entry. The ref may be
// empty.
func ParseReference(entry string) (ref string, ok bool) {
	return strings.CutPrefix(entry, referencePrefix)
}

// ResolveReferences checks that every autolink entry of the agent's
// gritz.schedule kinds is one of its schedules, by URL or by ref. With update,
// it also replaces each reference with its schedule's URL, which needs the
// schedules to have their IDs, and reports whether it replaced any.
//
// A URL must be that of one of the agent's schedules with an ID, and a
// reference must match the Ref of one of its schedules; refs must be unique
// within the agent. Two entries of a kind that name the same schedule, one by
// URL and one by ref, are rejected as duplicates. The entries must already be
// canonical.
func (a *Agent) ResolveReferences(update bool) (updated bool, err error) {
	byURL := map[string]*Schedule{}
	byRef := map[string]*Schedule{}
	for i, sched := range a.Schedules {
		if sched.ID != 0 {
			byURL[ScheduleURL(sched.ID)] = sched
		}
		if sched.Ref == "" {
			continue
		}
		if byRef[sched.Ref] != nil {
			return false, fmt.Errorf("schedule %d: duplicate ref %q", i+1, sched.Ref)
		}
		byRef[sched.Ref] = sched
	}
	for _, l := range a.Links {
		if l.Type != LinkTypeSchedule {
			continue
		}
		seen := map[*Schedule]string{}
		for i, entry := range l.Autolink {
			var sched *Schedule
			ref, isRef := ParseReference(entry)
			if isRef {
				if sched = byRef[ref]; sched == nil {
					return false, fmt.Errorf("link kind %q: autolink: reference %q matches no schedule's ref", l.Name(), entry)
				}
			} else if sched = byURL[entry]; sched == nil {
				return false, fmt.Errorf("link kind %q: autolink: %q is not a schedule of this agent", l.Name(), entry)
			}
			if prev, ok := seen[sched]; ok {
				return false, fmt.Errorf("link kind %q: autolink: %q and %q are the same schedule", l.Name(), prev, entry)
			}
			seen[sched] = entry
			if !isRef || !update {
				continue
			}
			if sched.ID == 0 {
				panic(fmt.Sprintf("model: agent %d autolink reference %q resolved before its schedule was saved", a.ID, entry))
			}
			l.Autolink[i] = ScheduleURL(sched.ID)
			updated = true
		}
	}
	return updated, nil
}

// AgentLinkEvent is an event type a link kind delivers, and the conditions,
// all of which must hold, its events must meet. Public allows delivery of its
// events from actors who aren't org members. Wake starts the task on delivery;
// without it, the event is only added to the task.
type AgentLinkEvent struct {
	Type       string      `json:"type"`
	Conditions []Condition `json:"conditions,omitempty"`
	Public     bool        `json:"public,omitempty"`
	Wake       bool        `json:"wake,omitempty"`
}

// Match reports whether every one of the entry's conditions holds for the
// event, as in AgentTrigger.Match. It does not compare the event's type: Event
// selects the entry by type.
func (e AgentLinkEvent) Match(event InputEvent) bool {
	return event.Satisfies(e.Conditions)
}

// Admits reports whether the entry admits the event's actor: a member of the
// link's org, or anyone when the entry is public.
func (e AgentLinkEvent) Admits(member bool) bool {
	return member || e.Public
}

// Event returns the entry whose type is typ, and false if l lists none.
func (l AgentLink) Event(typ string) (AgentLinkEvent, bool) {
	for _, e := range l.Events {
		if e.Type == typ {
			return e, true
		}
	}
	return AgentLinkEvent{}, false
}

// Name returns Kind, or Type when Kind is empty.
func (l AgentLink) Name() string {
	if l.Kind != "" {
		return l.Kind
	}
	return l.Type
}

// NewLink returns a new link of this kind on url, which must already be the
// canonical URL of the kind's link type: it carries the kind's name and is
// stamped with its claim.
func (l AgentLink) NewLink(url, relevance string) *Link {
	return &Link{
		URL:       url,
		Relevance: relevance,
		Kind:      l.Name(),
		Claim:     l.Claim,
		CreatedAt: time.Now().UTC(),
	}
}

// CreateLinks returns the links a new task gets from the kind's Autolink, one
// per entry, in order.
func (l AgentLink) CreateLinks() []*Link {
	var links []*Link
	for _, url := range l.Autolink {
		links = append(links, l.NewLink(url, "autolink"))
	}
	return links
}

// CreateLinks returns the links a new task of the agent gets from its kinds'
// Autolink, in the agent's order.
func (a *Agent) CreateLinks() []*Link {
	var links []*Link
	for _, l := range a.Links {
		links = append(links, l.CreateLinks()...)
	}
	return links
}
