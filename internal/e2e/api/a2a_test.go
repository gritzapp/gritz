package api_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"testing"

	"connectrpc.com/connect"
	"github.com/a2aproject/a2a-go/v2/a2a"
	"github.com/google/go-cmp/cmp/cmpopts"
	"github.com/google/uuid"
	"github.com/gritzapp/gritz/internal/auth/agentauth"
	"github.com/gritzapp/gritz/internal/auth/authscope"
	"github.com/gritzapp/gritz/internal/e2e/harness"
	"github.com/gritzapp/gritz/internal/gritzclient"
	"github.com/gritzapp/gritz/internal/model"
	gritzv1 "github.com/gritzapp/gritz/internal/proto/gritz/v1"
	"github.com/gritzapp/gritz/internal/version"
	"github.com/gritzapp/gritz/internal/x/cmpx"
	"github.com/gritzapp/gritz/internal/x/slicex"
	"google.golang.org/protobuf/testing/protocmp"
	"gotest.tools/v3/assert"
	"gotest.tools/v3/assert/cmp"
)

func TestA2ACard(t *testing.T) {
	t.Parallel()
	// Arrange
	h := harness.New(t, nil)
	agent := h.Org.CreateAgent(&gritzv1.CreateAgentRequest{Agent: &gritzv1.Agent{
		Name:      "fixer",
		Workspace: harness.DefaultWorkspace,
		Runner:    harness.DefaultRunner,
		Triggers:  []*gritzv1.AgentTrigger{{Source: "a2a", Type: "message", Public: true}},
	}})
	a := h.Org.A2AAgent(agent.Id, "")

	// Act - without a token.
	resp := a.Card()

	// Assert - the harness serves no OAuth routes, so only the key scheme.
	assert.Equal(t, resp.StatusCode, http.StatusOK)
	var card a2a.AgentCard
	assert.NilError(t, json.Unmarshal([]byte(resp.Body), &card))
	assert.DeepEqual(t, card, a2a.AgentCard{
		Name:        "fixer",
		Description: "A gritz agent. Each message is delivered to a coding agent running in a sandbox; poll GetTask for the outcome.",
		Version:     version.String(),
		SupportedInterfaces: []*a2a.AgentInterface{{
			URL:             a.URL,
			ProtocolBinding: "JSONRPC",
			ProtocolVersion: "1.0",
		}},
		DefaultInputModes:  []string{"text/plain"},
		DefaultOutputModes: []string{"text/plain"},
		Skills: []a2a.AgentSkill{{
			ID:          "task",
			Name:        "fixer",
			Description: "Hand a unit of work to a gritz agent.",
			Tags:        []string{"gritz"},
		}},
		SecuritySchemes: a2a.NamedSecuritySchemes{
			"apiKey": a2a.HTTPAuthSecurityScheme{Scheme: "Bearer", Description: "A gritz org API key."},
		},
		SecurityRequirements: a2a.SecurityRequirementsOptions{{"apiKey": {}}},
	})
}

// TestA2ANotFound asserts both routes are 404 for any agent that isn't
// published to the caller.
func TestA2ANotFound(t *testing.T) {
	t.Parallel()
	h := harness.New(t, nil)
	published := h.Org.CreateAgent(&gritzv1.CreateAgentRequest{Agent: &gritzv1.Agent{
		Name:      "fixer",
		Workspace: harness.DefaultWorkspace,
		Runner:    harness.DefaultRunner,
		Triggers:  []*gritzv1.AgentTrigger{{Source: "a2a", Type: "message", Public: true}},
	}})
	deleted := h.Org.CreateAgent(&gritzv1.CreateAgentRequest{Agent: &gritzv1.Agent{
		Name:      "gone",
		Workspace: harness.DefaultWorkspace,
		Runner:    harness.DefaultRunner,
		Triggers:  []*gritzv1.AgentTrigger{{Source: "a2a", Type: "message", Public: true}},
	}})
	_, err := h.Org.Client.DeleteAgent(t.Context(), &gritzv1.DeleteAgentRequest{Id: deleted.Id})
	assert.NilError(t, err)
	unpublished := h.Org.CreateAgent(&gritzv1.CreateAgentRequest{Agent: &gritzv1.Agent{
		Name:      "internal",
		Workspace: harness.DefaultWorkspace,
		Runner:    harness.DefaultRunner,
		Triggers:  []*gritzv1.AgentTrigger{{Source: "a2a", Type: "cancel", Public: true}},
	}})
	other := h.Server.CreateOrg()
	otherAgent := other.CreateAgent(&gritzv1.CreateAgentRequest{Agent: &gritzv1.Agent{
		Name:      "theirs",
		Workspace: harness.DefaultWorkspace,
		Runner:    harness.DefaultRunner,
		Triggers:  []*gritzv1.AgentTrigger{{Source: "a2a", Type: "message", Public: true}},
	}})
	token := h.Org.CreateKey(&gritzv1.CreateKeyRequest{Name: "client"}).Token
	tests := []struct {
		name string
		url  string
	}{
		{"unknown", fmt.Sprintf("%s/a2a/%d/%d", h.Server.URL, h.Org.ID, published.Id+1000)},
		{"malformed", fmt.Sprintf("%s/a2a/%d/fixer", h.Server.URL, h.Org.ID)},
		{"deleted", fmt.Sprintf("%s/a2a/%d/%d", h.Server.URL, h.Org.ID, deleted.Id)},
		{"no a2a:message trigger", fmt.Sprintf("%s/a2a/%d/%d", h.Server.URL, h.Org.ID, unpublished.Id)},
		{"another org's agent in the path org", fmt.Sprintf("%s/a2a/%d/%d", h.Server.URL, h.Org.ID, otherAgent.Id)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a := h.Org.A2AAgent(0, token)
			a.URL, a.CardURL = tt.url, tt.url+"/.well-known/agent-card.json"

			// Act
			card := a.Card()
			rpc := a.Post(http.Header{"A2A-Version": {"1.0"}}, `{"jsonrpc":"2.0","id":1,"method":"GetTask","params":{"id":"x"}}`)

			// Assert
			assert.Equal(t, card.StatusCode, http.StatusNotFound)
			assert.Equal(t, rpc.StatusCode, http.StatusNotFound)
		})
	}

	// Act - the other org's published agent, under its own org, with a key
	// of this org.
	rpc := other.A2AAgent(otherAgent.Id, token).Post(http.Header{"A2A-Version": {"1.0"}}, `{"jsonrpc":"2.0","id":1,"method":"GetTask","params":{"id":"x"}}`)

	// Assert - its card is public, but its endpoint is not this caller's.
	assert.Equal(t, other.A2AAgent(otherAgent.Id, "").Card().StatusCode, http.StatusOK)
	assert.Equal(t, rpc.StatusCode, http.StatusNotFound)
}

func TestA2AUnauthenticated(t *testing.T) {
	t.Parallel()
	// Arrange
	h := harness.New(t, nil)
	agent := h.Org.CreateAgent(&gritzv1.CreateAgentRequest{Agent: &gritzv1.Agent{
		Name:      "fixer",
		Workspace: harness.DefaultWorkspace,
		Runner:    harness.DefaultRunner,
		Triggers:  []*gritzv1.AgentTrigger{{Source: "a2a", Type: "message", Public: true}},
	}})

	// Act
	resp := h.Org.A2AAgent(agent.Id, "").Post(http.Header{"A2A-Version": {"1.0"}}, `{"jsonrpc":"2.0","id":1,"method":"GetTask","params":{"id":"x"}}`)

	// Assert
	assert.Equal(t, resp.StatusCode, http.StatusUnauthorized)
}

// TestA2ASendMessage follows a context: the agent's trigger creates a task
// for it, another agent's a2a:message trigger creates nothing, and a second
// message wakes the same task through its link.
func TestA2ASendMessage(t *testing.T) {
	t.Parallel()
	// Arrange - the agent's trigger links the task it creates to the
	// context, and yields to the task holding it, whose link kind delivers
	// and wakes on messages.
	h := harness.New(t, nil)
	agent := h.Org.CreateAgent(&gritzv1.CreateAgentRequest{Agent: &gritzv1.Agent{
		Name:      "fixer",
		Workspace: harness.DefaultWorkspace,
		Runner:    harness.DefaultRunner,
		Triggers: []*gritzv1.AgentTrigger{{
			Source: "a2a", Type: "message", Public: true, Link: "a2a", YieldTo: []string{"a2a"},
		}},
		Links: []*gritzv1.AgentLink{{
			Type:   "a2a.context",
			Kind:   "a2a",
			Claim:  "a2a",
			Events: []*gritzv1.AgentLinkEvent{{Type: "message", Public: true, Wake: true}},
		}},
	}})
	h.Org.CreateAgent(&gritzv1.CreateAgentRequest{Agent: &gritzv1.Agent{
		Name:      "bystander",
		Workspace: harness.DefaultWorkspace,
		Runner:    harness.DefaultRunner,
		Triggers:  []*gritzv1.AgentTrigger{{Source: "a2a", Type: "message", Public: true}},
	}})
	a := h.Org.A2AAgent(agent.Id, h.Org.CreateKey(&gritzv1.CreateKeyRequest{Name: "client"}).Token)

	// Act - two text parts.
	res, err := a.Client.SendMessage(t.Context(), &a2a.SendMessageRequest{Message: &a2a.Message{
		ID:        "m-1",
		ContextID: "c-1",
		Role:      a2a.MessageRoleUser,
		Parts:     a2a.ContentParts{a2a.NewTextPart("Fix the bug."), a2a.NewTextPart("It is in main.go.")},
	}})

	// Assert - a working a2atask, and one gritz task, of the path's agent,
	// holding the context's link and the message.
	assert.NilError(t, err)
	got, ok := res.(*a2a.Task)
	assert.Assert(t, ok, "result: %#v", res)
	assert.DeepEqual(t,
		got,
		&a2a.Task{ID: got.ID, ContextID: "c-1", Status: a2a.TaskStatus{State: a2a.TaskStateWorking}},
		cmpopts.IgnoreFields(a2a.TaskStatus{}, "Timestamp"),
	)
	assert.Assert(t, got.Status.Timestamp != nil)
	tasks := h.Org.ListTasks(&gritzv1.ListTasksRequest{})
	assert.Assert(t, cmp.Len(tasks, 1))
	assert.Equal(t, tasks[0].AgentId, agent.Id)
	assert.DeepEqual(t,
		h.Org.ListLinks(&gritzv1.ListLinksRequest{TaskId: tasks[0].Id}),
		[]*gritzv1.TaskLink{{TaskId: tasks[0].Id, Url: "urn:gritz:a2a:context:c-1", Kind: "a2a", Claim: "a2a"}},
		protocmp.Transform(),
		protocmp.IgnoreFields(&gritzv1.TaskLink{}, "id", "created_at", "relevance"),
	)
	assert.DeepEqual(t,
		h.Org.ListExternalEvents(&gritzv1.ListExternalEventsRequest{}),
		[]*gritzv1.Event{{
			TaskId: tasks[0].Id,
			Payload: &gritzv1.Event_External{External: &gritzv1.ExternalPayload{
				Description: "A2A message",
				Url:         "urn:gritz:a2a:context:c-1",
				Data:        "Fix the bug.\n\nIt is in main.go.",
				Details:     map[string]string{"a2a_task_id": string(got.ID), "context_id": "c-1"},
				Source:      "a2a",
				Type:        "message",
			}},
		}},
		protocmp.Transform(),
		protocmp.IgnoreFields(&gritzv1.Event{}, "id", "created_at"),
	)

	// Arrange - the task's run declares a wait on the a2atask, so the stop
	// check passes, and completes.
	token := h.Org.CreateTaskToken(&gritzv1.CreateTaskTokenRequest{TaskId: tasks[0].Id, Capabilities: []string{agentauth.CapabilityA2A}})
	h.Org.SubmitRunnerEvents(&gritzv1.SubmitRunnerEventsRequest{
		Events: []*gritzv1.RunnerEvent{{TaskId: tasks[0].Id, Event: "started", Version: 1}},
	})
	_, err = token.Client.UpdateA2ATask(t.Context(), &gritzv1.UpdateA2ATaskRequest{
		TaskId:    tasks[0].Id,
		A2ATaskId: string(got.ID),
		State:     gritzv1.A2ATaskState_A2A_TASK_STATE_WAITING,
		Message:   "Waiting for CI.",
	})
	assert.NilError(t, err)
	h.Org.SubmitRunnerEvents(&gritzv1.SubmitRunnerEventsRequest{
		Events: []*gritzv1.RunnerEvent{{TaskId: tasks[0].Id, Event: "stopped", Version: 1}},
	})
	assert.Equal(t, h.Org.GetTask(&gritzv1.GetTaskRequest{Id: tasks[0].Id}).Status, gritzv1.TaskStatus_COMPLETED)
	waiting := a.GetTask(&a2a.GetTaskRequest{ID: got.ID})

	// Act - a new a2atask in the same context.
	res, err = a.Client.SendMessage(t.Context(), &a2a.SendMessageRequest{Message: &a2a.Message{
		ID:        "m-2",
		ContextID: "c-1",
		Role:      a2a.MessageRoleUser,
		Parts:     a2a.ContentParts{a2a.NewTextPart("Also fix the tests.")},
	}})

	// Assert - delivered to the same task, which wakes for a second run.
	assert.NilError(t, err)
	next, ok := res.(*a2a.Task)
	assert.Assert(t, ok, "result: %#v", res)
	assert.Assert(t, next.ID != got.ID)
	assert.Equal(t, next.Status.State, a2a.TaskStateWorking)
	tasks = h.Org.ListTasks(&gritzv1.ListTasksRequest{})
	assert.Assert(t, cmp.Len(tasks, 1))
	assert.Equal(t, tasks[0].Status, gritzv1.TaskStatus_PENDING)
	assert.Equal(t, tasks[0].Version, int64(2))
	assert.Assert(t, cmp.Len(h.Org.ListExternalEvents(&gritzv1.ListExternalEventsRequest{}), 2))

	// Act - the first a2atask is unchanged.
	first, err := a.Client.GetTask(t.Context(), &a2a.GetTaskRequest{ID: got.ID})

	// Assert
	assert.NilError(t, err)
	assert.DeepEqual(t, first, waiting)
}

