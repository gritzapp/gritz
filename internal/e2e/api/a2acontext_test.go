package api_test

import (
	"errors"
	"fmt"
	"net/http"
	"sync"
	"testing"

	"connectrpc.com/connect"
	"github.com/a2aproject/a2a-go/v2/a2a"
	"github.com/google/uuid"
	"github.com/gritzapp/gritz/internal/e2e/harness"
	"github.com/gritzapp/gritz/internal/model"
	gritzv1 "github.com/gritzapp/gritz/internal/proto/gritz/v1"
	"github.com/gritzapp/gritz/internal/x/cmpx"
	"google.golang.org/protobuf/testing/protocmp"
	"gotest.tools/v3/assert"
	"gotest.tools/v3/assert/cmp"
)

// TestTaskContextID asserts every task has a context ID of its own, however
// it was created, and keeps it through whatever happens to the task.
func TestTaskContextID(t *testing.T) {
	t.Parallel()
	// Arrange - a task a user created, one an outside A2A client's message
	// created, and one a task's message created.
	h := harness.New(t, nil)
	worker := h.Org.CreateAgent(&gritzv1.CreateAgentRequest{Agent: &gritzv1.Agent{
		Name: "worker", Workspace: harness.DefaultWorkspace, Runner: harness.DefaultRunner, A2A: true,
	}})
	orchestrator := h.Org.CreateAgent(&gritzv1.CreateAgentRequest{Agent: &gritzv1.Agent{
		Name: "orchestrator", Workspace: harness.DefaultWorkspace, Runner: harness.DefaultRunner, A2AAgents: []int64{worker.Id},
	}})
	byUser := h.Org.CreateTask(&gritzv1.CreateTaskRequest{Name: "By a user", AgentId: orchestrator.Id})
	outside := h.Org.A2AAgent(worker.Id, h.Org.CreateKey(&gritzv1.CreateKeyRequest{Name: "client"}).Token)
	byClient := outside.SendMessage(&a2a.SendMessageRequest{Message: &a2a.Message{
		ID: "m-1", Role: a2a.MessageRoleUser, Parts: a2a.ContentParts{a2a.NewTextPart("Fix the bug.")},
	}})
	token := h.Org.CreateTaskToken(&gritzv1.CreateTaskTokenRequest{TaskId: byUser.ID})
	byTask, err := token.Client.SendA2AMessage(t.Context(), &gritzv1.SendA2AMessageRequest{
		TaskId: byUser.ID, AgentId: worker.Id, Text: "Review PR 7.",
	})
	assert.NilError(t, err)

	// Act
	tasks := h.Org.ListTasks(&gritzv1.ListTasksRequest{})

	// Assert - three tasks, each with a UUID of its own, which is the
	// context ID the message that created it was answered with.
	assert.Assert(t, cmp.Len(tasks, 3))
	contexts := map[string]int64{}
	for _, task := range tasks {
		_, err := uuid.Parse(task.ContextId)
		assert.NilError(t, err, "task %d: context ID %q", task.Id, task.ContextId)
		contexts[task.ContextId] = task.Id
	}
	assert.Assert(t, cmp.Len(contexts, 3))
	assert.Equal(t, contexts[byTask.A2ATask.ContextId], byTask.A2ATask.TaskId)
	clientTask, ok := contexts[byClient.ContextID]
	assert.Assert(t, ok, "context %q of the client's a2atask is no task's", byClient.ContextID)
	assert.Assert(t, clientTask != byUser.ID && clientTask != byTask.A2ATask.TaskId)

	// Act - the user's task is renamed, cancelled, archived and unarchived.
	before := h.Org.GetTask(&gritzv1.GetTaskRequest{Id: byUser.ID}).ContextId
	h.Org.UpdateTask(&gritzv1.UpdateTaskRequest{Id: byUser.ID, Name: "Renamed"})
	h.Org.CancelTask(&gritzv1.CancelTaskRequest{Id: byUser.ID})
	h.Org.ArchiveTask(&gritzv1.ArchiveTaskRequest{Id: byUser.ID})
	_, err = h.Org.Client.UnarchiveTask(t.Context(), &gritzv1.UnarchiveTaskRequest{Id: byUser.ID})

	// Assert - its context ID is the same.
	assert.NilError(t, err)
	assert.Equal(t, h.Org.GetTask(&gritzv1.GetTaskRequest{Id: byUser.ID}).ContextId, before)
}

