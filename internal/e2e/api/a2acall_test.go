package api_test

import (
	"fmt"
	"strconv"
	"sync"
	"testing"

	"connectrpc.com/connect"
	"github.com/a2aproject/a2a-go/v2/a2a"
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

// isA2AReport reports whether e is the message from the agent's task that
// tells a caller its a2atask id is in state, with the agent's words.
func isA2AReport(e *gritzv1.Event, id, state string) bool {
	m := e.GetMessage()
	return m.GetActor().GetKind() == model.ActorKindA2A &&
		m.GetDetails()["a2a_task_id"] == id && m.GetDetails()["state"] == state
}

// isA2AStatus reports whether e is the a2a status event that tells a caller
// its a2atask id ended in state without a report from its agent.
func isA2AStatus(e *gritzv1.Event, id, state string) bool {
	ext := e.GetExternal()
	return ext.GetSource() == "a2a" && ext.GetType() == "status" &&
		ext.GetDetails()["a2a_task_id"] == id && ext.GetDetails()["state"] == state
}

// a2aNotice is what a caller task was told of an a2atask it started.
type a2aNotice struct {
	A2ATaskID string
	State     string
	// Reported is whether it was told with the agent's message, rather than
	// with an a2a status event.
	Reported bool
}

// a2aNotices returns what the task was told of the a2atasks it started,
// oldest first.
func a2aNotices(h *harness.Harness, task int64) []a2aNotice {
	var notices []a2aNotice
	for _, e := range h.Org.ListEventsByTask(&gritzv1.ListEventsByTaskRequest{TaskId: task, PageSize: 200}) {
		if m := e.GetMessage(); m.GetActor().GetKind() == model.ActorKindA2A && m.GetDetails()["state"] != "" {
			notices = append(notices, a2aNotice{A2ATaskID: m.GetDetails()["a2a_task_id"], State: m.GetDetails()["state"], Reported: true})
		}
		if ext := e.GetExternal(); ext.GetSource() == "a2a" && ext.GetType() == "status" {
			notices = append(notices, a2aNotice{A2ATaskID: ext.GetDetails()["a2a_task_id"], State: ext.GetDetails()["state"]})
		}
	}
	return notices
}

// messages returns the task's message events, oldest first.
func messages(h *harness.Harness, task int64) []*gritzv1.Event {
	return h.Org.ListEventsByTask(&gritzv1.ListEventsByTaskRequest{TaskId: task, Types: []string{model.EventTypeMessage}, PageSize: 200})
}

// TestA2ACall is a whole conversation between a task and an agent that isn't
// published over A2A: the task lists the agents it may call and sends one a
// message, the agent's task asks a question that wakes the caller, the
// caller answers, the agent's task completes the work, which wakes the
// caller again, and the caller follows up in the same context. Both tasks'
// timelines have the conversation, each naming the other's agent and task.
func TestA2ACall(t *testing.T) {
	t.Parallel()
	// Arrange
	s := newA2ACallSetup(t)
	h := s.h

	// Act
	agents, err := s.token.Client.ListA2AAgents(t.Context(), &gritzv1.ListA2AAgentsRequest{TaskId: s.caller.ID})

	// Assert
	assert.NilError(t, err)
	assert.DeepEqual(t, agents.Agents, []*gritzv1.A2AAgent{{Id: s.worker.Id, Name: "worker"}}, protocmp.Transform())

	// Act - the caller hands the worker work, while its own run goes on.
	h.Org.SubmitRunnerEvents(&gritzv1.SubmitRunnerEventsRequest{Events: []*gritzv1.RunnerEvent{{TaskId: s.caller.ID, Event: "started", Version: 1}}})
	sent := s.send(t, "Review PR 7.")

	// Assert - a working a2atask of the worker, started by the caller, on a
	// new gritz task of the worker that reads it as a message from the
	// caller's agent and task, after the agent's prompt.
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
	details := map[string]string{"a2a_task_id": sent.Id, "context_id": sent.ContextId}
	orchestrator := &gritzv1.Actor{Kind: model.ActorKindA2A, Name: "orchestrator", TaskId: s.caller.ID}
	worker := &gritzv1.Actor{Kind: model.ActorKindA2A, Name: "worker", TaskId: callee}
	self := &gritzv1.Actor{Kind: model.ActorKindTask}
	ignoreEventIDs := protocmp.IgnoreFields(&gritzv1.Event{}, "id", "created_at")
	assert.DeepEqual(t,
		messages(h, callee),
		[]*gritzv1.Event{
			{TaskId: callee, Wake: true, Payload: &gritzv1.Event_Message{Message: &gritzv1.MessagePayload{
				Text: "You are the worker.", Actor: &gritzv1.Actor{Kind: model.ActorKindRouter},
			}}},
			{TaskId: callee, Wake: true, Payload: &gritzv1.Event_Message{Message: &gritzv1.MessagePayload{
				Text: "Review PR 7.", Actor: orchestrator, Details: details,
			}}},
		},
		protocmp.Transform(),
		ignoreEventIDs,
	)
	// The caller's timeline has what it sent, addressed to the worker's
	// task, and its run goes on undisturbed.
	assert.DeepEqual(t,
		messages(h, s.caller.ID),
		[]*gritzv1.Event{
			{TaskId: s.caller.ID, Payload: &gritzv1.Event_Message{Message: &gritzv1.MessagePayload{
				Text: "Review PR 7.", Actor: self, To: worker, Details: details,
			}}},
		},
		protocmp.Transform(),
		ignoreEventIDs,
	)
	assert.DeepEqual(t,
		s.caller.Get(),
		&gritzv1.Task{Id: s.caller.ID, Status: gritzv1.TaskStatus_RUNNING, Command: gritzv1.TaskCommand_NONE, Version: 1},
		protocmp.Transform(),
		cmpx.OnlyProtoFields(&gritzv1.Task{}, "id", "status", "command", "version"),
	)
	// The worker's task can report on it, though its agent isn't published.
	calleeToken := h.Org.CreateTaskToken(&gritzv1.CreateTaskTokenRequest{TaskId: callee})

	// Act - the caller's run ends, and the worker asks a question.
	h.Org.SubmitRunnerEvents(&gritzv1.SubmitRunnerEventsRequest{Events: []*gritzv1.RunnerEvent{{TaskId: s.caller.ID, Event: "stopped", Version: 1}}})
	assert.Equal(t, s.caller.Get().Status, gritzv1.TaskStatus_COMPLETED)
	h.Org.SubmitRunnerEvents(&gritzv1.SubmitRunnerEventsRequest{Events: []*gritzv1.RunnerEvent{{TaskId: callee, Event: "started", Version: 1}}})
	_, err = calleeToken.Client.UpdateA2ATask(t.Context(), &gritzv1.UpdateA2ATaskRequest{
		TaskId: callee, A2ATaskId: sent.Id, State: gritzv1.A2ATaskState_A2A_TASK_STATE_INPUT_REQUIRED, Message: "Which repo?",
	})
	assert.NilError(t, err)

	// Assert - the caller is woken by the worker's question, as a message
	// from the worker's task.
	question := h.Org.WaitEvent(s.caller.ID, func(e *gritzv1.Event) bool { return isA2AReport(e, sent.Id, "input-required") })
	asked := map[string]string{"a2a_task_id": sent.Id, "context_id": sent.ContextId, "state": "input-required"}
	assert.DeepEqual(t,
		question,
		&gritzv1.Event{TaskId: s.caller.ID, Wake: true, Payload: &gritzv1.Event_Message{Message: &gritzv1.MessagePayload{
			Text: "Which repo?", Actor: worker, Details: asked,
		}}},
		protocmp.Transform(),
		ignoreEventIDs,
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
	h.Org.WaitEvent(callee, func(e *gritzv1.Event) bool { return e.GetMessage().GetText() == "gritzapp/gritz." })

	// Act - the worker completes the work.
	_, err = calleeToken.Client.UpdateA2ATask(t.Context(), &gritzv1.UpdateA2ATaskRequest{
		TaskId: callee, A2ATaskId: sent.Id, State: gritzv1.A2ATaskState_A2A_TASK_STATE_COMPLETED, Message: "Looks good.",
	})
	assert.NilError(t, err)

	// Assert - the caller is woken again, with the result.
	h.Org.WaitEvent(s.caller.ID, func(e *gritzv1.Event) bool { return isA2AReport(e, sent.Id, "completed") })
	assert.Equal(t, s.caller.Get().Version, int64(3))
	assert.DeepEqual(t, a2aNotices(h, s.caller.ID), []a2aNotice{
		{A2ATaskID: sent.Id, State: "input-required", Reported: true},
		{A2ATaskID: sent.Id, State: "completed", Reported: true},
	})
	// Both timelines have the whole conversation: on each, the task's own
	// messages are addressed to the other, and the other's come from it.
	completed := map[string]string{"a2a_task_id": sent.Id, "context_id": sent.ContextId, "state": "completed"}
	message := func(task int64, wake bool, m *gritzv1.MessagePayload) *gritzv1.Event {
		return &gritzv1.Event{TaskId: task, Wake: wake, Payload: &gritzv1.Event_Message{Message: m}}
	}
	assert.DeepEqual(t,
		messages(h, s.caller.ID),
		[]*gritzv1.Event{
			message(s.caller.ID, false, &gritzv1.MessagePayload{Text: "Review PR 7.", Actor: self, To: worker, Details: details}),
			message(s.caller.ID, true, &gritzv1.MessagePayload{Text: "Which repo?", Actor: worker, Details: asked}),
			message(s.caller.ID, false, &gritzv1.MessagePayload{Text: "gritzapp/gritz.", Actor: self, To: worker, Details: details}),
			message(s.caller.ID, true, &gritzv1.MessagePayload{Text: "Looks good.", Actor: worker, Details: completed}),
		},
		protocmp.Transform(),
		ignoreEventIDs,
	)
	assert.DeepEqual(t,
		messages(h, callee),
		[]*gritzv1.Event{
			message(callee, true, &gritzv1.MessagePayload{Text: "You are the worker.", Actor: &gritzv1.Actor{Kind: model.ActorKindRouter}}),
			message(callee, true, &gritzv1.MessagePayload{Text: "Review PR 7.", Actor: orchestrator, Details: details}),
			message(callee, false, &gritzv1.MessagePayload{Text: "Which repo?", Actor: self, To: orchestrator, Details: asked}),
			message(callee, true, &gritzv1.MessagePayload{Text: "gritzapp/gritz.", Actor: orchestrator, Details: details}),
			message(callee, false, &gritzv1.MessagePayload{Text: "Looks good.", Actor: self, To: orchestrator, Details: completed}),
		},
		protocmp.Transform(),
		ignoreEventIDs,
	)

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

// TestListA2ATasks_Related lists, in one page and newest first, the a2atasks
// a task is on either side of, the one it started and the one it serves for
// another task, and no others.
func TestListA2ATasks_Related(t *testing.T) {
	t.Parallel()
	// Arrange - the worker is published and lists itself. The orchestrator's
	// task sends it work, and the worker's task that gets it sends work of
	// its own to the worker.
	s := newA2ACallSetup(t)
	h := s.h
	s.worker.A2A = true
	s.worker.A2AAgents = []int64{s.worker.Id}
	_, err := h.Org.Client.UpdateAgent(t.Context(), &gritzv1.UpdateAgentRequest{Agent: s.worker})
	assert.NilError(t, err)
	parent := s.send(t, "Review PR 7.")
	middle := parent.TaskId
	middleToken := h.Org.CreateTaskToken(&gritzv1.CreateTaskTokenRequest{TaskId: middle})
	child, err := middleToken.Client.SendA2AMessage(t.Context(), &gritzv1.SendA2AMessageRequest{
		TaskId: middle, AgentId: s.worker.Id, Text: "Read the diff.",
	})
	assert.NilError(t, err)
	// An unrelated a2atask of an outside client, on a task of its own.
	outside := h.Org.A2AAgent(s.worker.Id, h.Org.CreateKey(&gritzv1.CreateKeyRequest{Name: "client"}).Token)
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
			{Id: parent.Id, TaskId: middle, CallerTaskId: s.caller.ID},
		},
		protocmp.Transform(),
		cmpx.OnlyProtoFields(&gritzv1.A2ATask{}, "id", "task_id", "caller_task_id"),
	)
	assert.Equal(t, resp.NextPageToken, "")
}

func a2aTaskIDs(tasks []*gritzv1.A2ATask) []string {
	var ids []string
	for _, t := range tasks {
		ids = append(ids, t.Id)
	}
	return ids
}

// TestA2ACall_NotListed asserts the list is enforced by the server, for
// every call: a task whose agent lists nobody has nobody to call, one whose
// agent lists an agent can't call another, no task's token acts as another
// task, and saving an agent rejects an agent that doesn't exist.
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
	plainAgents, listErr := plainToken.Client.ListA2AAgents(t.Context(), &gritzv1.ListA2AAgentsRequest{TaskId: plain.ID})

	// Assert - it has nobody to call, and is told why its send is refused.
	assert.Equal(t, connect.CodeOf(sendErr), connect.CodePermissionDenied)
	assert.ErrorContains(t, sendErr, fmt.Sprintf("agent %d is not on the list of agents the agent of task %d can call", s.worker.Id, plain.ID))
	assert.NilError(t, listErr)
	assert.Assert(t, cmp.Len(plainAgents.Agents, 0))

	// Act - a task that may call the worker calls an agent it doesn't list,
	// published or not, and one that doesn't exist.
	_, otherErr := s.token.Client.SendA2AMessage(t.Context(), &gritzv1.SendA2AMessageRequest{TaskId: s.caller.ID, AgentId: other.Id, Text: "Hi."})
	_, missingErr := s.token.Client.SendA2AMessage(t.Context(), &gritzv1.SendA2AMessageRequest{TaskId: s.caller.ID, AgentId: 1 << 40, Text: "Hi."})

	// Assert
	assert.Equal(t, connect.CodeOf(otherErr), connect.CodePermissionDenied)
	assert.Equal(t, connect.CodeOf(missingErr), connect.CodePermissionDenied)
	assert.Assert(t, cmp.Len(h.Org.ListTasks(&gritzv1.ListTasksRequest{}), 2))

	// Act - a task uses each A2A call as another task, on that task's own
	// work: plain's token as the caller, which started an a2atask, and as
	// the worker's task that serves it.
	sent := s.send(t, "Review PR 7.")
	asOther := map[string]error{}
	_, asOther["list"] = plainToken.Client.ListA2AAgents(t.Context(), &gritzv1.ListA2AAgentsRequest{TaskId: s.caller.ID})
	_, asOther["send"] = plainToken.Client.SendA2AMessage(t.Context(), &gritzv1.SendA2AMessageRequest{TaskId: s.caller.ID, AgentId: s.worker.Id, Text: "Hi."})
	_, asOther["continue"] = plainToken.Client.SendA2AMessage(t.Context(), &gritzv1.SendA2AMessageRequest{TaskId: s.caller.ID, A2ATaskId: sent.Id, Text: "Hi."})
	_, asOther["cancel"] = plainToken.Client.CancelA2ACall(t.Context(), &gritzv1.CancelA2ACallRequest{TaskId: s.caller.ID, A2ATaskId: sent.Id})
	_, asOther["update"] = plainToken.Client.UpdateA2ATask(t.Context(), &gritzv1.UpdateA2ATaskRequest{
		TaskId: sent.TaskId, A2ATaskId: sent.Id, State: gritzv1.A2ATaskState_A2A_TASK_STATE_COMPLETED, Message: "Done.",
	})

	// Assert - all refused, and the a2atask is untouched.
	for call, err := range asOther {
		assert.Equal(t, connect.CodeOf(err), connect.CodePermissionDenied, "%s: %v", call, err)
	}
	got, err := h.Org.Client.GetA2ATask(t.Context(), &gritzv1.GetA2ATaskRequest{Id: sent.Id})
	assert.NilError(t, err)
	assert.Equal(t, got.A2ATask.State, gritzv1.A2ATaskState_A2A_TASK_STATE_WORKING)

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

// TestA2AAgents_Deleted asserts deleting an agent leaves the lists naming it
// alone, where it can't be called, and the next save of a listing agent, a
// create or an update, drops it from the list; an agent the org never had,
// another org's and a duplicate are still rejected.
func TestA2AAgents_Deleted(t *testing.T) {
	t.Parallel()
	// Arrange - a caller listing two workers, one of them then deleted.
	h := harness.New(t, nil)
	agent := func(name string, a2aAgents ...int64) *gritzv1.Agent {
		return &gritzv1.Agent{Name: name, Workspace: harness.DefaultWorkspace, Runner: harness.DefaultRunner, A2AAgents: a2aAgents}
	}
	kept := h.Org.CreateAgent(&gritzv1.CreateAgentRequest{Agent: agent("kept")})
	gone := h.Org.CreateAgent(&gritzv1.CreateAgentRequest{Agent: agent("gone")})
	caller := h.Org.CreateAgent(&gritzv1.CreateAgentRequest{Agent: agent("caller", gone.Id, kept.Id)})
	_, err := h.Org.Client.DeleteAgent(t.Context(), &gritzv1.DeleteAgentRequest{Id: gone.Id})
	assert.NilError(t, err)

	// Assert - the delete didn't touch the caller's list.
	assert.DeepEqual(t, h.Org.GetAgent(&gritzv1.GetAgentRequest{Id: caller.Id}).A2AAgents, []int64{gone.Id, kept.Id})

	// Act - the caller is saved with its list as it was, and a new agent is
	// created with the same list.
	caller.Prompt = "Hand work out."
	updated, updateErr := h.Org.Client.UpdateAgent(t.Context(), &gritzv1.UpdateAgentRequest{Agent: caller})
	created, createErr := h.Org.Client.CreateAgent(t.Context(), &gritzv1.CreateAgentRequest{Agent: agent("second", gone.Id, kept.Id)})

	// Assert - both are saved without the deleted agent.
	assert.NilError(t, updateErr)
	assert.NilError(t, createErr)
	assert.DeepEqual(t, updated.Agent.A2AAgents, []int64{kept.Id})
	assert.DeepEqual(t, h.Org.GetAgent(&gritzv1.GetAgentRequest{Id: caller.Id}).A2AAgents, []int64{kept.Id})
	assert.DeepEqual(t, created.Agent.A2AAgents, []int64{kept.Id})
	assert.DeepEqual(t, h.Org.GetAgent(&gritzv1.GetAgentRequest{Id: created.Agent.Id}).A2AAgents, []int64{kept.Id})

	// Act - lists naming an agent the org never had, another org's agent,
	// and an agent twice, a deleted one included.
	other := h.Server.CreateOrg()
	rejected := map[string][]int64{
		"unknown":           {kept.Id, 1 << 40},
		"another org's":     {other.DefaultAgent.Id},
		"duplicate":         {kept.Id, kept.Id},
		"duplicate deleted": {gone.Id, gone.Id},
	}
	for name, list := range rejected {
		caller.A2AAgents = list
		_, updateErr := h.Org.Client.UpdateAgent(t.Context(), &gritzv1.UpdateAgentRequest{Agent: caller})
		_, createErr := h.Org.Client.CreateAgent(t.Context(), &gritzv1.CreateAgentRequest{Agent: agent("third", list...)})

		// Assert
		assert.Equal(t, connect.CodeOf(updateErr), connect.CodeInvalidArgument, "%s: %v", name, updateErr)
		assert.Equal(t, connect.CodeOf(createErr), connect.CodeInvalidArgument, "%s: %v", name, createErr)
	}
	assert.DeepEqual(t, h.Org.GetAgent(&gritzv1.GetAgentRequest{Id: caller.Id}).A2AAgents, []int64{kept.Id})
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
	assert.DeepEqual(t, a2aNotices(h, s.caller.ID), []a2aNotice{{A2ATaskID: theirs.Id, State: "canceled"}})
}

// TestA2ACall_OnlyOwn asserts a task controls only the work it started, and
// reports only on the work it serves: another task of the same agent can't
// message, cancel or report on it or reuse its context, the caller can't
// report on it, the task serving it can't message or cancel it, and an
// outside A2A client of the agent can't touch it.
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

	// Assert - refused, with the reason.
	assert.Equal(t, connect.CodeOf(sendErr), connect.CodeNotFound)
	assert.ErrorContains(t, sendErr, fmt.Sprintf("task %d did not start an A2A task %s", sibling.ID, sent.Id))
	assert.Equal(t, connect.CodeOf(cancelErr), connect.CodeNotFound)
	assert.ErrorContains(t, cancelErr, fmt.Sprintf("task %d did not start an A2A task %s", sibling.ID, sent.Id))

	// Act - the sibling, and the caller itself, report on the a2atask,
	// which neither is serving; and the task serving it messages and
	// cancels it as if it had started it.
	report := &gritzv1.UpdateA2ATaskRequest{A2ATaskId: sent.Id, State: gritzv1.A2ATaskState_A2A_TASK_STATE_COMPLETED, Message: "Done."}
	report.TaskId = sibling.ID
	_, siblingUpdateErr := siblingToken.Client.UpdateA2ATask(t.Context(), report)
	report.TaskId = s.caller.ID
	_, callerUpdateErr := s.token.Client.UpdateA2ATask(t.Context(), report)
	calleeToken := h.Org.CreateTaskToken(&gritzv1.CreateTaskTokenRequest{TaskId: sent.TaskId})
	_, calleeSendErr := calleeToken.Client.SendA2AMessage(t.Context(), &gritzv1.SendA2AMessageRequest{TaskId: sent.TaskId, A2ATaskId: sent.Id, Text: "Mine now."})
	_, calleeCancelErr := calleeToken.Client.CancelA2ACall(t.Context(), &gritzv1.CancelA2ACallRequest{TaskId: sent.TaskId, A2ATaskId: sent.Id})

	// Assert
	assert.Equal(t, connect.CodeOf(siblingUpdateErr), connect.CodeNotFound)
	assert.Equal(t, connect.CodeOf(callerUpdateErr), connect.CodeNotFound)
	assert.ErrorContains(t, callerUpdateErr, fmt.Sprintf("task %d is not serving an A2A task %s", s.caller.ID, sent.Id))
	assert.Equal(t, connect.CodeOf(calleeSendErr), connect.CodeNotFound)
	assert.Equal(t, connect.CodeOf(calleeCancelErr), connect.CodeNotFound)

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
			assert.DeepEqual(t,
				failed,
				&gritzv1.Event{TaskId: s.caller.ID, Wake: true, Payload: &gritzv1.Event_External{External: &gritzv1.ExternalPayload{
					Source:      "a2a",
					Type:        "status",
					Description: fmt.Sprintf(`The A2A task you sent agent "worker" (task #%d) failed`, sent.TaskId),
					Data:        tt.want,
					Details: map[string]string{
						"a2a_task_id": sent.Id,
						"context_id":  sent.ContextId,
						"agent_id":    strconv.FormatInt(s.worker.Id, 10),
						"agent_name":  "worker",
						"task_id":     strconv.FormatInt(sent.TaskId, 10),
						"state":       "failed",
					},
				}}},
				protocmp.Transform(),
				protocmp.IgnoreFields(&gritzv1.Event{}, "id", "created_at"),
			)
			assert.DeepEqual(t, a2aNotices(h, s.caller.ID), []a2aNotice{{A2ATaskID: sent.Id, State: "failed"}})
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
	h.Org.WaitEvent(s.caller.ID, func(e *gritzv1.Event) bool { return isA2AReport(e, done.Id, "completed") })
	h.Org.WaitEvent(s.caller.ID, func(e *gritzv1.Event) bool { return isA2AReport(e, asking.Id, "input-required") })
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
	assert.Assert(t, cmp.Len(a2aNotices(h, s.caller.ID), 2))
	_, err := s.token.Client.SendA2AMessage(t.Context(), &gritzv1.SendA2AMessageRequest{TaskId: s.caller.ID, AgentId: s.worker.Id, Text: "More."})
	assert.Equal(t, connect.CodeOf(err), connect.CodePermissionDenied)
}

