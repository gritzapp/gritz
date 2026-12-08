package model

import "time"

// Link represents a link between a task and an external resource.
type Link struct {
	ID        int64     `json:"id"`
	TaskID    int64     `json:"task_id"`
	Relevance string    `json:"relevance"`
	URL       string    `json:"url"`
	Title     string    `json:"title"`
	CreatedAt time.Time `json:"created_at"`
	// Kind is the link kind of the task's agent the link was created with;
	// URL is the canonical URL of the kind's link type.
	Kind string `json:"kind,omitempty"`
	// Claim is copied from the kind when the link is created. The task holds
	// it on URL while the link is enabled and the task unarchived.
	Claim string `json:"claim,omitempty"`
	// DisabledAt is when the link was disabled; nil while it is enabled. A
	// disabled link receives no events and holds no claim.
	DisabledAt *time.Time `json:"disabled_at,omitempty"`
}

// EventPayload builds the link event body that mirrors this task_links row.
// The link event is the timeline source of truth; task_links is the projection.
// LinkID points back at this row, so the link must already be persisted (ID set)
// when this is called.
func (l *Link) EventPayload() *LinkPayload {
	return &LinkPayload{
		LinkID:    l.ID,
		Relevance: l.Relevance,
		URL:       l.URL,
		Title:     l.Title,
		Kind:      l.Kind,
		Claim:     l.Claim,
	}
}

// DisableEventPayload builds the link event body that records disabling l.
func (l *Link) DisableEventPayload() *LinkPayload {
	p := l.EventPayload()
	p.Disabled = true
	return p
}
