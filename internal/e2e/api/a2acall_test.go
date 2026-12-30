package api_test

import (
	"fmt"
	"strconv"
	"sync"
	"testing"

	"connectrpc.com/connect"
	"github.com/a2aproject/a2a-go/v2/a2a"
	"github.com/gritzapp/gritz/internal/auth/agentauth"
	"github.com/gritzapp/gritz/internal/e2e/harness"
	"github.com/gritzapp/gritz/internal/model"
	gritzv1 "github.com/gritzapp/gritz/internal/proto/gritz/v1"
	"github.com/gritzapp/gritz/internal/x/cmpx"
	"google.golang.org/protobuf/testing/protocmp"
	"gotest.tools/v3/assert"
	"gotest.tools/v3/assert/cmp"
)

// a2aCallSetup is an agent whose tasks may call another, and a task of it.
type a2aCallSetup struct {
	h *harness.Harness
	// worker is the agent that is called. It isn't published over A2A.
	worker *gritzv1.Agent
	// orchestrator lists worker in its a2a_agents.
	orchestrator *gritzv1.Agent
	// caller is a task of orchestrator, and token its task token.
	caller *harness.Task
	token  *harness.TaskToken
}

func newA2ACallSetup(t *testing.T) *a2aCallSetup {
	t.Helper()
	h := harness.New(t, nil)
	worker := h.Org.CreateAgent(&gritzv1.CreateAgentRequest{Agent: &gritzv1.Agent{
		Name:      "worker",
		Workspace: harness.DefaultWorkspace,
		Runner:    harness.DefaultRunner,
		Prompt:    "You are the worker.",
	}})
	orchestrator := h.Org.CreateAgent(&gritzv1.CreateAgentRequest{Agent: &gritzv1.Agent{
		Name:      "orchestrator",
		Workspace: harness.DefaultWorkspace,
		Runner:    harness.DefaultRunner,
		A2AAgents: []int64{worker.Id},
	}})
	caller := h.Org.CreateTask(&gritzv1.CreateTaskRequest{Name: "Orchestrate", AgentId: orchestrator.Id})
	return &a2aCallSetup{
		h:            h,
		worker:       worker,
		orchestrator: orchestrator,
		caller:       caller,
		token:        h.Org.CreateTaskToken(&gritzv1.CreateTaskTokenRequest{TaskId: caller.ID}),
	}
}

// send starts an a2atask at the worker from the caller.
func (s *a2aCallSetup) send(t *testing.T, text string) *gritzv1.A2ATask {
	t.Helper()
	resp, err := s.token.Client.SendA2AMessage(t.Context(), &gritzv1.SendA2AMessageRequest{
		TaskId:  s.caller.ID,
		AgentId: s.worker.Id,
		Text:    text,
	})
	assert.NilError(t, err)
	return resp.A2ATask
}

// runTask reports a whole run of the task at version: started, then stopped.
func runTask(h *harness.Harness, task, version int64) {
	h.Org.SubmitRunnerEvents(&gritzv1.SubmitRunnerEventsRequest{
		Events: []*gritzv1.RunnerEvent{
			{TaskId: task, Event: "started", Version: version},
			{TaskId: task, Event: "stopped", Version: version},
		},
	})
}

// isA2AStatus reports whether e is the a2a status event of the a2atask id in
// state.
func isA2AStatus(e *gritzv1.Event, id, state string) bool {
	ext := e.GetExternal()
	return ext.GetSource() == "a2a" && ext.GetType() == "status" &&
		ext.GetDetails()["a2a_task_id"] == id && ext.GetDetails()["state"] == state
}

// a2aStatusEvents returns the a2a status events of the task, oldest first.
func a2aStatusEvents(h *harness.Harness, task int64) []*gritzv1.Event {
	var events []*gritzv1.Event
	for _, e := range h.Org.ListEventsByTask(&gritzv1.ListEventsByTaskRequest{TaskId: task, Types: []string{model.EventTypeExternal}, PageSize: 200}) {
		if e.GetExternal().GetSource() == "a2a" && e.GetExternal().GetType() == "status" {
			events = append(events, e)
		}
	}
	return events
}

