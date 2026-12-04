package pagerdutyserver

import (
	"testing"

	"github.com/gritzapp/gritz/internal/domain"
	"github.com/gritzapp/gritz/internal/server/eventrouter"
	"github.com/gritzapp/gritz/internal/x/cmpx"
	"gotest.tools/v3/assert"
)

func TestSchemaRegistration(t *testing.T) {
	reg := eventrouter.NewSchemaRegistry()
	RegisterSchemas(reg)

	def, ok := reg.EventTypeFor("pagerduty", EventTypeIncidentAcknowledged)
	assert.Assert(t, ok, "EventTypeFor(pagerduty, %q) = _, false; want hit", EventTypeIncidentAcknowledged)

	// One incident type asserted whole: every incident type carries these attrs,
	// with only the user attr's help speaking to its own event.
	assert.DeepEqual(t, def, domain.EventTypeDef{
		Source:    "pagerduty",
		Type:      EventTypeIncidentAcknowledged,
		Label:     "PagerDuty: Incident Acknowledged",
		LinkTypes: []string{LinkTypeIncident},
		Public:    true,
		Attrs: []domain.AttrDef{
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
				Help:        "ID of the user who acknowledged the incident: the last path segment of the user's PagerDuty URL. Absent when PagerDuty attributes the event to no user, e.g. an integration or the escalation policy.",
			},
		},
	})

	// incident_annotated carries a note, which names its incident but not the
	// incident's service, team or urgency.
	def, ok = reg.EventTypeFor("pagerduty", EventTypeIncidentAnnotated)
	assert.Assert(t, ok, "EventTypeFor(pagerduty, %q) = _, false; want hit", EventTypeIncidentAnnotated)
	assert.DeepEqual(t, def, domain.EventTypeDef{
		Source:    "pagerduty",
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

func TestSchemaTypes(t *testing.T) {
	reg := eventrouter.NewSchemaRegistry()
	RegisterSchemas(reg)

	// Every type is about an incident and has no actor to admit it by
	// membership, so selecting it requires public.
	var got []string
	for _, def := range reg.EventTypes() {
		got = append(got, def.Type+" "+def.Label)
		assert.DeepEqual(t, def.LinkTypes, []string{LinkTypeIncident})
		assert.Assert(t, def.Public, "%s: Public = false", def.Type)
	}
	assert.DeepEqual(t, got, []string{
		"incident_triggered PagerDuty: Incident Triggered",
		"incident_acknowledged PagerDuty: Incident Acknowledged",
		"incident_unacknowledged PagerDuty: Incident Unacknowledged",
		"incident_escalated PagerDuty: Incident Escalated",
		"incident_reassigned PagerDuty: Incident Reassigned",
		"incident_priority_updated PagerDuty: Incident Priority Changed",
		"incident_resolved PagerDuty: Incident Resolved",
		"incident_reopened PagerDuty: Incident Reopened",
		"incident_annotated PagerDuty: Incident Note",
	})
}

func TestLinkTypeCanonical(t *testing.T) {
	reg := eventrouter.NewSchemaRegistry()
	RegisterSchemas(reg)
	lt, found := reg.LinkType(LinkTypeIncident)
	assert.Assert(t, found)
	assert.DeepEqual(t,
		lt,
		domain.LinkTypeDef{Name: LinkTypeIncident, Source: "pagerduty", Label: "PagerDuty: Incident"},
		cmpx.OnlyFields("Name", "Source", "Label"),
	)

	// The URL forms themselves are covered by pagerduty.CanonicalIncident's
	// tests; this proves the link type canonicalizes with it.
	got, ok := lt.Canonical("https://acme.pagerduty.com/incidents/Q1ABC/timeline")

	assert.Assert(t, ok)
	assert.Equal(t, got, "https://acme.pagerduty.com/incidents/Q1ABC")
}