// TestGetA2AAddress asserts a task learns its own context ID and what an
// outside client needs to reach it, with its own token.
func TestGetA2AAddress(t *testing.T) {
	t.Parallel()
	// Arrange - a task of a published agent, and one of an agent that
	// isn't.
	h := harness.New(t, nil)
	published := h.Org.CreateAgent(&gritzv1.CreateAgentRequest{Agent: &gritzv1.Agent{
		Name: "published", Workspace: harness.DefaultWorkspace, Runner: harness.DefaultRunner, A2A: true,
	}})
	reachable := h.Org.CreateTask(&gritzv1.CreateTaskRequest{Name: "Reachable", AgentId: published.Id})
	internal := h.Org.CreateTask(&gritzv1.CreateTaskRequest{Name: "Internal"})
	reachableToken := h.Org.CreateTaskToken(&gritzv1.CreateTaskTokenRequest{TaskId: reachable.ID})
	internalToken := h.Org.CreateTaskToken(&gritzv1.CreateTaskTokenRequest{TaskId: internal.ID})

	// Act
	got, err := reachableToken.Client.GetA2AAddress(t.Context(), &gritzv1.GetA2AAddressRequest{TaskId: reachable.ID})

	// Assert - its context ID, and its agent's endpoint and card, which are
	// the ones the agent is served at.
	assert.NilError(t, err)
	endpoint := h.Org.A2AAgent(published.Id, "")
	assert.DeepEqual(t,
		got,
		&gritzv1.GetA2AAddressResponse{
			ContextId: h.Org.GetTask(&gritzv1.GetTaskRequest{Id: reachable.ID}).ContextId,
			A2A:       true,
			Url:       endpoint.URL,
			CardUrl:   endpoint.CardURL,
		},
		protocmp.Transform(),
	)
	assert.Equal(t, endpoint.Card().StatusCode, http.StatusOK)

	// Act - the task of the agent with A2A off.
	got, err = internalToken.Client.GetA2AAddress(t.Context(), &gritzv1.GetA2AAddressRequest{TaskId: internal.ID})

	// Assert - a context ID, and nothing for an outside client.
	assert.NilError(t, err)
	assert.DeepEqual(t,
		got,
		&gritzv1.GetA2AAddressResponse{ContextId: h.Org.GetTask(&gritzv1.GetTaskRequest{Id: internal.ID}).ContextId},
		protocmp.Transform(),
	)

	// Act - a task asks for another task's address.
	_, err = internalToken.Client.GetA2AAddress(t.Context(), &gritzv1.GetA2AAddressRequest{TaskId: reachable.ID})

	// Assert
	assert.Equal(t, connect.CodeOf(err), connect.CodePermissionDenied)
}

// TestA2ASendMessage_TaskContext asserts an outside client's message with
// the context ID of a task a user created starts an a2atask on that task.
func TestA2ASendMessage_TaskContext(t *testing.T) {
	t.Parallel()
	// Arrange - a task a user created, of a published agent with a prompt.
	h := harness.New(t, nil)
	agent := h.Org.CreateAgent(&gritzv1.CreateAgentRequest{Agent: &gritzv1.Agent{
		Name: "fixer", Workspace: harness.DefaultWorkspace, Runner: harness.DefaultRunner, Prompt: "Fix what the client asks for.", A2A: true,
	}})
	task := h.Org.CreateTask(&gritzv1.CreateTaskRequest{Name: "By a user", AgentId: agent.Id})
	contextID := h.Org.GetTask(&gritzv1.GetTaskRequest{Id: task.ID}).ContextId
	a := h.Org.A2AAgent(agent.Id, h.Org.CreateKey(&gritzv1.CreateKeyRequest{Name: "client"}).Token)

	// Act - twice.
	first, err := a.Client.SendMessage(t.Context(), &a2a.SendMessageRequest{Message: &a2a.Message{
		ID: "m-1", ContextID: contextID, Role: a2a.MessageRoleUser, Parts: a2a.ContentParts{a2a.NewTextPart("Fix the bug.")},
	}})
	assert.NilError(t, err)
	second, err := a.Client.SendMessage(t.Context(), &a2a.SendMessageRequest{Message: &a2a.Message{
		ID: "m-2", ContextID: contextID, Role: a2a.MessageRoleUser, Parts: a2a.ContentParts{a2a.NewTextPart("Fix the tests too.")},
	}})

	// Assert - two a2atasks in the task's context, on the task, and no other
	// task. The task has the client's messages, and not the agent's prompt
	// again.
	assert.NilError(t, err)
	assert.Assert(t, cmp.Len(h.Org.ListTasks(&gritzv1.ListTasksRequest{}), 1))
	a2aTasks, err := h.Org.Client.ListA2ATasks(t.Context(), &gritzv1.ListA2ATasksRequest{ContextId: contextID})
	assert.NilError(t, err)
	firstID, secondID := string(first.(*a2a.Task).ID), string(second.(*a2a.Task).ID)
	assert.DeepEqual(t,
		a2aTasks.A2ATasks,
		[]*gritzv1.A2ATask{
			{Id: secondID, AgentId: agent.Id, ContextId: contextID, TaskId: task.ID, FirstMessage: "Fix the tests too.", State: gritzv1.A2ATaskState_A2A_TASK_STATE_WORKING},
			{Id: firstID, AgentId: agent.Id, ContextId: contextID, TaskId: task.ID, FirstMessage: "Fix the bug.", State: gritzv1.A2ATaskState_A2A_TASK_STATE_WORKING},
		},
		protocmp.Transform(),
		protocmp.IgnoreFields(&gritzv1.A2ATask{}, "created_at", "updated_at"),
	)
	assert.DeepEqual(t,
		h.Org.ListEventsByTask(&gritzv1.ListEventsByTaskRequest{TaskId: task.ID, Types: []string{model.EventTypeMessage}, PageSize: 200}),
		[]*gritzv1.Event{
			{TaskId: task.ID, Payload: &gritzv1.Event_Message{Message: &gritzv1.MessagePayload{
				Text: "Fix the bug.", Actor: &gritzv1.Actor{Kind: model.ActorKindA2A},
				Details: map[string]string{"a2a_task_id": firstID, "context_id": contextID},
			}}},
			{TaskId: task.ID, Payload: &gritzv1.Event_Message{Message: &gritzv1.MessagePayload{
				Text: "Fix the tests too.", Actor: &gritzv1.Actor{Kind: model.ActorKindA2A},
				Details: map[string]string{"a2a_task_id": secondID, "context_id": contextID},
			}}},
		},
		protocmp.Transform(),
		protocmp.IgnoreFields(&gritzv1.Event{}, "id", "created_at", "wake"),
	)
}

