package api_test

import (
	"testing"

	"connectrpc.com/connect"
	"github.com/gritzapp/gritz/internal/e2e/harness"
	"github.com/gritzapp/gritz/internal/model"
	gritzv1 "github.com/gritzapp/gritz/internal/proto/gritz/v1"
	"github.com/gritzapp/gritz/internal/runner/agentmcp"
	"github.com/gritzapp/gritz/internal/x/cmpx"
	"github.com/gritzapp/gritz/internal/x/mcptest"
	"github.com/gritzapp/gritz/internal/x/slicex"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"google.golang.org/protobuf/testing/protocmp"
	"gotest.tools/v3/assert"
)

func TestLifecycle_CreateAppendsCreatedEvent(t *testing.T) {
	t.Parallel()
	// Arrange
	h := harness.New(t, nil)

	// Act
	resp, err := h.Org.Client.CreateTask(t.Context(), &gritzv1.CreateTaskRequest{
		Name:    "Task",
		AgentId: h.Org.DefaultAgent.Id,
	})

	// Assert
	assert.NilError(t, err)
	events := h.Org.ListEventsByTask(&gritzv1.ListEventsByTaskRequest{
		TaskId: resp.Task.Id,
		Types:  []string{model.EventTypeLifecycle},
	})
	// A freshly created task has no prior status; it lands in PENDING.
	assert.DeepEqual(t,
		events,
		[]*gritzv1.Event{{
			TaskId: resp.Task.Id,
			Payload: &gritzv1.Event_Lifecycle{Lifecycle: &gritzv1.LifecyclePayload{
				Kind:     gritzv1.LifecycleKind_LIFECYCLE_KIND_CREATED,
				Actor:    &gritzv1.Actor{Kind: "user", Name: h.Org.Owner.UserID},
				ToStatus: "Pending",
			}},
		}},
		protocmp.Transform(),
		protocmp.IgnoreFields(&gritzv1.Event{}, "id", "created_at"),
	)
}

// A task renaming itself with update_my_task records the UPDATED lifecycle
// event as the task, not as a user.
func TestLifecycle_UpdateMyTaskRecordsTaskActor(t *testing.T) {
	t.Parallel()
	// Arrange
	h := harness.New(t, nil)
	task := h.Org.CreateTask(&gritzv1.CreateTaskRequest{Name: "Task", Draft: true})
	token := h.Org.CreateTaskToken(&gritzv1.CreateTaskTokenRequest{TaskId: task.ID})
	server := mcp.NewServer(&mcp.Implementation{Name: "gritz", Version: "v1"}, nil)
	agentmcp.NewServer(token.Client, &model.Task{ID: task.ID}, nil).AddTools(server)
	clientTransport, serverTransport := mcp.NewInMemoryTransports()
	_, err := server.Connect(t.Context(), serverTransport, nil)
	assert.NilError(t, err)
	session, err := mcp.NewClient(&mcp.Implementation{Name: "agent", Version: "v1"}, nil).
		Connect(t.Context(), clientTransport, nil)
	assert.NilError(t, err)
	t.Cleanup(func() { session.Close() })

	// Act
	result, err := session.CallTool(t.Context(), &mcp.CallToolParams{
		Name:      "update_my_task",
		Arguments: map[string]any{"name": "Renamed"},
	})

	// Assert
	assert.NilError(t, err)
	assert.Assert(t, !result.IsError, mcptest.CallToolResultText(t, result))
	events := h.Org.ListEventsByTask(&gritzv1.ListEventsByTaskRequest{
		TaskId: task.ID,
		Types:  []string{model.EventTypeLifecycle},
	})
	assert.DeepEqual(t,
		slicex.At(events, -1).GetLifecycle(),
		&gritzv1.LifecyclePayload{
			Kind:       gritzv1.LifecycleKind_LIFECYCLE_KIND_UPDATED,
			Actor:      &gritzv1.Actor{Kind: model.ActorKindTask},
			FromStatus: "Draft",
			ToStatus:   "Draft",
			Fields:     []string{"name"},
		},
		protocmp.Transform(),
	)
}

