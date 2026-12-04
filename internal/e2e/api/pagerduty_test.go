package api_test

import (
	"fmt"
	"net/http"
	"testing"

	"connectrpc.com/connect"
	"github.com/gritzapp/gritz/internal/domain"
	"github.com/gritzapp/gritz/internal/e2e/harness"
	gritzv1 "github.com/gritzapp/gritz/internal/proto/gritz/v1"
	"github.com/gritzapp/gritz/internal/x/cmpx"
	"google.golang.org/protobuf/testing/protocmp"
	"gotest.tools/v3/assert"
	"gotest.tools/v3/assert/cmp"
)

// TestPagerDutyWebhook delivers a signed incident.triggered, which creates a
// task linked to the incident, and then the incident's incident.resolved,
// which wakes that task.
func TestPagerDutyWebhook(t *testing.T) {
	t.Parallel()
	// Arrange
	h := harness.New(t, nil)
	agent := h.Org.CreateAgent(&gritzv1.CreateAgentRequest{Agent: &gritzv1.Agent{
		Name:      "responder",
		Workspace: harness.DefaultWorkspace,
		Runner:    harness.DefaultRunner,
		Prompt:    "Investigate the incident.",
		Triggers: []*gritzv1.AgentTrigger{{
			Source: "pagerduty",
			Type:   "incident_triggered",
			Public: true,
			Link:   "pagerduty.incident",
		}},
		Links: []*gritzv1.AgentLink{{
			Type:   "pagerduty.incident",
			Events: []*gritzv1.AgentLinkEvent{{Type: "incident_resolved", Public: true, Wake: true}},
		}},
	}})
	webhook := h.Org.CreatePagerDutyWebhook(&gritzv1.AddPagerDutyWebhookRequest{Label: "payments", Secret: "s3cret"})
	// incident is the data of a delivery whose incident has the given status.
	incident := func(status string) string {
		return `{
			"id": "PGR0VU2",
			"type": "incident",
			"html_url": "https://acme.pagerduty.com/incidents/PGR0VU2",
			"number": 2,
			"title": "Checkout latency above SLO",
			"status": "` + status + `",
			"service": {"id": "PF9KMXH", "summary": "Payments"},
			"escalation_policy": {"id": "PUS0KTE", "summary": "Default"},
			"urgency": "high"
		}`
	}

	// Act - the incident triggers.
	resp := webhook.Send(`{"event": {"id": "01TRIGGERED", "event_type": "incident.triggered", "resource_type": "incident", "agent": null, "data": ` + incident("triggered") + `}}`)

	// Assert - it created one task of the agent.
	assert.DeepEqual(t, resp, &harness.WebhookResponse{StatusCode: http.StatusOK, Body: "processed"})
	tasks := h.Org.ListTasks(&gritzv1.ListTasksRequest{})
	assert.DeepEqual(t,
		tasks,
		[]*gritzv1.Task{{AgentId: agent.Id, Status: gritzv1.TaskStatus_PENDING, Command: gritzv1.TaskCommand_START, Version: 1}},
		protocmp.Transform(),
		cmpx.OnlyProtoFields(&gritzv1.Task{}, "agent_id", "status", "command", "version"),
	)
	taskID := tasks[0].Id
	// Run 1 ends, as the runner would report it.
	h.Org.SubmitRunnerEvents(&gritzv1.SubmitRunnerEventsRequest{
		Events: []*gritzv1.RunnerEvent{
			{TaskId: taskID, Event: "started", Version: 1},
			{TaskId: taskID, Event: "stopped", Version: 1},
		},
	})

	// Act - the incident is resolved.
	resp = webhook.Send(`{"event": {"id": "01RESOLVED", "event_type": "incident.resolved", "resource_type": "incident", "agent": {"id": "PLH1HKV", "type": "user_reference", "summary": "Jane Doe"}, "data": ` + incident("resolved") + `}}`)

	// Assert - the task got the event and woke for run 2.
	assert.DeepEqual(t, resp, &harness.WebhookResponse{StatusCode: http.StatusOK, Body: "processed"})
	assert.DeepEqual(t,
		h.Org.GetTask(&gritzv1.GetTaskRequest{Id: taskID}),
		&gritzv1.Task{Id: taskID, Status: gritzv1.TaskStatus_PENDING, Command: gritzv1.TaskCommand_START, Version: 2},
		protocmp.Transform(),
		cmpx.OnlyProtoFields(&gritzv1.Task{}, "id", "status", "command", "version"),
	)
	assert.DeepEqual(t,
		h.Org.ListEventsByTask(&gritzv1.ListEventsByTaskRequest{TaskId: taskID, Types: []string{domain.EventTypeExternal}}),
		[]*gritzv1.Event{
			{
				TaskId: taskID,
				Payload: &gritzv1.Event_External{External: &gritzv1.ExternalPayload{
					Description: "#2 triggered: Checkout latency above SLO",
					Url:         "https://acme.pagerduty.com/incidents/PGR0VU2",
					Data:        "Checkout latency above SLO",
					Details:     map[string]string{"number": "2", "title": "Checkout latency above SLO", "status": "triggered", "service": "Payments", "urgency": "high"},
					Source:      "pagerduty",
					Type:        "incident_triggered",
				}},
			},
			{
				TaskId: taskID,
				Wake:   true,
				Payload: &gritzv1.Event_External{External: &gritzv1.ExternalPayload{
					Description: "Jane Doe resolved #2: Checkout latency above SLO",
					Url:         "https://acme.pagerduty.com/incidents/PGR0VU2",
					Data:        "Checkout latency above SLO",
					Details:     map[string]string{"number": "2", "title": "Checkout latency above SLO", "status": "resolved", "service": "Payments", "urgency": "high"},
					Source:      "pagerduty",
					Type:        "incident_resolved",
				}},
			},
		},
		protocmp.Transform(),
		protocmp.IgnoreFields(&gritzv1.Event{}, "id", "created_at"),
	)
}