// TestA2ASendMessage_ContextNotFound asserts an outside client's message
// with a context ID that isn't an unarchived task of the agent is rejected,
// with one answer for every reason, and creates nothing.
func TestA2ASendMessage_ContextNotFound(t *testing.T) {
	t.Parallel()
	// Arrange - a published agent with an archived task, a task of another
	// published agent of the org, and a task of another org's published
	// agent.
	h := harness.New(t, nil)
	agent := h.Org.CreateAgent(&gritzv1.CreateAgentRequest{Agent: &gritzv1.Agent{
		Name: "fixer", Workspace: harness.DefaultWorkspace, Runner: harness.DefaultRunner, A2A: true,
	}})
	otherAgent := h.Org.CreateAgent(&gritzv1.CreateAgentRequest{Agent: &gritzv1.Agent{
		Name: "reviewer", Workspace: harness.DefaultWorkspace, Runner: harness.DefaultRunner, A2A: true,
	}})
	archived := h.Org.CreateTask(&gritzv1.CreateTaskRequest{Name: "Archived", AgentId: agent.Id})
	h.Org.CancelTask(&gritzv1.CancelTaskRequest{Id: archived.ID})
	h.Org.ArchiveTask(&gritzv1.ArchiveTaskRequest{Id: archived.ID})
	otherAgents := h.Org.CreateTask(&gritzv1.CreateTaskRequest{Name: "Another agent's", AgentId: otherAgent.Id})
	otherOrg := h.Server.CreateOrg()
	theirAgent := otherOrg.CreateAgent(&gritzv1.CreateAgentRequest{Agent: &gritzv1.Agent{
		Name: "theirs", Workspace: harness.DefaultWorkspace, Runner: harness.DefaultRunner, A2A: true,
	}})
	otherOrgs := otherOrg.CreateTask(&gritzv1.CreateTaskRequest{Name: "Another org's", AgentId: theirAgent.Id})
	a := h.Org.A2AAgent(agent.Id, h.Org.CreateKey(&gritzv1.CreateKeyRequest{Name: "client"}).Token)
	tests := []struct {
		name      string
		contextID string
	}{
		{"unknown", uuid.NewString()},
		{"not a UUID", "c-1"},
		{"another agent's task", h.Org.GetTask(&gritzv1.GetTaskRequest{Id: otherAgents.ID}).ContextId},
		{"another org's task", otherOrg.GetTask(&gritzv1.GetTaskRequest{Id: otherOrgs.ID}).ContextId},
		{"an archived task", h.Org.GetTask(&gritzv1.GetTaskRequest{Id: archived.ID}).ContextId},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			_, err := a.Client.SendMessage(t.Context(), &a2a.SendMessageRequest{Message: &a2a.Message{
				ID: "m-1", ContextID: tt.contextID, Role: a2a.MessageRoleUser, Parts: a2a.ContentParts{a2a.NewTextPart("Fix the bug.")},
			}})

			// Assert - the same error, whatever the reason.
			assert.Assert(t, errors.Is(err, a2a.ErrInvalidParams), "%v", err)
			assert.ErrorContains(t, err, "message.contextId is not a context of this agent: leave it out to start a new one")
		})
	}

	// Assert - no message made an a2atask or a task, in either org.
	got, err := h.Org.Client.ListA2ATasks(t.Context(), &gritzv1.ListA2ATasksRequest{})
	assert.NilError(t, err)
	assert.Assert(t, cmp.Len(got.A2ATasks, 0))
	assert.Assert(t, cmp.Len(h.Org.ListTasks(&gritzv1.ListTasksRequest{Archived: true}), 2))
	theirs, err := otherOrg.Client.ListA2ATasks(t.Context(), &gritzv1.ListA2ATasksRequest{})
	assert.NilError(t, err)
	assert.Assert(t, cmp.Len(theirs.A2ATasks, 0))
	assert.Assert(t, cmp.Len(otherOrg.ListTasks(&gritzv1.ListTasksRequest{}), 1))
}