// TestA2ASendMessage_NewContext asserts a message with no contextId gets a
// generated one.
func TestA2ASendMessage_NewContext(t *testing.T) {
	t.Parallel()
	// Arrange - the trigger links the task it creates to the context.
	h := harness.New(t, nil)
	agent := h.Org.CreateAgent(&gritzv1.CreateAgentRequest{Agent: &gritzv1.Agent{
		Name:      "fixer",
		Workspace: harness.DefaultWorkspace,
		Runner:    harness.DefaultRunner,
		Triggers:  []*gritzv1.AgentTrigger{{Source: "a2a", Type: "message", Public: true, Link: "a2a"}},
		Links:     []*gritzv1.AgentLink{{Type: "a2a.context", Kind: "a2a"}},
	}})
	a := h.Org.A2AAgent(agent.Id, h.Org.CreateKey(&gritzv1.CreateKeyRequest{Name: "client"}).Token)

	// Act
	res, err := a.Client.SendMessage(t.Context(), &a2a.SendMessageRequest{Message: &a2a.Message{
		ID:    "m-1",
		Role:  a2a.MessageRoleUser,
		Parts: a2a.ContentParts{a2a.NewTextPart("Fix the bug.")},
	}})

	// Assert
	assert.NilError(t, err)
	got, ok := res.(*a2a.Task)
	assert.Assert(t, ok, "result: %#v", res)
	assert.Assert(t, got.ContextID != "")
	tasks := h.Org.ListTasks(&gritzv1.ListTasksRequest{})
	assert.Assert(t, cmp.Len(tasks, 1))
	links := h.Org.ListLinks(&gritzv1.ListLinksRequest{TaskId: tasks[0].Id})
	assert.Assert(t, cmp.Len(links, 1))
	assert.Equal(t, links[0].Url, "urn:gritz:a2a:context:"+got.ContextID)
}

// TestA2ASendMessage_NoTaskAccepts asserts a message no task accepts returns
// a failed a2atask.
func TestA2ASendMessage_NoTaskAccepts(t *testing.T) {
	t.Parallel()
	// Arrange - the trigger only takes messages that say please.
	h := harness.New(t, nil)
	agent := h.Org.CreateAgent(&gritzv1.CreateAgentRequest{Agent: &gritzv1.Agent{
		Name:      "fixer",
		Workspace: harness.DefaultWorkspace,
		Runner:    harness.DefaultRunner,
		Triggers: []*gritzv1.AgentTrigger{{
			Source:     "a2a",
			Type:       "message",
			Public:     true,
			Conditions: []*gritzv1.RuleCondition{{Attr: "body", Op: "contains", Value: "please"}},
		}},
	}})
	a := h.Org.A2AAgent(agent.Id, h.Org.CreateKey(&gritzv1.CreateKeyRequest{Name: "client"}).Token)

	// Act
	res, err := a.Client.SendMessage(t.Context(), &a2a.SendMessageRequest{Message: &a2a.Message{
		ID:        "m-1",
		ContextID: "c-1",
		Role:      a2a.MessageRoleUser,
		Parts:     a2a.ContentParts{a2a.NewTextPart("Fix the bug.")},
	}})

	// Assert
	assert.NilError(t, err)
	got, ok := res.(*a2a.Task)
	assert.Assert(t, ok, "result: %#v", res)
	assert.Assert(t, got.Status.Message != nil)
	assert.DeepEqual(t,
		got,
		&a2a.Task{ID: got.ID, ContextID: "c-1", Status: a2a.TaskStatus{
			State: a2a.TaskStateFailed,
			Message: &a2a.Message{
				ID:        got.Status.Message.ID,
				ContextID: "c-1",
				TaskID:    got.ID,
				Role:      a2a.MessageRoleAgent,
				Parts:     a2a.ContentParts{a2a.NewTextPart("no gritz task accepted the message")},
			},
		}},
		cmpopts.IgnoreFields(a2a.TaskStatus{}, "Timestamp"),
	)
	assert.Assert(t, cmp.Len(h.Org.ListTasks(&gritzv1.ListTasksRequest{}), 0))

	// Act - it reads the same.
	read, err := a.Client.GetTask(t.Context(), &a2a.GetTaskRequest{ID: got.ID})

	// Assert
	assert.NilError(t, err)
	assert.DeepEqual(t, read, got, cmpopts.IgnoreFields(a2a.TaskStatus{}, "Timestamp"))
}

// TestA2ASendMessage_TaskID sends a follow-up message to an a2atask: it is
// delivered to the context's task and keeps the a2atask working.
func TestA2ASendMessage_TaskID(t *testing.T) {
	t.Parallel()
	// Arrange - the context's task receives its messages through its link.
	h := harness.New(t, nil)
	agent := h.Org.CreateAgent(&gritzv1.CreateAgentRequest{Agent: &gritzv1.Agent{
		Name:      "fixer",
		Workspace: harness.DefaultWorkspace,
		Runner:    harness.DefaultRunner,
		Triggers: []*gritzv1.AgentTrigger{{
			Source: "a2a", Type: "message", Public: true, Link: "a2a", YieldTo: []string{"a2a"},
		}},
		Links: []*gritzv1.AgentLink{{
			Type:   "a2a.context",
			Kind:   "a2a",
			Claim:  "a2a",
			Events: []*gritzv1.AgentLinkEvent{{Type: "message", Public: true, Wake: true}},
		}},
	}})
	a := h.Org.A2AAgent(agent.Id, h.Org.CreateKey(&gritzv1.CreateKeyRequest{Name: "client"}).Token)
	created := a.SendMessage(&a2a.SendMessageRequest{Message: &a2a.Message{
		ID:        "m-1",
		ContextID: "c-1",
		Role:      a2a.MessageRoleUser,
		Parts:     a2a.ContentParts{a2a.NewTextPart("Fix the bug.")},
	}})

	// Act - with the taskId alone, the context is the a2atask's.
	res, err := a.Client.SendMessage(t.Context(), &a2a.SendMessageRequest{Message: &a2a.Message{
		ID:     "m-2",
		TaskID: created.ID,
		Role:   a2a.MessageRoleUser,
		Parts:  a2a.ContentParts{a2a.NewTextPart("It is in main.go.")},
	}})

	// Assert
	assert.NilError(t, err)
	assert.DeepEqual(t, res, created, cmpopts.IgnoreFields(a2a.TaskStatus{}, "Timestamp"))
	tasks := h.Org.ListTasks(&gritzv1.ListTasksRequest{})
	assert.Assert(t, cmp.Len(tasks, 1))
	events := h.Org.ListExternalEvents(&gritzv1.ListExternalEventsRequest{})
	assert.Assert(t, cmp.Len(events, 2))
	for _, ev := range events {
		assert.Equal(t, ev.TaskId, tasks[0].Id)
		assert.Equal(t, ev.GetExternal().Details["a2a_task_id"], string(created.ID))
	}

	// Act - another context.
	_, err = a.Client.SendMessage(t.Context(), &a2a.SendMessageRequest{Message: &a2a.Message{
		ID:        "m-3",
		ContextID: "c-2",
		TaskID:    created.ID,
		Role:      a2a.MessageRoleUser,
		Parts:     a2a.ContentParts{a2a.NewTextPart("Wrong context.")},
	}})

	// Assert
	assert.ErrorIs(t, err, a2a.ErrInvalidParams)
	assert.ErrorContains(t, err, "message.contextId is not the task's context")

	// Act - an unknown a2atask.
	_, err = a.Client.SendMessage(t.Context(), &a2a.SendMessageRequest{Message: &a2a.Message{
		ID:     "m-4",
		TaskID: "8d0b6f6e-0000-4000-8000-000000000000",
		Role:   a2a.MessageRoleUser,
		Parts:  a2a.ContentParts{a2a.NewTextPart("Hello?")},
	}})

	// Assert
	assert.ErrorIs(t, err, a2a.ErrTaskNotFound)

	// Act - the nil UUID, which names no a2atask either.
	_, err = a.Client.SendMessage(t.Context(), &a2a.SendMessageRequest{Message: &a2a.Message{
		ID:     "m-5",
		TaskID: "00000000-0000-0000-0000-000000000000",
		Role:   a2a.MessageRoleUser,
		Parts:  a2a.ContentParts{a2a.NewTextPart("Hello?")},
	}})

	// Assert - no new a2atask, and nothing routed.
	assert.ErrorIs(t, err, a2a.ErrTaskNotFound)
	assert.Assert(t, cmp.Len(h.Org.ListExternalEvents(&gritzv1.ListExternalEventsRequest{}), 2))
}