func TestAddPagerDutyWebhook(t *testing.T) {
	t.Parallel()
	// Arrange
	h := harness.New(t, nil)
	payments := h.Org.CreatePagerDutyWebhook(&gritzv1.AddPagerDutyWebhookRequest{Label: "payments", Secret: "payments-secret"})

	// Act
	resp, err := h.Org.Client.AddPagerDutyWebhook(t.Context(), &gritzv1.AddPagerDutyWebhookRequest{Label: "search", Secret: "search-secret"})

	// Assert - the settings list both webhooks, without their secrets.
	assert.NilError(t, err)
	assert.Equal(t, resp.Webhook.Label, "search")
	settings, err := h.Org.Client.GetOrgSettings(t.Context(), &gritzv1.GetOrgSettingsRequest{})
	assert.NilError(t, err)
	assert.DeepEqual(t,
		settings,
		&gritzv1.GetOrgSettingsResponse{
			PagerdutyWebhookUrl: payments.URL,
			PagerdutyWebhooks:   []*gritzv1.PagerDutyWebhook{payments.Resp.Webhook, resp.Webhook},
		},
		protocmp.Transform(),
		cmpx.OnlyProtoFields(&gritzv1.GetOrgSettingsResponse{}, "pagerduty_webhook_url", "pagerduty_webhooks"),
	)
}

func TestAddPagerDutyWebhook_InvalidArgument(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		req  *gritzv1.AddPagerDutyWebhookRequest
	}{
		{"no label", &gritzv1.AddPagerDutyWebhookRequest{Secret: "s3cret"}},
		{"no secret", &gritzv1.AddPagerDutyWebhookRequest{Label: "payments"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			// Arrange
			h := harness.New(t, nil)

			// Act
			_, err := h.Org.Client.AddPagerDutyWebhook(t.Context(), tt.req)

			// Assert
			assert.Equal(t, connect.CodeOf(err), connect.CodeInvalidArgument)
		})
	}
}

func TestAddPagerDutyWebhook_Max(t *testing.T) {
	t.Parallel()
	// Arrange
	h := harness.New(t, nil)
	for i := range 20 {
		h.Org.CreatePagerDutyWebhook(&gritzv1.AddPagerDutyWebhookRequest{Label: fmt.Sprint("service ", i), Secret: fmt.Sprint("secret-", i)})
	}

	// Act
	_, err := h.Org.Client.AddPagerDutyWebhook(t.Context(), &gritzv1.AddPagerDutyWebhookRequest{Label: "one too many", Secret: "s3cret"})

	// Assert
	assert.Equal(t, connect.CodeOf(err), connect.CodeResourceExhausted)
}

func TestDeletePagerDutyWebhook(t *testing.T) {
	t.Parallel()
	// Arrange
	h := harness.New(t, nil)
	webhook := h.Org.CreatePagerDutyWebhook(&gritzv1.AddPagerDutyWebhookRequest{Label: "payments", Secret: "s3cret"})

	// Act
	_, err := h.Org.Client.DeletePagerDutyWebhook(t.Context(), &gritzv1.DeletePagerDutyWebhookRequest{Id: webhook.Resp.Webhook.Id})

	// Assert - it is gone from the settings, and deliveries signed with it are
	// refused.
	assert.NilError(t, err)
	settings, err := h.Org.Client.GetOrgSettings(t.Context(), &gritzv1.GetOrgSettingsRequest{})
	assert.NilError(t, err)
	assert.Assert(t, cmp.Len(settings.PagerdutyWebhooks, 0))
	assert.DeepEqual(t,
		webhook.Send(`{"event": {}}`),
		&harness.WebhookResponse{StatusCode: http.StatusForbidden, Body: "webhook not configured\n"},
	)
}

func TestDeletePagerDutyWebhook_OtherOrg(t *testing.T) {
	t.Parallel()
	// Arrange
	h := harness.New(t, nil)
	webhook := h.Org.CreatePagerDutyWebhook(&gritzv1.AddPagerDutyWebhookRequest{Label: "payments", Secret: "s3cret"})
	other := h.Server.CreateOrg()

	// Act
	_, err := other.Client.DeletePagerDutyWebhook(t.Context(), &gritzv1.DeletePagerDutyWebhookRequest{Id: webhook.Resp.Webhook.Id})

	// Assert - the call succeeds, but the webhook stays with its org.
	assert.NilError(t, err)
	settings, err := h.Org.Client.GetOrgSettings(t.Context(), &gritzv1.GetOrgSettingsRequest{})
	assert.NilError(t, err)
	assert.DeepEqual(t,
		settings.PagerdutyWebhooks,
		[]*gritzv1.PagerDutyWebhook{webhook.Resp.Webhook},
		protocmp.Transform(),
	)
}