// TestA2ASendMessage_A2AOff asserts turning an agent's A2A off puts its
// existing tasks out of an outside client's reach: through its own endpoint,
// which is gone, and through another agent's.
func TestA2ASendMessage_A2AOff(t *testing.T) {
	t.Parallel()
	// Arrange - a task of a published agent, which an outside client has
	// reached, and then the agent's A2A turned off.
	h := harness.New(t, nil)
	agent := h.Org.CreateAgent(&gritzv1.CreateAgentRequest{Agent: &gritzv1.Agent{
		Name: "fixer", Workspace: harness.DefaultWorkspace, Runner: harness.DefaultRunner, A2A: true,
	}})
	published := h.Org.CreateAgent(&gritzv1.CreateAgentRequest{Agent: &gritzv1.Agent{
		Name: "reviewer", Workspace: harness.DefaultWorkspace, Runner: harness.DefaultRunner, A2A: true,
	}})
	task := h.Org.CreateTask(&gritzv1.CreateTaskRequest{Name: "By a user", AgentId: agent.Id})
	contextID := h.Org.GetTask(&gritzv1.GetTaskRequest{Id: task.ID}).ContextId
	key := h.Org.CreateKey(&gritzv1.CreateKeyRequest{Name: "client"}).Token
	a := h.Org.A2AAgent(agent.Id, key)
	a.SendMessage(&a2a.SendMessageRequest{Message: &a2a.Message{
		ID: "m-1", ContextID: contextID, Role: a2a.MessageRoleUser, Parts: a2a.ContentParts{a2a.NewTextPart("Fix the bug.")},
	}})
	agent.A2A = false
	_, err := h.Org.Client.UpdateAgent(t.Context(), &gritzv1.UpdateAgentRequest{Agent: agent})
	assert.NilError(t, err)

	// Act - the same message again, to the agent's endpoint.
	off := a.Post(http.Header{"A2A-Version": {"1.0"}}, fmt.Sprintf(
		`{"jsonrpc":"2.0","id":1,"method":"SendMessage","params":{"message":{"messageId":"m-2","contextId":%q,"role":"ROLE_USER","parts":[{"text":"Fix the tests too."}]}}}`, contextID))

	// Assert - the agent has no endpoint.
	assert.Equal(t, off.StatusCode, http.StatusNotFound)

	// Act - and to a published agent's endpoint.
	_, err = h.Org.A2AAgent(published.Id, key).Client.SendMessage(t.Context(), &a2a.SendMessageRequest{Message: &a2a.Message{
		ID: "m-3", ContextID: contextID, Role: a2a.MessageRoleUser, Parts: a2a.ContentParts{a2a.NewTextPart("Fix the tests too.")},
	}})

	// Assert - the context is no context of that agent, and the task has
	// only the a2atask from before.
	assert.Assert(t, errors.Is(err, a2a.ErrInvalidParams), "%v", err)
	got, err := h.Org.Client.ListA2ATasks(t.Context(), &gritzv1.ListA2ATasksRequest{})
	assert.NilError(t, err)
	assert.DeepEqual(t,
		got.A2ATasks,
		[]*gritzv1.A2ATask{{TaskId: task.ID, ContextId: contextID, FirstMessage: "Fix the bug."}},
		protocmp.Transform(),
		cmpx.OnlyProtoFields(&gritzv1.A2ATask{}, "task_id", "context_id", "first_message"),
	)
	assert.Assert(t, cmp.Len(h.Org.ListTasks(&gritzv1.ListTasksRequest{}), 1))
}