// TestA2ASendMessage_TaskIDNoTaskAccepts asserts a follow-up message no task
// accepts fails the request and writes nothing.
func TestA2ASendMessage_TaskIDNoTaskAccepts(t *testing.T) {
	t.Parallel()
	// Arrange - the context's task, which is responsible for the a2atask,
	// has disabled its link, and the trigger doesn't take the follow-up.
	h := harness.New(t, nil)
	agent := h.Org.CreateAgent(&gritzv1.CreateAgentRequest{Agent: &gritzv1.Agent{
		Name:      "fixer",
		Workspace: harness.DefaultWorkspace,
		Runner:    harness.DefaultRunner,
		Triggers: []*gritzv1.AgentTrigger{{
			Source:     "a2a",
			Type:       "message",
			Public:     true,
			Link:       "a2a",
			YieldTo:    []string{"a2a"},
			Conditions: []*gritzv1.RuleCondition{{Attr: "body", Op: "contains", Value: "please"}},
		}},
		Links: []*gritzv1.AgentLink{{
			Type:   "a2a.context",
			Kind:   "a2a",
			Claim:  "a2a",
			Events: []*gritzv1.AgentLinkEvent{{Type: "message", Public: true, Wake: true}},
		}},
	}})
	a := h.Org.A2AAgent(agent.Id, h.Org.CreateKey(&gritzv1.CreateKeyRequest{Name: "client"}).Token)
	created := a.SendMessage(&a2a.SendMessageRequest{Message: &a2a.Message{
		ID:        "m-1",
		ContextID: "c-1",
		Role:      a2a.MessageRoleUser,
		Parts:     a2a.ContentParts{a2a.NewTextPart("Fix the bug, please.")},
	}})
	tasks := h.Org.ListTasks(&gritzv1.ListTasksRequest{})
	assert.Assert(t, cmp.Len(tasks, 1))
	links := h.Org.ListLinks(&gritzv1.ListLinksRequest{TaskId: tasks[0].Id})
	assert.Assert(t, cmp.Len(links, 1))
	_, err := h.Org.Client.DisableLink(t.Context(), &gritzv1.DisableLinkRequest{TaskId: tasks[0].Id, LinkId: links[0].Id})
	assert.NilError(t, err)

	// Act
	_, err = a.Client.SendMessage(t.Context(), &a2a.SendMessageRequest{Message: &a2a.Message{
		ID:     "m-2",
		TaskID: created.ID,
		Role:   a2a.MessageRoleUser,
		Parts:  a2a.ContentParts{a2a.NewTextPart("Any news?")},
	}})

	// Assert
	assert.ErrorIs(t, err, a2a.ErrInternalError)
	assert.ErrorContains(t, err, "no gritz task accepted the message")
	assert.Assert(t, cmp.Len(h.Org.ListExternalEvents(&gritzv1.ListExternalEventsRequest{}), 1))
	read := a.GetTask(&a2a.GetTaskRequest{ID: created.ID})
	assert.DeepEqual(t, read, created)
}

// TestA2ACancelTask cancels an a2atask: the cancel reaches the context's task
// without waking it, and a second cancel is refused.
func TestA2ACancelTask(t *testing.T) {
	t.Parallel()
	// Arrange - the context's task receives its cancels through its link.
	h := harness.New(t, nil)
	agent := h.Org.CreateAgent(&gritzv1.CreateAgentRequest{Agent: &gritzv1.Agent{
		Name:      "fixer",
		Workspace: harness.DefaultWorkspace,
		Runner:    harness.DefaultRunner,
		Triggers:  []*gritzv1.AgentTrigger{{Source: "a2a", Type: "message", Public: true, Link: "a2a"}},
		Links: []*gritzv1.AgentLink{{
			Type:   "a2a.context",
			Kind:   "a2a",
			Events: []*gritzv1.AgentLinkEvent{{Type: "cancel", Public: true}},
		}},
	}})
	a := h.Org.A2AAgent(agent.Id, h.Org.CreateKey(&gritzv1.CreateKeyRequest{Name: "client"}).Token)
	created := a.SendMessage(&a2a.SendMessageRequest{Message: &a2a.Message{
		ID:        "m-1",
		ContextID: "c-1",
		Role:      a2a.MessageRoleUser,
		Parts:     a2a.ContentParts{a2a.NewTextPart("Fix the bug.")},
	}})
	tasks := h.Org.ListTasks(&gritzv1.ListTasksRequest{})
	assert.Assert(t, cmp.Len(tasks, 1))

	// Act
	got, err := a.Client.CancelTask(t.Context(), &a2a.CancelTaskRequest{ID: created.ID})

	// Assert
	assert.NilError(t, err)
	assert.DeepEqual(t,
		got,
		&a2a.Task{ID: created.ID, ContextID: "c-1", Status: a2a.TaskStatus{State: a2a.TaskStateCanceled}},
		cmpopts.IgnoreFields(a2a.TaskStatus{}, "Timestamp"),
	)
	events := h.Org.ListExternalEvents(&gritzv1.ListExternalEventsRequest{})
	assert.Assert(t, cmp.Len(events, 2))
	assert.DeepEqual(t,
		events[0],
		&gritzv1.Event{
			TaskId: tasks[0].Id,
			Payload: &gritzv1.Event_External{External: &gritzv1.ExternalPayload{
				Description: "A2A cancel",
				Url:         "urn:gritz:a2a:context:c-1",
				Data:        "This A2A task was canceled. Stop working on it: it can no longer be updated.",
				Details:     map[string]string{"a2a_task_id": string(created.ID), "context_id": "c-1"},
				Source:      "a2a",
				Type:        "cancel",
			}},
		},
		protocmp.Transform(),
		protocmp.IgnoreFields(&gritzv1.Event{}, "id", "created_at"),
	)

	// Act - again.
	_, err = a.Client.CancelTask(t.Context(), &a2a.CancelTaskRequest{ID: created.ID})

	// Assert
	assert.ErrorIs(t, err, a2a.ErrTaskNotCancelable)

	// Act - a message to the canceled a2atask.
	_, err = a.Client.SendMessage(t.Context(), &a2a.SendMessageRequest{Message: &a2a.Message{
		ID:     "m-2",
		TaskID: created.ID,
		Role:   a2a.MessageRoleUser,
		Parts:  a2a.ContentParts{a2a.NewTextPart("Never mind.")},
	}})

	// Assert
	assert.ErrorIs(t, err, a2a.ErrUnsupportedOperation)
	assert.ErrorContains(t, err, "task is in a terminal state and cannot accept messages")
	assert.Assert(t, cmp.Len(h.Org.ListExternalEvents(&gritzv1.ListExternalEventsRequest{}), 2))
}

// TestA2AGetTask_OtherAgent asserts an a2atask is found only under its own
// agent's path.
func TestA2AGetTask_OtherAgent(t *testing.T) {
	t.Parallel()
	// Arrange
	h := harness.New(t, nil)
	token := h.Org.CreateKey(&gritzv1.CreateKeyRequest{Name: "client"}).Token
	fixer := h.Org.A2AAgent(h.Org.CreateAgent(&gritzv1.CreateAgentRequest{Agent: &gritzv1.Agent{
		Name:      "fixer",
		Workspace: harness.DefaultWorkspace,
		Runner:    harness.DefaultRunner,
		Triggers:  []*gritzv1.AgentTrigger{{Source: "a2a", Type: "message", Public: true}},
	}}).Id, token)
	reviewer := h.Org.A2AAgent(h.Org.CreateAgent(&gritzv1.CreateAgentRequest{Agent: &gritzv1.Agent{
		Name:      "reviewer",
		Workspace: harness.DefaultWorkspace,
		Runner:    harness.DefaultRunner,
		Triggers:  []*gritzv1.AgentTrigger{{Source: "a2a", Type: "message", Public: true}},
	}}).Id, token)
	created := fixer.SendMessage(&a2a.SendMessageRequest{Message: &a2a.Message{
		ID:        "m-1",
		ContextID: "c-1",
		Role:      a2a.MessageRoleUser,
		Parts:     a2a.ContentParts{a2a.NewTextPart("Fix the bug.")},
	}})

	// Act
	_, err := reviewer.Client.GetTask(t.Context(), &a2a.GetTaskRequest{ID: created.ID})

	// Assert
	assert.ErrorIs(t, err, a2a.ErrTaskNotFound)
}

// TestA2AScopes asserts SendMessage and CancelTask need event.create, and
// GetTask event.read, and that a missing scope is an HTTP 403.
func TestA2AScopes(t *testing.T) {
	t.Parallel()
	// Arrange
	h := harness.New(t, nil)
	agent := h.Org.CreateAgent(&gritzv1.CreateAgentRequest{Agent: &gritzv1.Agent{
		Name:      "fixer",
		Workspace: harness.DefaultWorkspace,
		Runner:    harness.DefaultRunner,
		Triggers:  []*gritzv1.AgentTrigger{{Source: "a2a", Type: "message", Public: true}},
	}})
	writer := h.Org.A2AAgent(agent.Id, h.Org.CreateKey(&gritzv1.CreateKeyRequest{Name: "client"}).Token)
	created := writer.SendMessage(&a2a.SendMessageRequest{Message: &a2a.Message{
		ID:        "m-1",
		ContextID: "c-1",
		Role:      a2a.MessageRoleUser,
		Parts:     a2a.ContentParts{a2a.NewTextPart("Fix the bug.")},
	}})
	reader := h.Org.A2AAgent(agent.Id, h.Org.CreateScopedKey(authscope.Scopes{authscope.New(authscope.OpEventRead)}).Token)
	header := http.Header{"A2A-Version": {"1.0"}}

	// Act
	got, err := reader.Client.GetTask(t.Context(), &a2a.GetTaskRequest{ID: created.ID})
	send := reader.Post(header, `{"jsonrpc":"2.0","id":1,"method":"SendMessage","params":{"message":{"messageId":"m","role":"ROLE_USER","parts":[{"text":"hi"}]}}}`)
	cancel := reader.Post(header, fmt.Sprintf(`{"jsonrpc":"2.0","id":1,"method":"CancelTask","params":{"id":%q}}`, created.ID))
	_, clientErr := reader.Client.CancelTask(t.Context(), &a2a.CancelTaskRequest{ID: created.ID})

	// Assert - the A2A client reads a 403 as an authorization error.
	assert.NilError(t, err)
	assert.Equal(t, got.ID, created.ID)
	assert.Equal(t, send.StatusCode, http.StatusForbidden)
	assert.Equal(t, cancel.StatusCode, http.StatusForbidden)
	assert.ErrorIs(t, clientErr, a2a.ErrUnauthorized)
}