// TestA2ACall is a whole conversation between a task and an agent that isn't
// published over A2A: the task lists the agents it may call and sends one a
// message, the agent's task asks a question that wakes the caller, the
// caller answers, the agent's task completes the work, which wakes the
// caller again, and the caller follows up in the same context.
func TestA2ACall(t *testing.T) {
	t.Parallel()
	// Arrange
	s := newA2ACallSetup(t)
	h := s.h

	// Assert - the caller's token can call, and can't report: it serves no
	// a2atask.
	assert.DeepEqual(t, s.token.Resp.Capabilities, []string{agentauth.CapabilityA2ACall})

	// Act
	agents, err := s.token.Client.ListA2AAgents(t.Context(), &gritzv1.ListA2AAgentsRequest{TaskId: s.caller.ID})

	// Assert
	assert.NilError(t, err)
	assert.DeepEqual(t, agents.Agents, []*gritzv1.A2AAgent{{Id: s.worker.Id, Name: "worker"}}, protocmp.Transform())

	// Act - the caller hands the worker work, while its own run goes on.
	h.Org.SubmitRunnerEvents(&gritzv1.SubmitRunnerEventsRequest{Events: []*gritzv1.RunnerEvent{{TaskId: s.caller.ID, Event: "started", Version: 1}}})
	sent := s.send(t, "Review PR 7.")

	// Assert - a working a2atask of the worker, started by the caller, on a
	// new gritz task of the worker that reads it as an A2A client's message
	// after the agent's prompt.
	assert.DeepEqual(t,
		sent,
		&gritzv1.A2ATask{
			AgentId:      s.worker.Id,
			CallerTaskId: s.caller.ID,
			FirstMessage: "Review PR 7.",
			State:        gritzv1.A2ATaskState_A2A_TASK_STATE_WORKING,
		},
		protocmp.Transform(),
		protocmp.IgnoreFields(&gritzv1.A2ATask{}, "id", "context_id", "task_id", "created_at", "updated_at"),
	)
	assert.Assert(t, sent.TaskId != 0 && sent.TaskId != s.caller.ID)
	callee := sent.TaskId
	assert.DeepEqual(t,
		h.Org.GetTask(&gritzv1.GetTaskRequest{Id: callee}),
		&gritzv1.Task{Id: callee, AgentId: s.worker.Id, Status: gritzv1.TaskStatus_PENDING, Version: 1},
		protocmp.Transform(),
		cmpx.OnlyProtoFields(&gritzv1.Task{}, "id", "agent_id", "status", "version"),
	)
	var messages []*gritzv1.MessagePayload
	for _, e := range h.Org.ListEventsByTask(&gritzv1.ListEventsByTaskRequest{TaskId: callee, Types: []string{model.EventTypeMessage}}) {
		messages = append(messages, e.GetMessage())
	}
	assert.DeepEqual(t,
		messages,
		[]*gritzv1.MessagePayload{
			{Text: "You are the worker.", Actor: &gritzv1.Actor{Kind: model.ActorKindRouter}},
			{
				Text:    "Review PR 7.",
				Actor:   &gritzv1.Actor{Kind: model.ActorKindA2A},
				Details: map[string]string{"a2a_task_id": sent.Id, "context_id": sent.ContextId},
			},
		},
		protocmp.Transform(),
		protocmp.IgnoreFields(&gritzv1.Actor{}, "name"),
	)
	// The worker's task can report on it, though its agent isn't published.
	calleeToken := h.Org.CreateTaskToken(&gritzv1.CreateTaskTokenRequest{TaskId: callee})
	assert.DeepEqual(t, calleeToken.Resp.Capabilities, []string{agentauth.CapabilityA2A})

	// Act - the caller's run ends, and the worker asks a question.
	h.Org.SubmitRunnerEvents(&gritzv1.SubmitRunnerEventsRequest{Events: []*gritzv1.RunnerEvent{{TaskId: s.caller.ID, Event: "stopped", Version: 1}}})
	assert.Equal(t, s.caller.Get().Status, gritzv1.TaskStatus_COMPLETED)
	h.Org.SubmitRunnerEvents(&gritzv1.SubmitRunnerEventsRequest{Events: []*gritzv1.RunnerEvent{{TaskId: callee, Event: "started", Version: 1}}})
	_, err = calleeToken.Client.UpdateA2ATask(t.Context(), &gritzv1.UpdateA2ATaskRequest{
		TaskId: callee, A2ATaskId: sent.Id, State: gritzv1.A2ATaskState_A2A_TASK_STATE_INPUT_REQUIRED, Message: "Which repo?",
	})
	assert.NilError(t, err)

	// Assert - the caller is woken by an a2a status event with the question.
	question := h.Org.WaitEvent(s.caller.ID, func(e *gritzv1.Event) bool { return isA2AStatus(e, sent.Id, "input-required") })
	assert.Assert(t, question.Wake)
	assert.DeepEqual(t,
		question.GetExternal(),
		&gritzv1.ExternalPayload{
			Source:      "a2a",
			Type:        "status",
			Description: `The A2A task you sent agent "worker" needs your input: answer with send_a2a_message and this a2a_task_id`,
			Data:        "Which repo?",
			Details: map[string]string{
				"a2a_task_id": sent.Id,
				"context_id":  sent.ContextId,
				"agent_id":    strconv.FormatInt(s.worker.Id, 10),
				"state":       "input-required",
			},
		},
		protocmp.Transform(),
	)
	assert.DeepEqual(t,
		s.caller.Get(),
		&gritzv1.Task{Id: s.caller.ID, Status: gritzv1.TaskStatus_PENDING, Command: gritzv1.TaskCommand_START, Version: 2},
		protocmp.Transform(),
		cmpx.OnlyProtoFields(&gritzv1.Task{}, "id", "status", "command", "version"),
	)

	// Act - the caller's second run answers the question and ends.
	answered, err := s.token.Client.SendA2AMessage(t.Context(), &gritzv1.SendA2AMessageRequest{
		TaskId: s.caller.ID, A2ATaskId: sent.Id, Text: "gritzapp/gritz.",
	})
	runTask(h, s.caller.ID, 2)

	// Assert - the same a2atask is working again, and the worker's task
	// has the answer.
	assert.NilError(t, err)
	assert.Equal(t, answered.A2ATask.Id, sent.Id)
	assert.Equal(t, answered.A2ATask.State, gritzv1.A2ATaskState_A2A_TASK_STATE_WORKING)
	answer := h.Org.WaitEvent(callee, func(e *gritzv1.Event) bool { return e.GetMessage().GetText() == "gritzapp/gritz." })
	assert.Equal(t, answer.GetMessage().GetActor().GetKind(), model.ActorKindA2A)
	assert.Equal(t, answer.GetMessage().GetDetails()["a2a_task_id"], sent.Id)

	// Act - the worker completes the work.
	_, err = calleeToken.Client.UpdateA2ATask(t.Context(), &gritzv1.UpdateA2ATaskRequest{
		TaskId: callee, A2ATaskId: sent.Id, State: gritzv1.A2ATaskState_A2A_TASK_STATE_COMPLETED, Message: "Looks good.",
	})
	assert.NilError(t, err)

	// Assert - the caller is woken again, with the result.
	done := h.Org.WaitEvent(s.caller.ID, func(e *gritzv1.Event) bool { return isA2AStatus(e, sent.Id, "completed") })
	assert.Assert(t, done.Wake)
	assert.Equal(t, done.GetExternal().GetData(), "Looks good.")
	assert.Equal(t, done.GetExternal().GetDescription(), `The A2A task you sent agent "worker" completed`)
	assert.Equal(t, s.caller.Get().Version, int64(3))
	assert.Assert(t, cmp.Len(a2aStatusEvents(h, s.caller.ID), 2))

	// Act - the caller follows up in the context of the finished work.
	followUp, err := s.token.Client.SendA2AMessage(t.Context(), &gritzv1.SendA2AMessageRequest{
		TaskId: s.caller.ID, AgentId: s.worker.Id, ContextId: sent.ContextId, Text: "Review PR 8 too.",
	})

	// Assert - a new a2atask, on the gritz task that did the earlier work.
	assert.NilError(t, err)
	assert.Assert(t, followUp.A2ATask.Id != sent.Id)
	assert.Equal(t, followUp.A2ATask.ContextId, sent.ContextId)
	assert.Equal(t, followUp.A2ATask.TaskId, callee)

	// Assert - a user finds the work from either task.
	started, err := h.Org.Client.ListA2ATasks(t.Context(), &gritzv1.ListA2ATasksRequest{CallerTaskId: s.caller.ID})
	assert.NilError(t, err)
	assert.DeepEqual(t, a2aTaskIDs(started.A2ATasks), []string{followUp.A2ATask.Id, sent.Id})
	served, err := h.Org.Client.ListA2ATasks(t.Context(), &gritzv1.ListA2ATasksRequest{TaskId: callee})
	assert.NilError(t, err)
	assert.DeepEqual(t, a2aTaskIDs(served.A2ATasks), []string{followUp.A2ATask.Id, sent.Id})
	assert.Equal(t, served.A2ATasks[0].CallerTaskId, s.caller.ID)
}