// TestSendA2AMessage_Context asserts a task sends work to another task of
// its org with nothing but the context ID: the task is of an agent its own
// agent doesn't list and that has A2A off, and a user created it.
func TestSendA2AMessage_Context(t *testing.T) {
	t.Parallel()
	// Arrange - a caller whose agent lists no agent, and a user's task of
	// another agent.
	h := harness.New(t, nil)
	worker := h.Org.CreateAgent(&gritzv1.CreateAgentRequest{Agent: &gritzv1.Agent{
		Name: "worker", Workspace: harness.DefaultWorkspace, Runner: harness.DefaultRunner,
	}})
	caller := h.Org.CreateTask(&gritzv1.CreateTaskRequest{Name: "Caller"})
	target := h.Org.CreateTask(&gritzv1.CreateTaskRequest{Name: "Target", AgentId: worker.Id})
	contextID := h.Org.GetTask(&gritzv1.GetTaskRequest{Id: target.ID}).ContextId
	token := h.Org.CreateTaskToken(&gritzv1.CreateTaskTokenRequest{TaskId: caller.ID})

	// Act
	resp, err := token.Client.SendA2AMessage(t.Context(), &gritzv1.SendA2AMessageRequest{
		TaskId: caller.ID, ContextId: contextID, Text: "Review PR 7.",
	})

	// Assert - an a2atask of the caller's on the target, a message on each
	// timeline that names the other task, and no new task.
	assert.NilError(t, err)
	assert.DeepEqual(t,
		resp.A2ATask,
		&gritzv1.A2ATask{
			Id:            resp.A2ATask.GetId(),
			AgentId:       worker.Id,
			ContextId:     contextID,
			TaskId:        target.ID,
			State:         gritzv1.A2ATaskState_A2A_TASK_STATE_WORKING,
			FirstMessage:  "Review PR 7.",
			CallerTaskId:  caller.ID,
			CallerAgentId: h.Org.DefaultAgent.Id,
		},
		protocmp.Transform(),
		protocmp.IgnoreFields(&gritzv1.A2ATask{}, "created_at", "updated_at"),
	)
	assert.Assert(t, cmp.Len(h.Org.ListTasks(&gritzv1.ListTasksRequest{}), 2))
	details := map[string]string{"a2a_task_id": resp.A2ATask.Id, "context_id": contextID}
	assert.DeepEqual(t,
		h.Org.ListEventsByTask(&gritzv1.ListEventsByTaskRequest{TaskId: target.ID, Types: []string{model.EventTypeMessage}, PageSize: 200}),
		[]*gritzv1.Event{{TaskId: target.ID, Payload: &gritzv1.Event_Message{Message: &gritzv1.MessagePayload{
			Text:    "Review PR 7.",
			Actor:   &gritzv1.Actor{Kind: model.ActorKindA2A, AgentId: h.Org.DefaultAgent.Id, TaskId: caller.ID},
			Details: details,
		}}}},
		protocmp.Transform(),
		protocmp.IgnoreFields(&gritzv1.Event{}, "id", "created_at", "wake"),
	)
	assert.DeepEqual(t,
		h.Org.ListEventsByTask(&gritzv1.ListEventsByTaskRequest{TaskId: caller.ID, Types: []string{model.EventTypeMessage}, PageSize: 200}),
		[]*gritzv1.Event{{TaskId: caller.ID, Payload: &gritzv1.Event_Message{Message: &gritzv1.MessagePayload{
			Text:    "Review PR 7.",
			Actor:   &gritzv1.Actor{Kind: model.ActorKindTask},
			To:      &gritzv1.Actor{Kind: model.ActorKindA2A, AgentId: worker.Id, TaskId: target.ID},
			Details: details,
		}}}},
		protocmp.Transform(),
		protocmp.IgnoreFields(&gritzv1.Event{}, "id", "created_at"),
	)

	// Act - the caller asks for a new task of the same agent.
	_, err = token.Client.SendA2AMessage(t.Context(), &gritzv1.SendA2AMessageRequest{
		TaskId: caller.ID, AgentId: worker.Id, Text: "Review PR 8.",
	})

	// Assert - its agent's list still decides that.
	assert.Equal(t, connect.CodeOf(err), connect.CodePermissionDenied)
}

// TestSendA2AMessage_ContextNotFound asserts a task's message with a
// context ID that isn't an unarchived task of its org is rejected, with one
// answer for every reason, and that a task can't send to itself.
func TestSendA2AMessage_ContextNotFound(t *testing.T) {
	t.Parallel()
	// Arrange - a caller, an archived task of its org, and another org's
	// task.
	h := harness.New(t, nil)
	caller := h.Org.CreateTask(&gritzv1.CreateTaskRequest{Name: "Caller"})
	archived := h.Org.CreateTask(&gritzv1.CreateTaskRequest{Name: "Archived"})
	h.Org.CancelTask(&gritzv1.CancelTaskRequest{Id: archived.ID})
	h.Org.ArchiveTask(&gritzv1.ArchiveTaskRequest{Id: archived.ID})
	otherOrg := h.Server.CreateOrg()
	otherOrgs := otherOrg.CreateTask(&gritzv1.CreateTaskRequest{Name: "Another org's"})
	token := h.Org.CreateTaskToken(&gritzv1.CreateTaskTokenRequest{TaskId: caller.ID})
	tests := []struct {
		name      string
		contextID string
		code      connect.Code
		message   string
	}{
		{"unknown", uuid.NewString(), connect.CodeNotFound, "no task that can be sent to has this context ID"},
		{"not a UUID", "c-1", connect.CodeNotFound, "no task that can be sent to has this context ID"},
		{"another org's task", otherOrg.GetTask(&gritzv1.GetTaskRequest{Id: otherOrgs.ID}).ContextId, connect.CodeNotFound, "no task that can be sent to has this context ID"},
		{"an archived task", h.Org.GetTask(&gritzv1.GetTaskRequest{Id: archived.ID}).ContextId, connect.CodeNotFound, "no task that can be sent to has this context ID"},
		{"its own", h.Org.GetTask(&gritzv1.GetTaskRequest{Id: caller.ID}).ContextId, connect.CodeInvalidArgument, "a task cannot send an A2A message to itself"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			_, err := token.Client.SendA2AMessage(t.Context(), &gritzv1.SendA2AMessageRequest{
				TaskId: caller.ID, ContextId: tt.contextID, Text: "Review PR 7.",
			})

			// Assert
			var cerr *connect.Error
			assert.Assert(t, errors.As(err, &cerr), "%v", err)
			assert.Equal(t, cerr.Code(), tt.code)
			assert.Equal(t, cerr.Message(), tt.message)
		})
	}

	// Assert - nothing was sent: no a2atask, no task, and no message on any
	// timeline.
	for _, org := range []*harness.Org{h.Org, otherOrg} {
		got, err := org.Client.ListA2ATasks(t.Context(), &gritzv1.ListA2ATasksRequest{})
		assert.NilError(t, err)
		assert.Assert(t, cmp.Len(got.A2ATasks, 0))
	}
	assert.Assert(t, cmp.Len(h.Org.ListTasks(&gritzv1.ListTasksRequest{Archived: true}), 2))
	assert.Assert(t, cmp.Len(h.Org.ListEventsByTask(&gritzv1.ListEventsByTaskRequest{TaskId: caller.ID, Types: []string{model.EventTypeMessage}}), 0))
}

