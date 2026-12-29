package api_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	"github.com/google/go-cmp/cmp/cmpopts"
	"github.com/gritzapp/gritz/internal/auth/authscope"
	"github.com/gritzapp/gritz/internal/e2e/harness"
	gritzv1 "github.com/gritzapp/gritz/internal/proto/gritz/v1"
	"github.com/gritzapp/gritz/internal/server/a2aserver"
	"github.com/gritzapp/gritz/internal/version"
	"google.golang.org/protobuf/testing/protocmp"
	"gotest.tools/v3/assert"
	"gotest.tools/v3/assert/cmp"
)

// a2aAgent is the agent setup the A2A proposal documents: a trigger that
// creates a task for a new context and yields to the task holding it, and a
// link kind that delivers the context's messages and cancels.
func a2aAgent(name string) *gritzv1.Agent {
	return &gritzv1.Agent{
		Name:      name,
		Workspace: harness.DefaultWorkspace,
		Runner:    harness.DefaultRunner,
		Triggers: []*gritzv1.AgentTrigger{{
			Source: "a2a", Type: "message", Public: true, Link: "a2a", YieldTo: []string{"a2a"},
		}},
		Links: []*gritzv1.AgentLink{{
			Type:  "a2a.context",
			Kind:  "a2a",
			Claim: "a2a",
			Events: []*gritzv1.AgentLinkEvent{
				{Type: "message", Public: true, Wake: true},
				{Type: "cancel", Public: true},
			},
		}},
	}
}

// decode decodes a JSON-RPC result into a value of type T.
func decode[T any](t *testing.T, resp *a2aserver.Response) T {
	t.Helper()
	assert.Assert(t, resp.Error == nil, "error: %+v", resp.Error)
	var v T
	assert.NilError(t, json.Unmarshal(resp.Result, &v))
	return v
}

func textMessage(contextID, taskID, text string) a2aserver.SendMessageRequest {
	return a2aserver.SendMessageRequest{Message: &a2aserver.Message{
		MessageID: "m-" + text,
		ContextID: contextID,
		TaskID:    taskID,
		Role:      a2aserver.RoleUser,
		Parts:     []a2aserver.Part{{Text: &text}},
	}}
}

var ignoreTimestamp = cmpopts.IgnoreFields(a2aserver.TaskStatus{}, "Timestamp")

func TestA2ACard(t *testing.T) {
	t.Parallel()
	// Arrange
	h := harness.New(t, nil)
	agent := h.Org.CreateAgent(&gritzv1.CreateAgentRequest{Agent: a2aAgent("fixer")})
	a := h.Org.A2AAgent(agent.Id, "")

	// Act - without a token.
	resp := a.Card()

	// Assert - the harness serves no OAuth routes, so only the key scheme.
	assert.Equal(t, resp.StatusCode, http.StatusOK)
	var card a2aserver.AgentCard
	assert.NilError(t, json.Unmarshal([]byte(resp.Body), &card))
	assert.DeepEqual(t, card, a2aserver.AgentCard{
		Name:        "fixer",
		Description: "A gritz agent. Each message is delivered to a coding agent running in a sandbox; poll GetTask for the outcome.",
		Version:     version.String(),
		SupportedInterfaces: []a2aserver.AgentInterface{{
			URL:             a.URL,
			ProtocolBinding: "JSONRPC",
			ProtocolVersion: "1.0",
		}},
		DefaultInputModes:  []string{"text/plain"},
		DefaultOutputModes: []string{"text/plain"},
		Skills: []a2aserver.AgentSkill{{
			ID:          "task",
			Name:        "fixer",
			Description: "Hand a unit of work to a gritz agent.",
			Tags:        []string{"gritz"},
		}},
		SecuritySchemes: map[string]a2aserver.SecurityScheme{
			"apiKey": {HTTPAuth: &a2aserver.HTTPAuthSecurityScheme{Scheme: "Bearer", Description: "A gritz org API key."}},
		},
		SecurityRequirements: []a2aserver.SecurityRequirement{{Schemes: map[string]a2aserver.StringList{"apiKey": {}}}},
	})
}

