package api_test

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"connectrpc.com/connect"
	"github.com/a2aproject/a2a-go/v2/a2a"
	"github.com/google/go-cmp/cmp/cmpopts"
	"github.com/google/uuid"
	"github.com/gritzapp/gritz/internal/e2e/harness"
	"github.com/gritzapp/gritz/internal/model"
	gritzv1 "github.com/gritzapp/gritz/internal/proto/gritz/v1"
	"github.com/gritzapp/gritz/internal/x/cmpx"
	"google.golang.org/protobuf/testing/protocmp"
	"gotest.tools/v3/assert"
	"gotest.tools/v3/assert/cmp"
)

// TestA2ACall is a whole conversation between a task and an agent that isn't
// published over A2A: the task lists the agents it may call and sends one a
// message, the agent's task asks a question that wakes the caller, the
// caller answers, the agent's task completes the work, which wakes the
// caller again, and the caller follows up in the same context. Both tasks'
// timelines have the conversation, each naming the other's agent and task.
func TestA2ACall(t *testing.T) {
	t.Parallel()
	// Arrange
	h := harness.New(t, nil)
	worker := h.Org.CreateAgent(&gritzv1.CreateAgentRequest{Agent: &gritzv1.Agent{
		Name:        "worker",
		Description: "Reviews pull requests.",
		Workspace:   harness.DefaultWorkspace,
		Runner:      harness.DefaultRunner,
		Prompt:      "You are the worker.",
	}})
	orchestrator := h.Org.CreateAgent(&gritzv1.CreateAgentRequest{Agent: &gritzv1.Agent{
		Name:      "orchestrator",
		Workspace: harness.DefaultWorkspace,
		Runner:    harness.DefaultRunner,
		A2AAgents: []int64{worker.Id},
	}})
	caller := h.Org.CreateTask(&gritzv1.CreateTaskRequest{Name: "Orchestrate", AgentId: orchestrator.Id})
	token := h.Org.CreateTaskToken(&gritzv1.CreateTaskTokenRequest{TaskId: caller.ID})

	// Act
	agents, err := token.Client.ListA2AAgents(t.Context(), &gritzv1.ListA2AAgentsRequest{TaskId: caller.ID})

	// Assert
	assert.NilError(t, err)
	assert.DeepEqual(t, agents.Agents, []*gritzv1.A2AAgent{{Id: worker.Id, Name: "worker", Description: "Reviews pull requests."}}, protocmp.Transform())

	// Act - the caller hands the worker work, while its own run goes on.
	h.Org.SubmitRunnerEvents(&gritzv1.SubmitRunnerEventsRequest{Events: []*gritzv1.RunnerEvent{{TaskId: caller.ID, Event: "started", Version: 1}}})
	sentResp, err := token.Client.SendA2AMessage(t.Context(), &gritzv1.SendA2AMessageRequest{TaskId: caller.ID, AgentId: worker.Id, Text: "Review PR 7."})
	assert.NilError(t, err)
	sent := sentResp.A2ATask

	// Assert - a working a2atask of the worker, started by the caller, on a
	// new gritz task of the worker that reads it as a message from the
	// caller's agent and task, after the agent's prompt.
	assert.DeepEqual(t,
		sent,
		&gritzv1.A2ATask{
			AgentId:       worker.Id,
			CallerTaskId:  caller.ID,
			CallerAgentId: orchestrator.Id,
			FirstMessage:  "Review PR 7.",
			State:         gritzv1.A2ATaskState_A2A_TASK_STATE_WORKING,
		},
		protocmp.Transform(),
		protocmp.IgnoreFields(&gritzv1.A2ATask{}, "id", "context_id", "task_id", "created_at", "updated_at"),
	)
	assert.Assert(t, sent.TaskId > caller.ID)
	callee := sent.TaskId
	assert.DeepEqual(t,
		h.Org.GetTask(&gritzv1.GetTaskRequest{Id: callee}),
		&gritzv1.Task{Id: callee, AgentId: worker.Id, Status: gritzv1.TaskStatus_PENDING, Version: 1},
		protocmp.Transform(),
		cmpx.OnlyProtoFields(&gritzv1.Task{}, "id", "agent_id", "status", "version"),
	)
	// The caller's entries carry the worker task's context ID; the worker
	// task's own don't.
	details := map[string]string{"a2a_task_id": sent.Id}
	received := map[string]string{"a2a_task_id": sent.Id}
	orchestratorActor := &gritzv1.Actor{Kind: model.ActorKindA2A, AgentId: orchestrator.Id, TaskId: caller.ID}
	workerActor := &gritzv1.Actor{Kind: model.ActorKindA2A, AgentId: worker.Id, TaskId: callee}
	self := &gritzv1.Actor{Kind: model.ActorKindTask}
	ignoreEventIDs := protocmp.IgnoreFields(&gritzv1.Event{}, "id", "created_at")
	message := func(task int64, wake bool, m *gritzv1.MessagePayload) *gritzv1.Event {
		return &gritzv1.Event{TaskId: task, Wake: wake, Payload: &gritzv1.Event_Message{Message: m}}
	}
	assert.DeepEqual(t,
		h.Org.ListEventsByTask(&gritzv1.ListEventsByTaskRequest{TaskId: callee, Types: []string{model.EventTypeMessage}, PageSize: 200}),
		[]*gritzv1.Event{
			message(callee, true, &gritzv1.MessagePayload{Text: "You are the worker.", Actor: &gritzv1.Actor{Kind: model.ActorKindRouter}}),
			message(callee, true, &gritzv1.MessagePayload{Text: "Review PR 7.", Actor: orchestratorActor, Details: received}),
		},
		protocmp.Transform(),
		ignoreEventIDs,
	)
	// The caller's timeline has what it sent, addressed to the worker's
	// task, and its run goes on undisturbed.
	assert.DeepEqual(t,
		h.Org.ListEventsByTask(&gritzv1.ListEventsByTaskRequest{TaskId: caller.ID, Types: []string{model.EventTypeMessage}, PageSize: 200}),
		[]*gritzv1.Event{
			message(caller.ID, false, &gritzv1.MessagePayload{Text: "Review PR 7.", Actor: self, To: workerActor, Details: details}),
		},
		protocmp.Transform(),
		ignoreEventIDs,
	)
	assert.DeepEqual(t,
		caller.Get(),
		&gritzv1.Task{Id: caller.ID, Status: gritzv1.TaskStatus_RUNNING, Command: gritzv1.TaskCommand_NONE, Version: 1},
		protocmp.Transform(),
		cmpx.OnlyProtoFields(&gritzv1.Task{}, "id", "status", "command", "version"),
	)

	// Act - the caller's run ends, and the worker's task runs and asks a
	// question.
	h.Org.SubmitRunnerEvents(&gritzv1.SubmitRunnerEventsRequest{Events: []*gritzv1.RunnerEvent{{TaskId: caller.ID, Event: "stopped", Version: 1}}})
	assert.Equal(t, caller.Get().Status, gritzv1.TaskStatus_COMPLETED)
	calleeToken := h.Org.CreateTaskToken(&gritzv1.CreateTaskTokenRequest{TaskId: callee})
	h.Org.SubmitRunnerEvents(&gritzv1.SubmitRunnerEventsRequest{Events: []*gritzv1.RunnerEvent{{TaskId: callee, Event: "started", Version: 1}}})
	_, err = calleeToken.Client.UpdateA2ATask(t.Context(), &gritzv1.UpdateA2ATaskRequest{
		TaskId: callee, A2ATaskId: sent.Id, State: gritzv1.A2ATaskState_A2A_TASK_STATE_INPUT_REQUIRED, Message: "Which repo?",
	})
	assert.NilError(t, err)

	// Assert - the caller is woken by the worker's question, as a message
	// from the worker's task.
	question := h.Org.WaitEvent(caller.ID, func(e *gritzv1.Event) bool {
		m := e.GetMessage()
		return m.GetActor().GetKind() == model.ActorKindA2A && m.GetDetails()["a2a_task_id"] == sent.Id && m.GetDetails()["state"] == "input-required"
	})
	asked := map[string]string{"a2a_task_id": sent.Id, "state": "input-required"}
	assert.DeepEqual(t,
		question,
		message(caller.ID, true, &gritzv1.MessagePayload{Text: "Which repo?", Actor: workerActor, Details: asked}),
		protocmp.Transform(),
		ignoreEventIDs,
	)
	assert.DeepEqual(t,
		caller.Get(),
		&gritzv1.Task{Id: caller.ID, Status: gritzv1.TaskStatus_PENDING, Command: gritzv1.TaskCommand_START, Version: 2},
		protocmp.Transform(),
		cmpx.OnlyProtoFields(&gritzv1.Task{}, "id", "status", "command", "version"),
	)

	// Act - the worker's run ends, and the caller's second run answers the
	// question and ends.
	h.Org.SubmitRunnerEvents(&gritzv1.SubmitRunnerEventsRequest{Events: []*gritzv1.RunnerEvent{{TaskId: callee, Event: "stopped", Version: 1}}})
	answered, err := token.Client.SendA2AMessage(t.Context(), &gritzv1.SendA2AMessageRequest{
		TaskId: caller.ID, A2ATaskId: sent.Id, Text: "gritzapp/gritz.",
	})
	h.Org.SubmitRunnerEvents(&gritzv1.SubmitRunnerEventsRequest{Events: []*gritzv1.RunnerEvent{
		{TaskId: caller.ID, Event: "started", Version: 2},
		{TaskId: caller.ID, Event: "stopped", Version: 2},
	}})

	// Assert - the same a2atask is working again, and the worker's task is
	// woken by the answer.
	assert.NilError(t, err)
	assert.DeepEqual(t,
		answered.A2ATask,
		&gritzv1.A2ATask{Id: sent.Id, TaskId: callee, CallerTaskId: caller.ID, State: gritzv1.A2ATaskState_A2A_TASK_STATE_WORKING},
		protocmp.Transform(),
		cmpx.OnlyProtoFields(&gritzv1.A2ATask{}, "id", "task_id", "caller_task_id", "state", "status_message"),
	)
	assert.DeepEqual(t,
		h.Org.GetTask(&gritzv1.GetTaskRequest{Id: callee}),
		&gritzv1.Task{Id: callee, Status: gritzv1.TaskStatus_PENDING, Command: gritzv1.TaskCommand_START, Version: 2},
		protocmp.Transform(),
		cmpx.OnlyProtoFields(&gritzv1.Task{}, "id", "status", "command", "version"),
	)

	// Act - the worker completes the work.
	_, err = calleeToken.Client.UpdateA2ATask(t.Context(), &gritzv1.UpdateA2ATaskRequest{
		TaskId: callee, A2ATaskId: sent.Id, State: gritzv1.A2ATaskState_A2A_TASK_STATE_COMPLETED, Message: "Looks good.",
	})
	assert.NilError(t, err)

	// Assert - the caller is woken again, with the result.
	h.Org.WaitEvent(caller.ID, func(e *gritzv1.Event) bool {
		m := e.GetMessage()
		return m.GetActor().GetKind() == model.ActorKindA2A && m.GetDetails()["a2a_task_id"] == sent.Id && m.GetDetails()["state"] == "completed"
	})
	assert.DeepEqual(t,
		caller.Get(),
		&gritzv1.Task{Id: caller.ID, Status: gritzv1.TaskStatus_PENDING, Command: gritzv1.TaskCommand_START, Version: 3},
		protocmp.Transform(),
		cmpx.OnlyProtoFields(&gritzv1.Task{}, "id", "status", "command", "version"),
	)
	// Both timelines have the whole conversation: on each, the task's own
	// messages are addressed to the other, and the other's come from it.
	// The caller was told of each report once, and has no a2a event.
	completed := map[string]string{"a2a_task_id": sent.Id, "state": "completed"}
	assert.DeepEqual(t,
		h.Org.ListEventsByTask(&gritzv1.ListEventsByTaskRequest{TaskId: caller.ID, Types: []string{model.EventTypeMessage, model.EventTypeExternal}, PageSize: 200}),
		[]*gritzv1.Event{
			message(caller.ID, false, &gritzv1.MessagePayload{Text: "Review PR 7.", Actor: self, To: workerActor, Details: details}),
			message(caller.ID, true, &gritzv1.MessagePayload{Text: "Which repo?", Actor: workerActor, Details: asked}),
			message(caller.ID, false, &gritzv1.MessagePayload{Text: "gritzapp/gritz.", Actor: self, To: workerActor, Details: details}),
			message(caller.ID, true, &gritzv1.MessagePayload{Text: "Looks good.", Actor: workerActor, Details: completed}),
		},
		protocmp.Transform(),
		ignoreEventIDs,
	)
	assert.DeepEqual(t,
		h.Org.ListEventsByTask(&gritzv1.ListEventsByTaskRequest{TaskId: callee, Types: []string{model.EventTypeMessage}, PageSize: 200}),
		[]*gritzv1.Event{
			message(callee, true, &gritzv1.MessagePayload{Text: "You are the worker.", Actor: &gritzv1.Actor{Kind: model.ActorKindRouter}}),
			message(callee, true, &gritzv1.MessagePayload{Text: "Review PR 7.", Actor: orchestratorActor, Details: received}),
			message(callee, false, &gritzv1.MessagePayload{Text: "Which repo?", Actor: self, To: orchestratorActor, Details: map[string]string{"a2a_task_id": sent.Id, "state": "input-required"}}),
			message(callee, true, &gritzv1.MessagePayload{Text: "gritzapp/gritz.", Actor: orchestratorActor, Details: received}),
			message(callee, false, &gritzv1.MessagePayload{Text: "Looks good.", Actor: self, To: orchestratorActor, Details: map[string]string{"a2a_task_id": sent.Id, "state": "completed"}}),
		},
		protocmp.Transform(),
		ignoreEventIDs,
	)

	// Act - the caller follows up in the context of the finished work.
	followUp, err := token.Client.SendA2AMessage(t.Context(), &gritzv1.SendA2AMessageRequest{
		TaskId: caller.ID, ContextId: sent.ContextId, Text: "Review PR 8 too.",
	})

	// Assert - a new a2atask, on the gritz task that did the earlier work.
	assert.NilError(t, err)
	assert.Assert(t, followUp.A2ATask.Id != sent.Id)
	assert.Equal(t, followUp.A2ATask.ContextId, sent.ContextId)
	assert.Equal(t, followUp.A2ATask.TaskId, callee)

	// Act - a user lists the work from either task.
	started, startedErr := h.Org.Client.ListA2ATasks(t.Context(), &gritzv1.ListA2ATasksRequest{CallerTaskId: caller.ID})
	served, servedErr := h.Org.Client.ListA2ATasks(t.Context(), &gritzv1.ListA2ATasksRequest{TaskId: callee})

	// Assert - both a2atasks, newest first, with their caller.
	want := []*gritzv1.A2ATask{
		{Id: followUp.A2ATask.Id, TaskId: callee, CallerTaskId: caller.ID},
		{Id: sent.Id, TaskId: callee, CallerTaskId: caller.ID},
	}
	assert.NilError(t, startedErr)
	assert.DeepEqual(t,
		started.A2ATasks,
		want,
		protocmp.Transform(),
		cmpx.OnlyProtoFields(&gritzv1.A2ATask{}, "id", "task_id", "caller_task_id"),
	)
	assert.NilError(t, servedErr)
	assert.DeepEqual(t,
		served.A2ATasks,
		want,
		protocmp.Transform(),
		cmpx.OnlyProtoFields(&gritzv1.A2ATask{}, "id", "task_id", "caller_task_id"),
	)
}