func a2aTaskIDs(tasks []*gritzv1.A2ATask) []string {
	var ids []string
	for _, t := range tasks {
		ids = append(ids, t.Id)
	}
	return ids
}

// TestA2ACall_NotListed asserts the list is enforced by the server: a task
// whose agent lists nobody can't call at all, one whose agent lists an agent
// can't call another, and saving an agent rejects an agent that doesn't
// exist.
func TestA2ACall_NotListed(t *testing.T) {
	t.Parallel()
	// Arrange - the default agent lists nobody, as every agent does until
	// it is edited.
	s := newA2ACallSetup(t)
	h := s.h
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
	_, sendErr := plainToken.Client.SendA2AMessage(t.Context(), &gritzv1.SendA2AMessageRequest{TaskId: plain.ID, AgentId: s.worker.Id, Text: "Hi."})
	_, listErr := plainToken.Client.ListA2AAgents(t.Context(), &gritzv1.ListA2AAgentsRequest{TaskId: plain.ID})

	// Assert - its token has no call capability or scope.
	assert.Assert(t, cmp.Len(plainToken.Resp.Capabilities, 0))
	assert.Equal(t, connect.CodeOf(sendErr), connect.CodePermissionDenied)
	assert.Equal(t, connect.CodeOf(listErr), connect.CodePermissionDenied)

	// Act - a task that may call the worker calls an agent it doesn't list,
	// published or not, and one that doesn't exist.
	_, otherErr := s.token.Client.SendA2AMessage(t.Context(), &gritzv1.SendA2AMessageRequest{TaskId: s.caller.ID, AgentId: other.Id, Text: "Hi."})
	_, missingErr := s.token.Client.SendA2AMessage(t.Context(), &gritzv1.SendA2AMessageRequest{TaskId: s.caller.ID, AgentId: 1 << 40, Text: "Hi."})

	// Assert
	assert.Equal(t, connect.CodeOf(otherErr), connect.CodePermissionDenied)
	assert.Equal(t, connect.CodeOf(missingErr), connect.CodePermissionDenied)
	assert.Assert(t, cmp.Len(h.Org.ListTasks(&gritzv1.ListTasksRequest{}), 2))

	// Act - a task calls as another task.
	_, asOtherErr := s.token.Client.SendA2AMessage(t.Context(), &gritzv1.SendA2AMessageRequest{TaskId: plain.ID, AgentId: s.worker.Id, Text: "Hi."})

	// Assert
	assert.Equal(t, connect.CodeOf(asOtherErr), connect.CodePermissionDenied)

	// Act - an agent is saved with a list naming no agent.
	_, saveErr := h.Org.Client.CreateAgent(t.Context(), &gritzv1.CreateAgentRequest{Agent: &gritzv1.Agent{
		Name:      "broken",
		Workspace: harness.DefaultWorkspace,
		Runner:    harness.DefaultRunner,
		A2AAgents: []int64{1 << 40},
	}})

	// Assert
	assert.Equal(t, connect.CodeOf(saveErr), connect.CodeInvalidArgument)
}

