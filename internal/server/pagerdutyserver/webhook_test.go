package pagerdutyserver

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gritzapp/gritz/internal/server/eventrouter"
	"github.com/gritzapp/gritz/internal/x/pagerduty"
	"github.com/gritzapp/gritz/internal/x/testx"
	"gotest.tools/v3/assert"
)

// triggered is an incident.triggered delivery, trimmed from PagerDuty's sample.
const triggered = `{"event": {
	"id": "01DEN3VNJ6TQMW7E0DQAKSV6GI",
	"event_type": "incident.triggered",
	"resource_type": "incident",
	"occurred_at": "2020-10-02T18:45:22.169Z",
	"agent": {"id": "PLH1HKV", "type": "user_reference", "summary": "Tenex Engineer", "html_url": "https://acme.pagerduty.com/users/PLH1HKV"},
	"data": {
		"id": "PGR0VU2",
		"type": "incident",
		"html_url": "https://acme.pagerduty.com/incidents/PGR0VU2",
		"number": 2,
		"status": "triggered",
		"incident_key": "d3640fbd41094207a1c11e58e46b1662",
		"title": "A little bump in the road",
		"service": {"id": "PF9KMXH", "type": "service_reference", "summary": "API Service"},
		"assignees": [
			{"id": "PTUXL6G", "type": "user_reference", "summary": "User 123"},
			{"id": "PAM4FGS", "type": "user_reference", "summary": "User 456"}
		],
		"escalation_policy": {"id": "PUS0KTE", "type": "escalation_policy_reference", "summary": "Default"},
		"teams": [{"id": "PFCVPS0", "type": "team_reference", "summary": "Engineering"}],
		"priority": {"id": "PSO75BM", "type": "priority_reference", "summary": "P1"},
		"urgency": "high"
	}
}}`

func TestToInputEvent(t *testing.T) {
	tests := []struct {
		name string
		body string
		want eventrouter.InputEvent
	}{
		{
			name: "triggered by a user",
			body: triggered,
			want: eventrouter.InputEvent{
				Source:      "pagerduty",
				Type:        EventTypeIncidentTriggered,
				Description: "Tenex Engineer triggered #2: A little bump in the road",
				Data:        "A little bump in the road",
				URL:         "https://acme.pagerduty.com/incidents/PGR0VU2",
				Attrs: eventrouter.Attrs{
					"service":           {"PF9KMXH"},
					"team":              {"PFCVPS0"},
					"escalation_policy": {"PUS0KTE"},
					"urgency":           {"high"},
					"priority":          {"P1"},
					"assignee":          {"PTUXL6G", "PAM4FGS"},
					"user":              {"PLH1HKV"},
				},
				Details: map[string]string{
					"number":       "2",
					"title":        "A little bump in the road",
					"status":       "triggered",
					"service":      "API Service",
					"urgency":      "high",
					"priority":     "P1",
					"assignees":    "User 123, User 456",
					"incident_key": "d3640fbd41094207a1c11e58e46b1662",
				},
				Meta: PagerDutyMeta{EventID: "01DEN3VNJ6TQMW7E0DQAKSV6GI", WebhookID: "webhook-1"},
			},
		},
		{
			// An integration acts as a service, so the event has no user; the
			// incident has no priority, teams, assignees or incident key, and no
			// details for them.
			name: "priority updated by an integration",
			body: `{"event": {
				"id": "01DEN3VNJ6TQMW7E0DQAKSV6GJ",
				"event_type": "incident.priority_updated",
				"resource_type": "incident",
				"agent": {"id": "PF9KMXH", "type": "service_reference", "summary": "API Service"},
				"data": {
					"id": "PGR0VU2",
					"type": "incident",
					"html_url": "https://acme.eu.pagerduty.com/incidents/PGR0VU2",
					"number": 2,
					"status": "acknowledged",
					"title": "A little bump in the road",
					"service": {"id": "PF9KMXH", "summary": "API Service"},
					"escalation_policy": {"id": "PUS0KTE", "summary": "Default"},
					"teams": [],
					"assignees": [],
					"priority": null,
					"urgency": "low"
				}
			}}`,
			want: eventrouter.InputEvent{
				Source:      "pagerduty",
				Type:        EventTypeIncidentPriorityUpdated,
				Description: "#2 priority changed: A little bump in the road",
				Data:        "A little bump in the road",
				URL:         "https://acme.eu.pagerduty.com/incidents/PGR0VU2",
				Attrs: eventrouter.Attrs{
					"service":           {"PF9KMXH"},
					"team":              nil,
					"escalation_policy": {"PUS0KTE"},
					"urgency":           {"low"},
					"assignee":          nil,
				},
				Details: map[string]string{
					"number":  "2",
					"title":   "A little bump in the road",
					"status":  "acknowledged",
					"service": "API Service",
					"urgency": "low",
				},
				Meta: PagerDutyMeta{EventID: "01DEN3VNJ6TQMW7E0DQAKSV6GJ", WebhookID: "webhook-1"},
			},
		},
		{
			name: "annotated",
			body: `{"event": {
				"id": "01DEN3VNKP2B6N4Q3S5D7Z8XYA",
				"event_type": "incident.annotated",
				"resource_type": "incident",
				"agent": {"id": "PLH1HKV", "type": "user_reference", "summary": "Tenex Engineer"},
				"data": {
					"incident": {"id": "PGR0VU2", "type": "incident_reference", "summary": "A little bump in the road", "html_url": "https://acme.pagerduty.com/incidents/PGR0VU2"},
					"id": "PWL7QXS",
					"content": "Rolled back the 18:30 deploy.",
					"type": "incident_note"
				}
			}}`,
			want: eventrouter.InputEvent{
				Source:      "pagerduty",
				Type:        EventTypeIncidentAnnotated,
				Description: "Tenex Engineer added a note to PGR0VU2: A little bump in the road",
				Data:        "Rolled back the 18:30 deploy.",
				URL:         "https://acme.pagerduty.com/incidents/PGR0VU2",
				Attrs:       eventrouter.Attrs{"user": {"PLH1HKV"}},
				Details:     map[string]string{"title": "A little bump in the road"},
				Meta:        PagerDutyMeta{EventID: "01DEN3VNKP2B6N4Q3S5D7Z8XYA", WebhookID: "webhook-1"},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok, err := toInputEvent([]byte(tt.body), "webhook-1")

			assert.NilError(t, err)
			assert.Assert(t, ok)
			assert.DeepEqual(t, got, tt.want)
		})
	}
}