// TestListA2ATasks_Related lists, in one page and newest first, the a2atasks
// a task is on either side of, the one it started and the one it serves for
// another task, and no others.
func TestListA2ATasks_Related(t *testing.T) {
	t.Parallel()
	// Arrange - the worker is published and lists itself. The orchestrator's
	// task sends it work, and the worker's task that gets it sends work of
	// its own to the worker.
	h := harness.New(t, nil)
	worker := h.Org.DefaultAgent
	orchestrator := h.Org.CreateAgent(&gritzv1.CreateAgentRequest{Agent: &gritzv1.Agent{
		Name:      "orchestrator",
		Workspace: harness.DefaultWorkspace,
		Runner:    harness.DefaultRunner,
		A2AAgents: []int64{worker.Id},
	}})
	caller := h.Org.CreateTask(&gritzv1.CreateTaskRequest{Name: "Orchestrate", AgentId: orchestrator.Id})
	token := h.Org.CreateTaskToken(&gritzv1.CreateTaskTokenRequest{TaskId: caller.ID})
	worker.A2A = true
	worker.A2AAgents = []int64{worker.Id}
	_, err := h.Org.Client.UpdateAgent(t.Context(), &gritzv1.UpdateAgentRequest{Agent: worker})
	assert.NilError(t, err)
	parentResp, err := token.Client.SendA2AMessage(t.Context(), &gritzv1.SendA2AMessageRequest{TaskId: caller.ID, AgentId: worker.Id, Text: "Review PR 7."})
	assert.NilError(t, err)
	parent := parentResp.A2ATask
	middle := parent.TaskId
	middleToken := h.Org.CreateTaskToken(&gritzv1.CreateTaskTokenRequest{TaskId: middle})
	child, err := middleToken.Client.SendA2AMessage(t.Context(), &gritzv1.SendA2AMessageRequest{
		TaskId: middle, AgentId: worker.Id, Text: "Read the diff.",
	})
	assert.NilError(t, err)
	// An unrelated a2atask of an outside client, on a task of its own.
	outside := h.Org.A2AAgent(worker.Id, h.Org.CreateKey(&gritzv1.CreateKeyRequest{Name: "client"}).Token)
	outside.SendMessage(&a2a.SendMessageRequest{Message: &a2a.Message{
		ID: "m-1", Role: a2a.MessageRoleUser, Parts: a2a.ContentParts{a2a.NewTextPart("Unrelated.")},
	}})

	// Act
	resp, err := h.Org.Client.ListA2ATasks(t.Context(), &gritzv1.ListA2ATasksRequest{RelatedTaskId: middle})

	// Assert - the task's child, then its parent, and nothing else.
	assert.NilError(t, err)
	assert.DeepEqual(t,
		resp.A2ATasks,
		[]*gritzv1.A2ATask{
			{Id: child.A2ATask.Id, TaskId: child.A2ATask.TaskId, CallerTaskId: middle},
			{Id: parent.Id, TaskId: middle, CallerTaskId: caller.ID},
		},
		protocmp.Transform(),
		cmpx.OnlyProtoFields(&gritzv1.A2ATask{}, "id", "task_id", "caller_task_id"),
	)
	assert.Equal(t, resp.NextPageToken, "")
}

// TestListA2ATasks_PageTokenFilters asserts a page token is bound to each of
// the caller and related filters on its own: one minted with either is
// refused without it, and one minted without is refused with either.
func TestListA2ATasks_PageTokenFilters(t *testing.T) {
	t.Parallel()
	// Arrange - a caller with two a2atasks, so every listing of them has a
	// second page.
	h := harness.New(t, nil)
	worker := h.Org.DefaultAgent
	orchestrator := h.Org.CreateAgent(&gritzv1.CreateAgentRequest{Agent: &gritzv1.Agent{
		Name:      "orchestrator",
		Workspace: harness.DefaultWorkspace,
		Runner:    harness.DefaultRunner,
		A2AAgents: []int64{worker.Id},
	}})
	caller := h.Org.CreateTask(&gritzv1.CreateTaskRequest{Name: "Orchestrate", AgentId: orchestrator.Id})
	token := h.Org.CreateTaskToken(&gritzv1.CreateTaskTokenRequest{TaskId: caller.ID})
	_, err := token.Client.SendA2AMessage(t.Context(), &gritzv1.SendA2AMessageRequest{TaskId: caller.ID, AgentId: worker.Id, Text: "Review PR 7."})
	assert.NilError(t, err)
	_, err = token.Client.SendA2AMessage(t.Context(), &gritzv1.SendA2AMessageRequest{TaskId: caller.ID, AgentId: worker.Id, Text: "Review PR 8."})
	assert.NilError(t, err)
	tests := []struct {
		name string
		// minted is the request the token is minted for, and used the
		// request it is used with.
		minted, used *gritzv1.ListA2ATasksRequest
	}{
		{
			name:   "caller_task_id dropped",
			minted: &gritzv1.ListA2ATasksRequest{CallerTaskId: caller.ID},
			used:   &gritzv1.ListA2ATasksRequest{},
		},
		{
			name:   "caller_task_id added",
			minted: &gritzv1.ListA2ATasksRequest{},
			used:   &gritzv1.ListA2ATasksRequest{CallerTaskId: caller.ID},
		},
		{
			name:   "related_task_id dropped",
			minted: &gritzv1.ListA2ATasksRequest{RelatedTaskId: caller.ID},
			used:   &gritzv1.ListA2ATasksRequest{},
		},
		{
			name:   "related_task_id added",
			minted: &gritzv1.ListA2ATasksRequest{},
			used:   &gritzv1.ListA2ATasksRequest{RelatedTaskId: caller.ID},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.minted.PageSize = 1
			first, err := h.Org.Client.ListA2ATasks(t.Context(), tt.minted)
			assert.NilError(t, err)
			assert.Assert(t, first.NextPageToken != "")
			tt.used.PageSize = 1
			tt.used.PageToken = first.NextPageToken

			// Act
			_, err = h.Org.Client.ListA2ATasks(t.Context(), tt.used)

			// Assert
			assert.Equal(t, connect.CodeOf(err), connect.CodeInvalidArgument, "err: %v", err)
		})
	}
}

// TestA2ACall_NotListed asserts the list is enforced by the server, for
// every call: a task whose agent lists nobody has nobody to call, one whose
// agent lists an agent can't call another, and no task's token acts as
// another task.
func TestA2ACall_NotListed(t *testing.T) {
	t.Parallel()
	// Arrange - the default agent lists nobody, as every agent does until
	// it is edited.
	h := harness.New(t, nil)
	worker := h.Org.DefaultAgent
	orchestrator := h.Org.CreateAgent(&gritzv1.CreateAgentRequest{Agent: &gritzv1.Agent{
		Name:      "orchestrator",
		Workspace: harness.DefaultWorkspace,
		Runner:    harness.DefaultRunner,
		A2AAgents: []int64{worker.Id},
	}})
	caller := h.Org.CreateTask(&gritzv1.CreateTaskRequest{Name: "Orchestrate", AgentId: orchestrator.Id})
	token := h.Org.CreateTaskToken(&gritzv1.CreateTaskTokenRequest{TaskId: caller.ID})
	other := h.Org.CreateAgent(&gritzv1.CreateAgentRequest{Agent: &gritzv1.Agent{
		Name:      "other",
		Workspace: harness.DefaultWorkspace,
		Runner:    harness.DefaultRunner,
		A2A:       true,
	}})
	assert.Assert(t, cmp.Len(h.Org.DefaultAgent.A2AAgents, 0))
	plain := h.Org.CreateTask(&gritzv1.CreateTaskRequest{Name: "Plain"})
	plainToken := h.Org.CreateTaskToken(&gritzv1.CreateTaskTokenRequest{TaskId: plain.ID})

	// Act - a task of an agent with an empty list.
	_, sendErr := plainToken.Client.SendA2AMessage(t.Context(), &gritzv1.SendA2AMessageRequest{TaskId: plain.ID, AgentId: worker.Id, Text: "Hi."})
	plainAgents, listErr := plainToken.Client.ListA2AAgents(t.Context(), &gritzv1.ListA2AAgentsRequest{TaskId: plain.ID})

	// Assert - it has nobody to call, and is told why its send is refused.
	assert.Equal(t, connect.CodeOf(sendErr), connect.CodePermissionDenied)
	assert.ErrorContains(t, sendErr, fmt.Sprintf("agent %d is not on the list of agents the agent of task %d can call", worker.Id, plain.ID))
	assert.NilError(t, listErr)
	assert.Assert(t, cmp.Len(plainAgents.Agents, 0))

	// Act - a task that may call the worker calls an agent it doesn't list,
	// published or not, and one that doesn't exist.
	_, otherErr := token.Client.SendA2AMessage(t.Context(), &gritzv1.SendA2AMessageRequest{TaskId: caller.ID, AgentId: other.Id, Text: "Hi."})
	_, missingErr := token.Client.SendA2AMessage(t.Context(), &gritzv1.SendA2AMessageRequest{TaskId: caller.ID, AgentId: 1 << 40, Text: "Hi."})

	// Assert - refused alike, and no task was created.
	assert.Equal(t, connect.CodeOf(otherErr), connect.CodePermissionDenied)
	assert.Equal(t, connect.CodeOf(missingErr), connect.CodePermissionDenied)
	assert.Assert(t, cmp.Len(h.Org.ListTasks(&gritzv1.ListTasksRequest{}), 2))

	// Act - a task uses each call as another task, on that task's own work.
	sentResp, err := token.Client.SendA2AMessage(t.Context(), &gritzv1.SendA2AMessageRequest{TaskId: caller.ID, AgentId: worker.Id, Text: "Review PR 7."})
	assert.NilError(t, err)
	sent := sentResp.A2ATask
	_, asListErr := plainToken.Client.ListA2AAgents(t.Context(), &gritzv1.ListA2AAgentsRequest{TaskId: caller.ID})
	_, asSendErr := plainToken.Client.SendA2AMessage(t.Context(), &gritzv1.SendA2AMessageRequest{TaskId: caller.ID, AgentId: worker.Id, Text: "Hi."})
	_, asContinueErr := plainToken.Client.SendA2AMessage(t.Context(), &gritzv1.SendA2AMessageRequest{TaskId: caller.ID, A2ATaskId: sent.Id, Text: "Hi."})
	_, asCancelErr := plainToken.Client.CancelA2ACall(t.Context(), &gritzv1.CancelA2ACallRequest{TaskId: caller.ID, A2ATaskId: sent.Id})

	// Assert - all refused: the a2atask's task got no message, and the
	// a2atask is still open.
	assert.Equal(t, connect.CodeOf(asListErr), connect.CodePermissionDenied)
	assert.Equal(t, connect.CodeOf(asSendErr), connect.CodePermissionDenied)
	assert.Equal(t, connect.CodeOf(asContinueErr), connect.CodePermissionDenied)
	assert.Equal(t, connect.CodeOf(asCancelErr), connect.CodePermissionDenied)
	got, err := h.Org.Client.GetA2ATask(t.Context(), &gritzv1.GetA2ATaskRequest{Id: sent.Id})
	assert.NilError(t, err)
	assert.Equal(t, got.A2ATask.State, gritzv1.A2ATaskState_A2A_TASK_STATE_WORKING)
	assert.Assert(t, cmp.Len(h.Org.ListEventsByTask(&gritzv1.ListEventsByTaskRequest{TaskId: sent.TaskId, Types: []string{model.EventTypeMessage}, PageSize: 200}), 1))
}

// TestA2ACall_Deleted asserts an agent deleted since it was listed can't be
// called, and isn't among the agents a task may call.
func TestA2ACall_Deleted(t *testing.T) {
	t.Parallel()
	// Arrange - the orchestrator lists the worker, which is then deleted.
	h := harness.New(t, nil)
	worker := h.Org.DefaultAgent
	orchestrator := h.Org.CreateAgent(&gritzv1.CreateAgentRequest{Agent: &gritzv1.Agent{
		Name:      "orchestrator",
		Workspace: harness.DefaultWorkspace,
		Runner:    harness.DefaultRunner,
		A2AAgents: []int64{worker.Id},
	}})
	caller := h.Org.CreateTask(&gritzv1.CreateTaskRequest{Name: "Orchestrate", AgentId: orchestrator.Id})
	token := h.Org.CreateTaskToken(&gritzv1.CreateTaskTokenRequest{TaskId: caller.ID})
	_, err := h.Org.Client.DeleteAgent(t.Context(), &gritzv1.DeleteAgentRequest{Id: worker.Id})
	assert.NilError(t, err)

	// Act
	agents, listErr := token.Client.ListA2AAgents(t.Context(), &gritzv1.ListA2AAgentsRequest{TaskId: caller.ID})
	_, sendErr := token.Client.SendA2AMessage(t.Context(), &gritzv1.SendA2AMessageRequest{TaskId: caller.ID, AgentId: worker.Id, Text: "Hi."})

	// Assert
	assert.NilError(t, listErr)
	assert.Assert(t, cmp.Len(agents.Agents, 0))
	assert.Equal(t, connect.CodeOf(sendErr), connect.CodePermissionDenied)
}