// TestA2ACall_SettingsChanged asserts work under way outlives the settings
// that started it: after the called agent is unpublished and taken off the
// caller's list, its task still reports, the caller is still woken and can
// still answer, and only new work is refused.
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

	// Assert - the caller has nobody left to call.
	agents, err := callerToken.Client.ListA2AAgents(t.Context(), &gritzv1.ListA2AAgentsRequest{TaskId: s.caller.ID})
	assert.NilError(t, err)
	assert.Assert(t, cmp.Len(agents.Agents, 0))

	// Act - the conversation goes on.
	_, err = calleeToken.Client.UpdateA2ATask(t.Context(), &gritzv1.UpdateA2ATaskRequest{
		TaskId: sent.TaskId, A2ATaskId: sent.Id, State: gritzv1.A2ATaskState_A2A_TASK_STATE_INPUT_REQUIRED, Message: "Which repo?",
	})
	assert.NilError(t, err)
	h.Org.WaitEvent(s.caller.ID, func(e *gritzv1.Event) bool { return isA2AReport(e, sent.Id, "input-required") })
	_, err = callerToken.Client.SendA2AMessage(t.Context(), &gritzv1.SendA2AMessageRequest{TaskId: s.caller.ID, A2ATaskId: sent.Id, Text: "gritzapp/gritz."})
	assert.NilError(t, err)
	_, err = calleeToken.Client.UpdateA2ATask(t.Context(), &gritzv1.UpdateA2ATaskRequest{
		TaskId: sent.TaskId, A2ATaskId: sent.Id, State: gritzv1.A2ATaskState_A2A_TASK_STATE_COMPLETED, Message: "Looks good.",
	})
	assert.NilError(t, err)

	// Assert
	done := h.Org.WaitEvent(s.caller.ID, func(e *gritzv1.Event) bool { return isA2AReport(e, sent.Id, "completed") })
	assert.Equal(t, done.GetMessage().GetText(), "Looks good.")

	// Act - new work, in the old context or a new one.
	_, contextErr := callerToken.Client.SendA2AMessage(t.Context(), &gritzv1.SendA2AMessageRequest{
		TaskId: s.caller.ID, AgentId: s.worker.Id, ContextId: sent.ContextId, Text: "Review PR 8 too.",
	})
	_, newErr := callerToken.Client.SendA2AMessage(t.Context(), &gritzv1.SendA2AMessageRequest{TaskId: s.caller.ID, AgentId: s.worker.Id, Text: "Review PR 9."})

	// Assert
	assert.Equal(t, connect.CodeOf(contextErr), connect.CodePermissionDenied)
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

	// Act - the task calls its own agent, and the task that gets the work
	// completes it.
	resp, err := token.Client.SendA2AMessage(t.Context(), &gritzv1.SendA2AMessageRequest{
		TaskId: caller.ID, AgentId: solo.Id, Text: "Compute 1 + 1.",
	})
	assert.NilError(t, err)
	sent := resp.A2ATask
	callee := sent.TaskId
	_, err = h.Org.CreateTaskToken(&gritzv1.CreateTaskTokenRequest{TaskId: callee}).Client.UpdateA2ATask(t.Context(), &gritzv1.UpdateA2ATaskRequest{
		TaskId: callee, A2ATaskId: sent.Id, State: gritzv1.A2ATaskState_A2A_TASK_STATE_COMPLETED, Message: "1 + 1 = 2",
	})
	assert.NilError(t, err)
	h.Org.WaitEvent(caller.ID, func(e *gritzv1.Event) bool { return isA2AReport(e, sent.Id, "completed") })

	// Assert - another task of the agent did the work, and each timeline
	// names the other task.
	assert.Assert(t, callee != caller.ID)
	assert.Equal(t, h.Org.GetTask(&gritzv1.GetTaskRequest{Id: callee}).AgentId, solo.Id)
	var got [][]*gritzv1.MessagePayload
	for _, task := range []int64{caller.ID, callee} {
		var payloads []*gritzv1.MessagePayload
		for _, e := range messages(h, task) {
			payloads = append(payloads, e.GetMessage())
		}
		got = append(got, payloads)
	}
	details := map[string]string{"a2a_task_id": sent.Id, "context_id": sent.ContextId}
	completed := map[string]string{"a2a_task_id": sent.Id, "context_id": sent.ContextId, "state": "completed"}
	self := &gritzv1.Actor{Kind: model.ActorKindTask}
	assert.DeepEqual(t,
		got,
		[][]*gritzv1.MessagePayload{
			{
				{Text: "Compute 1 + 1.", Actor: self, To: &gritzv1.Actor{Kind: model.ActorKindA2A, Name: "solo", TaskId: callee}, Details: details},
				{Text: "1 + 1 = 2", Actor: &gritzv1.Actor{Kind: model.ActorKindA2A, Name: "solo", TaskId: callee}, Details: completed},
			},
			{
				{Text: "Compute 1 + 1.", Actor: &gritzv1.Actor{Kind: model.ActorKindA2A, Name: "solo", TaskId: caller.ID}, Details: details},
				{Text: "1 + 1 = 2", Actor: self, To: &gritzv1.Actor{Kind: model.ActorKindA2A, Name: "solo", TaskId: caller.ID}, Details: completed},
			},
		},
		protocmp.Transform(),
	)
}