// TestA2ACall_Cancel asserts a caller's cancel stops the work without
// telling the caller what it did itself, while a user's cancel of the
// caller's work wakes it.
func TestA2ACall_Cancel(t *testing.T) {
	t.Parallel()
	// Arrange
	s := newA2ACallSetup(t)
	h := s.h
	mine := s.send(t, "Review PR 7.")
	theirs := s.send(t, "Review PR 8.")
	calleeToken := h.Org.CreateTaskToken(&gritzv1.CreateTaskTokenRequest{TaskId: mine.TaskId})

	// Act
	resp, err := s.token.Client.CancelA2ACall(t.Context(), &gritzv1.CancelA2ACallRequest{TaskId: s.caller.ID, A2ATaskId: mine.Id})

	// Assert - canceled, the worker's task has the cancel event, and its
	// report is refused.
	assert.NilError(t, err)
	assert.Equal(t, resp.A2ATask.State, gritzv1.A2ATaskState_A2A_TASK_STATE_CANCELED)
	h.Org.WaitEvent(mine.TaskId, func(e *gritzv1.Event) bool {
		return e.GetExternal().GetType() == "cancel" && e.GetExternal().GetDetails()["a2a_task_id"] == mine.Id
	})
	_, err = calleeToken.Client.UpdateA2ATask(t.Context(), &gritzv1.UpdateA2ATaskRequest{
		TaskId: mine.TaskId, A2ATaskId: mine.Id, State: gritzv1.A2ATaskState_A2A_TASK_STATE_COMPLETED, Message: "Done.",
	})
	assert.Equal(t, connect.CodeOf(err), connect.CodeFailedPrecondition)
	_, err = s.token.Client.CancelA2ACall(t.Context(), &gritzv1.CancelA2ACallRequest{TaskId: s.caller.ID, A2ATaskId: mine.Id})
	assert.Equal(t, connect.CodeOf(err), connect.CodeFailedPrecondition)

	// Act - a user cancels the other one.
	_, err = h.Org.Client.CancelA2ATask(t.Context(), &gritzv1.CancelA2ATaskRequest{Id: theirs.Id})

	// Assert - the caller is told of the user's cancel, and only of it.
	assert.NilError(t, err)
	h.Org.WaitEvent(s.caller.ID, func(e *gritzv1.Event) bool { return isA2AStatus(e, theirs.Id, "canceled") })
	assert.Assert(t, cmp.Len(a2aStatusEvents(h, s.caller.ID), 1))
}