// TestA2ACall_Archived asserts an archived task can't send: its token is
// revoked, and a user's key can't send for it either.
func TestA2ACall_Archived(t *testing.T) {
	t.Parallel()
	// Arrange - the caller started an a2atask, and was archived.
	h := harness.New(t, nil)
	worker := h.Org.DefaultAgent
	orchestrator := h.Org.CreateAgent(&gritzv1.CreateAgentRequest{Agent: &gritzv1.Agent{
		Name:      "orchestrator",
		Workspace: harness.DefaultWorkspace,
		Runner:    harness.DefaultRunner,
		A2AAgents: []int64{worker.Id},
	}})
	caller := h.Org.CreateTask(&gritzv1.CreateTaskRequest{Name: "Orchestrate", AgentId: orchestrator.Id})
	token := h.Org.CreateTaskToken(&gritzv1.CreateTaskTokenRequest{TaskId: caller.ID})
	sentResp, err := token.Client.SendA2AMessage(t.Context(), &gritzv1.SendA2AMessageRequest{TaskId: caller.ID, AgentId: worker.Id, Text: "Review PR 7."})
	assert.NilError(t, err)
	sent := sentResp.A2ATask
	h.Org.SubmitRunnerEvents(&gritzv1.SubmitRunnerEventsRequest{
		Events: []*gritzv1.RunnerEvent{
			{TaskId: caller.ID, Event: "started", Version: 1},
			{TaskId: caller.ID, Event: "stopped", Version: 1},
		},
	})
	_, err = h.Org.Client.ArchiveTask(t.Context(), &gritzv1.ArchiveTaskRequest{Id: caller.ID})
	assert.NilError(t, err)

	// Act - the task's token, then the org owner, sends as the task: new
	// work, and a message to the a2atask it started.
	_, tokenErr := token.Client.SendA2AMessage(t.Context(), &gritzv1.SendA2AMessageRequest{TaskId: caller.ID, AgentId: worker.Id, Text: "Hi."})
	_, newErr := h.Org.Client.SendA2AMessage(t.Context(), &gritzv1.SendA2AMessageRequest{TaskId: caller.ID, AgentId: worker.Id, Text: "Hi."})
	_, continueErr := h.Org.Client.SendA2AMessage(t.Context(), &gritzv1.SendA2AMessageRequest{TaskId: caller.ID, A2ATaskId: sent.Id, Text: "Hi."})

	// Assert - refused, and the a2atask's task got no message.
	assert.Equal(t, connect.CodeOf(tokenErr), connect.CodePermissionDenied)
	assert.Equal(t, connect.CodeOf(newErr), connect.CodePermissionDenied)
	assert.ErrorContains(t, newErr, fmt.Sprintf("task %d is archived", caller.ID))
	assert.Equal(t, connect.CodeOf(continueErr), connect.CodePermissionDenied)
	assert.Assert(t, cmp.Len(h.Org.ListEventsByTask(&gritzv1.ListEventsByTaskRequest{TaskId: sent.TaskId, Types: []string{model.EventTypeMessage}, PageSize: 200}), 1))
}

// TestA2ACall_OnlyOwn asserts a task can continue and cancel only the
// a2atasks it started, that another task or an outside client that sends to
// the a2atask's context ID reaches the same gritz task with an a2atask of
// its own, and that an outside client of the agent can't read, message or
// cancel a task's a2atask.
func TestA2ACall_OnlyOwn(t *testing.T) {
	t.Parallel()
	// Arrange - the worker is also published to outside clients.
	h := harness.New(t, nil)
	worker := h.Org.DefaultAgent
	orchestrator := h.Org.CreateAgent(&gritzv1.CreateAgentRequest{Agent: &gritzv1.Agent{
		Name:      "orchestrator",
		Workspace: harness.DefaultWorkspace,
		Runner:    harness.DefaultRunner,
		A2AAgents: []int64{worker.Id},
	}})
	caller := h.Org.CreateTask(&gritzv1.CreateTaskRequest{Name: "Orchestrate", AgentId: orchestrator.Id})
	token := h.Org.CreateTaskToken(&gritzv1.CreateTaskTokenRequest{TaskId: caller.ID})
	worker.A2A = true
	_, err := h.Org.Client.UpdateAgent(t.Context(), &gritzv1.UpdateAgentRequest{Agent: worker})
	assert.NilError(t, err)
	sentResp, err := token.Client.SendA2AMessage(t.Context(), &gritzv1.SendA2AMessageRequest{TaskId: caller.ID, AgentId: worker.Id, Text: "Review PR 7."})
	assert.NilError(t, err)
	sent := sentResp.A2ATask
	sibling := h.Org.CreateTask(&gritzv1.CreateTaskRequest{Name: "Sibling", AgentId: orchestrator.Id})
	siblingToken := h.Org.CreateTaskToken(&gritzv1.CreateTaskTokenRequest{TaskId: sibling.ID})
	outside := h.Org.A2AAgent(worker.Id, h.Org.CreateKey(&gritzv1.CreateKeyRequest{Name: "client"}).Token)
	outsideOwn := outside.SendMessage(&a2a.SendMessageRequest{Message: &a2a.Message{
		ID: "m-0", Role: a2a.MessageRoleUser, Parts: a2a.ContentParts{a2a.NewTextPart("An outside client's.")},
	}})

	// Act - a sibling task, and the task serving the a2atask, message it as
	// if they had started it; the sibling messages an outside client's
	// a2atask, and one that doesn't exist.
	missing := uuid.NewString()
	calleeToken := h.Org.CreateTaskToken(&gritzv1.CreateTaskTokenRequest{TaskId: sent.TaskId})
	_, siblingErr := siblingToken.Client.SendA2AMessage(t.Context(), &gritzv1.SendA2AMessageRequest{TaskId: sibling.ID, A2ATaskId: sent.Id, Text: "Mine now."})
	_, calleeErr := calleeToken.Client.SendA2AMessage(t.Context(), &gritzv1.SendA2AMessageRequest{TaskId: sent.TaskId, A2ATaskId: sent.Id, Text: "Mine now."})
	_, outsideErr := siblingToken.Client.SendA2AMessage(t.Context(), &gritzv1.SendA2AMessageRequest{TaskId: sibling.ID, A2ATaskId: string(outsideOwn.ID), Text: "Mine now."})
	_, missingErr := siblingToken.Client.SendA2AMessage(t.Context(), &gritzv1.SendA2AMessageRequest{TaskId: sibling.ID, A2ATaskId: missing, Text: "Mine now."})

	// Assert - refused with one answer, whether the a2atask exists or not.
	assert.Equal(t, connect.CodeOf(siblingErr), connect.CodeNotFound)
	assert.ErrorContains(t, siblingErr, fmt.Sprintf("task %d did not start an A2A task %s", sibling.ID, sent.Id))
	assert.Equal(t, connect.CodeOf(calleeErr), connect.CodeNotFound)
	assert.Equal(t, connect.CodeOf(outsideErr), connect.CodeNotFound)
	assert.Equal(t, connect.CodeOf(missingErr), connect.CodeNotFound)
	assert.Equal(t, strings.ReplaceAll(missingErr.Error(), missing, sent.Id), siblingErr.Error())

	// Act - the same four cancel instead, and the sibling cancels an ID
	// that is no a2atask's.
	_, siblingCancelErr := siblingToken.Client.CancelA2ACall(t.Context(), &gritzv1.CancelA2ACallRequest{TaskId: sibling.ID, A2ATaskId: sent.Id})
	_, calleeCancelErr := calleeToken.Client.CancelA2ACall(t.Context(), &gritzv1.CancelA2ACallRequest{TaskId: sent.TaskId, A2ATaskId: sent.Id})
	_, outsideCancelErr := siblingToken.Client.CancelA2ACall(t.Context(), &gritzv1.CancelA2ACallRequest{TaskId: sibling.ID, A2ATaskId: string(outsideOwn.ID)})
	_, missingCancelErr := siblingToken.Client.CancelA2ACall(t.Context(), &gritzv1.CancelA2ACallRequest{TaskId: sibling.ID, A2ATaskId: missing})
	_, malformedCancelErr := siblingToken.Client.CancelA2ACall(t.Context(), &gritzv1.CancelA2ACallRequest{TaskId: sibling.ID, A2ATaskId: "nope"})

	// Assert - refused with the same answer, and the outside client's
	// a2atask is still open. The caller's is asserted on below.
	assert.Equal(t, connect.CodeOf(siblingCancelErr), connect.CodeNotFound)
	assert.Equal(t, siblingCancelErr.Error(), siblingErr.Error())
	assert.Equal(t, connect.CodeOf(calleeCancelErr), connect.CodeNotFound)
	assert.Equal(t, connect.CodeOf(outsideCancelErr), connect.CodeNotFound)
	assert.Equal(t, missingCancelErr.Error(), missingErr.Error())
	assert.Equal(t, connect.CodeOf(malformedCancelErr), connect.CodeNotFound)
	assert.Equal(t, outside.GetTask(&a2a.GetTaskRequest{ID: outsideOwn.ID}).Status.State, a2a.TaskStateWorking)

	// Act - the sibling and an outside client each use the a2atask's
	// context ID.
	siblingSent, err := siblingToken.Client.SendA2AMessage(t.Context(), &gritzv1.SendA2AMessageRequest{
		TaskId: sibling.ID, ContextId: sent.ContextId, Text: "Same context?",
	})
	assert.NilError(t, err)
	outsideSent := outside.SendMessage(&a2a.SendMessageRequest{Message: &a2a.Message{
		ID: "m-1", ContextID: sent.ContextId, Role: a2a.MessageRoleUser, Parts: a2a.ContentParts{a2a.NewTextPart("Same context?")},
	}})

	// Assert - each gets an a2atask of its own, on the context's gritz
	// task.
	outsideTask, err := h.Org.Client.GetA2ATask(t.Context(), &gritzv1.GetA2ATaskRequest{Id: string(outsideSent.ID)})
	assert.NilError(t, err)
	assert.DeepEqual(t,
		[]*gritzv1.A2ATask{siblingSent.A2ATask, outsideTask.A2ATask},
		[]*gritzv1.A2ATask{
			{Id: siblingSent.A2ATask.Id, ContextId: sent.ContextId, TaskId: sent.TaskId, CallerTaskId: sibling.ID},
			{Id: string(outsideSent.ID), ContextId: sent.ContextId, TaskId: sent.TaskId},
		},
		protocmp.Transform(),
		cmpx.OnlyProtoFields(&gritzv1.A2ATask{}, "id", "context_id", "task_id", "caller_task_id"),
	)
	assert.Assert(t, siblingSent.A2ATask.Id != sent.Id)
	assert.Assert(t, string(outsideSent.ID) != sent.Id)

	// Act - the outside client reads, messages and cancels the caller's
	// a2atask.
	_, getErr := outside.Client.GetTask(t.Context(), &a2a.GetTaskRequest{ID: a2a.TaskID(sent.Id)})
	_, cancelErr := outside.Client.CancelTask(t.Context(), &a2a.CancelTaskRequest{ID: a2a.TaskID(sent.Id)})
	_, sendErr := outside.Client.SendMessage(t.Context(), &a2a.SendMessageRequest{Message: &a2a.Message{
		ID: "m-2", TaskID: a2a.TaskID(sent.Id), Role: a2a.MessageRoleUser, Parts: a2a.ContentParts{a2a.NewTextPart("Mine now.")},
	}})

	// Assert - it has no such task, and the a2atask is untouched: its task
	// has its first message and the two sent to its context, and no other.
	assert.ErrorIs(t, getErr, a2a.ErrTaskNotFound)
	assert.ErrorIs(t, cancelErr, a2a.ErrTaskNotFound)
	assert.ErrorIs(t, sendErr, a2a.ErrTaskNotFound)
	got, err := h.Org.Client.GetA2ATask(t.Context(), &gritzv1.GetA2ATaskRequest{Id: sent.Id})
	assert.NilError(t, err)
	assert.Equal(t, got.A2ATask.State, gritzv1.A2ATaskState_A2A_TASK_STATE_WORKING)
	assert.Assert(t, cmp.Len(h.Org.ListEventsByTask(&gritzv1.ListEventsByTaskRequest{TaskId: sent.TaskId, Types: []string{model.EventTypeMessage}, PageSize: 200}), 3))
}

