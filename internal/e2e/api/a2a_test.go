package api_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	"github.com/a2aproject/a2a-go/v2/a2a"
	"github.com/google/go-cmp/cmp/cmpopts"
	"github.com/gritzapp/gritz/internal/auth/authscope"
	"github.com/gritzapp/gritz/internal/e2e/harness"
	gritzv1 "github.com/gritzapp/gritz/internal/proto/gritz/v1"
	"github.com/gritzapp/gritz/internal/version"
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

	// Arrange - the task's run completes.
	h.Org.SubmitRunnerEvents(&gritzv1.SubmitRunnerEventsRequest{
		Events: []*gritzv1.RunnerEvent{
			{TaskId: tasks[0].Id, Event: "started", Version: 1},
			{TaskId: tasks[0].Id, Event: "stopped", Version: 1},
		},
	})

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
	assert.DeepEqual(t, first, got, cmpopts.IgnoreFields(a2a.TaskStatus{}, "Timestamp"))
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
	assert.Assert(t, cmp.Len(h.Org.ListExternalEvents(&gritzv1.ListExternalEventsRequest{}), 2))
}

// TestA2ASendMessage_TaskIDNoTaskAccepts asserts a follow-up message no task
// accepts fails the request and writes nothing.
func TestA2ASendMessage_TaskIDNoTaskAccepts(t *testing.T) {
	t.Parallel()
	// Arrange - the context's task, which held its link, is archived, and
	// the trigger doesn't take the follow-up.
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
	h.Org.CancelTask(&gritzv1.CancelTaskRequest{Id: tasks[0].Id})
	h.Org.ArchiveTask(&gritzv1.ArchiveTaskRequest{Id: tasks[0].Id})

	// Act
	_, err := a.Client.SendMessage(t.Context(), &a2a.SendMessageRequest{Message: &a2a.Message{
		ID:     "m-2",
		TaskID: created.ID,
		Role:   a2a.MessageRoleUser,
		Parts:  a2a.ContentParts{a2a.NewTextPart("Any news?")},
	}})

	// Assert
	assert.ErrorIs(t, err, a2a.ErrInternalError)
	assert.ErrorContains(t, err, "no gritz task accepted the message")
	assert.Assert(t, cmp.Len(h.Org.ListExternalEvents(&gritzv1.ListExternalEventsRequest{}), 1))
	read, err := a.Client.GetTask(t.Context(), &a2a.GetTaskRequest{ID: created.ID})
	assert.NilError(t, err)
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
				Data:        "The A2A client canceled this A2A task. Stop working on it: it can no longer be updated.",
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
