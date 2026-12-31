package scenario_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/gritzapp/gritz/internal/e2e/harness"
	gritzv1 "github.com/gritzapp/gritz/internal/proto/gritz/v1"
	"gotest.tools/v3/assert"
	"gotest.tools/v3/assert/cmp"
)

// TestStart_A2AAddress asserts a task's first prompt gives its agent the
// task's context ID and, as its agent is published over A2A, the URL of its
// agent's card, which an outside client starts from.
func TestStart_A2AAddress(t *testing.T) {
	t.Parallel()
	// Arrange
	h := harness.New(t, &harness.Options{Runner: &harness.RunnerOptions{}})
	agent := h.Org.CreateAgent(&gritzv1.CreateAgentRequest{Agent: &gritzv1.Agent{
		Name: "published", Workspace: harness.DefaultWorkspace, Runner: harness.DefaultRunner, A2A: true,
	}})

	// Act
	task := h.Org.CreateTask(&gritzv1.CreateTaskRequest{
		AgentId:  agent.Id,
		Messages: []*gritzv1.MessageInput{{Text: "do the thing"}},
	})
	run := h.Agent.WaitRun(task.ID)

	// Assert
	contextID := h.Org.GetTask(&gritzv1.GetTaskRequest{Id: task.ID}).ContextId
	assert.Assert(t, cmp.Contains(run.Prompt, "- A2A context ID: "+contextID+" "))
	assert.Assert(t, cmp.Contains(run.Prompt, fmt.Sprintf("- A2A card: %s/a2a/%d/%d/.well-known/agent-card.json ", h.Server.URL, h.Org.ID, agent.Id)))
	run.Complete()
}

// TestStart_A2AAddress_Unpublished asserts the first prompt of a task whose
// agent has A2A off has its context ID and no card.
func TestStart_A2AAddress_Unpublished(t *testing.T) {
	t.Parallel()
	// Arrange
	h := harness.New(t, &harness.Options{Runner: &harness.RunnerOptions{}})

	// Act
	task := h.Org.CreateTask(&gritzv1.CreateTaskRequest{
		Messages: []*gritzv1.MessageInput{{Text: "do the thing"}},
	})
	run := h.Agent.WaitRun(task.ID)

	// Assert
	contextID := h.Org.GetTask(&gritzv1.GetTaskRequest{Id: task.ID}).ContextId
	assert.Assert(t, cmp.Contains(run.Prompt, "- A2A context ID: "+contextID+" "))
	assert.Assert(t, !strings.Contains(run.Prompt, "A2A card"), run.Prompt)
	run.Complete()
}