// TestA2ANotFound asserts both routes are 404 for any agent that isn't
// published to the caller.
func TestA2ANotFound(t *testing.T) {
	t.Parallel()
	h := harness.New(t, nil)
	published := h.Org.CreateAgent(&gritzv1.CreateAgentRequest{Agent: a2aAgent("fixer")})
	deleted := h.Org.CreateAgent(&gritzv1.CreateAgentRequest{Agent: a2aAgent("gone")})
	_, err := h.Org.Client.DeleteAgent(t.Context(), &gritzv1.DeleteAgentRequest{Id: deleted.Id})
	assert.NilError(t, err)
	unpublished := h.Org.CreateAgent(&gritzv1.CreateAgentRequest{Agent: &gritzv1.Agent{
		Name:      "internal",
		Workspace: harness.DefaultWorkspace,
		Runner:    harness.DefaultRunner,
		Triggers:  []*gritzv1.AgentTrigger{{Source: "a2a", Type: "cancel", Public: true}},
	}})
	other := h.Server.CreateOrg()
	otherAgent := other.CreateAgent(&gritzv1.CreateAgentRequest{Agent: a2aAgent("theirs")})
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
			a := &harness.A2AAgent{}
			*a = *h.Org.A2AAgent(0, token)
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
	agent := h.Org.CreateAgent(&gritzv1.CreateAgentRequest{Agent: a2aAgent("fixer")})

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
	// Arrange
	h := harness.New(t, nil)
	agent := h.Org.CreateAgent(&gritzv1.CreateAgentRequest{Agent: a2aAgent("fixer")})
	h.Org.CreateAgent(&gritzv1.CreateAgentRequest{Agent: a2aAgent("bystander")})
	a := h.Org.A2AAgent(agent.Id, h.Org.CreateKey(&gritzv1.CreateKeyRequest{Name: "client"}).Token)
	first, second := "Fix the bug.", "It is in main.go."

	// Act - two text parts.
	resp := a.Call("SendMessage", a2aserver.SendMessageRequest{Message: &a2aserver.Message{
		MessageID: "m-1",
		ContextID: "c-1",
		Role:      a2aserver.RoleUser,
		Parts:     []a2aserver.Part{{Text: &first}, {Text: &second}},
	}})

	// Assert - a working a2atask, and one gritz task, of the path's agent,
	// holding the context's link and the message.
	got := decode[a2aserver.SendMessageResponse](t, resp)
	assert.DeepEqual(t,
		got.Task,
		a2aserver.Task{ID: got.Task.ID, ContextID: "c-1", Status: a2aserver.TaskStatus{State: "TASK_STATE_WORKING"}},
		ignoreTimestamp,
	)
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
				Details:     map[string]string{"a2a_task_id": got.Task.ID, "context_id": "c-1"},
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
	resp = a.Call("SendMessage", textMessage("c-1", "", "Also fix the tests."))

	// Assert - delivered to the same task, which wakes for a second run.
	next := decode[a2aserver.SendMessageResponse](t, resp)
	assert.Assert(t, next.Task.ID != got.Task.ID)
	assert.Equal(t, next.Task.Status.State, "TASK_STATE_WORKING")
	tasks = h.Org.ListTasks(&gritzv1.ListTasksRequest{})
	assert.Assert(t, cmp.Len(tasks, 1))
	assert.Equal(t, tasks[0].Status, gritzv1.TaskStatus_PENDING)
	assert.Equal(t, tasks[0].Version, int64(2))
	assert.Assert(t, cmp.Len(h.Org.ListExternalEvents(&gritzv1.ListExternalEventsRequest{}), 2))

	// Act - the first a2atask is unchanged.
	resp = a.Call("GetTask", a2aserver.GetTaskRequest{ID: got.Task.ID})

	// Assert
	assert.DeepEqual(t, decode[a2aserver.Task](t, resp), got.Task, ignoreTimestamp)
}

// TestA2ASendMessage_NewContext asserts a message with no contextId gets a
// generated one.
func TestA2ASendMessage_NewContext(t *testing.T) {
	t.Parallel()
	// Arrange
	h := harness.New(t, nil)
	agent := h.Org.CreateAgent(&gritzv1.CreateAgentRequest{Agent: a2aAgent("fixer")})
	a := h.Org.A2AAgent(agent.Id, h.Org.CreateKey(&gritzv1.CreateKeyRequest{Name: "client"}).Token)

	// Act
	resp := a.Call("SendMessage", textMessage("", "", "Fix the bug."))

	// Assert
	got := decode[a2aserver.SendMessageResponse](t, resp)
	assert.Assert(t, got.Task.ContextID != "")
	tasks := h.Org.ListTasks(&gritzv1.ListTasksRequest{})
	assert.Assert(t, cmp.Len(tasks, 1))
	links := h.Org.ListLinks(&gritzv1.ListLinksRequest{TaskId: tasks[0].Id})
	assert.Assert(t, cmp.Len(links, 1))
	assert.Equal(t, links[0].Url, "urn:gritz:a2a:context:"+got.Task.ContextID)
}