// TestA2ACall_SendDoesNotWake asserts what a task sends is recorded on its
// own timeline without waking it: a first message, and one to an open
// a2atask, from a task whose run has ended.
func TestA2ACall_SendDoesNotWake(t *testing.T) {
	t.Parallel()
	// Arrange - the caller's run has ended.
	s := newA2ACallSetup(t)
	h := s.h
	runTask(h, s.caller.ID, 1)

	// Act
	sent := s.send(t, "Review PR 7.")
	_, err := s.token.Client.SendA2AMessage(t.Context(), &gritzv1.SendA2AMessageRequest{
		TaskId: s.caller.ID, A2ATaskId: sent.Id, Text: "And PR 8.",
	})

	// Assert - both are on its timeline, and it is still completed, at the
	// run it ended.
	assert.NilError(t, err)
	worker := &gritzv1.Actor{Kind: model.ActorKindA2A, Name: "worker", TaskId: sent.TaskId}
	details := map[string]string{"a2a_task_id": sent.Id, "context_id": sent.ContextId}
	assert.DeepEqual(t,
		messages(h, s.caller.ID),
		[]*gritzv1.Event{
			{TaskId: s.caller.ID, Payload: &gritzv1.Event_Message{Message: &gritzv1.MessagePayload{
				Text: "Review PR 7.", Actor: &gritzv1.Actor{Kind: model.ActorKindTask}, To: worker, Details: details,
			}}},
			{TaskId: s.caller.ID, Payload: &gritzv1.Event_Message{Message: &gritzv1.MessagePayload{
				Text: "And PR 8.", Actor: &gritzv1.Actor{Kind: model.ActorKindTask}, To: worker, Details: details,
			}}},
		},
		protocmp.Transform(),
		protocmp.IgnoreFields(&gritzv1.Event{}, "id", "created_at"),
	)
	assert.DeepEqual(t,
		s.caller.Get(),
		&gritzv1.Task{Id: s.caller.ID, Status: gritzv1.TaskStatus_COMPLETED, Command: gritzv1.TaskCommand_NONE, Version: 1},
		protocmp.Transform(),
		cmpx.OnlyProtoFields(&gritzv1.Task{}, "id", "status", "command", "version"),
	)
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
			h.Org.WaitEvent(caller, func(e *gritzv1.Event) bool { return isA2AReport(e, id, state) })
		}
	}
	for caller, a2aTasks := range want {
		got := map[string]int{}
		for _, n := range a2aNotices(h, caller) {
			if n.State == a2aTasks[n.A2ATaskID] {
				got[n.A2ATaskID]++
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
