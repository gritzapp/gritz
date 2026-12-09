package scenario_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/gritzapp/gritz/internal/e2e/harness"
	gritzv1 "github.com/gritzapp/gritz/internal/proto/gritz/v1"
	"github.com/gritzapp/gritz/internal/server/customserver"
	"github.com/gritzapp/gritz/internal/server/gritzevents"
	"gotest.tools/v3/assert"
	"gotest.tools/v3/assert/cmp"
)

// The agent's and the trigger's prompts reach the first brief of a task the
// router creates as messages from the trigger, whether a webhook or a schedule
// fired the trigger.
func TestRouter_PromptsAreMessages(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		trigger *gritzv1.AgentTrigger
		fire    func(t *testing.T, h *harness.Harness, agent *gritzv1.Agent) int64
	}{
		{
			name:    "custom event",
			trigger: &gritzv1.AgentTrigger{Source: "custom", Type: "problem", Public: true, Prompt: "Start with the logs."},
			fire: func(t *testing.T, h *harness.Harness, _ *gritzv1.Agent) int64 {
				webhook := h.Org.CustomWebhook(h.Org.CreateKey(&gritzv1.CreateKeyRequest{Name: "monitor"}))
				resp := webhook.Send(customserver.Envelope{Type: "problem", URL: "https://monitor.example.com/problems/1", Body: "CPU saturation"})
				assert.Equal(t, resp.StatusCode, http.StatusAccepted, resp.Body)
				tasks := h.Org.ListTasks(&gritzv1.ListTasksRequest{})
				assert.Assert(t, cmp.Len(tasks, 1))
				return tasks[0].Id
			},
		},
		{
			name:    "schedule",
			trigger: &gritzv1.AgentTrigger{Source: gritzevents.Source, Type: gritzevents.EventTypeScheduleFired, Prompt: "Start with the logs."},
			fire: func(_ *testing.T, h *harness.Harness, agent *gritzv1.Agent) int64 {
				h.Org.FireSchedule(agent.Id, agent.Schedules[0].Id)
				return h.Org.GetAgent(&gritzv1.GetAgentRequest{Id: agent.Id}).Schedules[0].LastTaskId
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			// Arrange
			h := harness.New(t, &harness.Options{Runner: &harness.RunnerOptions{}})
			_, err := h.Org.Client.SetCustomEventTypes(t.Context(), &gritzv1.SetCustomEventTypesRequest{
				EventTypes: []*gritzv1.EventTypeDef{{Source: "custom", Type: "problem", Label: "Problem", Public: true, Attrs: []*gritzv1.AttrDef{{Key: "body"}, {Key: "url"}}}},
			})
			assert.NilError(t, err)
			agent := h.Org.CreateAgent(&gritzv1.CreateAgentRequest{Agent: &gritzv1.Agent{
				Name:      "investigator",
				Workspace: harness.DefaultWorkspace,
				Runner:    harness.DefaultRunner,
				Prompt:    "Investigate the problem.",
				Triggers:  []*gritzv1.AgentTrigger{tt.trigger},
				Schedules: []*gritzv1.AgentSchedule{{Name: "nightly", CronExpr: "@daily", Enabled: true}},
			}})

			// Act
			id := tt.fire(t, h, agent)

			// Assert - each prompt is its own message from the trigger, the
			// agent's first; neither is an instruction.
			run := h.Agent.WaitRun(id)
			agentPrompt := strings.Index(run.Prompt, "Investigate the problem.")
			triggerPrompt := strings.Index(run.Prompt, "Start with the logs.")
			assert.Assert(t, agentPrompt >= 0 && triggerPrompt > agentPrompt, run.Prompt)
			assert.Equal(t, strings.Count(run.Prompt, "### Message from trigger"), 2, run.Prompt)
			assert.Assert(t, !strings.Contains(run.Prompt, "### Instruction"), run.Prompt)
			run.Complete()
		})
	}
}