// TestA2AErrors asserts the JSON-RPC and A2A errors of requests the endpoint
// refuses before routing anything. Each carries a google.rpc.ErrorInfo with
// the error's reason.
func TestA2AErrors(t *testing.T) {
	t.Parallel()
	h := harness.New(t, nil)
	agent := h.Org.CreateAgent(&gritzv1.CreateAgentRequest{Agent: &gritzv1.Agent{
		Name:      "fixer",
		Workspace: harness.DefaultWorkspace,
		Runner:    harness.DefaultRunner,
		Triggers:  []*gritzv1.AgentTrigger{{Source: "a2a", Type: "message", Public: true}},
	}})
	a := h.Org.A2AAgent(agent.Id, h.Org.CreateKey(&gritzv1.CreateKeyRequest{Name: "client"}).Token)
	v1 := http.Header{"A2A-Version": {"1.0"}}
	tests := []struct {
		name   string
		header http.Header
		body   string
		id     string
		code   int
		reason string
	}{
		{
			name: "no version is 0.3",
			body: `{"jsonrpc":"2.0","id":"a","method":"GetTask","params":{"id":"x"}}`,
			id:   `"a"`, code: -32009, reason: "VERSION_NOT_SUPPORTED",
		},
		{
			name: "version 0.3", header: http.Header{"A2A-Version": {"0.3"}},
			body: `{"jsonrpc":"2.0","id":"a","method":"GetTask","params":{"id":"x"}}`,
			id:   `"a"`, code: -32009, reason: "VERSION_NOT_SUPPORTED",
		},
		{
			name: "parse error", header: v1,
			body: `{"jsonrpc":`,
			id:   `null`, code: -32700, reason: "PARSE_ERROR",
		},
		{
			name: "not JSON-RPC 2.0", header: v1,
			body: `{"jsonrpc":"1.0","id":2,"method":"GetTask"}`,
			id:   `2`, code: -32600, reason: "INVALID_REQUEST",
		},
		{
			name: "unknown method", header: v1,
			body: `{"jsonrpc":"2.0","id":3,"method":"message/send","params":{}}`,
			id:   `3`, code: -32601, reason: "METHOD_NOT_FOUND",
		},
		{
			name: "streaming", header: http.Header{"A2A-Version": {"1.0"}, "Accept": {"application/json"}},
			body: `{"jsonrpc":"2.0","id":4,"method":"SendStreamingMessage","params":{}}`,
			id:   `4`, code: -32004, reason: "UNSUPPORTED_OPERATION",
		},
		{
			name: "list tasks", header: v1,
			body: `{"jsonrpc":"2.0","id":4,"method":"ListTasks","params":{}}`,
			id:   `4`, code: -32004, reason: "UNSUPPORTED_OPERATION",
		},
		{
			name: "push notification config", header: v1,
			body: `{"jsonrpc":"2.0","id":5,"method":"CreateTaskPushNotificationConfig","params":{}}`,
			id:   `5`, code: -32003, reason: "PUSH_NOTIFICATION_NOT_SUPPORTED",
		},
		{
			name: "extended card", header: v1,
			body: `{"jsonrpc":"2.0","id":6,"method":"GetExtendedAgentCard","params":{}}`,
			id:   `6`, code: -32007, reason: "EXTENDED_AGENT_CARD_NOT_CONFIGURED",
		},
		{
			name: "file part", header: v1,
			body: `{"jsonrpc":"2.0","id":7,"method":"SendMessage","params":{"message":{"messageId":"m","role":"ROLE_USER","parts":[{"text":"see"},{"url":"https://example.com/a.png"}]}}}`,
			id:   `7`, code: -32005, reason: "CONTENT_TYPE_NOT_SUPPORTED",
		},
		{
			name: "data part", header: v1,
			body: `{"jsonrpc":"2.0","id":7,"method":"SendMessage","params":{"message":{"messageId":"m","role":"ROLE_USER","parts":[{"data":{"invocationType":"x"}}]}}}`,
			id:   `7`, code: -32005, reason: "CONTENT_TYPE_NOT_SUPPORTED",
		},
		{
			name: "malformed context ID", header: v1,
			body: `{"jsonrpc":"2.0","id":8,"method":"SendMessage","params":{"message":{"messageId":"m","contextId":"a/b","role":"ROLE_USER","parts":[{"text":"hi"}]}}}`,
			id:   `8`, code: -32602, reason: "INVALID_PARAMS",
		},
		{
			name: "no parts", header: v1,
			body: `{"jsonrpc":"2.0","id":8,"method":"SendMessage","params":{"message":{"messageId":"m","role":"ROLE_USER","parts":[]}}}`,
			id:   `8`, code: -32602, reason: "INVALID_PARAMS",
		},
		{
			name: "null part", header: v1,
			body: `{"jsonrpc":"2.0","id":8,"method":"SendMessage","params":{"message":{"messageId":"m","role":"ROLE_USER","parts":[{"text":"hi"},null]}}}`,
			id:   `8`, code: -32602, reason: "INVALID_PARAMS",
		},
		{
			name: "agent role", header: v1,
			body: `{"jsonrpc":"2.0","id":8,"method":"SendMessage","params":{"message":{"messageId":"m","role":"ROLE_AGENT","parts":[{"text":"hi"}]}}}`,
			id:   `8`, code: -32602, reason: "INVALID_PARAMS",
		},
		{
			// The SDK decodes the absent params as JSON, and reads the failure
			// as a parse error.
			name: "no params", header: v1,
			body: `{"jsonrpc":"2.0","id":8,"method":"GetTask"}`,
			id:   `8`, code: -32700, reason: "PARSE_ERROR",
		},
		{
			name: "params of the wrong type", header: v1,
			body: `{"jsonrpc":"2.0","id":8,"method":"GetTask","params":{"id":1}}`,
			id:   `8`, code: -32602, reason: "INVALID_PARAMS",
		},
		{
			name: "task ID not a UUID", header: v1,
			body: `{"jsonrpc":"2.0","id":9,"method":"GetTask","params":{"id":"x"}}`,
			id:   `9`, code: -32001, reason: "TASK_NOT_FOUND",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			resp := a.Post(tt.header, tt.body)

			// Assert
			assert.Equal(t, resp.StatusCode, http.StatusOK)
			var got struct {
				ID     json.RawMessage `json:"id"`
				Result json.RawMessage `json:"result"`
				Error  *struct {
					Code int `json:"code"`
					Data []struct {
						Type   string `json:"@type"`
						Reason string `json:"reason"`
						Domain string `json:"domain"`
					} `json:"data"`
				} `json:"error"`
			}
			assert.NilError(t, json.Unmarshal([]byte(resp.Body), &got), resp.Body)
			assert.Equal(t, string(got.ID), tt.id)
			assert.Assert(t, got.Error != nil, "result: %s", got.Result)
			assert.Equal(t, got.Error.Code, tt.code)
			assert.Assert(t, cmp.Len(got.Error.Data, 1))
			assert.Equal(t, got.Error.Data[0].Type, "type.googleapis.com/google.rpc.ErrorInfo")
			assert.Equal(t, got.Error.Data[0].Reason, tt.reason)
			assert.Equal(t, got.Error.Data[0].Domain, "a2a-protocol.org")
		})
	}
	assert.Assert(t, cmp.Len(h.Org.ListTasks(&gritzv1.ListTasksRequest{}), 0))
}

// TestA2AUpdateTask has the context's task complete its a2atask, as its
// agent's update_a2a_task does with the task's token: the client reads it
// completed, with the agent's message, and it can't change again.
func TestA2AUpdateTask(t *testing.T) {
	t.Parallel()
	// Arrange
	h := harness.New(t, nil)
	agent := h.Org.CreateAgent(&gritzv1.CreateAgentRequest{Agent: &gritzv1.Agent{
		Name:      "fixer",
		Workspace: harness.DefaultWorkspace,
		Runner:    harness.DefaultRunner,
		Triggers:  []*gritzv1.AgentTrigger{{Source: "a2a", Type: "message", Public: true, Link: "a2a"}},
		Links:     []*gritzv1.AgentLink{{Type: "a2a.context", Kind: "a2a"}},
	}})
	a := h.Org.A2AAgent(agent.Id, h.Org.CreateKey(&gritzv1.CreateKeyRequest{Name: "client"}).Token)
	created := a.SendMessage(&a2a.SendMessageRequest{Message: &a2a.Message{
		ID:        "m-1",
		ContextID: "c-1",
		Role:      a2a.MessageRoleUser,
		Parts:     a2a.ContentParts{a2a.NewTextPart("Fix the bug.")},
	}})
	tasks := h.Org.ListTasks(&gritzv1.ListTasksRequest{})
	assert.Assert(t, cmp.Len(tasks, 1))
	token := h.Org.CreateTaskToken(&gritzv1.CreateTaskTokenRequest{TaskId: tasks[0].Id, Capabilities: []string{agentauth.CapabilityA2A}})

	// Act
	_, err := token.Client.UpdateA2ATask(t.Context(), &gritzv1.UpdateA2ATaskRequest{
		TaskId:    tasks[0].Id,
		A2ATaskId: string(created.ID),
		State:     gritzv1.A2ATaskState_A2A_TASK_STATE_COMPLETED,
		Message:   "Fixed in PR #42.",
	})

	// Assert
	assert.NilError(t, err)
	got := a.GetTask(&a2a.GetTaskRequest{ID: created.ID})
	assert.Assert(t, got.Status.Message != nil)
	assert.DeepEqual(t,
		got,
		&a2a.Task{ID: created.ID, ContextID: "c-1", Status: a2a.TaskStatus{
			State: a2a.TaskStateCompleted,
			Message: &a2a.Message{
				ID:        got.Status.Message.ID,
				ContextID: "c-1",
				TaskID:    created.ID,
				Role:      a2a.MessageRoleAgent,
				Parts:     a2a.ContentParts{a2a.NewTextPart("Fixed in PR #42.")},
			},
		}},
		cmpopts.IgnoreFields(a2a.TaskStatus{}, "Timestamp"),
	)

	// Act - again, now that it is terminal.
	_, err = token.Client.UpdateA2ATask(t.Context(), &gritzv1.UpdateA2ATaskRequest{
		TaskId:    tasks[0].Id,
		A2ATaskId: string(created.ID),
		State:     gritzv1.A2ATaskState_A2A_TASK_STATE_FAILED,
		Message:   "Never mind.",
	})

	// Assert
	assert.Equal(t, connect.CodeOf(err), connect.CodeFailedPrecondition)
	assert.ErrorContains(t, err, "a2a task is completed")
}

// TestA2AUpdateTask_Waiting declares a wait: the a2atask stays working with
// the reason as its status message, marked for the task's current run.
func TestA2AUpdateTask_Waiting(t *testing.T) {
	t.Parallel()
	// Arrange - the task's first run completed, and a second message woke
	// it: it is at version 2.
	h := harness.New(t, nil)
	agent := h.Org.CreateAgent(&gritzv1.CreateAgentRequest{Agent: &gritzv1.Agent{
		Name:      "fixer",
		Workspace: harness.DefaultWorkspace,
		Runner:    harness.DefaultRunner,
		Triggers: []*gritzv1.AgentTrigger{{
			Source: "a2a", Type: "message", Public: true, Link: "a2a", YieldTo: []string{"a2a"},
		}},
		Links: []*gritzv1.AgentLink{{
			Type:   "a2a.context",
			Kind:   "a2a",
			Claim:  "a2a",
			Events: []*gritzv1.AgentLinkEvent{{Type: "message", Public: true, Wake: true}},
		}},
	}})
	a := h.Org.A2AAgent(agent.Id, h.Org.CreateKey(&gritzv1.CreateKeyRequest{Name: "client"}).Token)
	created := a.SendMessage(&a2a.SendMessageRequest{Message: &a2a.Message{
		ID:        "m-1",
		ContextID: "c-1",
		Role:      a2a.MessageRoleUser,
		Parts:     a2a.ContentParts{a2a.NewTextPart("Fix the bug.")},
	}})
	tasks := h.Org.ListTasks(&gritzv1.ListTasksRequest{})
	assert.Assert(t, cmp.Len(tasks, 1))
	h.Org.SubmitRunnerEvents(&gritzv1.SubmitRunnerEventsRequest{
		Events: []*gritzv1.RunnerEvent{
			{TaskId: tasks[0].Id, Event: "started", Version: 1},
			{TaskId: tasks[0].Id, Event: "stopped", Version: 1},
		},
	})
	a.SendMessage(&a2a.SendMessageRequest{Message: &a2a.Message{
		ID:     "m-2",
		TaskID: created.ID,
		Role:   a2a.MessageRoleUser,
		Parts:  a2a.ContentParts{a2a.NewTextPart("It is in main.go.")},
	}})
	assert.Equal(t, h.Org.GetTask(&gritzv1.GetTaskRequest{Id: tasks[0].Id}).Version, int64(2))
	token := h.Org.CreateTaskToken(&gritzv1.CreateTaskTokenRequest{TaskId: tasks[0].Id, Capabilities: []string{agentauth.CapabilityA2A}})

	// Act
	_, err := token.Client.UpdateA2ATask(t.Context(), &gritzv1.UpdateA2ATaskRequest{
		TaskId:    tasks[0].Id,
		A2ATaskId: string(created.ID),
		State:     gritzv1.A2ATaskState_A2A_TASK_STATE_WAITING,
		Message:   "PR #42 is open, waiting for it to merge.",
	})

	// Assert
	assert.NilError(t, err)
	got := a.GetTask(&a2a.GetTaskRequest{ID: created.ID})
	assert.Equal(t, got.Status.State, a2a.TaskStateWorking)
	assert.Assert(t, got.Status.Message != nil)
	assert.DeepEqual(t, got.Status.Message.Parts, a2a.ContentParts{a2a.NewTextPart("PR #42 is open, waiting for it to merge.")})
	// No RPC shows the wait's run: read it from the store.
	stored, err := h.Server.Store.GetA2ATask(t.Context(), nil, uuid.MustParse(string(created.ID)), h.Org.ID)
	assert.NilError(t, err)
	assert.Equal(t, stored.WaitingRun, int64(2))
}