// TestSendA2AMessage_Invalid asserts the bad inputs of SendA2AMessage are
// refused, each with its code, and reach no task.
func TestSendA2AMessage_Invalid(t *testing.T) {
	t.Parallel()
	// Arrange - the caller has an open a2atask, and one that has ended.
	h := harness.New(t, nil)
	worker := h.Org.DefaultAgent
	orchestrator := h.Org.CreateAgent(&gritzv1.CreateAgentRequest{Agent: &gritzv1.Agent{
		Name:      "orchestrator",
		Workspace: harness.DefaultWorkspace,
		Runner:    harness.DefaultRunner,
		A2AAgents: []int64{worker.Id},
	}})
	caller := h.Org.CreateTask(&gritzv1.CreateTaskRequest{Name: "Orchestrate", AgentId: orchestrator.Id})
	token := h.Org.CreateTaskToken(&gritzv1.CreateTaskTokenRequest{TaskId: caller.ID})
	openResp, err := token.Client.SendA2AMessage(t.Context(), &gritzv1.SendA2AMessageRequest{TaskId: caller.ID, AgentId: worker.Id, Text: "Review PR 7."})
	assert.NilError(t, err)
	open := openResp.A2ATask
	endedResp, err := token.Client.SendA2AMessage(t.Context(), &gritzv1.SendA2AMessageRequest{TaskId: caller.ID, AgentId: worker.Id, Text: "Review PR 8."})
	assert.NilError(t, err)
	ended := endedResp.A2ATask
	_, err = h.Org.CreateTaskToken(&gritzv1.CreateTaskTokenRequest{TaskId: ended.TaskId}).Client.UpdateA2ATask(t.Context(), &gritzv1.UpdateA2ATaskRequest{
		TaskId: ended.TaskId, A2ATaskId: ended.Id, State: gritzv1.A2ATaskState_A2A_TASK_STATE_COMPLETED, Message: "Looks good.",
	})
	assert.NilError(t, err)
	h.Org.WaitEvent(caller.ID, func(e *gritzv1.Event) bool {
		m := e.GetMessage()
		return m.GetActor().GetKind() == model.ActorKindA2A && m.GetDetails()["a2a_task_id"] == ended.Id && m.GetDetails()["state"] == "completed"
	})
	archived := h.Org.CreateTask(&gritzv1.CreateTaskRequest{Name: "Archived"})
	h.Org.CancelTask(&gritzv1.CancelTaskRequest{Id: archived.ID})
	h.Org.ArchiveTask(&gritzv1.ArchiveTaskRequest{Id: archived.ID})
	otherOrg := h.Server.CreateOrg()
	otherOrgs := otherOrg.CreateTask(&gritzv1.CreateTaskRequest{Name: "Another org's"})
	tasks := len(h.Org.ListTasks(&gritzv1.ListTasksRequest{}))
	tests := []struct {
		name string
		req  *gritzv1.SendA2AMessageRequest
		code connect.Code
	}{
		{
			name: "empty text",
			req:  &gritzv1.SendA2AMessageRequest{AgentId: worker.Id},
			code: connect.CodeInvalidArgument,
		},
		{
			name: "empty text to an a2atask",
			req:  &gritzv1.SendA2AMessageRequest{A2ATaskId: open.Id},
			code: connect.CodeInvalidArgument,
		},
		{
			name: "no agent, context or a2atask",
			req:  &gritzv1.SendA2AMessageRequest{Text: "Hi."},
			code: connect.CodeInvalidArgument,
		},
		{
			name: "malformed a2a_task_id",
			req:  &gritzv1.SendA2AMessageRequest{A2ATaskId: "not-a-uuid", Text: "Hi."},
			code: connect.CodeNotFound,
		},
		{
			name: "nil a2a_task_id",
			req:  &gritzv1.SendA2AMessageRequest{AgentId: worker.Id, A2ATaskId: uuid.Nil.String(), Text: "Hi."},
			code: connect.CodeNotFound,
		},
		{
			name: "unknown a2a_task_id",
			req:  &gritzv1.SendA2AMessageRequest{A2ATaskId: uuid.NewString(), Text: "Hi."},
			code: connect.CodeNotFound,
		},
		{
			name: "malformed context_id",
			req:  &gritzv1.SendA2AMessageRequest{ContextId: "not a context", Text: "Hi."},
			code: connect.CodeNotFound,
		},
		{
			name: "unknown context_id",
			req:  &gritzv1.SendA2AMessageRequest{ContextId: uuid.NewString(), Text: "Hi."},
			code: connect.CodeNotFound,
		},
		{
			name: "context_id of another org's task",
			req:  &gritzv1.SendA2AMessageRequest{ContextId: otherOrg.GetTask(&gritzv1.GetTaskRequest{Id: otherOrgs.ID}).ContextId, Text: "Hi."},
			code: connect.CodeNotFound,
		},
		{
			name: "context_id of an archived task",
			req:  &gritzv1.SendA2AMessageRequest{ContextId: h.Org.GetTask(&gritzv1.GetTaskRequest{Id: archived.ID}).ContextId, Text: "Hi."},
			code: connect.CodeFailedPrecondition,
		},
		{
			name: "its own context_id",
			req:  &gritzv1.SendA2AMessageRequest{ContextId: h.Org.GetTask(&gritzv1.GetTaskRequest{Id: caller.ID}).ContextId, Text: "Hi."},
			code: connect.CodeInvalidArgument,
		},
		{
			name: "agent_id with context_id",
			req:  &gritzv1.SendA2AMessageRequest{AgentId: worker.Id, ContextId: open.ContextId, Text: "Hi."},
			code: connect.CodeInvalidArgument,
		},
		{
			name: "agent_id with a2a_task_id",
			req:  &gritzv1.SendA2AMessageRequest{AgentId: worker.Id, A2ATaskId: open.Id, Text: "Hi."},
			code: connect.CodeInvalidArgument,
		},
		{
			name: "context_id of another a2atask",
			req:  &gritzv1.SendA2AMessageRequest{A2ATaskId: open.Id, ContextId: ended.ContextId, Text: "Hi."},
			code: connect.CodeInvalidArgument,
		},
		{
			name: "an a2atask that has ended",
			req:  &gritzv1.SendA2AMessageRequest{A2ATaskId: ended.Id, Text: "Hi."},
			code: connect.CodeFailedPrecondition,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.req.TaskId = caller.ID

			// Act
			_, err := token.Client.SendA2AMessage(t.Context(), tt.req)

			// Assert
			assert.Equal(t, connect.CodeOf(err), tt.code, "err: %v", err)
		})
	}
	// Nothing was sent: no new task, no message to either a2atask's task,
	// the open one's with its first message and the ended one's with its
	// first message and its report, and only the two first messages and the
	// ended one's report on the caller's timeline.
	assert.Assert(t, cmp.Len(h.Org.ListTasks(&gritzv1.ListTasksRequest{}), tasks))
	assert.Assert(t, cmp.Len(h.Org.ListEventsByTask(&gritzv1.ListEventsByTaskRequest{TaskId: open.TaskId, Types: []string{model.EventTypeMessage}, PageSize: 200}), 1))
	assert.Assert(t, cmp.Len(h.Org.ListEventsByTask(&gritzv1.ListEventsByTaskRequest{TaskId: ended.TaskId, Types: []string{model.EventTypeMessage}, PageSize: 200}), 2))
	assert.Assert(t, cmp.Len(h.Org.ListEventsByTask(&gritzv1.ListEventsByTaskRequest{TaskId: caller.ID, Types: []string{model.EventTypeMessage}, PageSize: 200}), 3))
}

// TestSendA2AMessage_OwnContext asserts a message to an a2atask may name the
// a2atask's own context.
func TestSendA2AMessage_OwnContext(t *testing.T) {
	t.Parallel()
	// Arrange
	h := harness.New(t, nil)
	worker := h.Org.DefaultAgent
	orchestrator := h.Org.CreateAgent(&gritzv1.CreateAgentRequest{Agent: &gritzv1.Agent{
		Name:      "orchestrator",
		Workspace: harness.DefaultWorkspace,
		Runner:    harness.DefaultRunner,
		A2AAgents: []int64{worker.Id},
	}})
	caller := h.Org.CreateTask(&gritzv1.CreateTaskRequest{Name: "Orchestrate", AgentId: orchestrator.Id})
	token := h.Org.CreateTaskToken(&gritzv1.CreateTaskTokenRequest{TaskId: caller.ID})
	sentResp, err := token.Client.SendA2AMessage(t.Context(), &gritzv1.SendA2AMessageRequest{TaskId: caller.ID, AgentId: worker.Id, Text: "Review PR 7."})
	assert.NilError(t, err)
	sent := sentResp.A2ATask

	// Act
	resp, err := token.Client.SendA2AMessage(t.Context(), &gritzv1.SendA2AMessageRequest{
		TaskId: caller.ID, A2ATaskId: sent.Id, ContextId: sent.ContextId, Text: "And PR 8.",
	})

	// Assert
	assert.NilError(t, err)
	assert.Equal(t, resp.A2ATask.Id, sent.Id)
}

// TestA2ACall_CalleeEnds asserts the caller is woken, with the reason, when
// the work ends without the agent reporting it: its task fails, is
// archived, or keeps stopping without a report. Nobody wrote a message, so
// the caller gets an a2a status event that names the agent and its task, and
// no message from the agent.
func TestA2ACall_CalleeEnds(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		// end ends the work on the callee task.
		end  func(h *harness.Harness, callee int64)
		want string
	}{
		{
			name: "task failed",
			end: func(h *harness.Harness, callee int64) {
				h.Org.SubmitRunnerEvents(&gritzv1.SubmitRunnerEventsRequest{Events: []*gritzv1.RunnerEvent{
					{TaskId: callee, Event: "started", Version: 1},
					{TaskId: callee, Event: "failed", Version: 1, Reason: "boom"},
				}})
			},
			want: "the gritz task working on this failed",
		},
		{
			name: "task archived",
			end: func(h *harness.Harness, callee int64) {
				// A cancelled task keeps its a2atasks open, and can be
				// archived.
				h.Org.CancelTask(&gritzv1.CancelTaskRequest{Id: callee})
				h.Org.ArchiveTask(&gritzv1.ArchiveTaskRequest{Id: callee})
			},
			want: "the gritz task working on this was archived",
		},
		{
			name: "stopped without reporting",
			end: func(h *harness.Harness, callee int64) {
				// Two reminders, then the stop check gives up.
				for version := int64(1); version <= 3; version++ {
					h.Org.SubmitRunnerEvents(&gritzv1.SubmitRunnerEventsRequest{Events: []*gritzv1.RunnerEvent{
						{TaskId: callee, Event: "started", Version: version},
						{TaskId: callee, Event: "stopped", Version: version},
					}})
				}
			},
			want: "agent stopped without finishing",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			// Arrange - the caller's run has ended.
			h := harness.New(t, nil)
			worker := h.Org.CreateAgent(&gritzv1.CreateAgentRequest{Agent: &gritzv1.Agent{
				Name:      "worker",
				Workspace: harness.DefaultWorkspace,
				Runner:    harness.DefaultRunner,
			}})
			orchestrator := h.Org.CreateAgent(&gritzv1.CreateAgentRequest{Agent: &gritzv1.Agent{
				Name:      "orchestrator",
				Workspace: harness.DefaultWorkspace,
				Runner:    harness.DefaultRunner,
				A2AAgents: []int64{worker.Id},
			}})
			caller := h.Org.CreateTask(&gritzv1.CreateTaskRequest{Name: "Orchestrate", AgentId: orchestrator.Id})
			token := h.Org.CreateTaskToken(&gritzv1.CreateTaskTokenRequest{TaskId: caller.ID})
			sentResp, err := token.Client.SendA2AMessage(t.Context(), &gritzv1.SendA2AMessageRequest{TaskId: caller.ID, AgentId: worker.Id, Text: "Review PR 7."})
			assert.NilError(t, err)
			sent := sentResp.A2ATask
			h.Org.SubmitRunnerEvents(&gritzv1.SubmitRunnerEventsRequest{Events: []*gritzv1.RunnerEvent{
				{TaskId: caller.ID, Event: "started", Version: 1},
				{TaskId: caller.ID, Event: "stopped", Version: 1},
			}})

			// Act
			tt.end(h, sent.TaskId)

			// Assert
			failed := h.Org.WaitEvent(caller.ID, func(e *gritzv1.Event) bool {
				ext := e.GetExternal()
				return ext.GetSource() == "a2a" && ext.GetType() == "status" && ext.GetDetails()["a2a_task_id"] == sent.Id && ext.GetDetails()["state"] == "failed"
			})
			assert.DeepEqual(t,
				failed,
				&gritzv1.Event{TaskId: caller.ID, Wake: true, Payload: &gritzv1.Event_External{External: &gritzv1.ExternalPayload{
					Source:      "a2a",
					Type:        "status",
					Description: fmt.Sprintf(`The A2A task you sent agent #%d (task #%d) failed`, worker.Id, sent.TaskId),
					Data:        tt.want,
					Details: map[string]string{
						"a2a_task_id": sent.Id,
						"agent_id":    strconv.FormatInt(worker.Id, 10),
						"task_id":     strconv.FormatInt(sent.TaskId, 10),
						"state":       "failed",
					},
				}}},
				protocmp.Transform(),
				protocmp.IgnoreFields(&gritzv1.Event{}, "id", "created_at"),
			)
			// It is all the caller was told: its timeline has what it sent,
			// and the event.
			assert.DeepEqual(t,
				h.Org.ListEventsByTask(&gritzv1.ListEventsByTaskRequest{TaskId: caller.ID, Types: []string{model.EventTypeMessage, model.EventTypeExternal}, PageSize: 200}),
				[]*gritzv1.Event{
					{TaskId: caller.ID, Payload: &gritzv1.Event_Message{Message: &gritzv1.MessagePayload{
						Text:    "Review PR 7.",
						Actor:   &gritzv1.Actor{Kind: model.ActorKindTask},
						To:      &gritzv1.Actor{Kind: model.ActorKindA2A, AgentId: worker.Id, TaskId: sent.TaskId},
						Details: map[string]string{"a2a_task_id": sent.Id},
					}}},
					failed,
				},
				protocmp.Transform(),
				protocmp.IgnoreFields(&gritzv1.Event{}, "id", "created_at"),
			)
			// The agent's task has the failure on its own timeline, as before.
			h.Org.WaitEvent(sent.TaskId, func(e *gritzv1.Event) bool {
				return e.GetExternal().GetSource() == "a2a" && e.GetExternal().GetType() == "failed"
			})
			assert.DeepEqual(t,
				caller.Get(),
				&gritzv1.Task{Id: caller.ID, Status: gritzv1.TaskStatus_PENDING, Command: gritzv1.TaskCommand_START, Version: 2},
				protocmp.Transform(),
				cmpx.OnlyProtoFields(&gritzv1.Task{}, "id", "status", "command", "version"),
			)
		})
	}
}