// TestA2ACall_OnlyOwn asserts a task controls only the work it started:
// another task of the same agent can't message or cancel it or reuse its
// context, and neither can an outside A2A client of the agent.
func TestA2ACall_OnlyOwn(t *testing.T) {
	t.Parallel()
	// Arrange - the worker is also published to outside clients.
	s := newA2ACallSetup(t)
	h := s.h
	s.worker.A2A = true
	_, err := h.Org.Client.UpdateAgent(t.Context(), &gritzv1.UpdateAgentRequest{Agent: s.worker})
	assert.NilError(t, err)
	sent := s.send(t, "Review PR 7.")
	sibling := h.Org.CreateTask(&gritzv1.CreateTaskRequest{Name: "Sibling", AgentId: s.orchestrator.Id})
	siblingToken := h.Org.CreateTaskToken(&gritzv1.CreateTaskTokenRequest{TaskId: sibling.ID})
	outside := h.Org.A2AAgent(s.worker.Id, h.Org.CreateKey(&gritzv1.CreateKeyRequest{Name: "client"}).Token)

	// Act - a sibling task messages and cancels the a2atask.
	_, sendErr := siblingToken.Client.SendA2AMessage(t.Context(), &gritzv1.SendA2AMessageRequest{TaskId: sibling.ID, A2ATaskId: sent.Id, Text: "Mine now."})
	_, cancelErr := siblingToken.Client.CancelA2ACall(t.Context(), &gritzv1.CancelA2ACallRequest{TaskId: sibling.ID, A2ATaskId: sent.Id})

	// Assert
	assert.Equal(t, connect.CodeOf(sendErr), connect.CodeNotFound)
	assert.Equal(t, connect.CodeOf(cancelErr), connect.CodeNotFound)

	// Act - the sibling and an outside client each use the a2atask's
	// context ID.
	siblingSent, err := siblingToken.Client.SendA2AMessage(t.Context(), &gritzv1.SendA2AMessageRequest{
		TaskId: sibling.ID, AgentId: s.worker.Id, ContextId: sent.ContextId, Text: "Same context?",
	})
	assert.NilError(t, err)
	outsideSent := outside.SendMessage(&a2a.SendMessageRequest{Message: &a2a.Message{
		ID: "m-1", ContextID: sent.ContextId, Role: a2a.MessageRoleUser, Parts: a2a.ContentParts{a2a.NewTextPart("Same context?")},
	}})

	// Assert - each gets a context of its own, on its own gritz task.
	outsideTask, err := h.Org.Client.GetA2ATask(t.Context(), &gritzv1.GetA2ATaskRequest{Id: string(outsideSent.ID)})
	assert.NilError(t, err)
	assert.Assert(t, siblingSent.A2ATask.TaskId != sent.TaskId)
	assert.Assert(t, outsideTask.A2ATask.TaskId != sent.TaskId)
	assert.Assert(t, outsideTask.A2ATask.TaskId != siblingSent.A2ATask.TaskId)
	assert.Equal(t, outsideTask.A2ATask.CallerTaskId, int64(0))

	// Act - the outside client reads, messages and cancels the caller's
	// a2atask.
	_, getErr := outside.Client.GetTask(t.Context(), &a2a.GetTaskRequest{ID: a2a.TaskID(sent.Id)})
	_, cancelErr = outside.Client.CancelTask(t.Context(), &a2a.CancelTaskRequest{ID: a2a.TaskID(sent.Id)})
	_, sendErr = outside.Client.SendMessage(t.Context(), &a2a.SendMessageRequest{Message: &a2a.Message{
		ID: "m-2", TaskID: a2a.TaskID(sent.Id), Role: a2a.MessageRoleUser, Parts: a2a.ContentParts{a2a.NewTextPart("Mine now.")},
	}})

	// Assert
	assert.ErrorIs(t, getErr, a2a.ErrTaskNotFound)
	assert.ErrorIs(t, cancelErr, a2a.ErrTaskNotFound)
	assert.ErrorIs(t, sendErr, a2a.ErrTaskNotFound)
	got, err := h.Org.Client.GetA2ATask(t.Context(), &gritzv1.GetA2ATaskRequest{Id: sent.Id})
	assert.NilError(t, err)
	assert.Equal(t, got.A2ATask.State, gritzv1.A2ATaskState_A2A_TASK_STATE_WORKING)
}

// TestA2ACall_CalleeEnds asserts the caller is woken, with the reason, when
// the work ends without the agent reporting it: its task fails, is
// archived, or keeps stopping without a report.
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
					runTask(h, callee, version)
				}
			},
			want: "agent stopped without finishing",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			// Arrange - the caller's run has ended.
			s := newA2ACallSetup(t)
			h := s.h
			sent := s.send(t, "Review PR 7.")
			runTask(h, s.caller.ID, 1)

			// Act
			tt.end(h, sent.TaskId)

			// Assert
			failed := h.Org.WaitEvent(s.caller.ID, func(e *gritzv1.Event) bool { return isA2AStatus(e, sent.Id, "failed") })
			assert.Assert(t, failed.Wake)
			assert.Equal(t, failed.GetExternal().GetData(), tt.want)
			assert.DeepEqual(t,
				s.caller.Get(),
				&gritzv1.Task{Id: s.caller.ID, Status: gritzv1.TaskStatus_PENDING, Command: gritzv1.TaskCommand_START, Version: 2},
				protocmp.Transform(),
				cmpx.OnlyProtoFields(&gritzv1.Task{}, "id", "status", "command", "version"),
			)
		})
	}
}