// TestA2AContext_Ownership asserts knowing a context ID gives no access to
// the a2atasks others started in it: each of an outside client, a caller
// task and a second task that knows the context reads, continues and
// cancels only its own.
func TestA2AContext_Ownership(t *testing.T) {
	t.Parallel()
	// Arrange - a task of a published agent with two open a2atasks in its
	// context: an outside client's and a caller task's. A bystander task
	// knows the context ID too.
	h := harness.New(t, nil)
	agent := h.Org.CreateAgent(&gritzv1.CreateAgentRequest{Agent: &gritzv1.Agent{
		Name: "fixer", Workspace: harness.DefaultWorkspace, Runner: harness.DefaultRunner, A2A: true,
	}})
	target := h.Org.CreateTask(&gritzv1.CreateTaskRequest{Name: "Target", AgentId: agent.Id})
	contextID := h.Org.GetTask(&gritzv1.GetTaskRequest{Id: target.ID}).ContextId
	outside := h.Org.A2AAgent(agent.Id, h.Org.CreateKey(&gritzv1.CreateKeyRequest{Name: "client"}).Token)
	clients := outside.SendMessage(&a2a.SendMessageRequest{Message: &a2a.Message{
		ID: "m-1", ContextID: contextID, Role: a2a.MessageRoleUser, Parts: a2a.ContentParts{a2a.NewTextPart("Fix the bug.")},
	}})
	caller := h.Org.CreateTask(&gritzv1.CreateTaskRequest{Name: "Caller"})
	callerToken := h.Org.CreateTaskToken(&gritzv1.CreateTaskTokenRequest{TaskId: caller.ID})
	sent, err := callerToken.Client.SendA2AMessage(t.Context(), &gritzv1.SendA2AMessageRequest{
		TaskId: caller.ID, ContextId: contextID, Text: "Review PR 7.",
	})
	assert.NilError(t, err)
	callers := sent.A2ATask.Id
	bystander := h.Org.CreateTask(&gritzv1.CreateTaskRequest{Name: "Bystander"})
	bystanderToken := h.Org.CreateTaskToken(&gritzv1.CreateTaskTokenRequest{TaskId: bystander.ID})

	// Act - the outside client reads, continues and cancels the caller's
	// a2atask.
	_, getErr := outside.Client.GetTask(t.Context(), &a2a.GetTaskRequest{ID: a2a.TaskID(callers)})
	_, sendErr := outside.Client.SendMessage(t.Context(), &a2a.SendMessageRequest{Message: &a2a.Message{
		ID: "m-2", TaskID: a2a.TaskID(callers), ContextID: contextID, Role: a2a.MessageRoleUser, Parts: a2a.ContentParts{a2a.NewTextPart("Stop.")},
	}})
	_, cancelErr := outside.Client.CancelTask(t.Context(), &a2a.CancelTaskRequest{ID: a2a.TaskID(callers)})

	// Assert - it doesn't exist for the client.
	assert.Assert(t, errors.Is(getErr, a2a.ErrTaskNotFound), "%v", getErr)
	assert.Assert(t, errors.Is(sendErr, a2a.ErrTaskNotFound), "%v", sendErr)
	assert.Assert(t, errors.Is(cancelErr, a2a.ErrTaskNotFound), "%v", cancelErr)

	// Act - the caller, and then the bystander, continue and cancel
	// a2atasks that aren't theirs: the caller the client's, the bystander
	// both.
	tests := []struct {
		name    string
		token   *harness.TaskToken
		task    int64
		a2aTask string
	}{
		{"the caller, the client's", callerToken, caller.ID, string(clients.ID)},
		{"the bystander, the client's", bystanderToken, bystander.ID, string(clients.ID)},
		{"the bystander, the caller's", bystanderToken, bystander.ID, callers},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			_, sendErr := tt.token.Client.SendA2AMessage(t.Context(), &gritzv1.SendA2AMessageRequest{
				TaskId: tt.task, A2ATaskId: tt.a2aTask, ContextId: contextID, Text: "Stop.",
			})
			_, cancelErr := tt.token.Client.CancelA2ACall(t.Context(), &gritzv1.CancelA2ACallRequest{TaskId: tt.task, A2ATaskId: tt.a2aTask})

			// Assert
			assert.Equal(t, connect.CodeOf(sendErr), connect.CodeNotFound)
			assert.Equal(t, connect.CodeOf(cancelErr), connect.CodeNotFound)
		})
	}

	// Assert - both a2atasks are as their owners left them, and the target
	// got no other message.
	got, err := h.Org.Client.ListA2ATasks(t.Context(), &gritzv1.ListA2ATasksRequest{ContextId: contextID})
	assert.NilError(t, err)
	assert.DeepEqual(t,
		got.A2ATasks,
		[]*gritzv1.A2ATask{
			{Id: callers, State: gritzv1.A2ATaskState_A2A_TASK_STATE_WORKING, CallerTaskId: caller.ID},
			{Id: string(clients.ID), State: gritzv1.A2ATaskState_A2A_TASK_STATE_WORKING},
		},
		protocmp.Transform(),
		cmpx.OnlyProtoFields(&gritzv1.A2ATask{}, "id", "state", "caller_task_id"),
	)
	assert.Assert(t, cmp.Len(h.Org.ListEventsByTask(&gritzv1.ListEventsByTaskRequest{TaskId: target.ID, Types: []string{model.EventTypeMessage}}), 2))

	// Act - each owner continues its own.
	_, ownErr := callerToken.Client.SendA2AMessage(t.Context(), &gritzv1.SendA2AMessageRequest{TaskId: caller.ID, A2ATaskId: callers, Text: "Also PR 8."})
	_, clientErr := outside.Client.SendMessage(t.Context(), &a2a.SendMessageRequest{Message: &a2a.Message{
		ID: "m-3", TaskID: clients.ID, Role: a2a.MessageRoleUser, Parts: a2a.ContentParts{a2a.NewTextPart("And the tests.")},
	}})

	// Assert
	assert.NilError(t, ownErr)
	assert.NilError(t, clientErr)
}

