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

// TestStart_A2AAddress asserts a task's first prompt has the task's context
// ID, and the URL of its agent's card when the agent is published over A2A.
func TestStart_A2AAddress(t *testing.T) {
	t.Parallel()
	// Arrange
	h := harness.New(t, &harness.Options{Runner: &harness.RunnerOptions{}})
	agent := h.Org.CreateAgent(&gritzv1.CreateAgentRequest{Agent: &gritzv1.Agent{
		Name: "published", Workspace: harness.DefaultWorkspace, Runner: harness.DefaultRunner, A2A: true,
	}})

	// Act - a task of the published agent, and one of an agent with A2A off.
	published := h.Org.CreateTask(&gritzv1.CreateTaskRequest{AgentId: agent.Id, Messages: []*gritzv1.MessageInput{{Text: "do the thing"}}})
	internal := h.Org.CreateTask(&gritzv1.CreateTaskRequest{Messages: []*gritzv1.MessageInput{{Text: "do the thing"}}})
	publishedRun := h.Agent.WaitRun(published.ID)
	internalRun := h.Agent.WaitRun(internal.ID)

	// Assert
	assert.Assert(t, cmp.Contains(publishedRun.Prompt, "- A2A context ID: "+h.Org.GetTask(&gritzv1.GetTaskRequest{Id: published.ID}).ContextId+"\n"))
	assert.Assert(t, cmp.Contains(publishedRun.Prompt, fmt.Sprintf("- A2A card: %s/a2a/%d/%d/.well-known/agent-card.json\n", h.Server.URL, h.Org.ID, agent.Id)))
	assert.Assert(t, cmp.Contains(internalRun.Prompt, "- A2A context ID: "+h.Org.GetTask(&gritzv1.GetTaskRequest{Id: internal.ID}).ContextId+"\n"))
	assert.Assert(t, !strings.Contains(internalRun.Prompt, "A2A card"), internalRun.Prompt)
	publishedRun.Complete()
	internalRun.Complete()
}