// TestA2ACall_CallerArchived asserts archiving a caller cancels the work it
// started that is still open, tells the tasks working on it, and leaves the
// finished work alone.
func TestA2ACall_CallerArchived(t *testing.T) {
	t.Parallel()
	// Arrange - one a2atask is done, one working and one input-required,
	// each on a gritz task of its own.
	s := newA2ACallSetup(t)
	h := s.h
	done := s.send(t, "Review PR 7.")
	working := s.send(t, "Review PR 8.")
	asking := s.send(t, "Review PR 9.")
	for id, req := range map[*gritzv1.A2ATask]*gritzv1.UpdateA2ATaskRequest{
		done:   {State: gritzv1.A2ATaskState_A2A_TASK_STATE_COMPLETED, Message: "Looks good."},
		asking: {State: gritzv1.A2ATaskState_A2A_TASK_STATE_INPUT_REQUIRED, Message: "Which repo?"},
	} {
		req.TaskId, req.A2ATaskId = id.TaskId, id.Id
		_, err := h.Org.CreateTaskToken(&gritzv1.CreateTaskTokenRequest{TaskId: id.TaskId}).Client.UpdateA2ATask(t.Context(), req)
		assert.NilError(t, err)
	}
	h.Org.WaitEvent(s.caller.ID, func(e *gritzv1.Event) bool { return isA2AStatus(e, done.Id, "completed") })
	h.Org.WaitEvent(s.caller.ID, func(e *gritzv1.Event) bool { return isA2AStatus(e, asking.Id, "input-required") })
	h.Org.CancelTask(&gritzv1.CancelTaskRequest{Id: s.caller.ID})

	// Act
	s.caller.Archive()

	// Assert - the open ones are canceled with the archive, and their
	// tasks get the cancel event.
	states := map[string]gritzv1.A2ATaskState{}
	for _, id := range []string{done.Id, working.Id, asking.Id} {
		resp, err := h.Org.Client.GetA2ATask(t.Context(), &gritzv1.GetA2ATaskRequest{Id: id})
		assert.NilError(t, err)
		states[id] = resp.A2ATask.State
	}
	assert.DeepEqual(t, states, map[string]gritzv1.A2ATaskState{
		done.Id:    gritzv1.A2ATaskState_A2A_TASK_STATE_COMPLETED,
		working.Id: gritzv1.A2ATaskState_A2A_TASK_STATE_CANCELED,
		asking.Id:  gritzv1.A2ATaskState_A2A_TASK_STATE_CANCELED,
	})
	for _, canceled := range []*gritzv1.A2ATask{working, asking} {
		ev := h.Org.WaitEvent(canceled.TaskId, func(e *gritzv1.Event) bool {
			return e.GetExternal().GetType() == "cancel" && e.GetExternal().GetDetails()["a2a_task_id"] == canceled.Id
		})
		assert.Assert(t, !ev.Wake)
	}
	// The archived caller is told nothing more, and can send nothing more.
	assert.Assert(t, cmp.Len(a2aStatusEvents(h, s.caller.ID), 2))
	_, err := s.token.Client.SendA2AMessage(t.Context(), &gritzv1.SendA2AMessageRequest{TaskId: s.caller.ID, AgentId: s.worker.Id, Text: "More."})
	assert.Equal(t, connect.CodeOf(err), connect.CodePermissionDenied)
}

// TestA2ACall_SettingsChanged asserts work under way outlives the settings
// that started it: after the called agent is unpublished and taken off the
// caller's list, its task still has update_a2a_task and reports, the caller
// is still woken and can still answer, and only new work is refused.
func TestA2ACall_SettingsChanged(t *testing.T) {
	t.Parallel()
	// Arrange - the worker is published, and has work from the caller.
	s := newA2ACallSetup(t)
	h := s.h
	s.worker.A2A = true
	_, err := h.Org.Client.UpdateAgent(t.Context(), &gritzv1.UpdateAgentRequest{Agent: s.worker})
	assert.NilError(t, err)
	sent := s.send(t, "Review PR 7.")

	// Act - the worker is unpublished and taken off the list, and both
	// tasks get new tokens, as their next sandboxes would.
	s.worker.A2A = false
	_, err = h.Org.Client.UpdateAgent(t.Context(), &gritzv1.UpdateAgentRequest{Agent: s.worker})
	assert.NilError(t, err)
	s.orchestrator.A2AAgents = nil
	_, err = h.Org.Client.UpdateAgent(t.Context(), &gritzv1.UpdateAgentRequest{Agent: s.orchestrator})
	assert.NilError(t, err)
	calleeToken := h.Org.CreateTaskToken(&gritzv1.CreateTaskTokenRequest{TaskId: sent.TaskId})
	callerToken := h.Org.CreateTaskToken(&gritzv1.CreateTaskTokenRequest{TaskId: s.caller.ID})

	// Assert - the capabilities follow the work.
	assert.DeepEqual(t, calleeToken.Resp.Capabilities, []string{agentauth.CapabilityA2A})
	assert.DeepEqual(t, callerToken.Resp.Capabilities, []string{agentauth.CapabilityA2ACall})
	agents, err := callerToken.Client.ListA2AAgents(t.Context(), &gritzv1.ListA2AAgentsRequest{TaskId: s.caller.ID})
	assert.NilError(t, err)
	assert.Assert(t, cmp.Len(agents.Agents, 0))

	// Act - the conversation goes on.
	_, err = calleeToken.Client.UpdateA2ATask(t.Context(), &gritzv1.UpdateA2ATaskRequest{
		TaskId: sent.TaskId, A2ATaskId: sent.Id, State: gritzv1.A2ATaskState_A2A_TASK_STATE_INPUT_REQUIRED, Message: "Which repo?",
	})
	assert.NilError(t, err)
	h.Org.WaitEvent(s.caller.ID, func(e *gritzv1.Event) bool { return isA2AStatus(e, sent.Id, "input-required") })
	_, err = callerToken.Client.SendA2AMessage(t.Context(), &gritzv1.SendA2AMessageRequest{TaskId: s.caller.ID, A2ATaskId: sent.Id, Text: "gritzapp/gritz."})
	assert.NilError(t, err)
	_, err = calleeToken.Client.UpdateA2ATask(t.Context(), &gritzv1.UpdateA2ATaskRequest{
		TaskId: sent.TaskId, A2ATaskId: sent.Id, State: gritzv1.A2ATaskState_A2A_TASK_STATE_COMPLETED, Message: "Looks good.",
	})
	assert.NilError(t, err)

	// Assert
	done := h.Org.WaitEvent(s.caller.ID, func(e *gritzv1.Event) bool { return isA2AStatus(e, sent.Id, "completed") })
	assert.Equal(t, done.GetExternal().GetData(), "Looks good.")

	// Act - new work, in the old context or a new one.
	_, contextErr := callerToken.Client.SendA2AMessage(t.Context(), &gritzv1.SendA2AMessageRequest{
		TaskId: s.caller.ID, AgentId: s.worker.Id, ContextId: sent.ContextId, Text: "Review PR 8 too.",
	})
	_, newErr := callerToken.Client.SendA2AMessage(t.Context(), &gritzv1.SendA2AMessageRequest{TaskId: s.caller.ID, AgentId: s.worker.Id, Text: "Review PR 9."})

	// Assert
	assert.Equal(t, connect.CodeOf(contextErr), connect.CodePermissionDenied)
	assert.Equal(t, connect.CodeOf(newErr), connect.CodePermissionDenied)
}

