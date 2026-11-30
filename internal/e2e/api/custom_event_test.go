package api_test

import (
	"net/http"
	"testing"

	"github.com/gritzapp/gritz/internal/e2e/harness"
	gritzv1 "github.com/gritzapp/gritz/internal/proto/gritz/v1"
	"github.com/gritzapp/gritz/internal/server/customserver"
	"google.golang.org/protobuf/testing/protocmp"
	"google.golang.org/protobuf/types/known/durationpb"
	"gotest.tools/v3/assert"
)

// TestPostCustomEvent posts a custom event with an API key and asserts it
// creates a task through a public trigger.
func TestPostCustomEvent(t *testing.T) {
	t.Parallel()
	// Arrange
	h := harness.New(t, nil)
	_, err := h.Org.Client.SetCustomEventTypes(t.Context(), &gritzv1.SetCustomEventTypesRequest{
		EventTypes: []*gritzv1.EventTypeDef{
			{
				Source:         "custom",
				Type:           "problem",
				Label:          "Dynatrace Problem",
				RequiresPublic: true,
				Attrs: []*gritzv1.AttrDef{
					{Key: "body"},
					{Key: "url"},
					{Key: "severity"},
				},
			},
		},
	})
	assert.NilError(t, err)
	agent := h.Org.CreateAgent(&gritzv1.CreateAgentRequest{Agent: &gritzv1.Agent{
		Name:      "investigator",
		Workspace: harness.DefaultWorkspace,
		Runner:    harness.DefaultRunner,
		Prompt:    "Investigate the problem.",
		Triggers: []*gritzv1.AgentTrigger{{
			Source:     "custom",
			Type:       "problem",
			Conditions: []*gritzv1.RuleCondition{{Attr: "severity", Op: "equals", Value: "critical"}},
			Public:     true,
		}},
	}})
	key := h.Org.CreateKey(&gritzv1.CreateKeyRequest{Name: "dynatrace"})
	webhook := h.Org.CustomWebhook(key)
	url := "https://abc123.live.dynatrace.com/#problems/problemdetails;pid=-123_456V2"

	// Act
	resp := webhook.Send(customserver.Envelope{
		Type:    "problem",
		URL:     url,
		Body:    "CPU saturation on host web-1",
		Attrs:   map[string][]string{"severity": {"critical"}},
		Details: map[string]string{"state": "OPEN"},
	})

	// Assert
	assert.DeepEqual(t,
		resp,
		&harness.WebhookResponse{StatusCode: http.StatusOK, Body: "{\"routed\":1}\n"},
	)
	assert.DeepEqual(t,
		h.Org.ListTasks(&gritzv1.ListTasksRequest{}),
		[]*gritzv1.Task{{
			Workspace:   harness.DefaultWorkspace,
			Runner:      harness.DefaultRunner,
			Status:      gritzv1.TaskStatus_PENDING,
			Command:     gritzv1.TaskCommand_START,
			Version:     1,
			Actions:     &gritzv1.TaskActions{Cancel: true},
			AutoArchive: durationpb.New(0),
			AgentId:     agent.Id,
		}},
		protocmp.Transform(),
		protocmp.IgnoreFields(&gritzv1.Task{}, "id", "created_at", "updated_at"),
	)
	assert.DeepEqual(t,
		h.Org.ListExternalEvents(&gritzv1.ListExternalEventsRequest{}),
		[]*gritzv1.Event{{
			Payload: &gritzv1.Event_External{External: &gritzv1.ExternalPayload{
				Description: "Dynatrace Problem",
				Url:         url,
				Data:        "CPU saturation on host web-1",
				Details:     map[string]string{"state": "OPEN"},
				Source:      "custom",
				Type:        "problem",
			}},
		}},
		protocmp.Transform(),
		protocmp.IgnoreFields(&gritzv1.Event{}, "id", "task_id", "created_at"),
	)
}

// TestPostCustomEventDescription asserts an envelope's description replaces
// the type's label on the stored event.
func TestPostCustomEventDescription(t *testing.T) {
	t.Parallel()
	// Arrange
	h := harness.New(t, nil)
	_, err := h.Org.Client.SetCustomEventTypes(t.Context(), &gritzv1.SetCustomEventTypesRequest{
		EventTypes: []*gritzv1.EventTypeDef{
			{
				Source:         "custom",
				Type:           "problem",
				Label:          "Dynatrace Problem",
				RequiresPublic: true,
				Attrs:          []*gritzv1.AttrDef{{Key: "body"}, {Key: "url"}},
			},
		},
	})
	assert.NilError(t, err)
	h.Org.CreateAgent(&gritzv1.CreateAgentRequest{Agent: &gritzv1.Agent{
		Name:      "investigator",
		Workspace: harness.DefaultWorkspace,
		Runner:    harness.DefaultRunner,
		Triggers:  []*gritzv1.AgentTrigger{{Source: "custom", Type: "problem", Public: true}},
	}})
	webhook := h.Org.CustomWebhook(h.Org.CreateKey(&gritzv1.CreateKeyRequest{Name: "dynatrace"}))
	url := "https://abc123.live.dynatrace.com/#problems/problemdetails;pid=1"

	// Act
	resp := webhook.Send(customserver.Envelope{
		Type:        "problem",
		Description: "CPU saturation on web-1",
		URL:         url,
	})

	// Assert
	assert.DeepEqual(t,
		resp,
		&harness.WebhookResponse{StatusCode: http.StatusOK, Body: "{\"routed\":1}\n"},
	)
	assert.DeepEqual(t,
		h.Org.ListExternalEvents(&gritzv1.ListExternalEventsRequest{}),
		[]*gritzv1.Event{{
			Payload: &gritzv1.Event_External{External: &gritzv1.ExternalPayload{
				Description: "CPU saturation on web-1",
				Url:         url,
				Source:      "custom",
				Type:        "problem",
			}},
		}},
		protocmp.Transform(),
		protocmp.IgnoreFields(&gritzv1.Event{}, "id", "task_id", "created_at"),
	)
}