// TestA2ACall_Cancel has a task cancel work it started, and a user cancel
// more of it. Either way the agent's task gets its cancel event without
// being woken, and the report it then makes is refused. The caller is told
// nothing of its own cancel, and is woken by an a2a status event for the
// user's.
func TestA2ACall_Cancel(t *testing.T) {
	t.Parallel()
	// Arrange - the caller started two a2atasks, each on a task of the
	// worker. Its run has ended, and theirs are under way.
	h := harness.New(t, nil)
	worker := h.Org.CreateAgent(&gritzv1.CreateAgentRequest{Agent: &gritzv1.Agent{
		Name:      "worker",
		Workspace: harness.DefaultWorkspace,
		Runner:    harness.DefaultRunner,
	}})
	orchestrator := h.Org.CreateAgent(&gritzv1.CreateAgentRequest{Agent: &gritzv1.Agent{
		Name:      "orchestrator",
		Workspace: harness.DefaultWorkspace,
		Runner:    harness.DefaultRunner,
		A2AAgents: []int64{worker.Id},
	}})
	caller := h.Org.CreateTask(&gritzv1.CreateTaskRequest{Name: "Orchestrate", AgentId: orchestrator.Id})
	token := h.Org.CreateTaskToken(&gritzv1.CreateTaskTokenRequest{TaskId: caller.ID})
	ownResp, err := token.Client.SendA2AMessage(t.Context(), &gritzv1.SendA2AMessageRequest{TaskId: caller.ID, AgentId: worker.Id, Text: "Review PR 7."})
	assert.NilError(t, err)
	own := ownResp.A2ATask
	sentResp, err := token.Client.SendA2AMessage(t.Context(), &gritzv1.SendA2AMessageRequest{TaskId: caller.ID, AgentId: worker.Id, Text: "Review PR 8."})
	assert.NilError(t, err)
	sent := sentResp.A2ATask
	h.Org.SubmitRunnerEvents(&gritzv1.SubmitRunnerEventsRequest{Events: []*gritzv1.RunnerEvent{
		{TaskId: caller.ID, Event: "started", Version: 1},
		{TaskId: caller.ID, Event: "stopped", Version: 1},
	}})
	h.Org.SubmitRunnerEvents(&gritzv1.SubmitRunnerEventsRequest{Events: []*gritzv1.RunnerEvent{
		{TaskId: own.TaskId, Event: "started", Version: 1},
		{TaskId: sent.TaskId, Event: "started", Version: 1},
	}})
	ownCalleeToken := h.Org.CreateTaskToken(&gritzv1.CreateTaskTokenRequest{TaskId: own.TaskId})
	calleeToken := h.Org.CreateTaskToken(&gritzv1.CreateTaskTokenRequest{TaskId: sent.TaskId})

	// Act - the caller cancels the first.
	ownCanceled, err := token.Client.CancelA2ACall(t.Context(), &gritzv1.CancelA2ACallRequest{TaskId: caller.ID, A2ATaskId: own.Id})

	// Assert - canceled. The worker's task has the cancel event, and its run
	// goes on. The caller isn't woken.
	assert.NilError(t, err)
	assert.DeepEqual(t,
		ownCanceled.A2ATask,
		&gritzv1.A2ATask{
			Id:            own.Id,
			AgentId:       worker.Id,
			ContextId:     own.ContextId,
			TaskId:        own.TaskId,
			CallerTaskId:  caller.ID,
			CallerAgentId: orchestrator.Id,
			FirstMessage:  "Review PR 7.",
			State:         gritzv1.A2ATaskState_A2A_TASK_STATE_CANCELED,
		},
		protocmp.Transform(),
		protocmp.IgnoreFields(&gritzv1.A2ATask{}, "created_at", "updated_at"),
	)
	ownCancel := h.Org.WaitEvent(own.TaskId, func(e *gritzv1.Event) bool {
		return e.GetExternal().GetType() == "cancel"
	})
	assert.DeepEqual(t,
		ownCancel,
		&gritzv1.Event{TaskId: own.TaskId, Payload: &gritzv1.Event_External{External: &gritzv1.ExternalPayload{
			Source:      "a2a",
			Type:        "cancel",
			Description: "A2A cancel",
			Data:        "This A2A task was canceled. Stop working on it: it can no longer be updated.",
			Details:     map[string]string{"a2a_task_id": own.Id},
		}}},
		protocmp.Transform(),
		protocmp.IgnoreFields(&gritzv1.Event{}, "id", "created_at"),
	)
	assert.DeepEqual(t,
		h.Org.GetTask(&gritzv1.GetTaskRequest{Id: own.TaskId}),
		&gritzv1.Task{Id: own.TaskId, Status: gritzv1.TaskStatus_RUNNING, Command: gritzv1.TaskCommand_NONE, Version: 1},
		protocmp.Transform(),
		cmpx.OnlyProtoFields(&gritzv1.Task{}, "id", "status", "command", "version"),
	)
	assert.DeepEqual(t,
		caller.Get(),
		&gritzv1.Task{Id: caller.ID, Status: gritzv1.TaskStatus_COMPLETED, Command: gritzv1.TaskCommand_NONE, Version: 1},
		protocmp.Transform(),
		cmpx.OnlyProtoFields(&gritzv1.Task{}, "id", "status", "command", "version"),
	)

	// Act - the worker's task reports on the canceled work, and the caller
	// cancels it again.
	_, reportErr := ownCalleeToken.Client.UpdateA2ATask(t.Context(), &gritzv1.UpdateA2ATaskRequest{
		TaskId: own.TaskId, A2ATaskId: own.Id, State: gritzv1.A2ATaskState_A2A_TASK_STATE_COMPLETED, Message: "Done.",
	})
	_, againErr := token.Client.CancelA2ACall(t.Context(), &gritzv1.CancelA2ACallRequest{TaskId: caller.ID, A2ATaskId: own.Id})

	// Assert - both refused.
	assert.Equal(t, connect.CodeOf(reportErr), connect.CodeFailedPrecondition)
	assert.Equal(t, connect.CodeOf(againErr), connect.CodeFailedPrecondition)

	// Act - a user cancels the second.
	resp, err := h.Org.Client.CancelA2ATask(t.Context(), &gritzv1.CancelA2ATaskRequest{Id: sent.Id})

	// Assert - canceled, and the caller is woken by the status event, which
	// names the agent and its task.
	assert.NilError(t, err)
	assert.Equal(t, resp.A2ATask.State, gritzv1.A2ATaskState_A2A_TASK_STATE_CANCELED)
	canceled := h.Org.WaitEvent(caller.ID, func(e *gritzv1.Event) bool {
		ext := e.GetExternal()
		return ext.GetSource() == "a2a" && ext.GetType() == "status" && ext.GetDetails()["a2a_task_id"] == sent.Id && ext.GetDetails()["state"] == "canceled"
	})
	assert.DeepEqual(t,
		canceled,
		&gritzv1.Event{TaskId: caller.ID, Wake: true, Payload: &gritzv1.Event_External{External: &gritzv1.ExternalPayload{
			Source:      "a2a",
			Type:        "status",
			Description: fmt.Sprintf(`The A2A task you sent agent #%d (task #%d) was canceled by someone else`, worker.Id, sent.TaskId),
			Details: map[string]string{
				"a2a_task_id": sent.Id,
				"agent_id":    strconv.FormatInt(worker.Id, 10),
				"task_id":     strconv.FormatInt(sent.TaskId, 10),
				"state":       "canceled",
			},
		}}},
		protocmp.Transform(),
		protocmp.IgnoreFields(&gritzv1.Event{}, "id", "created_at"),
	)
	assert.DeepEqual(t,
		caller.Get(),
		&gritzv1.Task{Id: caller.ID, Status: gritzv1.TaskStatus_PENDING, Command: gritzv1.TaskCommand_START, Version: 2},
		protocmp.Transform(),
		cmpx.OnlyProtoFields(&gritzv1.Task{}, "id", "status", "command", "version"),
	)
	// The worker's task has the cancel event, and its run goes on.
	cancel := h.Org.WaitEvent(sent.TaskId, func(e *gritzv1.Event) bool {
		return e.GetExternal().GetType() == "cancel"
	})
	assert.DeepEqual(t,
		cancel,
		&gritzv1.Event{TaskId: sent.TaskId, Payload: &gritzv1.Event_External{External: &gritzv1.ExternalPayload{
			Source:      "a2a",
			Type:        "cancel",
			Description: "A2A cancel",
			Data:        "This A2A task was canceled. Stop working on it: it can no longer be updated.",
			Details:     map[string]string{"a2a_task_id": sent.Id},
		}}},
		protocmp.Transform(),
		protocmp.IgnoreFields(&gritzv1.Event{}, "id", "created_at"),
	)
	assert.DeepEqual(t,
		h.Org.GetTask(&gritzv1.GetTaskRequest{Id: sent.TaskId}),
		&gritzv1.Task{Id: sent.TaskId, Status: gritzv1.TaskStatus_RUNNING, Command: gritzv1.TaskCommand_NONE, Version: 1},
		protocmp.Transform(),
		cmpx.OnlyProtoFields(&gritzv1.Task{}, "id", "status", "command", "version"),
	)

	// Act - the worker's task reports on the canceled work.
	_, err = calleeToken.Client.UpdateA2ATask(t.Context(), &gritzv1.UpdateA2ATaskRequest{
		TaskId: sent.TaskId, A2ATaskId: sent.Id, State: gritzv1.A2ATaskState_A2A_TASK_STATE_COMPLETED, Message: "Done.",
	})

	// Assert - refused, and the caller was told of the user's cancel alone.
	assert.Equal(t, connect.CodeOf(err), connect.CodeFailedPrecondition)
	assert.DeepEqual(t,
		h.Org.ListEventsByTask(&gritzv1.ListEventsByTaskRequest{TaskId: caller.ID, Types: []string{model.EventTypeMessage, model.EventTypeExternal}, PageSize: 200}),
		[]*gritzv1.Event{
			{TaskId: caller.ID, Payload: &gritzv1.Event_Message{Message: &gritzv1.MessagePayload{
				Text:    "Review PR 7.",
				Actor:   &gritzv1.Actor{Kind: model.ActorKindTask},
				To:      &gritzv1.Actor{Kind: model.ActorKindA2A, AgentId: worker.Id, TaskId: own.TaskId},
				Details: map[string]string{"a2a_task_id": own.Id},
			}}},
			{TaskId: caller.ID, Payload: &gritzv1.Event_Message{Message: &gritzv1.MessagePayload{
				Text:    "Review PR 8.",
				Actor:   &gritzv1.Actor{Kind: model.ActorKindTask},
				To:      &gritzv1.Actor{Kind: model.ActorKindA2A, AgentId: worker.Id, TaskId: sent.TaskId},
				Details: map[string]string{"a2a_task_id": sent.Id},
			}}},
			canceled,
		},
		protocmp.Transform(),
		protocmp.IgnoreFields(&gritzv1.Event{}, "id", "created_at"),
	)
}

