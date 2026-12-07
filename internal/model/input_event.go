package model

import "encoding/json"

// Attrs maps a dimension name to the event's values for that dimension.
// Single-valued dimensions are one-element slices. Webhook handlers populate it
// at extraction time and the attribute matcher (AgentTrigger.Match) reads from it. See
// docs/src/content/docs/proposals/implemented/attribute-based-event-matching.md.
type Attrs map[string][]string

// InputEvent represents a parsed webhook event ready for routing. Its matchable
// dimensions travel in Attrs (populated by the webhook handlers), which the
// attribute matcher reads via Attr. It encodes to JSON as the args of the job
// that routes it.
type InputEvent struct {
	Source      string `json:"source"`
	Type        string `json:"type"`
	Description string `json:"description,omitempty"`
	Data        string `json:"data,omitempty"`
	URL         string `json:"url"`
	UserID      string `json:"user_id,omitempty"`
	// Orgs names the orgs this event belongs to, resolved by the webhook handler
	// independent of the actor's membership (GitHub: the orgs sharing the App
	// installation; Atlassian: the org in the webhook's ?org= param; custom: the
	// org it was posted to). It gates non-member routing: a public trigger or
	// a link kind's public event admits the event in one of these orgs even when UserID is empty
	// or the actor is not a member.
	Orgs []int64 `json:"orgs,omitempty"`
	// Internal marks an event the server produced: every org in Orgs routes
	// it as a member's.
	Internal bool `json:"internal,omitempty"`
	// AgentID, when set, limits triggers to that agent's. Deliveries are not
	// limited.
	AgentID int64 `json:"agent_id,omitempty"`
	// Attrs carries the event's matchable dimensions keyed by dimension name
	// (e.g. "mention", "assignee", "label"), which the attribute matcher reads.
	Attrs Attrs `json:"attrs,omitempty"`
	// Details is source-defined key/value context copied verbatim into the
	// persisted ExternalPayload for consumers (agent, UI). It is distinct from
	// Attrs: Attrs are matchable routing dimensions the matcher reads and the
	// router drops after routing; Details is persisted payload the router does
	// not interpret.
	Details map[string]string `json:"details,omitempty"`
	// Meta is source-defined data the router doesn't interpret, decoded by
	// that source's outcome hook. It is JSON because events travel in job
	// args.
	Meta json.RawMessage `json:"meta,omitempty"`
}

// Attr returns the event's values for a dimension. The "body" and "url"
// dimensions are derived views over Data and URL so extractors don't
// duplicate them; any other key reads from Attrs (nil/absent -> nil).
func (e InputEvent) Attr(key string) []string {
	switch key {
	case "body":
		return []string{e.Data}
	case "url":
		return []string{e.URL}
	default:
		return e.Attrs[key]
	}
}

// ExternalPayload returns the external event the event is recorded as on a
// task.
func (e InputEvent) ExternalPayload() *ExternalPayload {
	return &ExternalPayload{
		Description: e.Description,
		URL:         e.URL,
		Data:        e.Data,
		Details:     e.Details,
		Source:      e.Source,
		EventType:   e.Type,
	}
}

// Satisfies reports whether every one of conds holds for the event: as in
// AgentTrigger.Match, a condition holds when any value the event carries for
// its attr satisfies it, or with Negate, when none does.
func (e InputEvent) Satisfies(conds []Condition) bool {
	for _, cond := range conds {
		if !cond.Match(e.Attr(cond.Attr)) {
			return false
		}
	}
	return true
}