// TestA2ASendMessage_NoTaskAccepts asserts a message no task accepts returns
// a failed a2atask.
func TestA2ASendMessage_NoTaskAccepts(t *testing.T) {
	t.Parallel()
	// Arrange - the trigger only takes messages that say please.
	h := harness.New(t, nil)
	def := a2aAgent("fixer")
	def.Triggers[0].Conditions = []*gritzv1.RuleCondition{{Attr: "body", Op: "contains", Value: "please"}}
	agent := h.Org.CreateAgent(&gritzv1.CreateAgentRequest{Agent: def})
	a := h.Org.A2AAgent(agent.Id, h.Org.CreateKey(&gritzv1.CreateKeyRequest{Name: "client"}).Token)

	// Act
	resp := a.Call("SendMessage", textMessage("c-1", "", "Fix the bug."))

	// Assert
	got := decode[a2aserver.SendMessageResponse](t, resp)
	assert.Assert(t, got.Task.Status.Message != nil)
	text := "no gritz task accepted the message"
	assert.DeepEqual(t,
		got.Task,
		a2aserver.Task{ID: got.Task.ID, ContextID: "c-1", Status: a2aserver.TaskStatus{
			State: "TASK_STATE_FAILED",
			Message: &a2aserver.Message{
				MessageID: got.Task.Status.Message.MessageID,
				ContextID: "c-1",
				TaskID:    got.Task.ID,
				Role:      "ROLE_AGENT",
				Parts:     []a2aserver.Part{{Text: &text}},
			},
		}},
		ignoreTimestamp,
	)
	assert.Assert(t, cmp.Len(h.Org.ListTasks(&gritzv1.ListTasksRequest{}), 0))

	// Act - it reads the same.
	resp = a.Call("GetTask", a2aserver.GetTaskRequest{ID: got.Task.ID})

	// Assert
	assert.DeepEqual(t, decode[a2aserver.Task](t, resp), got.Task, ignoreTimestamp)
}

// TestA2ASendMessage_TaskID sends a follow-up message to an a2atask: it is
// delivered to the context's task and keeps the a2atask working.
func TestA2ASendMessage_TaskID(t *testing.T) {
	t.Parallel()
	// Arrange
	h := harness.New(t, nil)
	agent := h.Org.CreateAgent(&gritzv1.CreateAgentRequest{Agent: a2aAgent("fixer")})
	a := h.Org.A2AAgent(agent.Id, h.Org.CreateKey(&gritzv1.CreateKeyRequest{Name: "client"}).Token)
	created := decode[a2aserver.SendMessageResponse](t, a.Call("SendMessage", textMessage("c-1", "", "Fix the bug.")))

	// Act - with the taskId alone, the context is the a2atask's.
	resp := a.Call("SendMessage", textMessage("", created.Task.ID, "It is in main.go."))

	// Assert
	got := decode[a2aserver.SendMessageResponse](t, resp)
	assert.DeepEqual(t, got.Task, created.Task, ignoreTimestamp)
	tasks := h.Org.ListTasks(&gritzv1.ListTasksRequest{})
	assert.Assert(t, cmp.Len(tasks, 1))
	events := h.Org.ListExternalEvents(&gritzv1.ListExternalEventsRequest{})
	assert.Assert(t, cmp.Len(events, 2))
	for _, ev := range events {
		assert.Equal(t, ev.TaskId, tasks[0].Id)
		assert.Equal(t, ev.GetExternal().Details["a2a_task_id"], created.Task.ID)
	}

	// Act - another context.
	resp = a.Call("SendMessage", textMessage("c-2", created.Task.ID, "Wrong context."))

	// Assert
	assert.Equal(t, resp.Error.Code, a2aserver.CodeInvalidParams)

	// Act - an unknown a2atask.
	resp = a.Call("SendMessage", textMessage("", "8d0b6f6e-0000-4000-8000-000000000000", "Hello?"))

	// Assert
	assert.DeepEqual(t, resp.Error, &a2aserver.Error{
		Code:    -32001,
		Message: "Task not found",
		Data:    []a2aserver.ErrorInfo{{Type: "type.googleapis.com/google.rpc.ErrorInfo", Reason: "TASK_NOT_FOUND", Domain: "a2a-protocol.org"}},
	})
	assert.Assert(t, cmp.Len(h.Org.ListExternalEvents(&gritzv1.ListExternalEventsRequest{}), 2))
}