func TestToInputEvent_EveryIncidentType(t *testing.T) {
	tests := []struct {
		eventType   string
		typ         string
		description string
	}{
		{"incident.triggered", EventTypeIncidentTriggered, "Tenex Engineer triggered #2: A little bump in the road"},
		{"incident.acknowledged", EventTypeIncidentAcknowledged, "Tenex Engineer acknowledged #2: A little bump in the road"},
		{"incident.unacknowledged", EventTypeIncidentUnacknowledged, "Tenex Engineer unacknowledged #2: A little bump in the road"},
		{"incident.escalated", EventTypeIncidentEscalated, "Tenex Engineer escalated #2: A little bump in the road"},
		{"incident.reassigned", EventTypeIncidentReassigned, "Tenex Engineer reassigned #2: A little bump in the road"},
		{"incident.priority_updated", EventTypeIncidentPriorityUpdated, "Tenex Engineer changed the priority of #2: A little bump in the road"},
		{"incident.resolved", EventTypeIncidentResolved, "Tenex Engineer resolved #2: A little bump in the road"},
		{"incident.reopened", EventTypeIncidentReopened, "Tenex Engineer reopened #2: A little bump in the road"},
	}
	for _, tt := range tests {
		t.Run(tt.eventType, func(t *testing.T) {
			body := strings.Replace(triggered, "incident.triggered", tt.eventType, 1)

			got, ok, err := toInputEvent([]byte(body), "")

			assert.NilError(t, err)
			assert.Assert(t, ok)
			assert.Equal(t, got.Type, tt.typ)
			assert.Equal(t, got.Description, tt.description)
		})
	}
}

