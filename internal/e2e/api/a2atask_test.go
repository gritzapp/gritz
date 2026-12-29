package api_test

import (
	"testing"

	"connectrpc.com/connect"
	"github.com/a2aproject/a2a-go/v2/a2a"
	"github.com/google/uuid"
	"github.com/gritzapp/gritz/internal/auth/agentauth"
	"github.com/gritzapp/gritz/internal/auth/authscope"
	"github.com/gritzapp/gritz/internal/e2e/harness"
	"github.com/gritzapp/gritz/internal/model"
	gritzv1 "github.com/gritzapp/gritz/internal/proto/gritz/v1"
	"github.com/gritzapp/gritz/internal/x/cmpx"
	"google.golang.org/protobuf/testing/protocmp"
	"gotest.tools/v3/assert"
	"gotest.tools/v3/assert/cmp"
)

// TestGetA2ATask reads an a2atask as a user: working, then waiting once its
// task's run declares a wait, and no longer waiting once a new message wakes
// the task for another run.
func TestGetA2ATask(t *testing.T) {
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
		ID: "m-1", ContextID: "c-1", Role: a2a.MessageRoleUser, Parts: a2a.ContentParts{a2a.NewTextPart("Fix the bug.")},
	}})
	tasks := h.Org.ListTasks(&gritzv1.ListTasksRequest{})
	assert.Assert(t, cmp.Len(tasks, 1))
	task := tasks[0].Id

	// Act
	resp, err := h.Org.Client.GetA2ATask(t.Context(), &gritzv1.GetA2ATaskRequest{Id: string(created.ID)})

	// Assert
	assert.NilError(t, err)
	assert.DeepEqual(t,
		resp.A2ATask,
		&gritzv1.A2ATask{
			Id:        string(created.ID),
			AgentId:   agent.Id,
			ContextId: "c-1",
			TaskId:    task,
			State:     gritzv1.A2ATaskState_A2A_TASK_STATE_WORKING,
		},
		protocmp.Transform(),
		protocmp.IgnoreFields(&gritzv1.A2ATask{}, "created_at", "updated_at"),
	)
	assert.Assert(t, resp.A2ATask.CreatedAt != nil)
	assert.Assert(t, resp.A2ATask.UpdatedAt != nil)

	// Arrange - run 1 declares a wait and completes.
	token := h.Org.CreateTaskToken(&gritzv1.CreateTaskTokenRequest{TaskId: task, Capabilities: []string{agentauth.CapabilityA2A}})
	h.Org.SubmitRunnerEvents(&gritzv1.SubmitRunnerEventsRequest{
		Events: []*gritzv1.RunnerEvent{{TaskId: task, Event: "started", Version: 1}},
	})
	_, err = token.Client.UpdateA2ATask(t.Context(), &gritzv1.UpdateA2ATaskRequest{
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

	// Act
	resp, err = h.Org.Client.GetA2ATask(t.Context(), &gritzv1.GetA2ATaskRequest{Id: string(created.ID)})

	// Assert
	assert.NilError(t, err)
	assert.DeepEqual(t,
		resp.A2ATask,
		&gritzv1.A2ATask{
			Id:            string(created.ID),
			AgentId:       agent.Id,
			ContextId:     "c-1",
			TaskId:        task,
			State:         gritzv1.A2ATaskState_A2A_TASK_STATE_WORKING,
			StatusMessage: "Waiting for CI.",
			Waiting:       true,
		},
		protocmp.Transform(),
		protocmp.IgnoreFields(&gritzv1.A2ATask{}, "created_at", "updated_at"),
	)

	// Arrange - a new a2atask in the context wakes the task for run 2.
	a.SendMessage(&a2a.SendMessageRequest{Message: &a2a.Message{
		ID: "m-2", ContextID: "c-1", Role: a2a.MessageRoleUser, Parts: a2a.ContentParts{a2a.NewTextPart("Also fix the tests.")},
	}})
	assert.Equal(t, h.Org.GetTask(&gritzv1.GetTaskRequest{Id: task}).Version, int64(2))

	// Act
	resp, err = h.Org.Client.GetA2ATask(t.Context(), &gritzv1.GetA2ATaskRequest{Id: string(created.ID)})

	// Assert - run 1's wait doesn't count for run 2.
	assert.NilError(t, err)
	assert.DeepEqual(t,
		resp.A2ATask,
		&gritzv1.A2ATask{
			Id:            string(created.ID),
			AgentId:       agent.Id,
			ContextId:     "c-1",
			TaskId:        task,
			State:         gritzv1.A2ATaskState_A2A_TASK_STATE_WORKING,
			StatusMessage: "Waiting for CI.",
		},
		protocmp.Transform(),
		protocmp.IgnoreFields(&gritzv1.A2ATask{}, "created_at", "updated_at"),
	)
}

// TestGetA2ATask_NotFound asserts another org's a2atask and an ID that isn't
// a UUID are not found.
func TestGetA2ATask_NotFound(t *testing.T) {
	t.Parallel()
	// Arrange
	h := harness.New(t, nil)
	other := h.Server.CreateOrg()
	agent := other.CreateAgent(&gritzv1.CreateAgentRequest{Agent: &gritzv1.Agent{
		Name:      "theirs",
		Workspace: harness.DefaultWorkspace,
		Runner:    harness.DefaultRunner,
		Triggers:  []*gritzv1.AgentTrigger{{Source: "a2a", Type: "message", Public: true}},
	}})
	created := other.A2AAgent(agent.Id, other.CreateKey(&gritzv1.CreateKeyRequest{Name: "client"}).Token).SendMessage(&a2a.SendMessageRequest{Message: &a2a.Message{
		ID: "m-1", ContextID: "c-1", Role: a2a.MessageRoleUser, Parts: a2a.ContentParts{a2a.NewTextPart("Fix the bug.")},
	}})

	// Act
	_, otherOrg := h.Org.Client.GetA2ATask(t.Context(), &gritzv1.GetA2ATaskRequest{Id: string(created.ID)})
	_, malformed := h.Org.Client.GetA2ATask(t.Context(), &gritzv1.GetA2ATaskRequest{Id: "not-a-uuid"})

	// Assert
	assert.Equal(t, connect.CodeOf(otherOrg), connect.CodeNotFound)
	assert.Equal(t, connect.CodeOf(malformed), connect.CodeNotFound)
}

// TestListA2ATasks pages through the org's a2atasks newest first, and filters
// them by gritz task, and by agent and context.
func TestListA2ATasks(t *testing.T) {
	t.Parallel()
	// Arrange - fixer's trigger creates a task for each of its messages, as
	// does reviewer's; both agents get a message in a context named c-1.
	h := harness.New(t, nil)
	token := h.Org.CreateKey(&gritzv1.CreateKeyRequest{Name: "client"}).Token
	fixer := h.Org.CreateAgent(&gritzv1.CreateAgentRequest{Agent: &gritzv1.Agent{
		Name:      "fixer",
		Workspace: harness.DefaultWorkspace,
		Runner:    harness.DefaultRunner,
		Triggers:  []*gritzv1.AgentTrigger{{Source: "a2a", Type: "message", Public: true}},
	}})
	reviewer := h.Org.CreateAgent(&gritzv1.CreateAgentRequest{Agent: &gritzv1.Agent{
		Name:      "reviewer",
		Workspace: harness.DefaultWorkspace,
		Runner:    harness.DefaultRunner,
		Triggers:  []*gritzv1.AgentTrigger{{Source: "a2a", Type: "message", Public: true}},
	}})
	first := h.Org.A2AAgent(fixer.Id, token).SendMessage(&a2a.SendMessageRequest{Message: &a2a.Message{
		ID: "m-1", ContextID: "c-1", Role: a2a.MessageRoleUser, Parts: a2a.ContentParts{a2a.NewTextPart("Fix the bug.")},
	}})
	second := h.Org.A2AAgent(fixer.Id, token).SendMessage(&a2a.SendMessageRequest{Message: &a2a.Message{
		ID: "m-2", ContextID: "c-2", Role: a2a.MessageRoleUser, Parts: a2a.ContentParts{a2a.NewTextPart("Fix another bug.")},
	}})
	third := h.Org.A2AAgent(reviewer.Id, token).SendMessage(&a2a.SendMessageRequest{Message: &a2a.Message{
		ID: "m-3", ContextID: "c-1", Role: a2a.MessageRoleUser, Parts: a2a.ContentParts{a2a.NewTextPart("Review the fix.")},
	}})
	tasks := h.Org.ListTasks(&gritzv1.ListTasksRequest{})
	assert.Assert(t, cmp.Len(tasks, 3))

	// Act - the first page.
	page, err := h.Org.Client.ListA2ATasks(t.Context(), &gritzv1.ListA2ATasksRequest{PageSize: 2})

	// Assert
	assert.NilError(t, err)
	assert.DeepEqual(t,
		page.A2ATasks,
		[]*gritzv1.A2ATask{
			{Id: string(third.ID), AgentId: reviewer.Id, ContextId: "c-1", TaskId: tasks[0].Id},
			{Id: string(second.ID), AgentId: fixer.Id, ContextId: "c-2", TaskId: tasks[1].Id},
		},
		protocmp.Transform(),
		cmpx.OnlyProtoFields(&gritzv1.A2ATask{}, "id", "agent_id", "context_id", "task_id"),
	)
	assert.Assert(t, page.NextPageToken != "")

	// Act - the next page.
	page, err = h.Org.Client.ListA2ATasks(t.Context(), &gritzv1.ListA2ATasksRequest{PageSize: 2, PageToken: page.NextPageToken})

	// Assert
	assert.NilError(t, err)
	assert.DeepEqual(t,
		page.A2ATasks,
		[]*gritzv1.A2ATask{{Id: string(first.ID), AgentId: fixer.Id, ContextId: "c-1", TaskId: tasks[2].Id}},
		protocmp.Transform(),
		cmpx.OnlyProtoFields(&gritzv1.A2ATask{}, "id", "agent_id", "context_id", "task_id"),
	)
	assert.Equal(t, page.NextPageToken, "")

	// Act - fixer's c-1, which isn't reviewer's.
	byContext, err := h.Org.Client.ListA2ATasks(t.Context(), &gritzv1.ListA2ATasksRequest{AgentId: fixer.Id, ContextId: "c-1"})

	// Assert
	assert.NilError(t, err)
	assert.DeepEqual(t,
		byContext.A2ATasks,
		[]*gritzv1.A2ATask{{Id: string(first.ID)}},
		protocmp.Transform(),
		cmpx.OnlyProtoFields(&gritzv1.A2ATask{}, "id"),
	)

	// Act - the a2atasks of reviewer's task.
	byTask, err := h.Org.Client.ListA2ATasks(t.Context(), &gritzv1.ListA2ATasksRequest{TaskId: tasks[0].Id})

	// Assert
	assert.NilError(t, err)
	assert.DeepEqual(t,
		byTask.A2ATasks,
		[]*gritzv1.A2ATask{{Id: string(third.ID)}},
		protocmp.Transform(),
		cmpx.OnlyProtoFields(&gritzv1.A2ATask{}, "id"),
	)
}

// TestListA2ATasks_InvalidArgument asserts a context needs its agent, and a
// page token is bound to the filters it was minted for.
func TestListA2ATasks_InvalidArgument(t *testing.T) {
	t.Parallel()
	// Arrange - two a2atasks of one agent, so a page of one has a next one.
	h := harness.New(t, nil)
	agent := h.Org.CreateAgent(&gritzv1.CreateAgentRequest{Agent: &gritzv1.Agent{
		Name:      "fixer",
		Workspace: harness.DefaultWorkspace,
		Runner:    harness.DefaultRunner,
		Triggers:  []*gritzv1.AgentTrigger{{Source: "a2a", Type: "message", Public: true}},
	}})
	a := h.Org.A2AAgent(agent.Id, h.Org.CreateKey(&gritzv1.CreateKeyRequest{Name: "client"}).Token)
	a.SendMessage(&a2a.SendMessageRequest{Message: &a2a.Message{
		ID: "m-1", ContextID: "c-1", Role: a2a.MessageRoleUser, Parts: a2a.ContentParts{a2a.NewTextPart("Fix the bug.")},
	}})
	a.SendMessage(&a2a.SendMessageRequest{Message: &a2a.Message{
		ID: "m-2", ContextID: "c-2", Role: a2a.MessageRoleUser, Parts: a2a.ContentParts{a2a.NewTextPart("Fix another bug.")},
	}})
	page, err := h.Org.Client.ListA2ATasks(t.Context(), &gritzv1.ListA2ATasksRequest{PageSize: 1, AgentId: agent.Id})
	assert.NilError(t, err)
	assert.Assert(t, page.NextPageToken != "")

	// Act
	_, noAgent := h.Org.Client.ListA2ATasks(t.Context(), &gritzv1.ListA2ATasksRequest{ContextId: "c-1"})
	_, otherFilters := h.Org.Client.ListA2ATasks(t.Context(), &gritzv1.ListA2ATasksRequest{PageSize: 1, PageToken: page.NextPageToken})

	// Assert
	assert.Equal(t, connect.CodeOf(noAgent), connect.CodeInvalidArgument)
	assert.Equal(t, connect.CodeOf(otherFilters), connect.CodeInvalidArgument)
}

// TestCancelA2ATask has a user cancel an a2atask: the A2A client reads it
// canceled, the cancel reaches the context's task without waking or
// cancelling it, and a second cancel is refused.
func TestCancelA2ATask(t *testing.T) {
	t.Parallel()
	// Arrange - the context's task receives its cancels through its link,
	// and its run is going.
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
		ID: "m-1", ContextID: "c-1", Role: a2a.MessageRoleUser, Parts: a2a.ContentParts{a2a.NewTextPart("Fix the bug.")},
	}})
	tasks := h.Org.ListTasks(&gritzv1.ListTasksRequest{})
	assert.Assert(t, cmp.Len(tasks, 1))
	task := tasks[0].Id
	h.Org.SubmitRunnerEvents(&gritzv1.SubmitRunnerEventsRequest{
		Events: []*gritzv1.RunnerEvent{{TaskId: task, Event: "started", Version: 1}},
	})

	// Act
	resp, err := h.Org.Client.CancelA2ATask(t.Context(), &gritzv1.CancelA2ATaskRequest{Id: string(created.ID)})

	// Assert
	assert.NilError(t, err)
	assert.DeepEqual(t,
		resp.A2ATask,
		&gritzv1.A2ATask{
			Id:        string(created.ID),
			AgentId:   agent.Id,
			ContextId: "c-1",
			TaskId:    task,
			State:     gritzv1.A2ATaskState_A2A_TASK_STATE_CANCELED,
		},
		protocmp.Transform(),
		protocmp.IgnoreFields(&gritzv1.A2ATask{}, "created_at", "updated_at"),
	)
	assert.Equal(t, a.GetTask(&a2a.GetTaskRequest{ID: created.ID}).Status.State, a2a.TaskStateCanceled)
	got := h.Org.GetTask(&gritzv1.GetTaskRequest{Id: task})
	assert.Equal(t, got.Status, gritzv1.TaskStatus_RUNNING)
	assert.Equal(t, got.Version, int64(1))
	events := h.Org.ListEventsByTask(&gritzv1.ListEventsByTaskRequest{TaskId: task, Types: []string{model.EventTypeExternal}})
	assert.Assert(t, cmp.Len(events, 2))
	assert.DeepEqual(t,
		events[1],
		&gritzv1.Event{
			TaskId: task,
			Payload: &gritzv1.Event_External{External: &gritzv1.ExternalPayload{
				Description: "A2A cancel",
				Url:         "urn:gritz:a2a:context:c-1",
				Details:     map[string]string{"a2a_task_id": string(created.ID), "context_id": "c-1"},
				Source:      "a2a",
				Type:        "cancel",
			}},
		},
		protocmp.Transform(),
		protocmp.IgnoreFields(&gritzv1.Event{}, "id", "created_at"),
		protocmp.IgnoreFields(&gritzv1.ExternalPayload{}, "data"),
	)

	// Act - again.
	_, again := h.Org.Client.CancelA2ATask(t.Context(), &gritzv1.CancelA2ATaskRequest{Id: string(created.ID)})
	_, unknown := h.Org.Client.CancelA2ATask(t.Context(), &gritzv1.CancelA2ATaskRequest{Id: uuid.NewString()})

	// Assert
	assert.Equal(t, connect.CodeOf(again), connect.CodeFailedPrecondition)
	assert.Equal(t, connect.CodeOf(unknown), connect.CodeNotFound)
}