// TestA2ASendMessage_TaskIDNoTaskAccepts asserts a follow-up message no task
// accepts fails the request and writes nothing.
func TestA2ASendMessage_TaskIDNoTaskAccepts(t *testing.T) {
	t.Parallel()
	// Arrange - the context's task is archived, and the trigger doesn't take
	// the follow-up.
	h := harness.New(t, nil)
	def := a2aAgent("fixer")
	def.Triggers[0].Conditions = []*gritzv1.RuleCondition{{Attr: "body", Op: "contains", Value: "please"}}
	agent := h.Org.CreateAgent(&gritzv1.CreateAgentRequest{Agent: def})
	a := h.Org.A2AAgent(agent.Id, h.Org.CreateKey(&gritzv1.CreateKeyRequest{Name: "client"}).Token)
	created := decode[a2aserver.SendMessageResponse](t, a.Call("SendMessage", textMessage("c-1", "", "Fix the bug, please.")))
	tasks := h.Org.ListTasks(&gritzv1.ListTasksRequest{})
	assert.Assert(t, cmp.Len(tasks, 1))
	h.Org.CancelTask(&gritzv1.CancelTaskRequest{Id: tasks[0].Id})
	h.Org.ArchiveTask(&gritzv1.ArchiveTaskRequest{Id: tasks[0].Id})

	// Act
	resp := a.Call("SendMessage", textMessage("", created.Task.ID, "Any news?"))

	// Assert
	assert.Equal(t, resp.Error.Code, a2aserver.CodeInternalError)
	assert.Assert(t, cmp.Len(h.Org.ListExternalEvents(&gritzv1.ListExternalEventsRequest{}), 1))
	assert.DeepEqual(t,
		decode[a2aserver.Task](t, a.Call("GetTask", a2aserver.GetTaskRequest{ID: created.Task.ID})),
		created.Task,
	)
}

// TestA2ACancelTask cancels an a2atask: the cancel reaches the context's task
// without waking it, and a second cancel is refused.
func TestA2ACancelTask(t *testing.T) {
	t.Parallel()
	// Arrange
	h := harness.New(t, nil)
	agent := h.Org.CreateAgent(&gritzv1.CreateAgentRequest{Agent: a2aAgent("fixer")})
	a := h.Org.A2AAgent(agent.Id, h.Org.CreateKey(&gritzv1.CreateKeyRequest{Name: "client"}).Token)
	created := decode[a2aserver.SendMessageResponse](t, a.Call("SendMessage", textMessage("c-1", "", "Fix the bug.")))
	tasks := h.Org.ListTasks(&gritzv1.ListTasksRequest{})
	assert.Assert(t, cmp.Len(tasks, 1))

	// Act
	resp := a.Call("CancelTask", a2aserver.CancelTaskRequest{ID: created.Task.ID})

	// Assert
	assert.DeepEqual(t,
		decode[a2aserver.Task](t, resp),
		a2aserver.Task{ID: created.Task.ID, ContextID: "c-1", Status: a2aserver.TaskStatus{State: "TASK_STATE_CANCELED"}},
		ignoreTimestamp,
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
				Details:     map[string]string{"a2a_task_id": created.Task.ID, "context_id": "c-1"},
				Source:      "a2a",
				Type:        "cancel",
			}},
		},
		protocmp.Transform(),
		protocmp.IgnoreFields(&gritzv1.Event{}, "id", "created_at"),
	)

	// Act - again.
	resp = a.Call("CancelTask", a2aserver.CancelTaskRequest{ID: created.Task.ID})

	// Assert
	assert.DeepEqual(t, resp.Error, &a2aserver.Error{
		Code:    -32002,
		Message: "Task is in a terminal state and cannot be canceled",
		Data:    []a2aserver.ErrorInfo{{Type: "type.googleapis.com/google.rpc.ErrorInfo", Reason: "TASK_NOT_CANCELABLE", Domain: "a2a-protocol.org"}},
	})

	// Act - a message to the canceled a2atask.
	resp = a.Call("SendMessage", textMessage("", created.Task.ID, "Never mind."))

	// Assert
	assert.Equal(t, resp.Error.Code, a2aserver.CodeUnsupportedOperation)
	assert.Equal(t, resp.Error.Data[0].Reason, "UNSUPPORTED_OPERATION")
	assert.Assert(t, cmp.Len(h.Org.ListExternalEvents(&gritzv1.ListExternalEventsRequest{}), 2))
}

