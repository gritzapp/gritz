package api_test

import (
	"testing"

	"connectrpc.com/connect"
	"github.com/gritzapp/gritz/internal/auth/agentauth"
	"github.com/gritzapp/gritz/internal/auth/authscope"
	"github.com/gritzapp/gritz/internal/e2e/harness"
	gritzv1 "github.com/gritzapp/gritz/internal/proto/gritz/v1"
	"gotest.tools/v3/assert"
)

func TestGetRunSpecInputs(t *testing.T) {
	t.Parallel()
	// Arrange
	h := harness.New(t, nil)
	h.Org.RegisterWorkspaces(&gritzv1.RegisterWorkspacesRequest{
		RunnerId: "runner-1",
		Workspaces: []*gritzv1.RegisteredWorkspace{{
			Name: "story",
			Variables: []*gritzv1.VariableDecl{
				{Name: "BRANCH", Default: "main"},
				{Name: "JIRA_ISSUE", Required: true},
			},
			Features: []*gritzv1.FeatureDecl{{Name: "github"}, {Name: "jira"}},
		}},
	})
	agent := h.Org.CreateAgent(&gritzv1.CreateAgentRequest{Agent: &gritzv1.Agent{
		Name:      "story",
		Workspace: "story",
		Runner:    "runner-1",
		Variables: map[string]string{"JIRA_ISSUE": "APP-142"},
		Features:  []string{"jira", "github"},
		A2A:       true,
	}})
	task := h.Org.CreateTask(&gritzv1.CreateTaskRequest{AgentId: agent.Id, Draft: true})

	// Act
	resp, err := h.Org.Client.GetRunSpecInputs(t.Context(), &gritzv1.GetRunSpecInputsRequest{
		TaskId:       task.ID,
		Capabilities: []string{agentauth.CapabilityGitHubToken},
	})

	// Assert - the task's stored variables and features, the requested
	// capabilities with "a2a" for its agent's A2A setting, and a token the
	// task can call the API with, A2A tasks included: an unknown one is not
	// found rather than denied.
	assert.NilError(t, err)
	assert.DeepEqual(t, resp.Variables, map[string]string{"JIRA_ISSUE": "APP-142", "BRANCH": "main"})
	assert.DeepEqual(t, resp.Features, []string{"jira", "github"})
	assert.DeepEqual(t, resp.Capabilities, []string{agentauth.CapabilityGitHubToken, agentauth.CapabilityA2A})
	client := h.Server.Client(resp.Token)
	_, err = client.GetTask(t.Context(), &gritzv1.GetTaskRequest{Id: task.ID})
	assert.NilError(t, err)
	_, err = client.UpdateA2ATask(t.Context(), &gritzv1.UpdateA2ATaskRequest{
		TaskId:    task.ID,
		A2ATaskId: "8d0b6f6e-0000-4000-8000-000000000000",
		State:     gritzv1.A2ATaskState_A2A_TASK_STATE_COMPLETED,
		Message:   "Done.",
	})
	assert.Equal(t, connect.CodeOf(err), connect.CodeNotFound, "err: %v", err)
}

// TestGetRunSpecInputs_InvalidCapability asserts an unknown capability is refused, and so is
// "a2a", which only the task's agent's A2A setting grants.
func TestGetRunSpecInputs_InvalidCapability(t *testing.T) {
	t.Parallel()
	h := harness.New(t, nil)
	for _, capability := range []string{"bogus", agentauth.CapabilityA2A} {
		t.Run(capability, func(t *testing.T) {
			t.Parallel()
			// Arrange
			agent := h.Org.CreateAgent(&gritzv1.CreateAgentRequest{Agent: &gritzv1.Agent{
				Name:      "fixer",
				Workspace: harness.DefaultWorkspace,
				Runner:    harness.DefaultRunner,
				A2A:       true,
			}})
			task := h.Org.CreateTask(&gritzv1.CreateTaskRequest{AgentId: agent.Id, Draft: true})

			// Act
			_, err := h.Org.Client.GetRunSpecInputs(t.Context(), &gritzv1.GetRunSpecInputsRequest{
				TaskId:       task.ID,
				Capabilities: []string{capability},
			})

			// Assert
			assert.Equal(t, connect.CodeOf(err), connect.CodeInvalidArgument)
		})
	}
}

func TestGetRunSpecInputs_Denied(t *testing.T) {
	t.Parallel()
	// Arrange
	h := harness.New(t, nil)
	task := h.Org.CreateTask(&gritzv1.CreateTaskRequest{Draft: true})
	// A caller that can read the task but not mint its token.
	key := h.Org.CreateScopedKey(authscope.Scopes{authscope.New(authscope.OpTaskRead)})

	// Act
	_, err := key.Client.GetRunSpecInputs(t.Context(), &gritzv1.GetRunSpecInputsRequest{TaskId: task.ID})

	// Assert
	assert.Equal(t, connect.CodeOf(err), connect.CodePermissionDenied)
}

func TestGetRunSpecInputs_CrossOrg(t *testing.T) {
	t.Parallel()
	// Arrange
	h := harness.New(t, nil)
	other := h.Server.CreateOrg()
	task := h.Org.CreateTask(&gritzv1.CreateTaskRequest{Draft: true})

	// Act
	_, err := other.Client.GetRunSpecInputs(t.Context(), &gritzv1.GetRunSpecInputsRequest{TaskId: task.ID})

	// Assert
	assert.Equal(t, connect.CodeOf(err), connect.CodeNotFound)
}