// TestA2AUpdateTask_Takeover has a second task holding the context's link
// update an a2atask: it becomes responsible for it, which clears the first
// task's wait.
func TestA2AUpdateTask_Takeover(t *testing.T) {
	t.Parallel()
	// Arrange - the trigger's task declares a wait; a second task of the
	// agent joins the context.
	h := harness.New(t, nil)
	agent := h.Org.CreateAgent(&gritzv1.CreateAgentRequest{Agent: &gritzv1.Agent{
		Name:      "fixer",
		Workspace: harness.DefaultWorkspace,
		Runner:    harness.DefaultRunner,
		Triggers:  []*gritzv1.AgentTrigger{{Source: "a2a", Type: "message", Public: true, Link: "a2a"}},
		Links:     []*gritzv1.AgentLink{{Type: "a2a.context", Kind: "a2a"}},
	}})
	a := h.Org.A2AAgent(agent.Id, h.Org.CreateKey(&gritzv1.CreateKeyRequest{Name: "client"}).Token)
	created := a.SendMessage(&a2a.SendMessageRequest{Message: &a2a.Message{
		ID:        "m-1",
		ContextID: "c-1",
		Role:      a2a.MessageRoleUser,
		Parts:     a2a.ContentParts{a2a.NewTextPart("Fix the bug.")},
	}})
	tasks := h.Org.ListTasks(&gritzv1.ListTasksRequest{})
	assert.Assert(t, cmp.Len(tasks, 1))
	first := h.Org.CreateTaskToken(&gritzv1.CreateTaskTokenRequest{TaskId: tasks[0].Id, Capabilities: []string{agentauth.CapabilityA2A}})
	_, err := first.Client.UpdateA2ATask(t.Context(), &gritzv1.UpdateA2ATaskRequest{
		TaskId:    tasks[0].Id,
		A2ATaskId: string(created.ID),
		State:     gritzv1.A2ATaskState_A2A_TASK_STATE_WAITING,
		Message:   "Waiting for CI.",
	})
	assert.NilError(t, err)
	second := h.Org.CreateTask(&gritzv1.CreateTaskRequest{AgentId: agent.Id})
	h.Org.CreateLink(&gritzv1.CreateLinkRequest{TaskId: second.ID, Url: "urn:gritz:a2a:context:c-1", Kind: "a2a"})
	secondToken := h.Org.CreateTaskToken(&gritzv1.CreateTaskTokenRequest{TaskId: second.ID, Capabilities: []string{agentauth.CapabilityA2A}})

	// Act
	_, err = secondToken.Client.UpdateA2ATask(t.Context(), &gritzv1.UpdateA2ATaskRequest{
		TaskId:    second.ID,
		A2ATaskId: string(created.ID),
		State:     gritzv1.A2ATaskState_A2A_TASK_STATE_INPUT_REQUIRED,
		Message:   "Which branch?",
	})

	// Assert - no RPC shows the responsible task or the wait: read them
	// from the store.
	assert.NilError(t, err)
	stored, err := h.Server.Store.GetA2ATask(t.Context(), nil, uuid.MustParse(string(created.ID)), h.Org.ID)
	assert.NilError(t, err)
	assert.Equal(t, stored.TaskID, second.ID)
	assert.Equal(t, stored.WaitingRun, int64(0))
	assert.Equal(t, stored.State, model.A2ATaskStateInputRequired)
}

// TestA2AUpdateTask_Denied asserts who may not update an a2atask: a task
// without the a2a capability, a task neither responsible for it nor linked
// to its context, and a task that has never run, or is archived or failed.
func TestA2AUpdateTask_Denied(t *testing.T) {
	t.Parallel()
	h := harness.New(t, nil)
	agent := h.Org.CreateAgent(&gritzv1.CreateAgentRequest{Agent: &gritzv1.Agent{
		Name:      "fixer",
		Workspace: harness.DefaultWorkspace,
		Runner:    harness.DefaultRunner,
		Triggers:  []*gritzv1.AgentTrigger{{Source: "a2a", Type: "message", Public: true, Link: "a2a"}},
		Links:     []*gritzv1.AgentLink{{Type: "a2a.context", Kind: "a2a"}},
	}})
	a := h.Org.A2AAgent(agent.Id, h.Org.CreateKey(&gritzv1.CreateKeyRequest{Name: "client"}).Token)
	created := a.SendMessage(&a2a.SendMessageRequest{Message: &a2a.Message{
		ID:        "m-1",
		ContextID: "c-1",
		Role:      a2a.MessageRoleUser,
		Parts:     a2a.ContentParts{a2a.NewTextPart("Fix the bug.")},
	}})
	tasks := h.Org.ListTasks(&gritzv1.ListTasksRequest{})
	assert.Assert(t, cmp.Len(tasks, 1))
	responsible := tasks[0].Id
	// Another context's task: neither responsible nor linked.
	a.SendMessage(&a2a.SendMessageRequest{Message: &a2a.Message{
		ID:        "m-2",
		ContextID: "c-2",
		Role:      a2a.MessageRoleUser,
		Parts:     a2a.ContentParts{a2a.NewTextPart("Fix another bug.")},
	}})
	tasks = h.Org.ListTasks(&gritzv1.ListTasksRequest{})
	assert.Assert(t, cmp.Len(tasks, 2))
	unrelated := tasks[0].Id
	if unrelated == responsible {
		unrelated = tasks[1].Id
	}
	// A task linked to the context, started, then cancelled and archived.
	archived := h.Org.CreateTask(&gritzv1.CreateTaskRequest{AgentId: agent.Id})
	h.Org.CreateLink(&gritzv1.CreateLinkRequest{TaskId: archived.ID, Url: "urn:gritz:a2a:context:c-1", Kind: "a2a"})
	h.Org.CancelTask(&gritzv1.CancelTaskRequest{Id: archived.ID})
	h.Org.ArchiveTask(&gritzv1.ArchiveTaskRequest{Id: archived.ID})
	// A draft linked to the context: it has never run.
	draft := h.Org.CreateTask(&gritzv1.CreateTaskRequest{AgentId: agent.Id, Draft: true})
	h.Org.CreateLink(&gritzv1.CreateLinkRequest{TaskId: draft.ID, Url: "urn:gritz:a2a:context:c-1", Kind: "a2a"})
	tests := []struct {
		name   string
		client gritzclient.Client
		req    *gritzv1.UpdateA2ATaskRequest
		code   connect.Code
	}{
		{
			name:   "no capability",
			client: h.Org.CreateTaskToken(&gritzv1.CreateTaskTokenRequest{TaskId: responsible}).Client,
			req:    &gritzv1.UpdateA2ATaskRequest{TaskId: responsible, A2ATaskId: string(created.ID), State: gritzv1.A2ATaskState_A2A_TASK_STATE_COMPLETED, Message: "Done."},
			code:   connect.CodePermissionDenied,
		},
		{
			name:   "another task's token",
			client: h.Org.CreateTaskToken(&gritzv1.CreateTaskTokenRequest{TaskId: unrelated, Capabilities: []string{agentauth.CapabilityA2A}}).Client,
			req:    &gritzv1.UpdateA2ATaskRequest{TaskId: responsible, A2ATaskId: string(created.ID), State: gritzv1.A2ATaskState_A2A_TASK_STATE_COMPLETED, Message: "Done."},
			code:   connect.CodePermissionDenied,
		},
		{
			name:   "neither responsible nor linked",
			client: h.Org.CreateTaskToken(&gritzv1.CreateTaskTokenRequest{TaskId: unrelated, Capabilities: []string{agentauth.CapabilityA2A}}).Client,
			req:    &gritzv1.UpdateA2ATaskRequest{TaskId: unrelated, A2ATaskId: string(created.ID), State: gritzv1.A2ATaskState_A2A_TASK_STATE_COMPLETED, Message: "Done."},
			code:   connect.CodeNotFound,
		},
		{
			name:   "unknown a2atask",
			client: h.Org.CreateTaskToken(&gritzv1.CreateTaskTokenRequest{TaskId: responsible, Capabilities: []string{agentauth.CapabilityA2A}}).Client,
			req:    &gritzv1.UpdateA2ATaskRequest{TaskId: responsible, A2ATaskId: "8d0b6f6e-0000-4000-8000-000000000000", State: gritzv1.A2ATaskState_A2A_TASK_STATE_COMPLETED, Message: "Done."},
			code:   connect.CodeNotFound,
		},
		{
			// An archived task's token is revoked, as for every task RPC.
			name:   "archived, with its token",
			client: h.Org.CreateTaskToken(&gritzv1.CreateTaskTokenRequest{TaskId: archived.ID, Capabilities: []string{agentauth.CapabilityA2A}}).Client,
			req:    &gritzv1.UpdateA2ATaskRequest{TaskId: archived.ID, A2ATaskId: string(created.ID), State: gritzv1.A2ATaskState_A2A_TASK_STATE_COMPLETED, Message: "Done."},
			code:   connect.CodePermissionDenied,
		},
		{
			name:   "archived, as the org's owner",
			client: h.Org.Client,
			req:    &gritzv1.UpdateA2ATaskRequest{TaskId: archived.ID, A2ATaskId: string(created.ID), State: gritzv1.A2ATaskState_A2A_TASK_STATE_COMPLETED, Message: "Done."},
			code:   connect.CodeFailedPrecondition,
		},
		{
			// Only a caller whose scopes aren't tied to the task can get
			// here: an agent runs in a task that has.
			name:   "never run, as the org's owner",
			client: h.Org.Client,
			req:    &gritzv1.UpdateA2ATaskRequest{TaskId: draft.ID, A2ATaskId: string(created.ID), State: gritzv1.A2ATaskState_A2A_TASK_STATE_WAITING, Message: "Waiting."},
			code:   connect.CodeFailedPrecondition,
		},
		{
			name:   "no message",
			client: h.Org.CreateTaskToken(&gritzv1.CreateTaskTokenRequest{TaskId: responsible, Capabilities: []string{agentauth.CapabilityA2A}}).Client,
			req:    &gritzv1.UpdateA2ATaskRequest{TaskId: responsible, A2ATaskId: string(created.ID), State: gritzv1.A2ATaskState_A2A_TASK_STATE_COMPLETED},
			code:   connect.CodeInvalidArgument,
		},
		{
			name:   "no state",
			client: h.Org.CreateTaskToken(&gritzv1.CreateTaskTokenRequest{TaskId: responsible, Capabilities: []string{agentauth.CapabilityA2A}}).Client,
			req:    &gritzv1.UpdateA2ATaskRequest{TaskId: responsible, A2ATaskId: string(created.ID), Message: "Done."},
			code:   connect.CodeInvalidArgument,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			_, err := tt.client.UpdateA2ATask(t.Context(), tt.req)

			// Assert
			assert.Equal(t, connect.CodeOf(err), tt.code, "err: %v", err)
		})
	}

	// Arrange - a task linked to the context fails. It isn't responsible
	// for the a2atask, so its failure leaves it open.
	failed := h.Org.CreateTask(&gritzv1.CreateTaskRequest{AgentId: agent.Id})
	h.Org.CreateLink(&gritzv1.CreateLinkRequest{TaskId: failed.ID, Url: "urn:gritz:a2a:context:c-1", Kind: "a2a"})
	h.Org.SubmitRunnerEvents(&gritzv1.SubmitRunnerEventsRequest{
		Events: []*gritzv1.RunnerEvent{
			{TaskId: failed.ID, Event: "started", Version: 1},
			{TaskId: failed.ID, Event: "failed", Version: 1},
		},
	})
	assert.Equal(t, h.Org.GetTask(&gritzv1.GetTaskRequest{Id: failed.ID}).Status, gritzv1.TaskStatus_FAILED)
	token := h.Org.CreateTaskToken(&gritzv1.CreateTaskTokenRequest{TaskId: failed.ID, Capabilities: []string{agentauth.CapabilityA2A}})

	// Act
	_, err := token.Client.UpdateA2ATask(t.Context(), &gritzv1.UpdateA2ATaskRequest{
		TaskId: failed.ID, A2ATaskId: string(created.ID), State: gritzv1.A2ATaskState_A2A_TASK_STATE_COMPLETED, Message: "Done.",
	})

	// Assert - and the a2atask is unchanged.
	assert.Equal(t, connect.CodeOf(err), connect.CodeFailedPrecondition, "err: %v", err)
	got := a.GetTask(&a2a.GetTaskRequest{ID: created.ID})
	assert.DeepEqual(t, got, created, cmpopts.IgnoreFields(a2a.TaskStatus{}, "Timestamp"))
}

