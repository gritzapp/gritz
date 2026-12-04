// Package pagerdutyserver turns PagerDuty v3 webhook deliveries into events.
package pagerdutyserver

import (
	"github.com/gritzapp/gritz/internal/domain"
	"github.com/gritzapp/gritz/internal/server/eventrouter"
	"github.com/gritzapp/gritz/internal/x/pagerduty"
)

// Source is the event source of every PagerDuty event.
const Source = "pagerduty"

// LinkTypeIncident is the link type of a PagerDuty incident, the resource
// every pagerdutyserver event is about.
const LinkTypeIncident = "pagerduty.incident"

// Event types set on eventrouter.InputEvent.Type.
const (
	EventTypeIncidentTriggered       = "incident_triggered"
	EventTypeIncidentAcknowledged    = "incident_acknowledged"
	EventTypeIncidentUnacknowledged  = "incident_unacknowledged"
	EventTypeIncidentEscalated       = "incident_escalated"
	EventTypeIncidentReassigned      = "incident_reassigned"
	EventTypeIncidentPriorityUpdated = "incident_priority_updated"
	EventTypeIncidentResolved        = "incident_resolved"
	EventTypeIncidentReopened        = "incident_reopened"
	EventTypeIncidentAnnotated       = "incident_annotated"
)

// init registers pagerdutyserver's schemas on the process-wide default registry.
func init() {
	RegisterSchemas(eventrouter.DefaultSchemaRegistry)
}

// RegisterSchemas records the incident link type and every PagerDuty event
// type on reg. Every type is Public: PagerDuty events route without an actor,
// so only a public trigger or link kind event entry can admit them.
func RegisterSchemas(reg *eventrouter.SchemaRegistry) {
	reg.MustRegisterLinkType(domain.LinkTypeDef{
		Name:      LinkTypeIncident,
		Source:    Source,
		Label:     "PagerDuty: Incident",
		Canonical: pagerduty.CanonicalIncident,
	})
	for _, t := range []struct {
		typ   string
		label string
		verb  string // completes "the user who ... the incident"
	}{
		{EventTypeIncidentTriggered, "PagerDuty: Incident Triggered", "triggered"},
		{EventTypeIncidentAcknowledged, "PagerDuty: Incident Acknowledged", "acknowledged"},
		{EventTypeIncidentUnacknowledged, "PagerDuty: Incident Unacknowledged", "unacknowledged"},
		{EventTypeIncidentEscalated, "PagerDuty: Incident Escalated", "escalated"},
		{EventTypeIncidentReassigned, "PagerDuty: Incident Reassigned", "reassigned"},
		{EventTypeIncidentPriorityUpdated, "PagerDuty: Incident Priority Changed", "changed the priority of"},
		{EventTypeIncidentResolved, "PagerDuty: Incident Resolved", "resolved"},
		{EventTypeIncidentReopened, "PagerDuty: Incident Reopened", "reopened"},
	} {
		reg.MustRegister(domain.EventTypeDef{
			Source:    Source,
			Type:      t.typ,
			Label:     t.label,
			LinkTypes: []string{LinkTypeIncident},
			Public:    true,
			Attrs:     incidentAttrs(t.verb),
		})
	}
	reg.MustRegister(domain.EventTypeDef{
		Source:    Source,
		Type:      EventTypeIncidentAnnotated,
		Label:     "PagerDuty: Incident Note",
		LinkTypes: []string{LinkTypeIncident},
		Public:    true,
		Attrs: []domain.AttrDef{
			{
				Key:         "body",
				Label:       "Note",
				Placeholder: "gritz:",
				Help:        "Matched against the text of the note.",
			},
			{
				Key:         "url",
				Label:       "Incident URL",
				Placeholder: "https://your-subdomain.pagerduty.com/incidents/",
				Help:        "Matched against the URL of the incident the note was added to.",
			},
			{
				Key:         "user",
				Label:       "User",
				Placeholder: "PXPGF42",
				Help:        "ID of the user who added the note: the last path segment of the user's PagerDuty URL. Absent when PagerDuty attributes the event to no user, e.g. an integration or the escalation policy.",
			},
		},
	})
}

// incidentAttrs returns the attrs of an event whose data is an incident; verb
// completes "the user who ... the incident".
func incidentAttrs(verb string) []domain.AttrDef {
	return []domain.AttrDef{
		{
			Key:         "body",
			Label:       "Incident Title",
			Placeholder: "gritz:",
			Help:        "Matched against the incident's title.",
		},
		{
			Key:         "url",
			Label:       "Incident URL",
			Placeholder: "https://your-subdomain.pagerduty.com/incidents/",
			Help:        "Matched against the incident's URL.",
		},
		{
			Key:         "service",
			Label:       "Service",
			Placeholder: "PF9KMXH",
			Help:        "ID of the incident's service: the last path segment of the service's PagerDuty URL.",
		},
		{
			Key:         "team",
			Label:       "Team",
			Placeholder: "PQ9K7I8",
			Help:        "ID of a team the incident belongs to: the last path segment of the team's PagerDuty URL. A condition holds when any of the incident's teams satisfies it.",
		},
		{
			Key:         "escalation_policy",
			Label:       "Escalation Policy",
			Placeholder: "PUS0KTE",
			Help:        "ID of the incident's escalation policy: the last path segment of the escalation policy's PagerDuty URL.",
		},
		{
			Key:         "urgency",
			Label:       "Urgency",
			Placeholder: "high",
			Help:        "The incident's urgency: high or low.",
			Values:      []string{"high", "low"},
		},
		{
			Key:         "priority",
			Label:       "Priority",
			Placeholder: "P1",
			Help:        "Name of the incident's priority, e.g. P1. Absent when the incident has no priority.",
		},
		{
			Key:         "assignee",
			Label:       "Assignee",
			Placeholder: "PXPGF42",
			Help:        "ID of a user the incident is assigned to: the last path segment of the user's PagerDuty URL. A condition holds when any assignee satisfies it.",
		},
		{
			Key:         "user",
			Label:       "User",
			Placeholder: "PXPGF42",
			Help:        "ID of the user who " + verb + " the incident: the last path segment of the user's PagerDuty URL. Absent when PagerDuty attributes the event to no user, e.g. an integration or the escalation policy.",
		},
	}
}