// TestA2ATaskScopes asserts reading a2atasks needs a2a_task.read and
// cancelling them a2a_task.write, which a task's token doesn't have, even
// with the a2a capability.
func TestA2ATaskScopes(t *testing.T) {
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
	created := h.Org.A2AAgent(agent.Id, h.Org.CreateKey(&gritzv1.CreateKeyRequest{Name: "client"}).Token).SendMessage(&a2a.SendMessageRequest{Message: &a2a.Message{
		ID: "m-1", ContextID: "c-1", Role: a2a.MessageRoleUser, Parts: a2a.ContentParts{a2a.NewTextPart("Fix the bug.")},
	}})
	tasks := h.Org.ListTasks(&gritzv1.ListTasksRequest{})
	assert.Assert(t, cmp.Len(tasks, 1))
	token := h.Org.CreateTaskToken(&gritzv1.CreateTaskTokenRequest{TaskId: tasks[0].Id, Capabilities: []string{agentauth.CapabilityA2A}})
	reader := h.Org.CreateScopedKey(authscope.Scopes{authscope.New(authscope.OpA2ATaskRead)})

	// Act
	_, tokenGet := token.Client.GetA2ATask(t.Context(), &gritzv1.GetA2ATaskRequest{Id: string(created.ID)})
	_, tokenList := token.Client.ListA2ATasks(t.Context(), &gritzv1.ListA2ATasksRequest{TaskId: tasks[0].Id})
	_, tokenCancel := token.Client.CancelA2ATask(t.Context(), &gritzv1.CancelA2ATaskRequest{Id: string(created.ID)})
	_, readerGet := reader.Client.GetA2ATask(t.Context(), &gritzv1.GetA2ATaskRequest{Id: string(created.ID)})
	_, readerList := reader.Client.ListA2ATasks(t.Context(), &gritzv1.ListA2ATasksRequest{})
	_, readerCancel := reader.Client.CancelA2ATask(t.Context(), &gritzv1.CancelA2ATaskRequest{Id: string(created.ID)})

	// Assert
	assert.Equal(t, connect.CodeOf(tokenGet), connect.CodePermissionDenied)
	assert.Equal(t, connect.CodeOf(tokenList), connect.CodePermissionDenied)
	assert.Equal(t, connect.CodeOf(tokenCancel), connect.CodePermissionDenied)
	assert.NilError(t, readerGet)
	assert.NilError(t, readerList)
	assert.Equal(t, connect.CodeOf(readerCancel), connect.CodePermissionDenied)
}