func TestWebhookHandler(t *testing.T) {
	const secret = "s3cret"
	unhandled := `{"event": {"id": "01DEN3", "event_type": "service.updated", "resource_type": "service", "data": {"id": "PF9KMXH", "type": "service"}}}`
	tests := []struct {
		name     string
		query    string
		secrets  []string
		body     string
		sign     string // the secret the body is signed with
		routeErr error
		code     int
		resp     string
	}{
		{name: "missing org", query: "", secrets: []string{secret}, body: triggered, sign: secret, code: http.StatusBadRequest, resp: "missing org query parameter\n"},
		{name: "non-numeric org", query: "org=acme", secrets: []string{secret}, body: triggered, sign: secret, code: http.StatusBadRequest, resp: "invalid org query parameter\n"},
		{name: "no secrets", query: "org=7", secrets: []string{}, body: triggered, sign: secret, code: http.StatusForbidden, resp: "webhook not configured\n"},
		{name: "body too large", query: "org=7", secrets: []string{secret}, body: strings.Repeat(" ", maxBodySize) + triggered, sign: secret, code: http.StatusRequestEntityTooLarge, resp: "body too large\n"},
		{name: "no signature matches", query: "org=7", secrets: []string{secret}, body: triggered, sign: "other", code: http.StatusForbidden, resp: "invalid signature\n"},
		{name: "unparseable", query: "org=7", secrets: []string{secret}, body: `{"event": `, sign: secret, code: http.StatusBadRequest, resp: "invalid payload\n"},
		{name: "unhandled event type", query: "org=7", secrets: []string{secret}, body: unhandled, sign: secret, code: http.StatusOK, resp: "ignored"},
		{name: "route fails", query: "org=7", secrets: []string{secret}, body: triggered, sign: secret, routeErr: errors.New("db down"), code: http.StatusInternalServerError, resp: "internal error\n"},
		{name: "routed", query: "org=7", secrets: []string{"old", secret}, body: triggered, sign: secret, code: http.StatusOK, resp: "processed"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			router := &RouterMock{RouteFunc: func(ctx context.Context, input eventrouter.InputEvent) (int, error) {
				return 1, tt.routeErr
			}}
			h := &WebhookHandler{
				Router: router,
				Store: &StoreMock{ListPagerDutyWebhookSecretsFunc: func(ctx context.Context, tx *sql.Tx, orgID int64) ([]string, error) {
					return tt.secrets, nil
				}},
			}
			req := httptest.NewRequest(http.MethodPost, "/webhook/pagerduty?"+tt.query, strings.NewReader(tt.body))
			req.Header.Set(pagerduty.SignatureHeader, pagerduty.SignWebhook([]byte(tt.body), tt.sign))
			rec := httptest.NewRecorder()

			h.ServeHTTP(rec, req)

			assert.Equal(t, rec.Code, tt.code)
			assert.Equal(t, rec.Body.String(), tt.resp)
		})
	}
}

func TestWebhookHandler_Routes(t *testing.T) {
	// Arrange
	router := &RouterMock{RouteFunc: func(ctx context.Context, input eventrouter.InputEvent) (int, error) {
		return 1, nil
	}}
	store := &StoreMock{ListPagerDutyWebhookSecretsFunc: func(ctx context.Context, tx *sql.Tx, orgID int64) ([]string, error) {
		return []string{"s3cret"}, nil
	}}
	h := &WebhookHandler{Router: router, Store: store}
	body := strings.Replace(triggered, "incident.triggered", "incident.resolved", 1)
	req := httptest.NewRequest(http.MethodPost, "/webhook/pagerduty?org=7", strings.NewReader(body))
	req.Header.Set(pagerduty.SignatureHeader, pagerduty.SignWebhook([]byte(body), "s3cret"))
	req.Header.Set(pagerduty.WebhookIDHeader, "f2a6b4c0-webhook")
	rec := httptest.NewRecorder()

	// Act
	h.ServeHTTP(rec, req)

	// Assert
	assert.Equal(t, rec.Code, http.StatusOK)
	assert.DeepEqual(t, testx.ExtractField(store.ListPagerDutyWebhookSecretsCalls(), "OrgID"), []int64{7})
	assert.DeepEqual(t, testx.ExtractField(router.RouteCalls(), "Input"), []eventrouter.InputEvent{{
		Source:      "pagerduty",
		Type:        EventTypeIncidentResolved,
		Description: "Tenex Engineer resolved #2: A little bump in the road",
		Data:        "A little bump in the road",
		URL:         "https://acme.pagerduty.com/incidents/PGR0VU2",
		Orgs:        []int64{7},
		Attrs: eventrouter.Attrs{
			"service":           {"PF9KMXH"},
			"team":              {"PFCVPS0"},
			"escalation_policy": {"PUS0KTE"},
			"urgency":           {"high"},
			"priority":          {"P1"},
			"assignee":          {"PTUXL6G", "PAM4FGS"},
			"user":              {"PLH1HKV"},
		},
		Details: map[string]string{
			"number":       "2",
			"title":        "A little bump in the road",
			"status":       "triggered",
			"service":      "API Service",
			"urgency":      "high",
			"priority":     "P1",
			"assignees":    "User 123, User 456",
			"incident_key": "d3640fbd41094207a1c11e58e46b1662",
		},
		Meta: PagerDutyMeta{EventID: "01DEN3VNJ6TQMW7E0DQAKSV6GI", WebhookID: "f2a6b4c0-webhook"},
	}})
}