// TestA2ACall_CallerArchived asserts archiving a task cancels the work it
// started that is still open, and leaves what ended alone. Each task working
// on canceled work gets its cancel event without being woken, and the
// archived task gets no entry. A report on the canceled work is refused as
// on any canceled a2atask, even once the archived task's agent is deleted.
func TestA2ACall_CallerArchived(t *testing.T) {
	t.Parallel()
	// Arrange - the caller started three a2atasks, each on a task of the
	// worker: one is completed, one working and one input-required. The
	// caller's run had ended, the first report woke it, and a user cancelled
	// it.
	h := harness.New(t, nil)
	worker := h.Org.CreateAgent(&gritzv1.CreateAgentRequest{Agent: &gritzv1.Agent{
		Name:      "worker",
		Workspace: harness.DefaultWorkspace,
		Runner:    harness.DefaultRunner,
	}})
	orchestrator := h.Org.CreateAgent(&gritzv1.CreateAgentRequest{Agent: &gritzv1.Agent{
		Name:      "orchestrator",
		Workspace: harness.DefaultWorkspace,
		Runner:    harness.DefaultRunner,
		A2AAgents: []int64{worker.Id},
	}})
	caller := h.Org.CreateTask(&gritzv1.CreateTaskRequest{Name: "Orchestrate", AgentId: orchestrator.Id})
	token := h.Org.CreateTaskToken(&gritzv1.CreateTaskTokenRequest{TaskId: caller.ID})
	doneResp, err := token.Client.SendA2AMessage(t.Context(), &gritzv1.SendA2AMessageRequest{TaskId: caller.ID, AgentId: worker.Id, Text: "Review PR 7."})
	assert.NilError(t, err)
	done := doneResp.A2ATask
	workingResp, err := token.Client.SendA2AMessage(t.Context(), &gritzv1.SendA2AMessageRequest{TaskId: caller.ID, AgentId: worker.Id, Text: "Review PR 8."})
	assert.NilError(t, err)
	working := workingResp.A2ATask
	askingResp, err := token.Client.SendA2AMessage(t.Context(), &gritzv1.SendA2AMessageRequest{TaskId: caller.ID, AgentId: worker.Id, Text: "Review PR 9."})
	assert.NilError(t, err)
	asking := askingResp.A2ATask
	h.Org.SubmitRunnerEvents(&gritzv1.SubmitRunnerEventsRequest{Events: []*gritzv1.RunnerEvent{
		{TaskId: caller.ID, Event: "started", Version: 1},
		{TaskId: caller.ID, Event: "stopped", Version: 1},
	}})
	doneToken := h.Org.CreateTaskToken(&gritzv1.CreateTaskTokenRequest{TaskId: done.TaskId})
	workingToken := h.Org.CreateTaskToken(&gritzv1.CreateTaskTokenRequest{TaskId: working.TaskId})
	askingToken := h.Org.CreateTaskToken(&gritzv1.CreateTaskTokenRequest{TaskId: asking.TaskId})
	_, err = doneToken.Client.UpdateA2ATask(t.Context(), &gritzv1.UpdateA2ATaskRequest{
		TaskId: done.TaskId, A2ATaskId: done.Id, State: gritzv1.A2ATaskState_A2A_TASK_STATE_COMPLETED, Message: "Looks good.",
	})
	assert.NilError(t, err)
	h.Org.WaitEvent(caller.ID, func(e *gritzv1.Event) bool {
		return e.GetMessage().GetDetails()["a2a_task_id"] == done.Id && e.GetMessage().GetDetails()["state"] == "completed"
	})
	_, err = askingToken.Client.UpdateA2ATask(t.Context(), &gritzv1.UpdateA2ATaskRequest{
		TaskId: asking.TaskId, A2ATaskId: asking.Id, State: gritzv1.A2ATaskState_A2A_TASK_STATE_INPUT_REQUIRED, Message: "Which repo?",
	})
	assert.NilError(t, err)
	h.Org.WaitEvent(caller.ID, func(e *gritzv1.Event) bool {
		return e.GetMessage().GetDetails()["a2a_task_id"] == asking.Id && e.GetMessage().GetDetails()["state"] == "input-required"
	})
	h.Org.CancelTask(&gritzv1.CancelTaskRequest{Id: caller.ID})
	before := h.Org.ListEventsByTask(&gritzv1.ListEventsByTaskRequest{TaskId: caller.ID, Types: []string{model.EventTypeMessage, model.EventTypeExternal}, PageSize: 200})

	// Act
	_, err = h.Org.Client.ArchiveTask(t.Context(), &gritzv1.ArchiveTaskRequest{Id: caller.ID})

	// Assert - the open ones are canceled with the archive, newest first,
	// and the completed one is as it was.
	assert.NilError(t, err)
	started, err := h.Org.Client.ListA2ATasks(t.Context(), &gritzv1.ListA2ATasksRequest{CallerTaskId: caller.ID})
	assert.NilError(t, err)
	assert.DeepEqual(t,
		started.A2ATasks,
		[]*gritzv1.A2ATask{
			{Id: asking.Id, State: gritzv1.A2ATaskState_A2A_TASK_STATE_CANCELED},
			{Id: working.Id, State: gritzv1.A2ATaskState_A2A_TASK_STATE_CANCELED},
			{Id: done.Id, State: gritzv1.A2ATaskState_A2A_TASK_STATE_COMPLETED, StatusMessage: "Looks good."},
		},
		protocmp.Transform(),
		cmpx.OnlyProtoFields(&gritzv1.A2ATask{}, "id", "state", "status_message"),
	)
	// Each task working on canceled work has its cancel event, and isn't
	// woken by it.
	workingCancel := h.Org.WaitEvent(working.TaskId, func(e *gritzv1.Event) bool {
		return e.GetExternal().GetType() == "cancel"
	})
	assert.DeepEqual(t,
		workingCancel,
		&gritzv1.Event{TaskId: working.TaskId, Payload: &gritzv1.Event_External{External: &gritzv1.ExternalPayload{
			Source:      "a2a",
			Type:        "cancel",
			Description: "A2A cancel",
			Data:        "This A2A task was canceled. Stop working on it: it can no longer be updated.",
			Details:     map[string]string{"a2a_task_id": working.Id},
		}}},
		protocmp.Transform(),
		protocmp.IgnoreFields(&gritzv1.Event{}, "id", "created_at"),
	)
	askingCancel := h.Org.WaitEvent(asking.TaskId, func(e *gritzv1.Event) bool {
		return e.GetExternal().GetType() == "cancel"
	})
	assert.DeepEqual(t,
		askingCancel,
		&gritzv1.Event{TaskId: asking.TaskId, Payload: &gritzv1.Event_External{External: &gritzv1.ExternalPayload{
			Source:      "a2a",
			Type:        "cancel",
			Description: "A2A cancel",
			Data:        "This A2A task was canceled. Stop working on it: it can no longer be updated.",
			Details:     map[string]string{"a2a_task_id": asking.Id},
		}}},
		protocmp.Transform(),
		protocmp.IgnoreFields(&gritzv1.Event{}, "id", "created_at"),
	)
	// The task whose work was completed got no cancel.
	assert.Assert(t, cmp.Len(h.Org.ListEventsByTask(&gritzv1.ListEventsByTaskRequest{TaskId: done.TaskId, Types: []string{model.EventTypeExternal}, PageSize: 200}), 0))
	// The archived caller got no entry: its timeline has what it sent and
	// the two reports, as before the archive.
	assert.DeepEqual(t,
		before,
		[]*gritzv1.Event{
			{TaskId: caller.ID, Payload: &gritzv1.Event_Message{Message: &gritzv1.MessagePayload{
				Text:    "Review PR 7.",
				Actor:   &gritzv1.Actor{Kind: model.ActorKindTask},
				To:      &gritzv1.Actor{Kind: model.ActorKindA2A, AgentId: worker.Id, TaskId: done.TaskId},
				Details: map[string]string{"a2a_task_id": done.Id},
			}}},
			{TaskId: caller.ID, Payload: &gritzv1.Event_Message{Message: &gritzv1.MessagePayload{
				Text:    "Review PR 8.",
				Actor:   &gritzv1.Actor{Kind: model.ActorKindTask},
				To:      &gritzv1.Actor{Kind: model.ActorKindA2A, AgentId: worker.Id, TaskId: working.TaskId},
				Details: map[string]string{"a2a_task_id": working.Id},
			}}},
			{TaskId: caller.ID, Payload: &gritzv1.Event_Message{Message: &gritzv1.MessagePayload{
				Text:    "Review PR 9.",
				Actor:   &gritzv1.Actor{Kind: model.ActorKindTask},
				To:      &gritzv1.Actor{Kind: model.ActorKindA2A, AgentId: worker.Id, TaskId: asking.TaskId},
				Details: map[string]string{"a2a_task_id": asking.Id},
			}}},
			{TaskId: caller.ID, Wake: true, Payload: &gritzv1.Event_Message{Message: &gritzv1.MessagePayload{
				Text:    "Looks good.",
				Actor:   &gritzv1.Actor{Kind: model.ActorKindA2A, AgentId: worker.Id, TaskId: done.TaskId},
				Details: map[string]string{"a2a_task_id": done.Id, "state": "completed"},
			}}},
			{TaskId: caller.ID, Payload: &gritzv1.Event_Message{Message: &gritzv1.MessagePayload{
				Text:    "Which repo?",
				Actor:   &gritzv1.Actor{Kind: model.ActorKindA2A, AgentId: worker.Id, TaskId: asking.TaskId},
				Details: map[string]string{"a2a_task_id": asking.Id, "state": "input-required"},
			}}},
		},
		protocmp.Transform(),
		protocmp.IgnoreFields(&gritzv1.Event{}, "id", "created_at"),
	)
	assert.DeepEqual(t,
		h.Org.ListEventsByTask(&gritzv1.ListEventsByTaskRequest{TaskId: caller.ID, Types: []string{model.EventTypeMessage, model.EventTypeExternal}, PageSize: 200}),
		before,
		protocmp.Transform(),
	)

	// Act - the archived caller's agent is deleted, and the worker's task
	// reports on the work that was canceled under it.
	_, deleteErr := h.Org.Client.DeleteAgent(t.Context(), &gritzv1.DeleteAgentRequest{Id: orchestrator.Id})
	_, reportErr := workingToken.Client.UpdateA2ATask(t.Context(), &gritzv1.UpdateA2ATaskRequest{
		TaskId: working.TaskId, A2ATaskId: working.Id, State: gritzv1.A2ATaskState_A2A_TASK_STATE_COMPLETED, Message: "Done.",
	})

	// Assert - refused as a report on any canceled a2atask.
	assert.NilError(t, deleteErr)
	assert.Equal(t, connect.CodeOf(reportErr), connect.CodeFailedPrecondition)
}

// TestA2ACall_Waiting asserts a waiting report stays on the agent's task: it
// is addressed to the caller there, and the caller gets no entry and isn't
// woken.
func TestA2ACall_Waiting(t *testing.T) {
	t.Parallel()
	// Arrange - the caller's run has ended, and the worker's is under way.
	h := harness.New(t, nil)
	worker := h.Org.CreateAgent(&gritzv1.CreateAgentRequest{Agent: &gritzv1.Agent{
		Name:      "worker",
		Workspace: harness.DefaultWorkspace,
		Runner:    harness.DefaultRunner,
	}})
	orchestrator := h.Org.CreateAgent(&gritzv1.CreateAgentRequest{Agent: &gritzv1.Agent{
		Name:      "orchestrator",
		Workspace: harness.DefaultWorkspace,
		Runner:    harness.DefaultRunner,
		A2AAgents: []int64{worker.Id},
	}})
	caller := h.Org.CreateTask(&gritzv1.CreateTaskRequest{Name: "Orchestrate", AgentId: orchestrator.Id})
	token := h.Org.CreateTaskToken(&gritzv1.CreateTaskTokenRequest{TaskId: caller.ID})
	sentResp, err := token.Client.SendA2AMessage(t.Context(), &gritzv1.SendA2AMessageRequest{TaskId: caller.ID, AgentId: worker.Id, Text: "Review PR 7."})
	assert.NilError(t, err)
	sent := sentResp.A2ATask
	h.Org.SubmitRunnerEvents(&gritzv1.SubmitRunnerEventsRequest{Events: []*gritzv1.RunnerEvent{
		{TaskId: caller.ID, Event: "started", Version: 1},
		{TaskId: caller.ID, Event: "stopped", Version: 1},
	}})
	h.Org.SubmitRunnerEvents(&gritzv1.SubmitRunnerEventsRequest{Events: []*gritzv1.RunnerEvent{{TaskId: sent.TaskId, Event: "started", Version: 1}}})
	calleeToken := h.Org.CreateTaskToken(&gritzv1.CreateTaskTokenRequest{TaskId: sent.TaskId})

	// Act - the worker's task declares a wait, and then asks a question, so
	// that the caller's deliveries are known to have run.
	_, waitErr := calleeToken.Client.UpdateA2ATask(t.Context(), &gritzv1.UpdateA2ATaskRequest{
		TaskId: sent.TaskId, A2ATaskId: sent.Id, State: gritzv1.A2ATaskState_A2A_TASK_STATE_WAITING, Message: "Waiting for CI.",
	})
	waiting := caller.Get()
	_, askErr := calleeToken.Client.UpdateA2ATask(t.Context(), &gritzv1.UpdateA2ATaskRequest{
		TaskId: sent.TaskId, A2ATaskId: sent.Id, State: gritzv1.A2ATaskState_A2A_TASK_STATE_INPUT_REQUIRED, Message: "Which repo?",
	})

	// Assert - the wait is on the worker's timeline, addressed to the
	// caller, and the caller was told of the question alone.
	assert.NilError(t, waitErr)
	assert.NilError(t, askErr)
	h.Org.WaitEvent(caller.ID, func(e *gritzv1.Event) bool {
		m := e.GetMessage()
		return m.GetActor().GetKind() == model.ActorKindA2A && m.GetDetails()["a2a_task_id"] == sent.Id && m.GetDetails()["state"] == "input-required"
	})
	assert.DeepEqual(t,
		h.Org.ListEventsByTask(&gritzv1.ListEventsByTaskRequest{TaskId: caller.ID, Types: []string{model.EventTypeMessage, model.EventTypeExternal}, PageSize: 200}),
		[]*gritzv1.Event{
			{TaskId: caller.ID, Payload: &gritzv1.Event_Message{Message: &gritzv1.MessagePayload{
				Text:    "Review PR 7.",
				Actor:   &gritzv1.Actor{Kind: model.ActorKindTask},
				To:      &gritzv1.Actor{Kind: model.ActorKindA2A, AgentId: worker.Id, TaskId: sent.TaskId},
				Details: map[string]string{"a2a_task_id": sent.Id},
			}}},
			{TaskId: caller.ID, Wake: true, Payload: &gritzv1.Event_Message{Message: &gritzv1.MessagePayload{
				Text:    "Which repo?",
				Actor:   &gritzv1.Actor{Kind: model.ActorKindA2A, AgentId: worker.Id, TaskId: sent.TaskId},
				Details: map[string]string{"a2a_task_id": sent.Id, "state": "input-required"},
			}}},
		},
		protocmp.Transform(),
		protocmp.IgnoreFields(&gritzv1.Event{}, "id", "created_at"),
	)
	assert.DeepEqual(t,
		waiting,
		&gritzv1.Task{Id: caller.ID, Status: gritzv1.TaskStatus_COMPLETED, Command: gritzv1.TaskCommand_NONE, Version: 1},
		protocmp.Transform(),
		cmpx.OnlyProtoFields(&gritzv1.Task{}, "id", "status", "command", "version"),
	)
	calleeMessages := h.Org.ListEventsByTask(&gritzv1.ListEventsByTaskRequest{TaskId: sent.TaskId, Types: []string{model.EventTypeMessage}, PageSize: 200})
	assert.DeepEqual(t,
		calleeMessages[len(calleeMessages)-2],
		&gritzv1.Event{TaskId: sent.TaskId, Payload: &gritzv1.Event_Message{Message: &gritzv1.MessagePayload{
			Text:    "Waiting for CI.",
			Actor:   &gritzv1.Actor{Kind: model.ActorKindTask},
			To:      &gritzv1.Actor{Kind: model.ActorKindA2A, AgentId: orchestrator.Id, TaskId: caller.ID},
			Details: map[string]string{"a2a_task_id": sent.Id, "state": "waiting"},
		}}},
		protocmp.Transform(),
		protocmp.IgnoreFields(&gritzv1.Event{}, "id", "created_at"),
	)
}