// TestA2ACall_Mutual has two agents that list each other, and a task of each
// calling the other at once, over and over, while the work they were handed
// is reported, answered, canceled and archived at the same time. Nothing
// deadlocks, and each caller gets exactly one notice of every a2atask of its
// own that someone else ended.
func TestA2ACall_Mutual(t *testing.T) {
	t.Parallel()
	// Arrange - ping and pong list each other.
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
		agent, peer int64
	}
	newSide := func(agent, peer *gritzv1.Agent) *side {
		task := h.Org.CreateTask(&gritzv1.CreateTaskRequest{Name: agent.Name, AgentId: agent.Id})
		return &side{task: task.ID, token: h.Org.CreateTaskToken(&gritzv1.CreateTaskTokenRequest{TaskId: task.ID}), agent: agent.Id, peer: peer.Id}
	}
	sides := []*side{newSide(ping, pong), newSide(pong, ping)}
	const rounds = 8

	// Act - each side, at once: calls the other in a context of its own,
	// so that every a2atask of a side lands on one gritz task of the peer;
	// that task calls back to the first side's agent, reports on what it
	// was handed, and its caller answers the question it asked.
	var wg sync.WaitGroup
	errs := make(chan error, 1024)
	check := func(err error) {
		if err != nil {
			errs <- err
		}
	}
	// want is, by caller task, the a2atasks it started and the state each
	// must be told of.
	var mu sync.Mutex
	want := map[int64]map[string]string{}
	expect := func(caller int64, id, state string) {
		mu.Lock()
		defer mu.Unlock()
		if want[caller] == nil {
			want[caller] = map[string]string{}
		}
		want[caller][id] = state
	}
	for _, s := range sides {
		for round := range rounds {
			wg.Go(func() {
				ctx := t.Context()
				sent, err := s.token.Client.SendA2AMessage(ctx, &gritzv1.SendA2AMessageRequest{
					TaskId: s.task, AgentId: s.peer, ContextId: "shared", Text: fmt.Sprintf("Round %d.", round),
				})
				if err != nil {
					errs <- err
					return
				}
				callee := sent.A2ATask.TaskId
				calleeToken := h.Org.CreateTaskToken(&gritzv1.CreateTaskTokenRequest{TaskId: callee})
				var inner sync.WaitGroup
				// The callee calls back across, while it reports.
				inner.Go(func() {
					back, err := calleeToken.Client.SendA2AMessage(ctx, &gritzv1.SendA2AMessageRequest{
						TaskId: callee, AgentId: s.agent, Text: "Back at you.",
					})
					if err != nil {
						errs <- err
						return
					}
					backToken := h.Org.CreateTaskToken(&gritzv1.CreateTaskTokenRequest{TaskId: back.A2ATask.TaskId})
					_, err = backToken.Client.UpdateA2ATask(ctx, &gritzv1.UpdateA2ATaskRequest{
						TaskId: back.A2ATask.TaskId, A2ATaskId: back.A2ATask.Id, State: gritzv1.A2ATaskState_A2A_TASK_STATE_REJECTED, Message: "No.",
					})
					check(err)
					expect(callee, back.A2ATask.Id, "rejected")
				})
				inner.Go(func() {
					_, err := calleeToken.Client.UpdateA2ATask(ctx, &gritzv1.UpdateA2ATaskRequest{
						TaskId: callee, A2ATaskId: sent.A2ATask.Id, State: gritzv1.A2ATaskState_A2A_TASK_STATE_INPUT_REQUIRED, Message: "Why?",
					})
					check(err)
				})
				// The caller follows up, whether or not the question beat it.
				inner.Go(func() {
					_, err := s.token.Client.SendA2AMessage(ctx, &gritzv1.SendA2AMessageRequest{
						TaskId: s.task, A2ATaskId: sent.A2ATask.Id, Text: "Because.",
					})
					check(err)
				})
				inner.Wait()
				_, err = calleeToken.Client.UpdateA2ATask(ctx, &gritzv1.UpdateA2ATaskRequest{
					TaskId: callee, A2ATaskId: sent.A2ATask.Id, State: gritzv1.A2ATaskState_A2A_TASK_STATE_COMPLETED, Message: fmt.Sprintf("Done %d.", round),
				})
				check(err)
				expect(s.task, sent.A2ATask.Id, "completed")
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
	// Each caller is told of every a2atask's end, once.
	assert.Assert(t, cmp.Len(want[sides[0].task], rounds))
	assert.Assert(t, cmp.Len(want[sides[1].task], rounds))
	for caller, a2aTasks := range want {
		for id, state := range a2aTasks {
			h.Org.WaitEvent(caller, func(e *gritzv1.Event) bool { return isA2AStatus(e, id, state) })
		}
	}
	for caller, a2aTasks := range want {
		got := map[string]int{}
		for _, e := range a2aStatusEvents(h, caller) {
			d := e.GetExternal().GetDetails()
			if d["state"] == a2aTasks[d["a2a_task_id"]] {
				got[d["a2a_task_id"]]++
			}
		}
		for id := range a2aTasks {
			assert.Equal(t, got[id], 1, "task %d: notices of a2a task %s", caller, id)
		}
		// Woken: queued to run again.
		task := h.Org.GetTask(&gritzv1.GetTaskRequest{Id: caller})
		assert.Equal(t, task.Command, gritzv1.TaskCommand_START, "task %d", caller)
	}
	// Every side's a2atasks in the shared context landed on one gritz task.
	for _, s := range sides {
		started, err := h.Org.Client.ListA2ATasks(t.Context(), &gritzv1.ListA2ATasksRequest{CallerTaskId: s.task})
		assert.NilError(t, err)
		callees := map[int64]bool{}
		for _, a := range started.A2ATasks {
			callees[a.TaskId] = true
		}
		assert.Assert(t, cmp.Len(callees, 1))
	}
}

// TestA2ACall_MutualArchive archives a caller and the task working for it at
// once, each of which ends the same a2atask its own way, with every other
// pair doing the same. Nothing deadlocks, and every a2atask ends.
func TestA2ACall_MutualArchive(t *testing.T) {
	t.Parallel()
	// Arrange - callers with open work, all finished and archivable.
	s := newA2ACallSetup(t)
	h := s.h
	const pairs = 6
	var callers, callees []int64
	var sent []*gritzv1.A2ATask
	for range pairs {
		caller := h.Org.CreateTask(&gritzv1.CreateTaskRequest{Name: "Orchestrate", AgentId: s.orchestrator.Id})
		token := h.Org.CreateTaskToken(&gritzv1.CreateTaskTokenRequest{TaskId: caller.ID})
		resp, err := token.Client.SendA2AMessage(t.Context(), &gritzv1.SendA2AMessageRequest{TaskId: caller.ID, AgentId: s.worker.Id, Text: "Review."})
		assert.NilError(t, err)
		h.Org.CancelTask(&gritzv1.CancelTaskRequest{Id: caller.ID})
		h.Org.CancelTask(&gritzv1.CancelTaskRequest{Id: resp.A2ATask.TaskId})
		callers = append(callers, caller.ID)
		callees = append(callees, resp.A2ATask.TaskId)
		sent = append(sent, resp.A2ATask)
	}

	// Act
	var wg sync.WaitGroup
	errs := make(chan error, 2*pairs)
	for _, id := range append(callers, callees...) {
		wg.Go(func() {
			if _, err := h.Org.Client.ArchiveTask(t.Context(), &gritzv1.ArchiveTaskRequest{Id: id}); err != nil {
				errs <- err
			}
		})
	}
	wg.Wait()
	close(errs)

	// Assert - each a2atask was failed by its task's archive or canceled
	// by its caller's, whichever came first.
	for err := range errs {
		t.Error(err)
	}
	for _, a := range sent {
		resp, err := h.Org.Client.GetA2ATask(t.Context(), &gritzv1.GetA2ATaskRequest{Id: a.Id})
		assert.NilError(t, err)
		assert.Assert(t, resp.A2ATask.State == gritzv1.A2ATaskState_A2A_TASK_STATE_FAILED ||
			resp.A2ATask.State == gritzv1.A2ATaskState_A2A_TASK_STATE_CANCELED, "a2a task %s is %s", a.Id, resp.A2ATask.State)
	}
}
