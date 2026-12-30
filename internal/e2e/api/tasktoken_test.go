package api_test

import (
	"testing"

	"connectrpc.com/connect"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/go-cmp/cmp/cmpopts"
	"github.com/gritzapp/gritz/internal/auth/agentauth"
	"github.com/gritzapp/gritz/internal/auth/apiauth"
	"github.com/gritzapp/gritz/internal/auth/authscope"
	"github.com/gritzapp/gritz/internal/e2e/harness"
	gritzv1 "github.com/gritzapp/gritz/internal/proto/gritz/v1"
	"gotest.tools/v3/assert"
)

func TestCreateTaskToken(t *testing.T) {
	t.Parallel()
	// Arrange
	h := harness.New(t, nil)
	task := h.Org.CreateTask(&gritzv1.CreateTaskRequest{Draft: true})

	// Act
	resp, err := h.Org.Client.CreateTaskToken(t.Context(), &gritzv1.CreateTaskTokenRequest{
		TaskId:       task.ID,
		Capabilities: []string{agentauth.CapabilityGitHubToken},
	})

	// Assert
	assert.NilError(t, err)
	assert.Assert(t, resp.Token != "")
	// The minted token is an ordinary app JWT: it verifies on the normal path...
	_, err = h.Server.Client(resp.Token).GetTask(t.Context(), &gritzv1.GetTaskRequest{Id: task.ID})
	assert.NilError(t, err)
	// ...and carries the task's org and id plus the narrow scopes derived from the row
	// (not the admin wildcard the caller holds). The server verified the
	// signature above, so the claims are read without verifying it again.
	var claims apiauth.AppClaims
	_, _, err = jwt.NewParser().ParseUnverified(resp.Token, &claims)
	assert.NilError(t, err)
	assert.DeepEqual(t,
		claims,
		apiauth.AppClaims{
			OrgID:  h.Org.ID,
			TaskID: task.ID,
			Scopes: agentauth.Scopes(agentauth.ScopeOptions{
				TaskID:       task.ID,
				Capabilities: []string{agentauth.CapabilityGitHubToken},
			}),
		},
		cmpopts.IgnoreFields(apiauth.AppClaims{}, "RegisteredClaims"),
	)
}

// TestCreateTaskToken_InvalidCapability asserts an unknown capability is refused, and so are
// "a2a" and "a2a_call", which only the server grants.
func TestCreateTaskToken_InvalidCapability(t *testing.T) {
	t.Parallel()
	h := harness.New(t, nil)
	for _, capability := range []string{"bogus", agentauth.CapabilityA2A, agentauth.CapabilityA2ACall} {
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
			_, err := h.Org.Client.CreateTaskToken(t.Context(), &gritzv1.CreateTaskTokenRequest{
				TaskId:       task.ID,
				Capabilities: []string{capability},
			})

			// Assert
			assert.Equal(t, connect.CodeOf(err), connect.CodeInvalidArgument)
		})
	}
}

func TestCreateTaskToken_Denied(t *testing.T) {
	t.Parallel()
	// Arrange
	h := harness.New(t, nil)
	task := h.Org.CreateTask(&gritzv1.CreateTaskRequest{Draft: true})
	// A present-but-scopeless caller lacks the task_token.create capability.
	key := h.Org.CreateScopedKey(authscope.Scopes{})

	// Act
	_, err := key.Client.CreateTaskToken(t.Context(), &gritzv1.CreateTaskTokenRequest{TaskId: task.ID})

	// Assert
	assert.Equal(t, connect.CodeOf(err), connect.CodePermissionDenied)
}

func TestCreateTaskToken_CrossOrg(t *testing.T) {
	t.Parallel()
	// Arrange
	h := harness.New(t, nil)
	other := h.Server.CreateOrg()
	task := h.Org.CreateTask(&gritzv1.CreateTaskRequest{Draft: true})

	// Act - the other org's caller cannot mint a token for this org's task; the
	// org-scoped read hides it.
	_, err := other.Client.CreateTaskToken(t.Context(), &gritzv1.CreateTaskTokenRequest{TaskId: task.ID})

	// Assert
	assert.Equal(t, connect.CodeOf(err), connect.CodeNotFound)
}