// TestA2ACall_SettingsChanged asserts work under way survives its agents'
// settings: after the called agent is unpublished and taken off the caller's
// list, the caller can still message the a2atask it started, and send new
// work to the task by its context ID, and can start no new task.
func TestA2ACall_SettingsChanged(t *testing.T) {
	t.Parallel()
	// Arrange - the worker is published, and has work from the caller.
	h := harness.New(t, nil)
	worker := h.Org.DefaultAgent
	orchestrator := h.Org.CreateAgent(&gritzv1.CreateAgentRequest{Agent: &gritzv1.Agent{
		Name:      "orchestrator",
		Workspace: harness.DefaultWorkspace,
		Runner:    harness.DefaultRunner,
		A2AAgents: []int64{worker.Id},
	}})
	caller := h.Org.CreateTask(&gritzv1.CreateTaskRequest{Name: "Orchestrate", AgentId: orchestrator.Id})
	token := h.Org.CreateTaskToken(&gritzv1.CreateTaskTokenRequest{TaskId: caller.ID})
	worker.A2A = true
	_, err := h.Org.Client.UpdateAgent(t.Context(), &gritzv1.UpdateAgentRequest{Agent: worker})
	assert.NilError(t, err)
	sentResp, err := token.Client.SendA2AMessage(t.Context(), &gritzv1.SendA2AMessageRequest{TaskId: caller.ID, AgentId: worker.Id, Text: "Review PR 7."})
	assert.NilError(t, err)
	sent := sentResp.A2ATask

	// Act - the worker is unpublished and taken off the list, and both
	// tasks get new tokens, as their next sandboxes would.
	worker.A2A = false
	_, err = h.Org.Client.UpdateAgent(t.Context(), &gritzv1.UpdateAgentRequest{Agent: worker})
	assert.NilError(t, err)
	orchestrator.A2AAgents = nil
	_, err = h.Org.Client.UpdateAgent(t.Context(), &gritzv1.UpdateAgentRequest{Agent: orchestrator})
	assert.NilError(t, err)
	calleeToken := h.Org.CreateTaskToken(&gritzv1.CreateTaskTokenRequest{TaskId: sent.TaskId})
	callerToken := h.Org.CreateTaskToken(&gritzv1.CreateTaskTokenRequest{TaskId: caller.ID})
	agents, err := callerToken.Client.ListA2AAgents(t.Context(), &gritzv1.ListA2AAgentsRequest{TaskId: caller.ID})

	// Assert - the caller has nobody left to call.
	assert.NilError(t, err)
	assert.Assert(t, cmp.Len(agents.Agents, 0))

	// Act - the conversation goes on: a question, the answer, the result.
	_, askErr := calleeToken.Client.UpdateA2ATask(t.Context(), &gritzv1.UpdateA2ATaskRequest{
		TaskId: sent.TaskId, A2ATaskId: sent.Id, State: gritzv1.A2ATaskState_A2A_TASK_STATE_INPUT_REQUIRED, Message: "Which repo?",
	})
	answered, answerErr := callerToken.Client.SendA2AMessage(t.Context(), &gritzv1.SendA2AMessageRequest{TaskId: caller.ID, A2ATaskId: sent.Id, Text: "gritzapp/gritz."})
	_, doneErr := calleeToken.Client.UpdateA2ATask(t.Context(), &gritzv1.UpdateA2ATaskRequest{
		TaskId: sent.TaskId, A2ATaskId: sent.Id, State: gritzv1.A2ATaskState_A2A_TASK_STATE_COMPLETED, Message: "Looks good.",
	})

	// Assert
	assert.NilError(t, askErr)
	assert.NilError(t, answerErr)
	assert.Equal(t, answered.A2ATask.State, gritzv1.A2ATaskState_A2A_TASK_STATE_WORKING)
	assert.NilError(t, doneErr)

	// Act - new work, for the task that did the earlier work or for a new
	// one.
	followUp, contextErr := callerToken.Client.SendA2AMessage(t.Context(), &gritzv1.SendA2AMessageRequest{
		TaskId: caller.ID, ContextId: sent.ContextId, Text: "Review PR 8 too.",
	})
	_, newErr := callerToken.Client.SendA2AMessage(t.Context(), &gritzv1.SendA2AMessageRequest{TaskId: caller.ID, AgentId: worker.Id, Text: "Review PR 9."})

	// Assert - the list limits only new tasks.
	assert.NilError(t, contextErr)
	assert.Equal(t, followUp.A2ATask.TaskId, sent.TaskId)
	assert.Equal(t, connect.CodeOf(newErr), connect.CodePermissionDenied)
}

// TestA2ACall_Self has an agent call itself: the work goes to another task of
// the same agent, and each task's timeline tells the two apart by the task
// the other side is.
func TestA2ACall_Self(t *testing.T) {
	t.Parallel()
	// Arrange - an agent that lists itself, and a task of it.
	h := harness.New(t, nil)
	solo := h.Org.CreateAgent(&gritzv1.CreateAgentRequest{Agent: &gritzv1.Agent{
		Name: "solo", Workspace: harness.DefaultWorkspace, Runner: harness.DefaultRunner,
	}})
	solo.A2AAgents = []int64{solo.Id}
	_, err := h.Org.Client.UpdateAgent(t.Context(), &gritzv1.UpdateAgentRequest{Agent: solo})
	assert.NilError(t, err)
	caller := h.Org.CreateTask(&gritzv1.CreateTaskRequest{Name: "Solo", AgentId: solo.Id})
	token := h.Org.CreateTaskToken(&gritzv1.CreateTaskTokenRequest{TaskId: caller.ID})

	// Act - the task calls its own agent.
	resp, err := token.Client.SendA2AMessage(t.Context(), &gritzv1.SendA2AMessageRequest{
		TaskId: caller.ID, AgentId: solo.Id, Text: "Compute 1 + 1.",
	})

	// Assert - another task of the agent has the work, and each timeline
	// names the other task.
	assert.NilError(t, err)
	sent := resp.A2ATask
	callee := sent.TaskId
	assert.Assert(t, callee != caller.ID)
	assert.Equal(t, h.Org.GetTask(&gritzv1.GetTaskRequest{Id: callee}).AgentId, solo.Id)
	details := map[string]string{"a2a_task_id": sent.Id}
	ignoreEventIDs := protocmp.IgnoreFields(&gritzv1.Event{}, "id", "created_at")
	assert.DeepEqual(t,
		h.Org.ListEventsByTask(&gritzv1.ListEventsByTaskRequest{TaskId: caller.ID, Types: []string{model.EventTypeMessage}, PageSize: 200}),
		[]*gritzv1.Event{
			{TaskId: caller.ID, Payload: &gritzv1.Event_Message{Message: &gritzv1.MessagePayload{
				Text:    "Compute 1 + 1.",
				Actor:   &gritzv1.Actor{Kind: model.ActorKindTask},
				To:      &gritzv1.Actor{Kind: model.ActorKindA2A, AgentId: solo.Id, TaskId: callee},
				Details: details,
			}}},
		},
		protocmp.Transform(),
		ignoreEventIDs,
	)
	assert.DeepEqual(t,
		h.Org.ListEventsByTask(&gritzv1.ListEventsByTaskRequest{TaskId: callee, Types: []string{model.EventTypeMessage}, PageSize: 200}),
		[]*gritzv1.Event{
			{TaskId: callee, Wake: true, Payload: &gritzv1.Event_Message{Message: &gritzv1.MessagePayload{
				Text:    "Compute 1 + 1.",
				Actor:   &gritzv1.Actor{Kind: model.ActorKindA2A, AgentId: solo.Id, TaskId: caller.ID},
				Details: map[string]string{"a2a_task_id": sent.Id},
			}}},
		},
		protocmp.Transform(),
		ignoreEventIDs,
	)
}

// TestA2ACall_SendDoesNotWake asserts what a task sends is recorded on its
// own timeline without waking it: a first message, and one to an open
// a2atask, from a task whose run has ended.
func TestA2ACall_SendDoesNotWake(t *testing.T) {
	t.Parallel()
	// Arrange - the caller's run has ended.
	h := harness.New(t, nil)
	worker := h.Org.DefaultAgent
	orchestrator := h.Org.CreateAgent(&gritzv1.CreateAgentRequest{Agent: &gritzv1.Agent{
		Name:      "orchestrator",
		Workspace: harness.DefaultWorkspace,
		Runner:    harness.DefaultRunner,
		A2AAgents: []int64{worker.Id},
	}})
	caller := h.Org.CreateTask(&gritzv1.CreateTaskRequest{Name: "Orchestrate", AgentId: orchestrator.Id})
	token := h.Org.CreateTaskToken(&gritzv1.CreateTaskTokenRequest{TaskId: caller.ID})
	h.Org.SubmitRunnerEvents(&gritzv1.SubmitRunnerEventsRequest{
		Events: []*gritzv1.RunnerEvent{
			{TaskId: caller.ID, Event: "started", Version: 1},
			{TaskId: caller.ID, Event: "stopped", Version: 1},
		},
	})

	// Act
	sentResp, err := token.Client.SendA2AMessage(t.Context(), &gritzv1.SendA2AMessageRequest{TaskId: caller.ID, AgentId: worker.Id, Text: "Review PR 7."})
	assert.NilError(t, err)
	sent := sentResp.A2ATask
	_, err = token.Client.SendA2AMessage(t.Context(), &gritzv1.SendA2AMessageRequest{
		TaskId: caller.ID, A2ATaskId: sent.Id, Text: "And PR 8.",
	})

	// Assert - both are on its timeline, and it is still completed, at the
	// run it ended.
	assert.NilError(t, err)
	workerActor := &gritzv1.Actor{Kind: model.ActorKindA2A, AgentId: worker.Id, TaskId: sent.TaskId}
	details := map[string]string{"a2a_task_id": sent.Id}
	assert.DeepEqual(t,
		h.Org.ListEventsByTask(&gritzv1.ListEventsByTaskRequest{TaskId: caller.ID, Types: []string{model.EventTypeMessage}, PageSize: 200}),
		[]*gritzv1.Event{
			{TaskId: caller.ID, Payload: &gritzv1.Event_Message{Message: &gritzv1.MessagePayload{
				Text: "Review PR 7.", Actor: &gritzv1.Actor{Kind: model.ActorKindTask}, To: workerActor, Details: details,
			}}},
			{TaskId: caller.ID, Payload: &gritzv1.Event_Message{Message: &gritzv1.MessagePayload{
				Text: "And PR 8.", Actor: &gritzv1.Actor{Kind: model.ActorKindTask}, To: workerActor, Details: details,
			}}},
		},
		protocmp.Transform(),
		protocmp.IgnoreFields(&gritzv1.Event{}, "id", "created_at"),
	)
	assert.DeepEqual(t,
		caller.Get(),
		&gritzv1.Task{Id: caller.ID, Status: gritzv1.TaskStatus_COMPLETED, Command: gritzv1.TaskCommand_NONE, Version: 1},
		protocmp.Transform(),
		cmpx.OnlyProtoFields(&gritzv1.Task{}, "id", "status", "command", "version"),
	)
}