// TestA2ATaskFailed fails the gritz task: its open a2atasks, working,
// waiting or input-required, fail with it, before any poll and for good,
// and a terminal one keeps its state.
func TestA2ATaskFailed(t *testing.T) {
	t.Parallel()
	// Arrange - three a2atasks of one context's task: one waiting, one
	// input-required and one completed. Its run is still going.
	h := harness.New(t, nil)
	agent := h.Org.CreateAgent(&gritzv1.CreateAgentRequest{Agent: &gritzv1.Agent{
		Name:      "fixer",
		Workspace: harness.DefaultWorkspace,
		Runner:    harness.DefaultRunner,
		Triggers: []*gritzv1.AgentTrigger{{
			Source: "a2a", Type: "message", Public: true, Link: "a2a", YieldTo: []string{"a2a"},
		}},
		Links: []*gritzv1.AgentLink{{
			Type:   "a2a.context",
			Kind:   "a2a",
			Claim:  "a2a",
			Events: []*gritzv1.AgentLinkEvent{{Type: "message", Public: true, Wake: true}},
		}},
	}})
	a := h.Org.A2AAgent(agent.Id, h.Org.CreateKey(&gritzv1.CreateKeyRequest{Name: "client"}).Token)
	send := func(id, text string) *a2a.Task {
		return a.SendMessage(&a2a.SendMessageRequest{Message: &a2a.Message{
			ID: id, ContextID: "c-1", Role: a2a.MessageRoleUser, Parts: a2a.ContentParts{a2a.NewTextPart(text)},
		}})
	}
	waiting := send("m-1", "Fix the bug.")
	tasks := h.Org.ListTasks(&gritzv1.ListTasksRequest{})
	assert.Assert(t, cmp.Len(tasks, 1))
	task := tasks[0].Id
	h.Org.SubmitRunnerEvents(&gritzv1.SubmitRunnerEventsRequest{
		Events: []*gritzv1.RunnerEvent{{TaskId: task, Event: "started", Version: 1}},
	})
	question := send("m-2", "Also fix the tests.")
	done := send("m-3", "And the docs.")
	token := h.Org.CreateTaskToken(&gritzv1.CreateTaskTokenRequest{TaskId: task, Capabilities: []string{agentauth.CapabilityA2A}})
	for _, req := range []*gritzv1.UpdateA2ATaskRequest{
		{TaskId: task, A2ATaskId: string(waiting.ID), State: gritzv1.A2ATaskState_A2A_TASK_STATE_WAITING, Message: "Waiting for CI."},
		{TaskId: task, A2ATaskId: string(question.ID), State: gritzv1.A2ATaskState_A2A_TASK_STATE_INPUT_REQUIRED, Message: "Which tests?"},
		{TaskId: task, A2ATaskId: string(done.ID), State: gritzv1.A2ATaskState_A2A_TASK_STATE_COMPLETED, Message: "Docs fixed."},
	} {
		_, err := token.Client.UpdateA2ATask(t.Context(), req)
		assert.NilError(t, err)
	}

	// Act - the run fails, and the task is restarted at once.
	h.Org.SubmitRunnerEvents(&gritzv1.SubmitRunnerEventsRequest{
		Events: []*gritzv1.RunnerEvent{{TaskId: task, Event: "failed", Version: 1}},
	})
	_, err := h.Org.Client.RestartTask(t.Context(), &gritzv1.RestartTaskRequest{Id: task})
	assert.NilError(t, err)

	// Assert - the first poll after the restart sees the open ones failed.
	for _, id := range []a2a.TaskID{waiting.ID, question.ID} {
		got := a.GetTask(&a2a.GetTaskRequest{ID: id})
		assert.Equal(t, got.Status.State, a2a.TaskStateFailed)
		assert.Assert(t, got.Status.Message != nil)
		assert.DeepEqual(t, got.Status.Message.Parts, a2a.ContentParts{a2a.NewTextPart("the gritz task working on this failed")})
	}
	got := a.GetTask(&a2a.GetTaskRequest{ID: done.ID})
	assert.Equal(t, got.Status.State, a2a.TaskStateCompleted)
	assert.Assert(t, got.Status.Message != nil)
	assert.DeepEqual(t, got.Status.Message.Parts, a2a.ContentParts{a2a.NewTextPart("Docs fixed.")})
	// The task's timeline has the agent's three reports, as its own
	// messages, and an a2a failed event for each a2atask the server failed,
	// none waking it.
	assert.DeepEqual(t,
		h.Org.ListEventsByTask(&gritzv1.ListEventsByTaskRequest{TaskId: task, Types: []string{model.EventTypeMessage}}),
		[]*gritzv1.Event{
			{TaskId: task, Payload: &gritzv1.Event_Message{Message: &gritzv1.MessagePayload{
				Text:    "Waiting for CI.",
				Actor:   &gritzv1.Actor{Kind: "task"},
				Details: map[string]string{"a2a_task_id": string(waiting.ID), "context_id": "c-1", "state": "waiting"},
			}}},
			{TaskId: task, Payload: &gritzv1.Event_Message{Message: &gritzv1.MessagePayload{
				Text:    "Which tests?",
				Actor:   &gritzv1.Actor{Kind: "task"},
				Details: map[string]string{"a2a_task_id": string(question.ID), "context_id": "c-1", "state": "input-required"},
			}}},
			{TaskId: task, Payload: &gritzv1.Event_Message{Message: &gritzv1.MessagePayload{
				Text:    "Docs fixed.",
				Actor:   &gritzv1.Actor{Kind: "task"},
				Details: map[string]string{"a2a_task_id": string(done.ID), "context_id": "c-1", "state": "completed"},
			}}},
		},
		protocmp.Transform(),
		protocmp.IgnoreFields(&gritzv1.Event{}, "id", "created_at"),
	)
	events := h.Org.ListEventsByTask(&gritzv1.ListEventsByTaskRequest{TaskId: task, Types: []string{model.EventTypeExternal}})
	assert.Assert(t, cmp.Len(events, 5))
	assert.DeepEqual(t,
		events[3:],
		[]*gritzv1.Event{
			{TaskId: task, Payload: &gritzv1.Event_External{External: &gritzv1.ExternalPayload{
				Url:     "urn:gritz:a2a:context:c-1",
				Details: map[string]string{"a2a_task_id": string(waiting.ID), "context_id": "c-1", "state": "failed"},
				Source:  "a2a",
				Type:    "failed",
			}}},
			{TaskId: task, Payload: &gritzv1.Event_External{External: &gritzv1.ExternalPayload{
				Url:     "urn:gritz:a2a:context:c-1",
				Details: map[string]string{"a2a_task_id": string(question.ID), "context_id": "c-1", "state": "failed"},
				Source:  "a2a",
				Type:    "failed",
			}}},
		},
		protocmp.Transform(),
		protocmp.IgnoreFields(&gritzv1.Event{}, "id", "created_at"),
		protocmp.IgnoreFields(&gritzv1.ExternalPayload{}, "description", "data"),
		// The server fails them in a2atask ID order.
		cmpopts.SortSlices(func(a, b *gritzv1.Event) bool {
			return a.GetExternal().GetDetails()["a2a_task_id"] < b.GetExternal().GetDetails()["a2a_task_id"]
		}),
	)
}

// TestA2ATaskArchived archives the gritz task after its run declares a wait
// and completes: its a2atask fails, and unarchiving the task doesn't reopen
// it.
func TestA2ATaskArchived(t *testing.T) {
	t.Parallel()
	// Arrange
	h := harness.New(t, nil)
	agent := h.Org.CreateAgent(&gritzv1.CreateAgentRequest{Agent: &gritzv1.Agent{
		Name:      "fixer",
		Workspace: harness.DefaultWorkspace,
		Runner:    harness.DefaultRunner,
		Triggers: []*gritzv1.AgentTrigger{{
			Source: "a2a", Type: "message", Public: true, Link: "a2a", YieldTo: []string{"a2a"},
		}},
		Links: []*gritzv1.AgentLink{{
			Type:   "a2a.context",
			Kind:   "a2a",
			Claim:  "a2a",
			Events: []*gritzv1.AgentLinkEvent{{Type: "message", Public: true, Wake: true}},
		}},
	}})
	a := h.Org.A2AAgent(agent.Id, h.Org.CreateKey(&gritzv1.CreateKeyRequest{Name: "client"}).Token)
	created := a.SendMessage(&a2a.SendMessageRequest{Message: &a2a.Message{
		ID: "m-1", ContextID: "c-1", Role: a2a.MessageRoleUser, Parts: a2a.ContentParts{a2a.NewTextPart("Fix the bug.")},
	}})
	tasks := h.Org.ListTasks(&gritzv1.ListTasksRequest{})
	assert.Assert(t, cmp.Len(tasks, 1))
	task := tasks[0].Id
	token := h.Org.CreateTaskToken(&gritzv1.CreateTaskTokenRequest{TaskId: task, Capabilities: []string{agentauth.CapabilityA2A}})
	h.Org.SubmitRunnerEvents(&gritzv1.SubmitRunnerEventsRequest{
		Events: []*gritzv1.RunnerEvent{{TaskId: task, Event: "started", Version: 1}},
	})
	_, err := token.Client.UpdateA2ATask(t.Context(), &gritzv1.UpdateA2ATaskRequest{
		TaskId:    task,
		A2ATaskId: string(created.ID),
		State:     gritzv1.A2ATaskState_A2A_TASK_STATE_WAITING,
		Message:   "Waiting for CI.",
	})
	assert.NilError(t, err)
	h.Org.SubmitRunnerEvents(&gritzv1.SubmitRunnerEventsRequest{
		Events: []*gritzv1.RunnerEvent{{TaskId: task, Event: "stopped", Version: 1}},
	})
	assert.Equal(t, a.GetTask(&a2a.GetTaskRequest{ID: created.ID}).Status.State, a2a.TaskStateWorking)

	// Act
	_, err = h.Org.Client.ArchiveTask(t.Context(), &gritzv1.ArchiveTaskRequest{Id: task})

	// Assert
	assert.NilError(t, err)
	got := a.GetTask(&a2a.GetTaskRequest{ID: created.ID})
	assert.Equal(t, got.Status.State, a2a.TaskStateFailed)
	assert.Assert(t, got.Status.Message != nil)
	assert.DeepEqual(t, got.Status.Message.Parts, a2a.ContentParts{a2a.NewTextPart("the gritz task working on this was archived")})
	events := h.Org.ListEventsByTask(&gritzv1.ListEventsByTaskRequest{TaskId: task, Types: []string{model.EventTypeExternal}})
	assert.Assert(t, cmp.Len(events, 2))
	assert.DeepEqual(t,
		events[1],
		&gritzv1.Event{TaskId: task, Payload: &gritzv1.Event_External{External: &gritzv1.ExternalPayload{
			Url:     "urn:gritz:a2a:context:c-1",
			Details: map[string]string{"a2a_task_id": string(created.ID), "context_id": "c-1", "state": "failed"},
			Source:  "a2a",
			Type:    "failed",
		}}},
		protocmp.Transform(),
		protocmp.IgnoreFields(&gritzv1.Event{}, "id", "created_at"),
		protocmp.IgnoreFields(&gritzv1.ExternalPayload{}, "description", "data"),
	)

	// Act - unarchive it.
	_, err = h.Org.Client.UnarchiveTask(t.Context(), &gritzv1.UnarchiveTaskRequest{Id: task})

	// Assert - still failed.
	assert.NilError(t, err)
	got = a.GetTask(&a2a.GetTaskRequest{ID: created.ID})
	assert.Equal(t, got.Status.State, a2a.TaskStateFailed)
}