// TestA2AGetTask_OtherAgent asserts an a2atask is found only under its own
// agent's path.
func TestA2AGetTask_OtherAgent(t *testing.T) {
	t.Parallel()
	// Arrange
	h := harness.New(t, nil)
	token := h.Org.CreateKey(&gritzv1.CreateKeyRequest{Name: "client"}).Token
	fixer := h.Org.A2AAgent(h.Org.CreateAgent(&gritzv1.CreateAgentRequest{Agent: a2aAgent("fixer")}).Id, token)
	reviewer := h.Org.A2AAgent(h.Org.CreateAgent(&gritzv1.CreateAgentRequest{Agent: a2aAgent("reviewer")}).Id, token)
	created := decode[a2aserver.SendMessageResponse](t, fixer.Call("SendMessage", textMessage("c-1", "", "Fix the bug.")))

	// Act
	resp := reviewer.Call("GetTask", a2aserver.GetTaskRequest{ID: created.Task.ID})

	// Assert
	assert.Equal(t, resp.Error.Code, a2aserver.CodeTaskNotFound)
}

// TestA2AScopes asserts SendMessage and CancelTask need event.create, and
// GetTask event.read.
func TestA2AScopes(t *testing.T) {
	t.Parallel()
	// Arrange
	h := harness.New(t, nil)
	agent := h.Org.CreateAgent(&gritzv1.CreateAgentRequest{Agent: a2aAgent("fixer")})
	writer := h.Org.A2AAgent(agent.Id, h.Org.CreateKey(&gritzv1.CreateKeyRequest{Name: "client"}).Token)
	created := decode[a2aserver.SendMessageResponse](t, writer.Call("SendMessage", textMessage("c-1", "", "Fix the bug.")))
	reader := h.Org.A2AAgent(agent.Id, h.Org.CreateScopedKey(authscope.Scopes{authscope.New(authscope.OpEventRead)}).Token)
	header := http.Header{"A2A-Version": {"1.0"}}

	// Act
	get := reader.Call("GetTask", a2aserver.GetTaskRequest{ID: created.Task.ID})
	send := reader.Post(header, `{"jsonrpc":"2.0","id":1,"method":"SendMessage","params":{"message":{"messageId":"m","role":"ROLE_USER","parts":[{"text":"hi"}]}}}`)
	cancel := reader.Post(header, fmt.Sprintf(`{"jsonrpc":"2.0","id":1,"method":"CancelTask","params":{"id":%q}}`, created.Task.ID))

	// Assert
	assert.Equal(t, decode[a2aserver.Task](t, get).ID, created.Task.ID)
	assert.Equal(t, send.StatusCode, http.StatusForbidden)
	assert.Equal(t, cancel.StatusCode, http.StatusForbidden)
}