// TestSendA2AMessage_Mutual has tasks that already exist send each other
// work by context ID at once, in both directions of every pair, so that
// senders lock the same two rows from either side. Nothing deadlocks: every
// message goes through and lands on the task it named.
func TestSendA2AMessage_Mutual(t *testing.T) {
	t.Parallel()
	// Arrange - three tasks of an agent that lists no agent.
	h := harness.New(t, nil)
	type peer struct {
		task      int64
		contextID string
		token     *harness.TaskToken
	}
	var peers []*peer
	for i := range 3 {
		task := h.Org.CreateTask(&gritzv1.CreateTaskRequest{Name: fmt.Sprintf("Peer %d", i)})
		peers = append(peers, &peer{
			task:      task.ID,
			contextID: h.Org.GetTask(&gritzv1.GetTaskRequest{Id: task.ID}).ContextId,
			token:     h.Org.CreateTaskToken(&gritzv1.CreateTaskTokenRequest{TaskId: task.ID}),
		})
	}
	const rounds = 8

	// Act - every task sends every other task a message, rounds times, all
	// at once, and each receiver completes what it was sent.
	var wg sync.WaitGroup
	errs := make(chan error, 1024)
	for _, from := range peers {
		for _, to := range peers {
			if from == to {
				continue
			}
			for round := range rounds {
				wg.Go(func() {
					resp, err := from.token.Client.SendA2AMessage(t.Context(), &gritzv1.SendA2AMessageRequest{
						TaskId: from.task, ContextId: to.contextID, Text: fmt.Sprintf("Round %d.", round),
					})
					if err != nil {
						errs <- fmt.Errorf("task %d to task %d: %w", from.task, to.task, err)
						return
					}
					if resp.A2ATask.TaskId != to.task {
						errs <- fmt.Errorf("task %d to task %d: landed on task %d", from.task, to.task, resp.A2ATask.TaskId)
						return
					}
					if _, err := to.token.Client.UpdateA2ATask(t.Context(), &gritzv1.UpdateA2ATaskRequest{
						TaskId: to.task, A2ATaskId: resp.A2ATask.Id, State: gritzv1.A2ATaskState_A2A_TASK_STATE_COMPLETED, Message: "Done.",
					}); err != nil {
						errs <- fmt.Errorf("task %d completes for task %d: %w", to.task, from.task, err)
					}
				})
			}
		}
	}
	wg.Wait()
	close(errs)

	// Assert - every send and report went through, each task served every
	// message sent to it, and no task was created.
	for err := range errs {
		t.Error(err)
	}
	if t.Failed() {
		t.FailNow()
	}
	for _, p := range peers {
		served, err := h.Org.Client.ListA2ATasks(t.Context(), &gritzv1.ListA2ATasksRequest{ContextId: p.contextID, PageSize: 100})
		assert.NilError(t, err)
		assert.Assert(t, cmp.Len(served.A2ATasks, 2*rounds))
		for _, a := range served.A2ATasks {
			assert.Equal(t, a.TaskId, p.task)
			assert.Equal(t, a.State, gritzv1.A2ATaskState_A2A_TASK_STATE_COMPLETED)
		}
	}
	assert.Assert(t, cmp.Len(h.Org.ListTasks(&gritzv1.ListTasksRequest{}), 3))
}