// TestA2ATaskCancelled cancels the gritz task's run: its a2atask stays open,
// as it was.
func TestA2ATaskCancelled(t *testing.T) {
	t.Parallel()
	// Arrange - the task's run is going.
	h := harness.New(t, nil)
	agent := h.Org.CreateAgent(&gritzv1.CreateAgentRequest{Agent: &gritzv1.Agent{
		Name:      "fixer",
		Workspace: harness.DefaultWorkspace,
		Runner:    harness.DefaultRunner,
		Triggers: []*gritzv1.AgentTrigger{{
			Source: "a2a", Type: "message", Public: true, Link: "a2a", YieldTo: []string{"a2a"},
		}},
		Links: []*gritzv1.AgentLink{{
			Type:   "a2a.context",
			Kind:   "a2a",
			Claim:  "a2a",
			Events: []*gritzv1.AgentLinkEvent{{Type: "message", Public: true, Wake: true}},
		}},
	}})
	a := h.Org.A2AAgent(agent.Id, h.Org.CreateKey(&gritzv1.CreateKeyRequest{Name: "client"}).Token)
	created := a.SendMessage(&a2a.SendMessageRequest{Message: &a2a.Message{
		ID: "m-1", ContextID: "c-1", Role: a2a.MessageRoleUser, Parts: a2a.ContentParts{a2a.NewTextPart("Fix the bug.")},
	}})
	tasks := h.Org.ListTasks(&gritzv1.ListTasksRequest{})
	assert.Assert(t, cmp.Len(tasks, 1))
	task := tasks[0].Id
	h.Org.SubmitRunnerEvents(&gritzv1.SubmitRunnerEventsRequest{
		Events: []*gritzv1.RunnerEvent{{TaskId: task, Event: "started", Version: 1}},
	})

	// Act - cancel it, and the runner stops the run.
	_, err := h.Org.Client.CancelTask(t.Context(), &gritzv1.CancelTaskRequest{Id: task})
	assert.NilError(t, err)
	h.Org.SubmitRunnerEvents(&gritzv1.SubmitRunnerEventsRequest{
		Events: []*gritzv1.RunnerEvent{{TaskId: task, Event: "stopped", Version: 1}},
	})

	// Assert
	assert.Equal(t, h.Org.GetTask(&gritzv1.GetTaskRequest{Id: task}).Status, gritzv1.TaskStatus_CANCELLED)
	got := a.GetTask(&a2a.GetTaskRequest{ID: created.ID})
	assert.DeepEqual(t, got, created, cmpopts.IgnoreFields(a2a.TaskStatus{}, "Timestamp"))
}

// TestA2AUpdateTask_ArchiveRace has a task holding a context's link take
// over its a2atask while the task is archived, many times: whichever
// commits first, the a2atask never stays open on the archived task. Either
// the takeover lands first and the archive fails the a2atask, or the
// archive does and the takeover is refused.
func TestA2AUpdateTask_ArchiveRace(t *testing.T) {
	t.Parallel()
	h := harness.New(t, nil)
	agent := h.Org.CreateAgent(&gritzv1.CreateAgentRequest{Agent: &gritzv1.Agent{
		Name:      "fixer",
		Workspace: harness.DefaultWorkspace,
		Runner:    harness.DefaultRunner,
		Triggers: []*gritzv1.AgentTrigger{{
			Source: "a2a", Type: "message", Public: true, Link: "a2a", YieldTo: []string{"a2a"},
		}},
		Links: []*gritzv1.AgentLink{{
			Type:   "a2a.context",
			Kind:   "a2a",
			Claim:  "a2a",
			Events: []*gritzv1.AgentLinkEvent{{Type: "message", Public: true, Wake: true}},
		}},
	}})
	a := h.Org.A2AAgent(agent.Id, h.Org.CreateKey(&gritzv1.CreateKeyRequest{Name: "client"}).Token)
	for i := range 20 {
		// Arrange - the context's trigger task is responsible for the
		// a2atask; a second task joined the context and its run completed.
		contextID := fmt.Sprintf("c-%d", i)
		created := a.SendMessage(&a2a.SendMessageRequest{Message: &a2a.Message{
			ID: fmt.Sprintf("m-%d", i), ContextID: contextID, Role: a2a.MessageRoleUser, Parts: a2a.ContentParts{a2a.NewTextPart("Fix the bug.")},
		}})
		id := uuid.MustParse(string(created.ID))
		// No RPC shows the responsible task: read it from the store.
		before, err := h.Server.Store.GetA2ATask(t.Context(), nil, id, h.Org.ID)
		assert.NilError(t, err)
		second := h.Org.CreateTask(&gritzv1.CreateTaskRequest{AgentId: agent.Id})
		h.Org.CreateLink(&gritzv1.CreateLinkRequest{TaskId: second.ID, Url: "urn:gritz:a2a:context:" + contextID, Kind: "a2a"})
		h.Org.SubmitRunnerEvents(&gritzv1.SubmitRunnerEventsRequest{
			Events: []*gritzv1.RunnerEvent{
				{TaskId: second.ID, Event: "started", Version: 1},
				{TaskId: second.ID, Event: "stopped", Version: 1},
			},
		})

		// Act - the owner's update, so the scope check doesn't depend on
		// the archive, and the archive, at once.
		var updateErr, archiveErr error
		var wg sync.WaitGroup
		wg.Go(func() {
			_, updateErr = h.Org.Client.UpdateA2ATask(t.Context(), &gritzv1.UpdateA2ATaskRequest{
				TaskId: second.ID, A2ATaskId: string(created.ID), State: gritzv1.A2ATaskState_A2A_TASK_STATE_INPUT_REQUIRED, Message: "Which branch?",
			})
		})
		wg.Go(func() {
			_, archiveErr = h.Org.Client.ArchiveTask(t.Context(), &gritzv1.ArchiveTaskRequest{Id: second.ID})
		})
		wg.Wait()

		// Assert
		assert.NilError(t, archiveErr)
		got, err := h.Server.Store.GetA2ATask(t.Context(), nil, id, h.Org.ID)
		assert.NilError(t, err)
		if updateErr == nil {
			assert.Equal(t, got.TaskID, second.ID)
			assert.Equal(t, got.State, model.A2ATaskStateFailed)
			assert.Equal(t, got.StatusMessage, "the gritz task working on this was archived")
		} else {
			assert.Equal(t, connect.CodeOf(updateErr), connect.CodeFailedPrecondition, "err: %v", updateErr)
			assert.Equal(t, got.TaskID, before.TaskID)
			assert.Equal(t, got.State, model.A2ATaskStateWorking)
		}
	}
}

// TestA2AStopCheck_Silent has the agent stop three times without saying
// anything about its a2atask: the first two runs restart the task with an
// a2a unreported event, and the third completes it and fails the a2atask.
func TestA2AStopCheck_Silent(t *testing.T) {
	t.Parallel()
	// Arrange
	h := harness.New(t, nil)
	agent := h.Org.CreateAgent(&gritzv1.CreateAgentRequest{Agent: &gritzv1.Agent{
		Name:      "fixer",
		Workspace: harness.DefaultWorkspace,
		Runner:    harness.DefaultRunner,
		Triggers: []*gritzv1.AgentTrigger{{
			Source: "a2a", Type: "message", Public: true, Link: "a2a", YieldTo: []string{"a2a"},
		}},
		Links: []*gritzv1.AgentLink{{
			Type:   "a2a.context",
			Kind:   "a2a",
			Claim:  "a2a",
			Events: []*gritzv1.AgentLinkEvent{{Type: "message", Public: true, Wake: true}},
		}},
	}})
	a := h.Org.A2AAgent(agent.Id, h.Org.CreateKey(&gritzv1.CreateKeyRequest{Name: "client"}).Token)
	created := a.SendMessage(&a2a.SendMessageRequest{Message: &a2a.Message{
		ID: "m-1", ContextID: "c-1", Role: a2a.MessageRoleUser, Parts: a2a.ContentParts{a2a.NewTextPart("Fix the bug.")},
	}})
	tasks := h.Org.ListTasks(&gritzv1.ListTasksRequest{})
	assert.Assert(t, cmp.Len(tasks, 1))
	task := tasks[0].Id

	// Act - run 1 stops silently.
	h.Org.SubmitRunnerEvents(&gritzv1.SubmitRunnerEventsRequest{
		Events: []*gritzv1.RunnerEvent{
			{TaskId: task, Event: "started", Version: 1},
			{TaskId: task, Event: "stopped", Version: 1},
		},
	})

	// Assert - the task goes back to pending at version 2, woken by an
	// a2a unreported event, and the a2atask is still working.
	assert.DeepEqual(t,
		h.Org.GetTask(&gritzv1.GetTaskRequest{Id: task}),
		&gritzv1.Task{Id: task, Status: gritzv1.TaskStatus_PENDING, Command: gritzv1.TaskCommand_START, Version: 2},
		protocmp.Transform(),
		cmpx.OnlyProtoFields(&gritzv1.Task{}, "id", "status", "command", "version"),
	)
	events := h.Org.ListEventsByTask(&gritzv1.ListEventsByTaskRequest{TaskId: task, Types: []string{model.EventTypeExternal}})
	assert.Assert(t, cmp.Len(events, 2))
	assert.Assert(t, events[1].Wake)
	assert.DeepEqual(t,
		events[1].GetExternal(),
		&gritzv1.ExternalPayload{
			Source:  "a2a",
			Type:    "unreported",
			Url:     "urn:gritz:a2a:context:c-1",
			Details: map[string]string{"a2a_task_id": string(created.ID), "context_id": "c-1"},
		},
		protocmp.Transform(),
		protocmp.IgnoreFields(&gritzv1.ExternalPayload{}, "description", "data"),
	)
	// The timeline ends with the exit, which records the completed run,
	// then the unreported event the stop check wrote in response, then the
	// start it queued.
	timeline := h.Org.ListEventsByTask(&gritzv1.ListEventsByTaskRequest{TaskId: task})
	assert.DeepEqual(t,
		slicex.At(timeline, -3).GetLifecycle(),
		&gritzv1.LifecyclePayload{
			Kind:       gritzv1.LifecycleKind_LIFECYCLE_KIND_SANDBOX_EXITED,
			FromStatus: "Running",
			ToStatus:   "Completed",
		},
		protocmp.Transform(),
		cmpx.OnlyProtoFields(&gritzv1.LifecyclePayload{}, "kind", "from_status", "to_status"),
	)
	assert.Equal(t, slicex.At(timeline, -2).Id, events[1].Id)
	assert.DeepEqual(t,
		slicex.At(timeline, -1).GetCommand(),
		&gritzv1.CommandPayload{Command: gritzv1.TaskCommand_START, Version: 2},
		protocmp.Transform(),
		cmpx.OnlyProtoFields(&gritzv1.CommandPayload{}, "command", "version"),
	)
	assert.Equal(t, a.GetTask(&a2a.GetTaskRequest{ID: created.ID}).Status.State, a2a.TaskStateWorking)

	// Act - run 2 stops silently too.
	h.Org.SubmitRunnerEvents(&gritzv1.SubmitRunnerEventsRequest{
		Events: []*gritzv1.RunnerEvent{
			{TaskId: task, Event: "started", Version: 2},
			{TaskId: task, Event: "stopped", Version: 2},
		},
	})

	// Assert - restarted at version 3, woken by a second unreported event.
	got := h.Org.GetTask(&gritzv1.GetTaskRequest{Id: task})
	assert.Equal(t, got.Status, gritzv1.TaskStatus_PENDING)
	assert.Equal(t, got.Version, int64(3))
	events = h.Org.ListEventsByTask(&gritzv1.ListEventsByTaskRequest{TaskId: task, Types: []string{model.EventTypeExternal}})
	assert.Assert(t, cmp.Len(events, 3))
	assert.Assert(t, events[2].Wake)
	assert.DeepEqual(t,
		events[2].GetExternal(),
		&gritzv1.ExternalPayload{
			Source:  "a2a",
			Type:    "unreported",
			Url:     "urn:gritz:a2a:context:c-1",
			Details: map[string]string{"a2a_task_id": string(created.ID), "context_id": "c-1"},
		},
		protocmp.Transform(),
		protocmp.IgnoreFields(&gritzv1.ExternalPayload{}, "description", "data"),
	)
	assert.Equal(t, a.GetTask(&a2a.GetTaskRequest{ID: created.ID}).Status.State, a2a.TaskStateWorking)

	// Act - and run 3.
	h.Org.SubmitRunnerEvents(&gritzv1.SubmitRunnerEventsRequest{
		Events: []*gritzv1.RunnerEvent{
			{TaskId: task, Event: "started", Version: 3},
			{TaskId: task, Event: "stopped", Version: 3},
		},
	})

	// Assert - the task completes, with no third unreported event but an
	// a2a failed event that doesn't wake it, and the a2atask fails.
	got = h.Org.GetTask(&gritzv1.GetTaskRequest{Id: task})
	assert.Equal(t, got.Status, gritzv1.TaskStatus_COMPLETED)
	assert.Equal(t, got.Version, int64(3))
	events = h.Org.ListEventsByTask(&gritzv1.ListEventsByTaskRequest{TaskId: task, Types: []string{model.EventTypeExternal}})
	assert.Assert(t, cmp.Len(events, 4))
	assert.DeepEqual(t,
		events[3],
		&gritzv1.Event{TaskId: task, Payload: &gritzv1.Event_External{External: &gritzv1.ExternalPayload{
			Url:     "urn:gritz:a2a:context:c-1",
			Details: map[string]string{"a2a_task_id": string(created.ID), "context_id": "c-1", "state": "failed"},
			Source:  "a2a",
			Type:    "failed",
		}}},
		protocmp.Transform(),
		protocmp.IgnoreFields(&gritzv1.Event{}, "id", "created_at"),
		protocmp.IgnoreFields(&gritzv1.ExternalPayload{}, "description", "data"),
	)
	failed := a.GetTask(&a2a.GetTaskRequest{ID: created.ID})
	assert.Equal(t, failed.Status.State, a2a.TaskStateFailed)
	assert.Assert(t, failed.Status.Message != nil)
	assert.DeepEqual(t, failed.Status.Message.Parts, a2a.ContentParts{a2a.NewTextPart("agent stopped without finishing")})
}