// TestA2ACall_Mutual has two agents that list each other, and a task of each
// sending to the other at once, over and over, while the tasks that get the
// work send back across, report on it and are answered at the same time.
// Nothing deadlocks, every call goes through, each side's a2atasks land on
// the gritz task whose context ID it sent to, and each caller gets one entry for every
// report on an a2atask it started.
func TestA2ACall_Mutual(t *testing.T) {
	t.Parallel()
	// Arrange - ping and pong list each other, and each has a task that
	// sends and a task the other sends to.
	h := harness.New(t, nil)
	ping := h.Org.CreateAgent(&gritzv1.CreateAgentRequest{Agent: &gritzv1.Agent{
		Name: "ping", Workspace: harness.DefaultWorkspace, Runner: harness.DefaultRunner,
	}})
	pong := h.Org.CreateAgent(&gritzv1.CreateAgentRequest{Agent: &gritzv1.Agent{
		Name: "pong", Workspace: harness.DefaultWorkspace, Runner: harness.DefaultRunner, A2AAgents: []int64{ping.Id},
	}})
	ping.A2AAgents = []int64{pong.Id}
	_, err := h.Org.Client.UpdateAgent(t.Context(), &gritzv1.UpdateAgentRequest{Agent: ping})
	assert.NilError(t, err)
	type side struct {
		task  int64
		token *harness.TaskToken
		// agent is the task's agent, and peer the agent it calls.
		agent, peer *gritzv1.Agent
		// context is the context ID of the peer's task the side sends to.
		context string
	}
	// Each side sends to a task of the other's agent: one older than the
	// side's own task, and one newer, so the two sides lock their rows in
	// opposite orders of caller and responsible task.
	pongWorker := h.Org.CreateTask(&gritzv1.CreateTaskRequest{Name: "pong worker", AgentId: pong.Id})
	pingTask := h.Org.CreateTask(&gritzv1.CreateTaskRequest{Name: "ping", AgentId: ping.Id})
	pongTask := h.Org.CreateTask(&gritzv1.CreateTaskRequest{Name: "pong", AgentId: pong.Id})
	pingWorker := h.Org.CreateTask(&gritzv1.CreateTaskRequest{Name: "ping worker", AgentId: ping.Id})
	sides := []*side{
		{
			task: pingTask.ID, token: h.Org.CreateTaskToken(&gritzv1.CreateTaskTokenRequest{TaskId: pingTask.ID}), agent: ping, peer: pong,
			context: h.Org.GetTask(&gritzv1.GetTaskRequest{Id: pongWorker.ID}).ContextId,
		},
		{
			task: pongTask.ID, token: h.Org.CreateTaskToken(&gritzv1.CreateTaskTokenRequest{TaskId: pongTask.ID}), agent: pong, peer: ping,
			context: h.Org.GetTask(&gritzv1.GetTaskRequest{Id: pingWorker.ID}).ContextId,
		},
	}
	const rounds = 8

	// Act - each side, at once: sends to the other's task by its context
	// ID; the task that gets the work sends back across to the first
	// side's agent, whose task rejects it, and asks a question, while its
	// caller sends it more; then it completes the work.
	var wg sync.WaitGroup
	errs := make(chan error, 1024)
	// want is, by task, the messages each call that went through puts on
	// the timelines of the two sides and of the tasks their work lands on.
	var mu sync.Mutex
	want := map[int64][]*gritzv1.Event{}
	for _, s := range sides {
		for round := range rounds {
			wg.Go(func() {
				ctx := t.Context()
				sentResp, err := s.token.Client.SendA2AMessage(ctx, &gritzv1.SendA2AMessageRequest{
					TaskId: s.task, ContextId: s.context, Text: fmt.Sprintf("Round %d.", round),
				})
				if err != nil {
					errs <- err
					return
				}
				sent := sentResp.A2ATask
				callee := sent.TaskId
				self := &gritzv1.Actor{Kind: model.ActorKindTask}
				sideActor := &gritzv1.Actor{Kind: model.ActorKindA2A, AgentId: s.agent.Id, TaskId: s.task}
				calleeActor := &gritzv1.Actor{Kind: model.ActorKindA2A, AgentId: s.peer.Id, TaskId: callee}
				// The side's entries carry the context ID of the task it sent
				// to; that task's own entries don't.
				details := map[string]string{"a2a_task_id": sent.Id}
				mu.Lock()
				want[s.task] = append(want[s.task], &gritzv1.Event{TaskId: s.task, Payload: &gritzv1.Event_Message{Message: &gritzv1.MessagePayload{
					Text: fmt.Sprintf("Round %d.", round), Actor: self, To: calleeActor, Details: details,
				}}})
				want[callee] = append(want[callee], &gritzv1.Event{TaskId: callee, Payload: &gritzv1.Event_Message{Message: &gritzv1.MessagePayload{
					Text: fmt.Sprintf("Round %d.", round), Actor: sideActor, Details: map[string]string{"a2a_task_id": sent.Id},
				}}})
				mu.Unlock()
				calleeToken := h.Org.CreateTaskToken(&gritzv1.CreateTaskTokenRequest{TaskId: callee})
				var inner sync.WaitGroup
				inner.Go(func() {
					backResp, err := calleeToken.Client.SendA2AMessage(ctx, &gritzv1.SendA2AMessageRequest{
						TaskId: callee, AgentId: s.agent.Id, Text: "Back at you.",
					})
					if err != nil {
						errs <- err
						return
					}
					back := backResp.A2ATask
					backActor := &gritzv1.Actor{Kind: model.ActorKindA2A, AgentId: s.agent.Id, TaskId: back.TaskId}
					mu.Lock()
					want[callee] = append(want[callee], &gritzv1.Event{TaskId: callee, Payload: &gritzv1.Event_Message{Message: &gritzv1.MessagePayload{
						Text: "Back at you.", Actor: self, To: backActor,
						Details: map[string]string{"a2a_task_id": back.Id},
					}}})
					mu.Unlock()
					backToken := h.Org.CreateTaskToken(&gritzv1.CreateTaskTokenRequest{TaskId: back.TaskId})
					_, err = backToken.Client.UpdateA2ATask(ctx, &gritzv1.UpdateA2ATaskRequest{
						TaskId: back.TaskId, A2ATaskId: back.Id, State: gritzv1.A2ATaskState_A2A_TASK_STATE_REJECTED, Message: "No.",
					})
					if err != nil {
						errs <- err
						return
					}
					mu.Lock()
					want[callee] = append(want[callee], &gritzv1.Event{TaskId: callee, Payload: &gritzv1.Event_Message{Message: &gritzv1.MessagePayload{
						Text: "No.", Actor: backActor,
						Details: map[string]string{"a2a_task_id": back.Id, "state": "rejected"},
					}}})
					mu.Unlock()
				})
				inner.Go(func() {
					_, err := calleeToken.Client.UpdateA2ATask(ctx, &gritzv1.UpdateA2ATaskRequest{
						TaskId: callee, A2ATaskId: sent.Id, State: gritzv1.A2ATaskState_A2A_TASK_STATE_INPUT_REQUIRED, Message: "Why?",
					})
					if err != nil {
						errs <- err
						return
					}
					asked := map[string]string{"a2a_task_id": sent.Id, "state": "input-required"}
					mu.Lock()
					want[callee] = append(want[callee], &gritzv1.Event{TaskId: callee, Payload: &gritzv1.Event_Message{Message: &gritzv1.MessagePayload{
						Text: "Why?", Actor: self, To: sideActor, Details: map[string]string{"a2a_task_id": sent.Id, "state": "input-required"},
					}}})
					want[s.task] = append(want[s.task], &gritzv1.Event{TaskId: s.task, Payload: &gritzv1.Event_Message{Message: &gritzv1.MessagePayload{
						Text: "Why?", Actor: calleeActor, Details: asked,
					}}})
					mu.Unlock()
				})
				inner.Go(func() {
					_, err := s.token.Client.SendA2AMessage(ctx, &gritzv1.SendA2AMessageRequest{
						TaskId: s.task, A2ATaskId: sent.Id, Text: "Because.",
					})
					if err != nil {
						errs <- err
						return
					}
					mu.Lock()
					want[s.task] = append(want[s.task], &gritzv1.Event{TaskId: s.task, Payload: &gritzv1.Event_Message{Message: &gritzv1.MessagePayload{
						Text: "Because.", Actor: self, To: calleeActor, Details: details,
					}}})
					want[callee] = append(want[callee], &gritzv1.Event{TaskId: callee, Payload: &gritzv1.Event_Message{Message: &gritzv1.MessagePayload{
						Text: "Because.", Actor: sideActor, Details: map[string]string{"a2a_task_id": sent.Id},
					}}})
					mu.Unlock()
				})
				inner.Wait()
				_, err = calleeToken.Client.UpdateA2ATask(ctx, &gritzv1.UpdateA2ATaskRequest{
					TaskId: callee, A2ATaskId: sent.Id, State: gritzv1.A2ATaskState_A2A_TASK_STATE_COMPLETED, Message: fmt.Sprintf("Done %d.", round),
				})
				if err != nil {
					errs <- err
					return
				}
				completed := map[string]string{"a2a_task_id": sent.Id, "state": "completed"}
				mu.Lock()
				want[callee] = append(want[callee], &gritzv1.Event{TaskId: callee, Payload: &gritzv1.Event_Message{Message: &gritzv1.MessagePayload{
					Text: fmt.Sprintf("Done %d.", round), Actor: self, To: sideActor, Details: map[string]string{"a2a_task_id": sent.Id, "state": "completed"},
				}}})
				want[s.task] = append(want[s.task], &gritzv1.Event{TaskId: s.task, Payload: &gritzv1.Event_Message{Message: &gritzv1.MessagePayload{
					Text: fmt.Sprintf("Done %d.", round), Actor: calleeActor, Details: completed,
				}}})
				mu.Unlock()
			})
		}
	}
	wg.Wait()
	close(errs)

	// Assert - every call went through.
	for err := range errs {
		t.Error(err)
	}
	if t.Failed() {
		t.FailNow()
	}
	// Four tasks have a side in it: the two sides, and the one task each
	// side's work landed on. Each one's timeline has every message it sent
	// and was sent, and one entry for every report on an a2atask it started,
	// in whatever order, and nothing else. Each is queued to run again.
	// The wake isn't compared: an entry wakes only a task that can start,
	// and these tasks are pending throughout.
	assert.Assert(t, cmp.Len(want, 4))
	for task, events := range want {
		for _, w := range events {
			h.Org.WaitEvent(task, func(e *gritzv1.Event) bool {
				return e.GetMessage().GetText() == w.GetMessage().Text &&
					e.GetMessage().GetDetails()["a2a_task_id"] == w.GetMessage().Details["a2a_task_id"]
			})
		}
		assert.DeepEqual(t,
			h.Org.ListEventsByTask(&gritzv1.ListEventsByTaskRequest{
				TaskId: task, Types: []string{model.EventTypeMessage, model.EventTypeExternal}, PageSize: 200,
			}),
			events,
			protocmp.Transform(),
			protocmp.IgnoreFields(&gritzv1.Event{}, "id", "created_at", "wake"),
			cmpopts.SortSlices(func(a, b *gritzv1.Event) bool {
				return a.GetMessage().GetDetails()["a2a_task_id"]+a.GetMessage().GetText() < b.GetMessage().GetDetails()["a2a_task_id"]+b.GetMessage().GetText()
			}),
		)
		assert.Equal(t, h.Org.GetTask(&gritzv1.GetTaskRequest{Id: task}).Command, gritzv1.TaskCommand_START, "task %d", task)
	}
	// Every side's a2atasks in the context it sent to are completed, on
	// one gritz task.
	for _, s := range sides {
		started, err := h.Org.Client.ListA2ATasks(t.Context(), &gritzv1.ListA2ATasksRequest{CallerTaskId: s.task})
		assert.NilError(t, err)
		assert.Assert(t, cmp.Len(started.A2ATasks, rounds))
		callees := map[int64]bool{}
		for _, a := range started.A2ATasks {
			callees[a.TaskId] = true
			assert.Equal(t, a.State, gritzv1.A2ATaskState_A2A_TASK_STATE_COMPLETED)
		}
		assert.Assert(t, cmp.Len(callees, 1))
	}
	assert.DeepEqual(t, slices.Sorted(maps.Keys(want)), []int64{pongWorker.ID, pingTask.ID, pongTask.ID, pingWorker.ID})
}

// TestA2ACall_MutualArchive archives a caller and the task working for it at
// once, each of which ends the same a2atask its own way, with every other
// pair doing the same. Nothing deadlocks, and every a2atask is ended by
// whichever archive came first: failed, and its caller told, or canceled,
// and its task told.
func TestA2ACall_MutualArchive(t *testing.T) {
	t.Parallel()
	// Arrange - callers with open work on a task each, all cancelled by a
	// user, so that they can be archived.
	h := harness.New(t, nil)
	worker := h.Org.CreateAgent(&gritzv1.CreateAgentRequest{Agent: &gritzv1.Agent{
		Name:      "worker",
		Workspace: harness.DefaultWorkspace,
		Runner:    harness.DefaultRunner,
	}})
	orchestrator := h.Org.CreateAgent(&gritzv1.CreateAgentRequest{Agent: &gritzv1.Agent{
		Name:      "orchestrator",
		Workspace: harness.DefaultWorkspace,
		Runner:    harness.DefaultRunner,
		A2AAgents: []int64{worker.Id},
	}})
	const pairs = 6
	var tasks []int64
	var sent []*gritzv1.A2ATask
	for range pairs {
		caller := h.Org.CreateTask(&gritzv1.CreateTaskRequest{Name: "Orchestrate", AgentId: orchestrator.Id})
		token := h.Org.CreateTaskToken(&gritzv1.CreateTaskTokenRequest{TaskId: caller.ID})
		resp, err := token.Client.SendA2AMessage(t.Context(), &gritzv1.SendA2AMessageRequest{TaskId: caller.ID, AgentId: worker.Id, Text: "Review PR 7."})
		assert.NilError(t, err)
		h.Org.CancelTask(&gritzv1.CancelTaskRequest{Id: caller.ID})
		h.Org.CancelTask(&gritzv1.CancelTaskRequest{Id: resp.A2ATask.TaskId})
		tasks = append(tasks, caller.ID, resp.A2ATask.TaskId)
		sent = append(sent, resp.A2ATask)
	}

	// Act - every caller and every task working for one is archived at
	// once.
	var wg sync.WaitGroup
	errs := make(chan error, len(tasks))
	for _, id := range tasks {
		wg.Go(func() {
			if _, err := h.Org.Client.ArchiveTask(t.Context(), &gritzv1.ArchiveTaskRequest{Id: id}); err != nil {
				errs <- fmt.Errorf("archive task %d: %w", id, err)
			}
		})
	}
	wg.Wait()
	close(errs)

	// Assert - every archive went through.
	for err := range errs {
		t.Error(err)
	}
	if t.Failed() {
		t.FailNow()
	}
	for _, a := range sent {
		resp, err := h.Org.Client.GetA2ATask(t.Context(), &gritzv1.GetA2ATaskRequest{Id: a.Id})
		assert.NilError(t, err)
		switch resp.A2ATask.State {
		case gritzv1.A2ATaskState_A2A_TASK_STATE_FAILED:
			// Its task's archive came first: the caller has the status
			// event, written without a wake if it was archived by then.
			failed := h.Org.WaitEvent(a.CallerTaskId, func(e *gritzv1.Event) bool {
				return e.GetExternal().GetType() == "status"
			})
			assert.DeepEqual(t,
				failed,
				&gritzv1.Event{TaskId: a.CallerTaskId, Payload: &gritzv1.Event_External{External: &gritzv1.ExternalPayload{
					Source:      "a2a",
					Type:        "status",
					Description: fmt.Sprintf(`The A2A task you sent agent #%d (task #%d) failed`, worker.Id, a.TaskId),
					Data:        "the gritz task working on this was archived",
					Details: map[string]string{
						"a2a_task_id": a.Id,
						"agent_id":    strconv.FormatInt(worker.Id, 10),
						"task_id":     strconv.FormatInt(a.TaskId, 10),
						"state":       "failed",
					},
				}}},
				protocmp.Transform(),
				protocmp.IgnoreFields(&gritzv1.Event{}, "id", "created_at", "wake"),
			)
		case gritzv1.A2ATaskState_A2A_TASK_STATE_CANCELED:
			// Its caller's archive came first: its task has the cancel
			// event.
			cancel := h.Org.WaitEvent(a.TaskId, func(e *gritzv1.Event) bool {
				return e.GetExternal().GetType() == "cancel"
			})
			assert.DeepEqual(t,
				cancel,
				&gritzv1.Event{TaskId: a.TaskId, Payload: &gritzv1.Event_External{External: &gritzv1.ExternalPayload{
					Source:      "a2a",
					Type:        "cancel",
					Description: "A2A cancel",
					Data:        "This A2A task was canceled. Stop working on it: it can no longer be updated.",
					Details:     map[string]string{"a2a_task_id": a.Id},
				}}},
				protocmp.Transform(),
				protocmp.IgnoreFields(&gritzv1.Event{}, "id", "created_at"),
			)
		default:
			t.Errorf("a2a task %s is %s", a.Id, resp.A2ATask.State)
		}
	}
}