// TestUpdateA2ATask_Recorded has a completed task report on its a2atask: the
// report is on the task's timeline, and the task stays completed.
func TestUpdateA2ATask_Recorded(t *testing.T) {
	t.Parallel()
	// Arrange - run 1 declares a wait and completes.
	h := harness.New(t, nil)
	agent := h.Org.CreateAgent(&gritzv1.CreateAgentRequest{Agent: &gritzv1.Agent{
		Name:      "fixer",
		Workspace: harness.DefaultWorkspace,
		Runner:    harness.DefaultRunner,
		Triggers:  []*gritzv1.AgentTrigger{{Source: "a2a", Type: "message", Public: true, Link: "a2a"}},
		Links:     []*gritzv1.AgentLink{{Type: "a2a.context", Kind: "a2a"}},
	}})
	created := h.Org.A2AAgent(agent.Id, h.Org.CreateKey(&gritzv1.CreateKeyRequest{Name: "client"}).Token).SendMessage(&a2a.SendMessageRequest{Message: &a2a.Message{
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
		Message:   "PR #42 is open, waiting for it to merge.",
	})
	assert.NilError(t, err)
	h.Org.SubmitRunnerEvents(&gritzv1.SubmitRunnerEventsRequest{
		Events: []*gritzv1.RunnerEvent{{TaskId: task, Event: "stopped", Version: 1}},
	})

	// Act
	_, err = token.Client.UpdateA2ATask(t.Context(), &gritzv1.UpdateA2ATaskRequest{
		TaskId:    task,
		A2ATaskId: string(created.ID),
		State:     gritzv1.A2ATaskState_A2A_TASK_STATE_COMPLETED,
		Message:   "PR #42 merged.",
	})

	// Assert - both reports are recorded, and neither woke the task.
	assert.NilError(t, err)
	assert.DeepEqual(t,
		h.Org.ListEventsByTask(&gritzv1.ListEventsByTaskRequest{TaskId: task, Types: []string{model.EventTypeA2ATask}}),
		[]*gritzv1.Event{
			{TaskId: task, Payload: &gritzv1.Event_A2ATask{A2ATask: &gritzv1.A2ATaskPayload{
				A2ATaskId: string(created.ID),
				ContextId: "c-1",
				State:     gritzv1.A2ATaskState_A2A_TASK_STATE_WORKING,
				Waiting:   true,
				Message:   "PR #42 is open, waiting for it to merge.",
				Actor:     &gritzv1.Actor{Kind: "task"},
			}}},
			{TaskId: task, Payload: &gritzv1.Event_A2ATask{A2ATask: &gritzv1.A2ATaskPayload{
				A2ATaskId: string(created.ID),
				ContextId: "c-1",
				State:     gritzv1.A2ATaskState_A2A_TASK_STATE_COMPLETED,
				Message:   "PR #42 merged.",
				Actor:     &gritzv1.Actor{Kind: "task"},
			}}},
		},
		protocmp.Transform(),
		protocmp.IgnoreFields(&gritzv1.Event{}, "id", "created_at"),
	)
	got := h.Org.GetTask(&gritzv1.GetTaskRequest{Id: task})
	assert.Equal(t, got.Status, gritzv1.TaskStatus_COMPLETED)
	assert.Equal(t, got.Version, int64(1))
}