// TestA2AErrors asserts the JSON-RPC and A2A errors of requests the endpoint
// refuses before routing anything.
func TestA2AErrors(t *testing.T) {
	t.Parallel()
	h := harness.New(t, nil)
	agent := h.Org.CreateAgent(&gritzv1.CreateAgentRequest{Agent: a2aAgent("fixer")})
	a := h.Org.A2AAgent(agent.Id, h.Org.CreateKey(&gritzv1.CreateKeyRequest{Name: "client"}).Token)
	v1 := http.Header{"A2A-Version": {"1.0"}}
	errorInfo := func(reason string) []a2aserver.ErrorInfo {
		return []a2aserver.ErrorInfo{{Type: "type.googleapis.com/google.rpc.ErrorInfo", Reason: reason, Domain: "a2a-protocol.org"}}
	}
	tests := []struct {
		name   string
		header http.Header
		body   string
		want   string
		code   int
		data   []a2aserver.ErrorInfo
	}{
		{
			name: "no version is 0.3",
			body: `{"jsonrpc":"2.0","id":"a","method":"GetTask","params":{"id":"x"}}`,
			want: `"a"`, code: -32009, data: errorInfo("VERSION_NOT_SUPPORTED"),
		},
		{
			name: "version 0.3", header: http.Header{"A2A-Version": {"0.3"}},
			body: `{"jsonrpc":"2.0","id":"a","method":"GetTask","params":{"id":"x"}}`,
			want: `"a"`, code: -32009, data: errorInfo("VERSION_NOT_SUPPORTED"),
		},
		{
			name: "parse error", header: v1,
			body: `{"jsonrpc":`,
			want: `null`, code: -32700,
		},
		{
			name: "not JSON-RPC 2.0", header: v1,
			body: `{"jsonrpc":"1.0","id":2,"method":"GetTask"}`,
			want: `2`, code: -32600,
		},
		{
			name: "unknown method", header: v1,
			body: `{"jsonrpc":"2.0","id":3,"method":"message/send","params":{}}`,
			want: `3`, code: -32601,
		},
		{
			name: "streaming", header: v1,
			body: `{"jsonrpc":"2.0","id":4,"method":"SendStreamingMessage","params":{}}`,
			want: `4`, code: -32004, data: errorInfo("UNSUPPORTED_OPERATION"),
		},
		{
			name: "list tasks", header: v1,
			body: `{"jsonrpc":"2.0","id":4,"method":"ListTasks","params":{}}`,
			want: `4`, code: -32004, data: errorInfo("UNSUPPORTED_OPERATION"),
		},
		{
			name: "push notification config", header: v1,
			body: `{"jsonrpc":"2.0","id":5,"method":"CreateTaskPushNotificationConfig","params":{}}`,
			want: `5`, code: -32003, data: errorInfo("PUSH_NOTIFICATION_NOT_SUPPORTED"),
		},
		{
			name: "extended card", header: v1,
			body: `{"jsonrpc":"2.0","id":6,"method":"GetExtendedAgentCard"}`,
			want: `6`, code: -32007, data: errorInfo("EXTENDED_AGENT_CARD_NOT_CONFIGURED"),
		},
		{
			name: "file part", header: v1,
			body: `{"jsonrpc":"2.0","id":7,"method":"SendMessage","params":{"message":{"messageId":"m","role":"ROLE_USER","parts":[{"text":"see"},{"url":"https://example.com/a.png"}]}}}`,
			want: `7`, code: -32005, data: errorInfo("CONTENT_TYPE_NOT_SUPPORTED"),
		},
		{
			name: "data part", header: v1,
			body: `{"jsonrpc":"2.0","id":7,"method":"SendMessage","params":{"message":{"messageId":"m","role":"ROLE_USER","parts":[{"data":{"invocationType":"x"}}]}}}`,
			want: `7`, code: -32005, data: errorInfo("CONTENT_TYPE_NOT_SUPPORTED"),
		},
		{
			name: "malformed context ID", header: v1,
			body: `{"jsonrpc":"2.0","id":8,"method":"SendMessage","params":{"message":{"messageId":"m","contextId":"a/b","role":"ROLE_USER","parts":[{"text":"hi"}]}}}`,
			want: `8`, code: -32602,
		},
		{
			name: "no parts", header: v1,
			body: `{"jsonrpc":"2.0","id":8,"method":"SendMessage","params":{"message":{"messageId":"m","role":"ROLE_USER","parts":[]}}}`,
			want: `8`, code: -32602,
		},
		{
			name: "agent role", header: v1,
			body: `{"jsonrpc":"2.0","id":8,"method":"SendMessage","params":{"message":{"messageId":"m","role":"ROLE_AGENT","parts":[{"text":"hi"}]}}}`,
			want: `8`, code: -32602,
		},
		{
			name: "no params", header: v1,
			body: `{"jsonrpc":"2.0","id":8,"method":"GetTask"}`,
			want: `8`, code: -32602,
		},
		{
			name: "task ID not a UUID", header: v1,
			body: `{"jsonrpc":"2.0","id":9,"method":"GetTask","params":{"id":"x"}}`,
			want: `9`, code: -32001, data: errorInfo("TASK_NOT_FOUND"),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			resp := a.Post(tt.header, tt.body)

			// Assert
			assert.Equal(t, resp.StatusCode, http.StatusOK)
			var got a2aserver.Response
			assert.NilError(t, json.Unmarshal([]byte(resp.Body), &got))
			assert.Equal(t, string(got.ID), tt.want)
			assert.Assert(t, got.Error != nil, "result: %s", got.Result)
			assert.Equal(t, got.Error.Code, tt.code)
			assert.DeepEqual(t, got.Error.Data, tt.data)
		})
	}
	assert.Assert(t, cmp.Len(h.Org.ListTasks(&gritzv1.ListTasksRequest{}), 0))
}