// TestA2AStopCheck_Waiting has the agent answer the first restart with a
// wait: that run completes, and the next is restarted only because it stops
// without declaring the wait again.
func TestA2AStopCheck_Waiting(t *testing.T) {
	t.Parallel()
	// Arrange - run 1 stopped silently and restarted the task; run 2 is
	// going.
	h := harness.New(t, nil)
	agent := h.Org.CreateAgent(&gritzv1.CreateAgentRequest{Agent: &gritzv1.Agent{
		Name:      "fixer",
		Workspace: harness.DefaultWorkspace,
		Runner:    harness.DefaultRunner,
		Triggers: []*gritzv1.AgentTrigger{{
			Source: "a2a", Type: "message", Public: true, Link: "a2a", YieldTo: []string{"a2a"},
		}},
		Links: []*gritzv1.AgentLink{{
			Type:   "a2a.context",
			Kind:   "a2a",
			Claim:  "a2a",
			Events: []*gritzv1.AgentLinkEvent{{Type: "message", Public: true, Wake: true}},
		}},
	}})
	a := h.Org.A2AAgent(agent.Id, h.Org.CreateKey(&gritzv1.CreateKeyRequest{Name: "client"}).Token)
	created := a.SendMessage(&a2a.SendMessageRequest{Message: &a2a.Message{
		ID: "m-1", ContextID: "c-1", Role: a2a.MessageRoleUser, Parts: a2a.ContentParts{a2a.NewTextPart("Fix the bug.")},
	}})
	tasks := h.Org.ListTasks(&gritzv1.ListTasksRequest{})
	assert.Assert(t, cmp.Len(tasks, 1))
	task := tasks[0].Id
	h.Org.SubmitRunnerEvents(&gritzv1.SubmitRunnerEventsRequest{
		Events: []*gritzv1.RunnerEvent{
			{TaskId: task, Event: "started", Version: 1},
			{TaskId: task, Event: "stopped", Version: 1},
			{TaskId: task, Event: "started", Version: 2},
		},
	})
	assert.Equal(t, h.Org.GetTask(&gritzv1.GetTaskRequest{Id: task}).Version, int64(2))
	token := h.Org.CreateTaskToken(&gritzv1.CreateTaskTokenRequest{TaskId: task, Capabilities: []string{agentauth.CapabilityA2A}})

	// Act - run 2 declares a wait and stops.
	_, err := token.Client.UpdateA2ATask(t.Context(), &gritzv1.UpdateA2ATaskRequest{
		TaskId:    task,
		A2ATaskId: string(created.ID),
		State:     gritzv1.A2ATaskState_A2A_TASK_STATE_WAITING,
		Message:   "PR #42 is open, waiting for it to merge",
	})
	assert.NilError(t, err)
	h.Org.SubmitRunnerEvents(&gritzv1.SubmitRunnerEventsRequest{
		Events: []*gritzv1.RunnerEvent{{TaskId: task, Event: "stopped", Version: 2}},
	})

	// Assert - the task completes, with only the first restart's unreported event.
	got := h.Org.GetTask(&gritzv1.GetTaskRequest{Id: task})
	assert.Equal(t, got.Status, gritzv1.TaskStatus_COMPLETED)
	assert.Equal(t, got.Version, int64(2))
	events := h.Org.ListEventsByTask(&gritzv1.ListEventsByTaskRequest{TaskId: task, Types: []string{model.EventTypeExternal}})
	assert.Assert(t, cmp.Len(events, 2))

	// Act - a user starts the task again, and run 3 stops without
	// declaring the wait again.
	h.Org.UpdateTask(&gritzv1.UpdateTaskRequest{Id: task, Start: true})
	h.Org.SubmitRunnerEvents(&gritzv1.SubmitRunnerEventsRequest{
		Events: []*gritzv1.RunnerEvent{
			{TaskId: task, Event: "started", Version: 3},
			{TaskId: task, Event: "stopped", Version: 3},
		},
	})

	// Assert - restarted at version 4, woken by an unreported event.
	got = h.Org.GetTask(&gritzv1.GetTaskRequest{Id: task})
	assert.Equal(t, got.Status, gritzv1.TaskStatus_PENDING)
	assert.Equal(t, got.Version, int64(4))
	events = h.Org.ListEventsByTask(&gritzv1.ListEventsByTaskRequest{TaskId: task, Types: []string{model.EventTypeExternal}})
	assert.Assert(t, cmp.Len(events, 3))
	assert.Assert(t, events[2].Wake)
	assert.DeepEqual(t,
		events[2].GetExternal(),
		&gritzv1.ExternalPayload{
			Source:  "a2a",
			Type:    "unreported",
			Url:     "urn:gritz:a2a:context:c-1",
			Details: map[string]string{"a2a_task_id": string(created.ID), "context_id": "c-1"},
		},
		protocmp.Transform(),
		protocmp.IgnoreFields(&gritzv1.ExternalPayload{}, "description", "data"),
	)
}

// TestA2AStopCheck_Shell closes a debug shell on a task whose agent declared
// a wait: the shell run's exit restarts the agent once, and the agent
// declaring its wait again completes the task.
func TestA2AStopCheck_Shell(t *testing.T) {
	t.Parallel()
	// Arrange - run 1 declares a wait and completes.
	h := harness.New(t, nil)
	agent := h.Org.CreateAgent(&gritzv1.CreateAgentRequest{Agent: &gritzv1.Agent{
		Name:      "fixer",
		Workspace: harness.DefaultWorkspace,
		Runner:    harness.DefaultRunner,
		Triggers: []*gritzv1.AgentTrigger{{
			Source: "a2a", Type: "message", Public: true, Link: "a2a", YieldTo: []string{"a2a"},
		}},
		Links: []*gritzv1.AgentLink{{
			Type:   "a2a.context",
			Kind:   "a2a",
			Claim:  "a2a",
			Events: []*gritzv1.AgentLinkEvent{{Type: "message", Public: true, Wake: true}},
		}},
	}})
	a := h.Org.A2AAgent(agent.Id, h.Org.CreateKey(&gritzv1.CreateKeyRequest{Name: "client"}).Token)
	created := a.SendMessage(&a2a.SendMessageRequest{Message: &a2a.Message{
		ID: "m-1", ContextID: "c-1", Role: a2a.MessageRoleUser, Parts: a2a.ContentParts{a2a.NewTextPart("Fix the bug.")},
	}})
	tasks := h.Org.ListTasks(&gritzv1.ListTasksRequest{})
	assert.Assert(t, cmp.Len(tasks, 1))
	task := tasks[0].Id
	token := h.Org.CreateTaskToken(&gritzv1.CreateTaskTokenRequest{TaskId: task, Capabilities: []string{agentauth.CapabilityA2A}})
	h.Org.SubmitRunnerEvents(&gritzv1.SubmitRunnerEventsRequest{
		Events: []*gritzv1.RunnerEvent{{TaskId: task, Event: "started", Version: 1}},
	})
	_, err := token.Client.UpdateA2ATask(t.Context(), &gritzv1.UpdateA2ATaskRequest{
		TaskId:    task,
		A2ATaskId: string(created.ID),
		State:     gritzv1.A2ATaskState_A2A_TASK_STATE_WAITING,
		Message:   "Waiting for CI.",
	})
	assert.NilError(t, err)
	h.Org.SubmitRunnerEvents(&gritzv1.SubmitRunnerEventsRequest{
		Events: []*gritzv1.RunnerEvent{{TaskId: task, Event: "stopped", Version: 1}},
	})
	assert.Equal(t, h.Org.GetTask(&gritzv1.GetTaskRequest{Id: task}).Status, gritzv1.TaskStatus_COMPLETED)

	// Act - a debug shell runs as run 2, and is closed.
	_, err = h.Org.Client.OpenShell(t.Context(), &gritzv1.OpenShellRequest{TaskId: task})
	assert.NilError(t, err)
	h.Org.SubmitRunnerEvents(&gritzv1.SubmitRunnerEventsRequest{
		Events: []*gritzv1.RunnerEvent{
			{TaskId: task, Event: "started", Version: 2},
			{TaskId: task, Event: "stopped", Version: 2},
		},
	})

	// Assert - the agent is restarted as run 3, woken by an unreported
	// event.
	got := h.Org.GetTask(&gritzv1.GetTaskRequest{Id: task})
	assert.Equal(t, got.Status, gritzv1.TaskStatus_PENDING)
	assert.Equal(t, got.Version, int64(3))
	events := h.Org.ListEventsByTask(&gritzv1.ListEventsByTaskRequest{TaskId: task, Types: []string{model.EventTypeExternal}})
	assert.Assert(t, cmp.Len(events, 2))
	assert.Assert(t, events[1].Wake)
	assert.DeepEqual(t,
		events[1].GetExternal(),
		&gritzv1.ExternalPayload{
			Source:  "a2a",
			Type:    "unreported",
			Url:     "urn:gritz:a2a:context:c-1",
			Details: map[string]string{"a2a_task_id": string(created.ID), "context_id": "c-1"},
		},
		protocmp.Transform(),
		protocmp.IgnoreFields(&gritzv1.ExternalPayload{}, "description", "data"),
	)

	// Act - run 3 declares its wait again and stops.
	h.Org.SubmitRunnerEvents(&gritzv1.SubmitRunnerEventsRequest{
		Events: []*gritzv1.RunnerEvent{{TaskId: task, Event: "started", Version: 3}},
	})
	_, err = token.Client.UpdateA2ATask(t.Context(), &gritzv1.UpdateA2ATaskRequest{
		TaskId:    task,
		A2ATaskId: string(created.ID),
		State:     gritzv1.A2ATaskState_A2A_TASK_STATE_WAITING,
		Message:   "Waiting for CI.",
	})
	assert.NilError(t, err)
	h.Org.SubmitRunnerEvents(&gritzv1.SubmitRunnerEventsRequest{
		Events: []*gritzv1.RunnerEvent{{TaskId: task, Event: "stopped", Version: 3}},
	})

	// Assert - the task completes: only one restart.
	got = h.Org.GetTask(&gritzv1.GetTaskRequest{Id: task})
	assert.Equal(t, got.Status, gritzv1.TaskStatus_COMPLETED)
	assert.Equal(t, got.Version, int64(3))
	events = h.Org.ListEventsByTask(&gritzv1.ListEventsByTaskRequest{TaskId: task, Types: []string{model.EventTypeExternal}})
	assert.Assert(t, cmp.Len(events, 2))
	assert.Equal(t, a.GetTask(&a2a.GetTaskRequest{ID: created.ID}).Status.State, a2a.TaskStateWorking)
}