// TestA2AContext_ArchiveRace sends work to tasks by context ID while they
// are being archived, from an outside client and from a task. Each message
// is delivered or rejected, and never both or neither: one that went
// through left an a2atask the archive then failed, and one that was rejected
// left nothing.
func TestA2AContext_ArchiveRace(t *testing.T) {
	t.Parallel()
	// Arrange - cancelled tasks of a published agent, which can be
	// archived, and a caller task.
	h := harness.New(t, nil)
	agent := h.Org.CreateAgent(&gritzv1.CreateAgentRequest{Agent: &gritzv1.Agent{
		Name: "fixer", Workspace: harness.DefaultWorkspace, Runner: harness.DefaultRunner, A2A: true,
	}})
	outside := h.Org.A2AAgent(agent.Id, h.Org.CreateKey(&gritzv1.CreateKeyRequest{Name: "client"}).Token)
	caller := h.Org.CreateTask(&gritzv1.CreateTaskRequest{Name: "Caller"})
	token := h.Org.CreateTaskToken(&gritzv1.CreateTaskTokenRequest{TaskId: caller.ID})
	type target struct {
		task      int64
		contextID string
		sendErr   error
		archive   error
	}
	var targets []*target
	for i := range 16 {
		task := h.Org.CreateTask(&gritzv1.CreateTaskRequest{Name: fmt.Sprintf("Target %d", i), AgentId: agent.Id})
		h.Org.CancelTask(&gritzv1.CancelTaskRequest{Id: task.ID})
		targets = append(targets, &target{task: task.ID, contextID: h.Org.GetTask(&gritzv1.GetTaskRequest{Id: task.ID}).ContextId})
	}

	// Act - each target is sent a message and archived at once: the even
	// ones by the outside client, the odd ones by the caller task.
	var wg sync.WaitGroup
	for i, tg := range targets {
		wg.Go(func() {
			if i%2 == 0 {
				_, tg.sendErr = outside.Client.SendMessage(t.Context(), &a2a.SendMessageRequest{Message: &a2a.Message{
					ID: "m-1", ContextID: tg.contextID, Role: a2a.MessageRoleUser, Parts: a2a.ContentParts{a2a.NewTextPart("Fix the bug.")},
				}})
				return
			}
			_, tg.sendErr = token.Client.SendA2AMessage(t.Context(), &gritzv1.SendA2AMessageRequest{
				TaskId: caller.ID, ContextId: tg.contextID, Text: "Fix the bug.",
			})
		})
		wg.Go(func() {
			_, tg.archive = h.Org.Client.ArchiveTask(t.Context(), &gritzv1.ArchiveTaskRequest{Id: tg.task})
		})
	}
	wg.Wait()

	// Assert
	for i, tg := range targets {
		got, err := h.Org.Client.ListA2ATasks(t.Context(), &gritzv1.ListA2ATasksRequest{ContextId: tg.contextID})
		assert.NilError(t, err)
		archived := h.Org.GetTask(&gritzv1.GetTaskRequest{Id: tg.task}).Archived
		if tg.sendErr != nil {
			// Rejected: the archive came first, the error is the one for a
			// context that names no task, and nothing was written.
			if i%2 == 0 {
				assert.Assert(t, errors.Is(tg.sendErr, a2a.ErrInvalidParams), "target %d: %v", i, tg.sendErr)
			} else {
				assert.Equal(t, connect.CodeOf(tg.sendErr), connect.CodeNotFound, "target %d: %v", i, tg.sendErr)
			}
			assert.NilError(t, tg.archive)
			assert.Assert(t, archived)
			assert.Assert(t, cmp.Len(got.A2ATasks, 0))
			continue
		}
		// Delivered: the message came first and restarted the task, which
		// can't be archived while it is queued to run.
		assert.Assert(t, cmp.Len(got.A2ATasks, 1))
		assert.Equal(t, got.A2ATasks[0].TaskId, tg.task)
		assert.Equal(t, connect.CodeOf(tg.archive), connect.CodeFailedPrecondition, "target %d: %v", i, tg.archive)
		assert.Assert(t, !archived)
		assert.Equal(t, got.A2ATasks[0].State, gritzv1.A2ATaskState_A2A_TASK_STATE_WORKING)
	}
}