func TestLifecycle_CancelAppendsCancelledEventBesideProjection(t *testing.T) {
	t.Parallel()
	// Arrange
	h := harness.New(t, nil)
	task := h.Org.CreateTask(&gritzv1.CreateTaskRequest{Name: "Task", Draft: true})
	h.Org.UpdateTask(&gritzv1.UpdateTaskRequest{Id: task.ID, Start: true})

	// Act
	_, err := h.Org.Client.CancelTask(t.Context(), &gritzv1.CancelTaskRequest{Id: task.ID})

	// Assert - the lifecycle event records the transition...
	assert.NilError(t, err)
	events := h.Org.ListEventsByTask(&gritzv1.ListEventsByTaskRequest{
		TaskId: task.ID,
		Types:  []string{model.EventTypeLifecycle},
	})
	assert.DeepEqual(t,
		events[len(events)-1].GetLifecycle(),
		&gritzv1.LifecyclePayload{
			Kind:       gritzv1.LifecycleKind_LIFECYCLE_KIND_CANCELLED,
			Actor:      &gritzv1.Actor{Kind: "user", Name: h.Org.Owner.UserID},
			FromStatus: "Pending",
			ToStatus:   "Cancelled",
		},
		protocmp.Transform(),
	)
	// ...and the materialized status projection is updated in the same tx.
	assert.DeepEqual(t,
		h.Org.GetTask(&gritzv1.GetTaskRequest{Id: task.ID}),
		&gritzv1.Task{Id: task.ID, Status: gritzv1.TaskStatus_CANCELLED},
		protocmp.Transform(),
		cmpx.OnlyProtoFields(&gritzv1.Task{}, "id", "status"),
	)
	// A finished task can't be cancelled again: the caller's error, not the
	// server's.
	_, err = h.Org.Client.CancelTask(t.Context(), &gritzv1.CancelTaskRequest{Id: task.ID})
	assert.Equal(t, connect.CodeOf(err), connect.CodeFailedPrecondition)
}

func TestLifecycle_TaskMutationsAppendEvents(t *testing.T) {
	t.Parallel()
	// Arrange
	h := harness.New(t, nil)
	runner := h.Org.CreateKey(&gritzv1.CreateKeyRequest{Name: "runner"})
	task := h.Org.CreateTask(&gritzv1.CreateTaskRequest{Name: "Task", Draft: true})
	h.Org.UpdateTask(&gritzv1.UpdateTaskRequest{Id: task.ID, Start: true})

	// Act - a pending task can't be restarted, so start its sandbox first, then
	// restart the running task. Runner events use version 0 to bypass the
	// version check.
	_, err := runner.Client.SubmitRunnerEvents(t.Context(), &gritzv1.SubmitRunnerEventsRequest{
		Events: []*gritzv1.RunnerEvent{{TaskId: task.ID, Event: "started", Version: 0}},
	})
	assert.NilError(t, err)
	// A running task can't be archived.
	_, err = h.Org.Client.ArchiveTask(t.Context(), &gritzv1.ArchiveTaskRequest{Id: task.ID})
	assert.Equal(t, connect.CodeOf(err), connect.CodeFailedPrecondition)
	_, err = h.Org.Client.RestartTask(t.Context(), &gritzv1.RestartTaskRequest{Id: task.ID})
	assert.NilError(t, err)
	// Drive it back to running, then to a terminal status so it can be archived.
	_, err = runner.Client.SubmitRunnerEvents(t.Context(), &gritzv1.SubmitRunnerEventsRequest{
		Events: []*gritzv1.RunnerEvent{{TaskId: task.ID, Event: "started", Version: 0}},
	})
	assert.NilError(t, err)
	_, err = runner.Client.SubmitRunnerEvents(t.Context(), &gritzv1.SubmitRunnerEventsRequest{
		Events: []*gritzv1.RunnerEvent{{TaskId: task.ID, Event: "stopped", Version: 0}},
	})
	assert.NilError(t, err)
	_, err = h.Org.Client.ArchiveTask(t.Context(), &gritzv1.ArchiveTaskRequest{Id: task.ID})
	assert.NilError(t, err)
	_, err = h.Org.Client.UnarchiveTask(t.Context(), &gritzv1.UnarchiveTaskRequest{Id: task.ID})
	assert.NilError(t, err)
	// A task that isn't archived can't be unarchived.
	_, err = h.Org.Client.UnarchiveTask(t.Context(), &gritzv1.UnarchiveTaskRequest{Id: task.ID})
	assert.Equal(t, connect.CodeOf(err), connect.CodeFailedPrecondition)

	// Assert - collect the set of lifecycle kinds present on the stream.
	kinds := map[gritzv1.LifecycleKind]bool{}
	for _, e := range h.Org.ListEventsByTask(&gritzv1.ListEventsByTaskRequest{
		TaskId: task.ID,
		Types:  []string{model.EventTypeLifecycle},
	}) {
		kinds[e.GetLifecycle().Kind] = true
	}
	assert.Assert(t, kinds[gritzv1.LifecycleKind_LIFECYCLE_KIND_CREATED])
	assert.Assert(t, kinds[gritzv1.LifecycleKind_LIFECYCLE_KIND_RESTARTED])
	assert.Assert(t, kinds[gritzv1.LifecycleKind_LIFECYCLE_KIND_SANDBOX_STARTED])
	assert.Assert(t, kinds[gritzv1.LifecycleKind_LIFECYCLE_KIND_SANDBOX_EXITED])
	assert.Assert(t, kinds[gritzv1.LifecycleKind_LIFECYCLE_KIND_ARCHIVED])
	assert.Assert(t, kinds[gritzv1.LifecycleKind_LIFECYCLE_KIND_UNARCHIVED])
}

func TestLifecycle_RunnerEventsAppendSandboxEvents(t *testing.T) {
	t.Parallel()
	// Arrange
	h := harness.New(t, nil)
	runner := h.Org.CreateKey(&gritzv1.CreateKeyRequest{Name: "runner"})
	task := h.Org.CreateTask(&gritzv1.CreateTaskRequest{Name: "Task", Draft: true})
	h.Org.UpdateTask(&gritzv1.UpdateTaskRequest{Id: task.ID, Start: true})

	// Act - started: PENDING -> RUNNING, actor is the runner.
	_, err := runner.Client.SubmitRunnerEvents(t.Context(), &gritzv1.SubmitRunnerEventsRequest{
		Events: []*gritzv1.RunnerEvent{{TaskId: task.ID, Event: "started", Version: 1}},
	})

	// Assert
	assert.NilError(t, err)
	events := h.Org.ListEventsByTask(&gritzv1.ListEventsByTaskRequest{
		TaskId: task.ID,
		Types:  []string{model.EventTypeLifecycle},
	})
	assert.DeepEqual(t,
		events[len(events)-1].GetLifecycle(),
		&gritzv1.LifecyclePayload{
			Kind:       gritzv1.LifecycleKind_LIFECYCLE_KIND_SANDBOX_STARTED,
			Actor:      &gritzv1.Actor{Kind: "runner"},
			FromStatus: "Pending",
			ToStatus:   "Running",
		},
		protocmp.Transform(),
	)

	// Act - failed: RUNNING -> FAILED, with the producer's reason threaded into
	// message.
	_, err = runner.Client.SubmitRunnerEvents(t.Context(), &gritzv1.SubmitRunnerEventsRequest{
		Events: []*gritzv1.RunnerEvent{{
			TaskId:  task.ID,
			Event:   "failed",
			Version: 0,
			Reason:  "setup command 0 failed: exit status 1",
		}},
	})

	// Assert
	assert.NilError(t, err)
	events = h.Org.ListEventsByTask(&gritzv1.ListEventsByTaskRequest{
		TaskId: task.ID,
		Types:  []string{model.EventTypeLifecycle},
	})
	assert.DeepEqual(t,
		events[len(events)-1].GetLifecycle(),
		&gritzv1.LifecyclePayload{
			Kind:       gritzv1.LifecycleKind_LIFECYCLE_KIND_SANDBOX_FAILED,
			Actor:      &gritzv1.Actor{Kind: "runner"},
			FromStatus: "Running",
			ToStatus:   "Failed",
			Message:    "setup command 0 failed: exit status 1",
		},
		protocmp.Transform(),
	)
}

// TestLifecycle_RunnerFailedFallsBackWhenNoReason verifies that a "failed" event
// with an empty reason (an old runner/driver) keeps the legacy message.
func TestLifecycle_RunnerFailedFallsBackWhenNoReason(t *testing.T) {
	t.Parallel()
	// Arrange
	h := harness.New(t, nil)
	runner := h.Org.CreateKey(&gritzv1.CreateKeyRequest{Name: "runner"})
	task := h.Org.CreateTask(&gritzv1.CreateTaskRequest{Name: "Task", Draft: true})
	h.Org.UpdateTask(&gritzv1.UpdateTaskRequest{Id: task.ID, Start: true})
	h.Org.SubmitRunnerEvents(&gritzv1.SubmitRunnerEventsRequest{
		Events: []*gritzv1.RunnerEvent{{TaskId: task.ID, Event: "started", Version: 1}},
	})

	// Act
	_, err := runner.Client.SubmitRunnerEvents(t.Context(), &gritzv1.SubmitRunnerEventsRequest{
		Events: []*gritzv1.RunnerEvent{{TaskId: task.ID, Event: "failed", Version: 0}},
	})

	// Assert
	assert.NilError(t, err)
	events := h.Org.ListEventsByTask(&gritzv1.ListEventsByTaskRequest{
		TaskId: task.ID,
		Types:  []string{model.EventTypeLifecycle},
	})
	assert.DeepEqual(t,
		events[len(events)-1].GetLifecycle(),
		&gritzv1.LifecyclePayload{
			Kind:       gritzv1.LifecycleKind_LIFECYCLE_KIND_SANDBOX_FAILED,
			Actor:      &gritzv1.Actor{Kind: "runner"},
			FromStatus: "Running",
			ToStatus:   "Failed",
			Message:    "container failed",
		},
		protocmp.Transform(),
	)
}
