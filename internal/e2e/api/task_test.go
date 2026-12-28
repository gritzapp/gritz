package api_test

import (
	"fmt"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/gritzapp/gritz/internal/e2e/harness"
	"github.com/gritzapp/gritz/internal/model"
	gritzv1 "github.com/gritzapp/gritz/internal/proto/gritz/v1"
	"github.com/gritzapp/gritz/internal/x/cmpx"
	"google.golang.org/protobuf/testing/protocmp"
	"google.golang.org/protobuf/types/known/durationpb"
	"gotest.tools/v3/assert"
)

func TestGetTask(t *testing.T) {
	t.Parallel()
	// Arrange
	h := harness.New(t, nil)
	task := h.Org.CreateTask(&gritzv1.CreateTaskRequest{
		Draft: true,
		Name:  "Test Task",
		Messages: []*gritzv1.MessageInput{
			{Text: "Do something important"},
			{Text: "Do something else"},
		},
	})
	h.Org.UpdateTask(&gritzv1.UpdateTaskRequest{Id: task.ID, Start: true})

	// Act
	resp, err := h.Org.Client.GetTask(t.Context(), &gritzv1.GetTaskRequest{Id: task.ID})

	// Assert: messages are not a task field; they are message events in the
	// stream, asserted below.
	assert.NilError(t, err)
	assert.DeepEqual(t, resp.Task, &gritzv1.Task{
		Id:          task.ID,
		Name:        "Test Task",
		Runner:      harness.DefaultRunner,
		Workspace:   harness.DefaultWorkspace,
		Status:      gritzv1.TaskStatus_PENDING,
		Command:     gritzv1.TaskCommand_START,
		Actions:     &gritzv1.TaskActions{Cancel: true},
		Version:     1,
		CreatedAt:   resp.Task.CreatedAt, // Copy timestamps since we can't predict them
		UpdatedAt:   resp.Task.UpdatedAt,
		AutoArchive: durationpb.New(0),
		AgentId:     h.Org.DefaultAgent.Id,
		Url:         model.TaskURL(h.Server.URL, task.ID, h.Org.ID),
		BadgeUrl:    model.TaskBadgeURL(h.Server.URL, task.ID),
	}, protocmp.Transform())
	// The initial messages are seeded into the stream as message events from
	// the creating user.
	events := h.Org.ListEventsByTask(&gritzv1.ListEventsByTaskRequest{
		TaskId: task.ID,
		Types:  []string{model.EventTypeMessage},
	})
	owner := &gritzv1.Actor{Kind: model.ActorKindUser, Name: h.Org.Owner.UserID}
	assert.DeepEqual(t,
		events,
		[]*gritzv1.Event{
			{
				TaskId: task.ID,
				Wake:   true,
				Payload: &gritzv1.Event_Message{Message: &gritzv1.MessagePayload{
					Text:  "Do something important",
					Actor: owner,
				}},
			},
			{
				TaskId: task.ID,
				Wake:   true,
				Payload: &gritzv1.Event_Message{Message: &gritzv1.MessagePayload{
					Text:  "Do something else",
					Actor: owner,
				}},
			},
		},
		protocmp.Transform(),
		protocmp.IgnoreFields(&gritzv1.Event{}, "id", "created_at"),
	)
}

func TestGetTask_Permissions(t *testing.T) {
	t.Parallel()
	// Arrange
	h := harness.New(t, nil)
	other := h.Server.CreateOrg()
	task := h.Org.CreateTask(&gritzv1.CreateTaskRequest{Name: "User A's Task", Draft: true})

	// Act & Assert - the task's own org reads it.
	_, err := h.Org.Client.GetTask(t.Context(), &gritzv1.GetTaskRequest{Id: task.ID})
	assert.NilError(t, err)

	// Act & Assert - another org can't see it.
	_, err = other.Client.GetTask(t.Context(), &gritzv1.GetTaskRequest{Id: task.ID})
	assert.ErrorContains(t, err, "not found")
}

func TestCreateTask(t *testing.T) {
	t.Parallel()
	// Arrange
	h := harness.New(t, nil)

	// Act
	resp, err := h.Org.Client.CreateTask(t.Context(), &gritzv1.CreateTaskRequest{
		Name:    "New Task",
		AgentId: h.Org.DefaultAgent.Id,
		Messages: []*gritzv1.MessageInput{
			{Text: "Do something"},
		},
	})

	// Assert
	assert.NilError(t, err)
	assert.DeepEqual(t, resp.Task, &gritzv1.Task{
		Id:          resp.Task.Id,
		Name:        "New Task",
		Runner:      harness.DefaultRunner,
		Workspace:   harness.DefaultWorkspace,
		Status:      gritzv1.TaskStatus_PENDING,
		Command:     gritzv1.TaskCommand_START,
		Actions:     &gritzv1.TaskActions{Cancel: true},
		Version:     1,
		CreatedAt:   resp.Task.CreatedAt,
		UpdatedAt:   resp.Task.UpdatedAt,
		AutoArchive: durationpb.New(0),
		AgentId:     h.Org.DefaultAgent.Id,
		Url:         model.TaskURL(h.Server.URL, resp.Task.Id, h.Org.ID),
		BadgeUrl:    model.TaskBadgeURL(h.Server.URL, resp.Task.Id),
	}, protocmp.Transform())
	// The initial message is seeded into the stream as a message from the
	// creating user.
	events := h.Org.ListEventsByTask(&gritzv1.ListEventsByTaskRequest{
		TaskId: resp.Task.Id,
		Types:  []string{model.EventTypeMessage},
	})
	assert.DeepEqual(t,
		events,
		[]*gritzv1.Event{{
			TaskId: resp.Task.Id,
			Wake:   true,
			Payload: &gritzv1.Event_Message{Message: &gritzv1.MessagePayload{
				Text:  "Do something",
				Actor: &gritzv1.Actor{Kind: model.ActorKindUser, Name: h.Org.Owner.UserID},
			}},
		}},
		protocmp.Transform(),
		protocmp.IgnoreFields(&gritzv1.Event{}, "id", "created_at"),
	)
}

// A draft task carries no command, so no runner picks it up, and the first
// message from the task page's composer starts it.
func TestCreateTask_Draft(t *testing.T) {
	t.Parallel()
	// Arrange
	h := harness.New(t, nil)

	// Act
	resp, err := h.Org.Client.CreateTask(t.Context(), &gritzv1.CreateTaskRequest{
		Name:    "Draft Task",
		AgentId: h.Org.DefaultAgent.Id,
		Draft:   true,
	})

	// Assert: draft, no command, and startable + archivable. Not cancellable and
	// not restartable — there is nothing to cancel, and nothing to restart.
	assert.NilError(t, err)
	assert.DeepEqual(t, resp.Task, &gritzv1.Task{
		Id:          resp.Task.Id,
		Name:        "Draft Task",
		Runner:      harness.DefaultRunner,
		Workspace:   harness.DefaultWorkspace,
		Status:      gritzv1.TaskStatus_DRAFT,
		Command:     gritzv1.TaskCommand_NONE,
		Actions:     &gritzv1.TaskActions{Start: true, Archive: true},
		Version:     0,
		CreatedAt:   resp.Task.CreatedAt,
		UpdatedAt:   resp.Task.UpdatedAt,
		AutoArchive: durationpb.New(0),
		AgentId:     h.Org.DefaultAgent.Id,
		Url:         model.TaskURL(h.Server.URL, resp.Task.Id, h.Org.ID),
		BadgeUrl:    model.TaskBadgeURL(h.Server.URL, resp.Task.Id),
	}, protocmp.Transform())
	// The Created lifecycle event is the only event, so the timeline is not
	// empty, and there is no message and no command event: no runner ever
	// acts on it, so nothing is launched.
	events := h.Org.ListEventsByTask(&gritzv1.ListEventsByTaskRequest{TaskId: resp.Task.Id})
	assert.DeepEqual(t,
		events,
		[]*gritzv1.Event{{
			TaskId: resp.Task.Id,
			Payload: &gritzv1.Event_Lifecycle{Lifecycle: &gritzv1.LifecyclePayload{
				Kind:     gritzv1.LifecycleKind_LIFECYCLE_KIND_CREATED,
				Actor:    &gritzv1.Actor{Kind: "user", Name: h.Org.Owner.UserID},
				ToStatus: "Draft",
			}},
		}},
		protocmp.Transform(),
		protocmp.IgnoreFields(&gritzv1.Event{}, "id", "created_at"),
	)
}

// The first message from the composer starts a draft task: it lands on
// PENDING/START — the row an ordinary create presents — and the message event
// wakes.
func TestCreateTask_Draft_FirstMessageStarts(t *testing.T) {
	t.Parallel()
	// Arrange
	h := harness.New(t, nil)
	task := h.Org.CreateTask(&gritzv1.CreateTaskRequest{Name: "Draft Task", Draft: true})

	// Act: exactly what the task page composer sends.
	_, err := h.Org.Client.UpdateTask(t.Context(), &gritzv1.UpdateTaskRequest{
		Id:          task.ID,
		Start:       true,
		AddMessages: []*gritzv1.MessageInput{{Text: "Do something"}},
	})

	// Assert
	assert.NilError(t, err)
	// The draft was never provisioned (version 0), so its first run is run 1 —
	// the same run number an ordinary create starts at.
	assert.DeepEqual(t,
		h.Org.GetTask(&gritzv1.GetTaskRequest{Id: task.ID}),
		&gritzv1.Task{
			Id:      task.ID,
			Status:  gritzv1.TaskStatus_PENDING,
			Command: gritzv1.TaskCommand_START,
			Version: 1,
		},
		protocmp.Transform(),
		cmpx.OnlyProtoFields(&gritzv1.Task{}, "id", "status", "command", "version"),
	)
	// The runner now has work for it: a start for run 1.
	assert.DeepEqual(t,
		h.Org.ListEventsByTask(&gritzv1.ListEventsByTaskRequest{
			TaskId: task.ID,
			Types:  []string{model.EventTypeCommand},
		}),
		[]*gritzv1.Event{{
			TaskId: task.ID,
			Payload: &gritzv1.Event_Command{Command: &gritzv1.CommandPayload{
				Command:   gritzv1.TaskCommand_START,
				Version:   1,
				Runner:    harness.DefaultRunner,
				Workspace: harness.DefaultWorkspace,
			}},
		}},
		protocmp.Transform(),
		protocmp.IgnoreFields(&gritzv1.Event{}, "id", "created_at"),
	)
	// The message's wake shows the start, so the update records no UPDATED
	// lifecycle event: Created is the only one.
	assert.DeepEqual(t,
		h.Org.ListEventsByTask(&gritzv1.ListEventsByTaskRequest{
			TaskId: task.ID,
			Types:  []string{model.EventTypeLifecycle},
		}),
		[]*gritzv1.Event{{
			TaskId: task.ID,
			Payload: &gritzv1.Event_Lifecycle{Lifecycle: &gritzv1.LifecyclePayload{
				Kind:     gritzv1.LifecycleKind_LIFECYCLE_KIND_CREATED,
				Actor:    &gritzv1.Actor{Kind: "user", Name: h.Org.Owner.UserID},
				ToStatus: "Draft",
			}},
		}},
		protocmp.Transform(),
		protocmp.IgnoreFields(&gritzv1.Event{}, "id", "created_at"),
	)
	// The message is in the stream, from the user, and woke the task.
	assert.DeepEqual(t,
		h.Org.ListEventsByTask(&gritzv1.ListEventsByTaskRequest{
			TaskId: task.ID,
			Types:  []string{model.EventTypeMessage},
		}),
		[]*gritzv1.Event{{
			TaskId: task.ID,
			Wake:   true,
			Payload: &gritzv1.Event_Message{Message: &gritzv1.MessagePayload{
				Text:  "Do something",
				Actor: &gritzv1.Actor{Kind: model.ActorKindUser, Name: h.Org.Owner.UserID},
			}},
		}},
		protocmp.Transform(),
		protocmp.IgnoreFields(&gritzv1.Event{}, "id", "created_at"),
	)
}

func TestListTasks(t *testing.T) {
	t.Parallel()
	// Arrange
	h := harness.New(t, nil)
	h.Org.CreateTask(&gritzv1.CreateTaskRequest{Name: "Task 1", Draft: true})
	h.Org.CreateTask(&gritzv1.CreateTaskRequest{Name: "Task 2", Draft: true})

	// Act
	resp, err := h.Org.Client.ListTasks(t.Context(), &gritzv1.ListTasksRequest{})

	// Assert
	assert.NilError(t, err)
	assert.Equal(t, len(resp.Tasks), 2)
}

func TestListTasks_IncludeArchived(t *testing.T) {
	t.Parallel()
	// Arrange: one active task and one archived task in the same org.
	h := harness.New(t, nil)
	active := h.Org.CreateTask(&gritzv1.CreateTaskRequest{Name: "active", Draft: true})
	archived := h.Org.CreateTask(&gritzv1.CreateTaskRequest{Name: "archived", Draft: true})
	h.Org.ArchiveTask(&gritzv1.ArchiveTaskRequest{Id: archived.ID})

	// Act & Assert - the default request (archived unset) returns active tasks
	// only.
	def, err := h.Org.Client.ListTasks(t.Context(), &gritzv1.ListTasksRequest{})
	assert.NilError(t, err)
	assert.DeepEqual(t,
		def.Tasks,
		[]*gritzv1.Task{{Id: active.ID, Name: "active"}},
		protocmp.Transform(),
		cmpx.OnlyProtoFields(&gritzv1.Task{}, "id", "name", "archived"),
	)

	// Act & Assert - Archived: false is likewise active-only.
	off, err := h.Org.Client.ListTasks(t.Context(), &gritzv1.ListTasksRequest{Archived: false})
	assert.NilError(t, err)
	assert.Equal(t, len(off.Tasks), 1)

	// Act & Assert - Archived: true returns active and archived rows together.
	on, err := h.Org.Client.ListTasks(t.Context(), &gritzv1.ListTasksRequest{Archived: true})
	assert.NilError(t, err)
	assert.Equal(t, len(on.Tasks), 2)
}

func TestListTasks_ArchivedTokenMismatch(t *testing.T) {
	t.Parallel()
	// Arrange: two active and two archived rows so each filter mints a
	// next-page token.
	h := harness.New(t, nil)
	h.Org.CreateTask(&gritzv1.CreateTaskRequest{Name: "active-1", Draft: true})
	h.Org.CreateTask(&gritzv1.CreateTaskRequest{Name: "active-2", Draft: true})
	archived1 := h.Org.CreateTask(&gritzv1.CreateTaskRequest{Name: "archived-1", Draft: true})
	h.Org.ArchiveTask(&gritzv1.ArchiveTaskRequest{Id: archived1.ID})
	archived2 := h.Org.CreateTask(&gritzv1.CreateTaskRequest{Name: "archived-2", Draft: true})
	h.Org.ArchiveTask(&gritzv1.ArchiveTaskRequest{Id: archived2.ID})

	// Act & Assert - a token minted under archived=true, replayed under
	// archived=false, is invalid.
	archivedPage, err := h.Org.Client.ListTasks(t.Context(), &gritzv1.ListTasksRequest{PageSize: 1, Archived: true})
	assert.NilError(t, err)
	assert.Assert(t, archivedPage.NextPageToken != "")
	_, err = h.Org.Client.ListTasks(t.Context(), &gritzv1.ListTasksRequest{
		PageSize:  1,
		PageToken: archivedPage.NextPageToken,
		Archived:  false,
	})
	assert.Equal(t, connect.CodeOf(err), connect.CodeInvalidArgument)

	// Act & Assert - and the reverse: an active-minted token replayed under
	// archived=true.
	activePage, err := h.Org.Client.ListTasks(t.Context(), &gritzv1.ListTasksRequest{PageSize: 1, Archived: false})
	assert.NilError(t, err)
	assert.Assert(t, activePage.NextPageToken != "")
	_, err = h.Org.Client.ListTasks(t.Context(), &gritzv1.ListTasksRequest{
		PageSize:  1,
		PageToken: activePage.NextPageToken,
		Archived:  true,
	})
	assert.Equal(t, connect.CodeOf(err), connect.CodeInvalidArgument)
}

func TestListTasks_Permissions(t *testing.T) {
	t.Parallel()
	// Arrange
	h := harness.New(t, nil)
	other := h.Server.CreateOrg()
	h.Org.CreateTask(&gritzv1.CreateTaskRequest{Name: "User A's Task 1", Draft: true})
	h.Org.CreateTask(&gritzv1.CreateTaskRequest{Name: "User A's Task 2", Draft: true})
	other.CreateTask(&gritzv1.CreateTaskRequest{Name: "User B's Task", Draft: true})

	// Act & Assert - each org lists only its own tasks.
	respA, err := h.Org.Client.ListTasks(t.Context(), &gritzv1.ListTasksRequest{})
	assert.NilError(t, err)
	assert.Equal(t, len(respA.Tasks), 2)

	respB, err := other.Client.ListTasks(t.Context(), &gritzv1.ListTasksRequest{})
	assert.NilError(t, err)
	assert.Equal(t, len(respB.Tasks), 1)
}

func TestListTasks_Pagination(t *testing.T) {
	t.Parallel()
	// Arrange
	h := harness.New(t, nil)
	first := h.Org.CreateTask(&gritzv1.CreateTaskRequest{Name: "task-1", Draft: true})
	second := h.Org.CreateTask(&gritzv1.CreateTaskRequest{Name: "task-2", Draft: true})

	// Act & Assert - the first page holds the newest task and a token for the
	// next page.
	page1, err := h.Org.Client.ListTasks(t.Context(), &gritzv1.ListTasksRequest{PageSize: 1})
	assert.NilError(t, err)
	assert.DeepEqual(t,
		page1.Tasks,
		[]*gritzv1.Task{{Id: second.ID, Name: "task-2"}},
		protocmp.Transform(),
		cmpx.OnlyProtoFields(&gritzv1.Task{}, "id", "name"),
	)
	assert.Assert(t, page1.NextPageToken != "")

	// Act & Assert - passing that token back returns the next (older) task and
	// no further pages.
	page2, err := h.Org.Client.ListTasks(t.Context(), &gritzv1.ListTasksRequest{
		PageSize:  1,
		PageToken: page1.NextPageToken,
	})
	assert.NilError(t, err)
	assert.DeepEqual(t,
		page2,
		&gritzv1.ListTasksResponse{
			Tasks: []*gritzv1.Task{{Id: first.ID, Name: "task-1"}},
		},
		protocmp.Transform(),
		cmpx.OnlyProtoFields(&gritzv1.Task{}, "id", "name"),
	)
}

func TestCreateTask_UnknownAgent(t *testing.T) {
	t.Parallel()
	// Arrange - another org's agent.
	h := harness.New(t, nil)
	other := h.Server.CreateOrg()

	// Act
	_, err := h.Org.Client.CreateTask(t.Context(), &gritzv1.CreateTaskRequest{
		Name:    "Bad Task",
		AgentId: other.DefaultAgent.Id,
	})

	// Assert
	assert.Equal(t, connect.CodeOf(err), connect.CodeNotFound)
	assert.ErrorContains(t, err, fmt.Sprintf("agent %d not found", other.DefaultAgent.Id))
}

func TestCreateTask_AgentWorkspaceGone(t *testing.T) {
	t.Parallel()
	// Arrange - the agent's workspace was unregistered after it was saved.
	h := harness.New(t, nil)
	_, err := h.Org.Client.ClearWorkspaces(t.Context(), &gritzv1.ClearWorkspacesRequest{})
	assert.NilError(t, err)

	// Act
	_, err = h.Org.Client.CreateTask(t.Context(), &gritzv1.CreateTaskRequest{
		Name:    "Bad Task",
		AgentId: h.Org.DefaultAgent.Id,
	})

	// Assert
	assert.Equal(t, connect.CodeOf(err), connect.CodeFailedPrecondition)
	assert.ErrorContains(t, err, "not found on runner")
}

func TestUpdateTask(t *testing.T) {
	t.Parallel()
	// Arrange
	h := harness.New(t, nil)
	task := h.Org.CreateTask(&gritzv1.CreateTaskRequest{Name: "Original Name", Draft: true})

	// Act
	_, err := h.Org.Client.UpdateTask(t.Context(), &gritzv1.UpdateTaskRequest{
		Id:   task.ID,
		Name: "Updated Name",
	})

	// Assert
	assert.NilError(t, err)
	got := h.Org.GetTask(&gritzv1.GetTaskRequest{Id: task.ID})
	assert.Equal(t, got.Name, "Updated Name")
}

func TestUpdateTask_Permissions(t *testing.T) {
	t.Parallel()
	// Arrange
	h := harness.New(t, nil)
	other := h.Server.CreateOrg()
	task := h.Org.CreateTask(&gritzv1.CreateTaskRequest{Name: "User A's Task", Draft: true})

	// Act
	_, err := other.Client.UpdateTask(t.Context(), &gritzv1.UpdateTaskRequest{
		Id:   task.ID,
		Name: "Hijacked Name",
	})

	// Assert
	assert.ErrorContains(t, err, "not found")
}

func TestArchiveTask_Permissions(t *testing.T) {
	t.Parallel()
	// Arrange
	h := harness.New(t, nil)
	other := h.Server.CreateOrg()
	task := h.Org.CreateTask(&gritzv1.CreateTaskRequest{Name: "User A's Task", Draft: true})

	// Act
	_, err := other.Client.ArchiveTask(t.Context(), &gritzv1.ArchiveTaskRequest{Id: task.ID})

	// Assert
	assert.ErrorContains(t, err, "not found")
}

func TestCancelTask_Permissions(t *testing.T) {
	t.Parallel()
	// Arrange
	h := harness.New(t, nil)
	other := h.Server.CreateOrg()
	task := h.Org.CreateTask(&gritzv1.CreateTaskRequest{Name: "User A's Task", Draft: true})
	h.Org.UpdateTask(&gritzv1.UpdateTaskRequest{Id: task.ID, Start: true})

	// Act
	_, err := other.Client.CancelTask(t.Context(), &gritzv1.CancelTaskRequest{Id: task.ID})

	// Assert
	assert.ErrorContains(t, err, "not found")
}

func TestRestartTask_Permissions(t *testing.T) {
	t.Parallel()
	// Arrange
	h := harness.New(t, nil)
	other := h.Server.CreateOrg()
	task := h.Org.CreateTask(&gritzv1.CreateTaskRequest{Name: "User A's Task", Draft: true})
	h.Org.UpdateTask(&gritzv1.UpdateTaskRequest{Id: task.ID, Start: true})

	// Act
	_, err := other.Client.RestartTask(t.Context(), &gritzv1.RestartTaskRequest{Id: task.ID})

	// Assert
	assert.ErrorContains(t, err, "not found")
}

func TestCreateTask_AutoArchive(t *testing.T) {
	t.Parallel()
	// Arrange
	h := harness.New(t, nil)
	want := 90 * time.Minute
	agent := h.Org.CreateAgent(&gritzv1.CreateAgentRequest{Agent: &gritzv1.Agent{
		Name:        "archiving",
		Workspace:   harness.DefaultWorkspace,
		Runner:      harness.DefaultRunner,
		AutoArchive: durationpb.New(want),
	}})

	// Act
	resp, err := h.Org.Client.CreateTask(t.Context(), &gritzv1.CreateTaskRequest{
		Name:    "With archive",
		AgentId: agent.Id,
	})

	// Assert - the task gets the agent's auto-archive delay.
	assert.NilError(t, err)
	assert.Equal(t, resp.Task.AutoArchive.AsDuration(), want)
	got := h.Org.GetTask(&gritzv1.GetTaskRequest{Id: resp.Task.Id})
	assert.Equal(t, got.AutoArchive.AsDuration(), want)
}

func TestUpdateTask_AutoArchive(t *testing.T) {
	t.Parallel()
	// Arrange
	h := harness.New(t, nil)
	task := h.Org.CreateTask(&gritzv1.CreateTaskRequest{Name: "No archive", Draft: true})
	assert.Equal(t, task.Resp.Task.AutoArchive.AsDuration(), time.Duration(0), "unset means never auto-archive")
	want := 24 * time.Hour

	// Act & Assert - setting a value.
	_, err := h.Org.Client.UpdateTask(t.Context(), &gritzv1.UpdateTaskRequest{
		Id:          task.ID,
		AutoArchive: durationpb.New(want),
	})
	assert.NilError(t, err)
	got := h.Org.GetTask(&gritzv1.GetTaskRequest{Id: task.ID})
	assert.Assert(t, got.AutoArchive != nil)
	assert.Equal(t, got.AutoArchive.AsDuration(), want)

	// Act & Assert - omitting AutoArchive leaves the existing value untouched.
	_, err = h.Org.Client.UpdateTask(t.Context(), &gritzv1.UpdateTaskRequest{
		Id:   task.ID,
		Name: "just a rename",
	})
	assert.NilError(t, err)
	got = h.Org.GetTask(&gritzv1.GetTaskRequest{Id: task.ID})
	assert.Equal(t, got.AutoArchive.AsDuration(), want, "omitted AutoArchive preserves existing value")

	// Act & Assert - setting zero reverts to "never auto-archive" (omitted on
	// the wire).
	_, err = h.Org.Client.UpdateTask(t.Context(), &gritzv1.UpdateTaskRequest{
		Id:          task.ID,
		AutoArchive: durationpb.New(0),
	})
	assert.NilError(t, err)
	got = h.Org.GetTask(&gritzv1.GetTaskRequest{Id: task.ID})
	assert.Equal(t, got.AutoArchive.AsDuration(), time.Duration(0), "zero duration means never auto-archive")
}

func TestUnarchiveTask_ClearsAutoArchive(t *testing.T) {
	t.Parallel()
	// Arrange: a draft can be archived directly.
	h := harness.New(t, nil)
	agent := h.Org.CreateAgent(&gritzv1.CreateAgentRequest{Agent: &gritzv1.Agent{
		Name:        "archiving",
		Workspace:   harness.DefaultWorkspace,
		Runner:      harness.DefaultRunner,
		AutoArchive: durationpb.New(time.Hour),
	}})
	task := h.Org.CreateTask(&gritzv1.CreateTaskRequest{
		AgentId: agent.Id,
		Draft:   true,
		Name:    "Auto-archive task",
	})
	h.Org.ArchiveTask(&gritzv1.ArchiveTaskRequest{Id: task.ID})

	// Act
	_, err := h.Org.Client.UnarchiveTask(t.Context(), &gritzv1.UnarchiveTaskRequest{Id: task.ID})

	// Assert: unarchive clears auto_archive so the archiver doesn't immediately
	// re-archive. The task is no longer archived, and auto_archive resets to 0
	// (never) rather than keeping the hour it was created with.
	assert.NilError(t, err)
	assert.DeepEqual(t,
		h.Org.GetTask(&gritzv1.GetTaskRequest{Id: task.ID}),
		&gritzv1.Task{
			Id:          task.ID,
			AutoArchive: durationpb.New(0),
		},
		protocmp.Transform(),
		cmpx.OnlyProtoFields(&gritzv1.Task{}, "id", "archived", "auto_archive"),
	)
}

func TestCreateTask_Variables(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name      string
		variables map[string]string
		want      map[string]string
	}{
		{
			// The default fills BRANCH, and the unset optional LABEL is absent.
			name:      "defaults",
			variables: map[string]string{"JIRA_ISSUE": "APP-142"},
			want:      map[string]string{"JIRA_ISSUE": "APP-142", "BRANCH": "main"},
		},
		{
			// An explicit empty string is a value too.
			name:      "overrides",
			variables: map[string]string{"JIRA_ISSUE": "APP-142", "BRANCH": "dev", "LABEL": ""},
			want:      map[string]string{"JIRA_ISSUE": "APP-142", "BRANCH": "dev", "LABEL": ""},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			// Arrange
			h := harness.New(t, nil)
			h.Org.RegisterWorkspaces(&gritzv1.RegisterWorkspacesRequest{
				RunnerId: "runner-1",
				Workspaces: []*gritzv1.RegisteredWorkspace{{
					Name: "story",
					Variables: []*gritzv1.VariableDecl{
						{Name: "BRANCH", Default: "main"},
						{Name: "JIRA_ISSUE", Required: true},
						{Name: "LABEL"},
					},
				}},
			})
			agent := h.Org.CreateAgent(&gritzv1.CreateAgentRequest{Agent: &gritzv1.Agent{
				Name:      "story",
				Workspace: "story",
				Runner:    "runner-1",
				Variables: tt.variables,
			}})

			// Act
			task := h.Org.CreateTask(&gritzv1.CreateTaskRequest{AgentId: agent.Id, Draft: true})

			// Assert - the agent's variables, resolved against the workspace, in
			// the response and read back.
			assert.DeepEqual(t, task.Resp.Task.Variables, tt.want)
			assert.DeepEqual(t, h.Org.GetTask(&gritzv1.GetTaskRequest{Id: task.ID}).Variables, tt.want)
		})
	}
}

func TestCreateTask_AgentVariablesNoLongerAccepted(t *testing.T) {
	t.Parallel()
	// Arrange - the workspace requires a variable it didn't when the agent
	// was saved.
	h := harness.New(t, nil)
	h.Org.RegisterWorkspaces(&gritzv1.RegisterWorkspacesRequest{
		RunnerId: harness.DefaultRunner,
		Workspaces: []*gritzv1.RegisteredWorkspace{{
			Name:      harness.DefaultWorkspace,
			Variables: []*gritzv1.VariableDecl{{Name: "JIRA_ISSUE", Required: true}},
		}},
	})

	// Act
	_, err := h.Org.Client.CreateTask(t.Context(), &gritzv1.CreateTaskRequest{
		AgentId: h.Org.DefaultAgent.Id,
		Draft:   true,
	})

	// Assert
	assert.Equal(t, connect.CodeOf(err), connect.CodeFailedPrecondition)
	assert.ErrorContains(t, err, `variable "JIRA_ISSUE": required`)
}

func TestCreateTask_Features(t *testing.T) {
	t.Parallel()
	// Arrange
	h := harness.New(t, nil)
	h.Org.RegisterWorkspaces(&gritzv1.RegisterWorkspacesRequest{
		RunnerId: "runner-1",
		Workspaces: []*gritzv1.RegisteredWorkspace{{
			Name:     "story",
			Features: []*gritzv1.FeatureDecl{{Name: "github"}, {Name: "jira"}, {Name: "slack"}},
		}},
	})
	agent := h.Org.CreateAgent(&gritzv1.CreateAgentRequest{Agent: &gritzv1.Agent{
		Name:      "story",
		Workspace: "story",
		Runner:    "runner-1",
		Features:  []string{"slack", "github"}, // not in declaration order
	}})

	// Act
	task := h.Org.CreateTask(&gritzv1.CreateTaskRequest{AgentId: agent.Id, Draft: true})

	// Assert - the agent's features in its order, in the response and read
	// back.
	want := []string{"slack", "github"}
	assert.DeepEqual(t, task.Resp.Task.Features, want)
	assert.DeepEqual(t, h.Org.GetTask(&gritzv1.GetTaskRequest{Id: task.ID}).Features, want)
}

func TestCreateTask_AgentFeatureNoLongerDeclared(t *testing.T) {
	t.Parallel()
	// Arrange - the workspace dropped a feature the agent was saved with.
	h := harness.New(t, nil)
	h.Org.RegisterWorkspaces(&gritzv1.RegisterWorkspacesRequest{
		RunnerId: "runner-1",
		Workspaces: []*gritzv1.RegisteredWorkspace{{
			Name:     "story",
			Features: []*gritzv1.FeatureDecl{{Name: "jira"}},
		}},
	})
	agent := h.Org.CreateAgent(&gritzv1.CreateAgentRequest{Agent: &gritzv1.Agent{
		Name:      "story",
		Workspace: "story",
		Runner:    "runner-1",
		Features:  []string{"jira"},
	}})
	h.Org.RegisterWorkspaces(&gritzv1.RegisterWorkspacesRequest{
		RunnerId:   "runner-1",
		Workspaces: []*gritzv1.RegisteredWorkspace{{Name: "story"}},
	})

	// Act
	_, err := h.Org.Client.CreateTask(t.Context(), &gritzv1.CreateTaskRequest{
		AgentId: agent.Id,
		Draft:   true,
	})

	// Assert
	assert.Equal(t, connect.CodeOf(err), connect.CodeFailedPrecondition)
	assert.ErrorContains(t, err, `feature "jira": not declared by the workspace`)
}

// Every task of an agent, draft or not, is linked from creation to each
// autolink entry of its kinds, in the agent's order, with the kind's name and
// claim; and an event on one of those URLs is delivered to it.
func TestCreateTask_Autolink(t *testing.T) {
	t.Parallel()
	for _, draft := range []bool{false, true} {
		t.Run(fmt.Sprintf("draft=%t", draft), func(t *testing.T) {
			t.Parallel()
			// Arrange
			h := harness.New(t, nil)
			agent := h.Org.CreateAgent(&gritzv1.CreateAgentRequest{Agent: &gritzv1.Agent{
				Name:      "shepherd",
				Workspace: harness.DefaultWorkspace,
				Runner:    harness.DefaultRunner,
				Links: []*gritzv1.AgentLink{
					{Type: "github.pr"},
					{
						Type:     "github.issue",
						Kind:     "tracker",
						Claim:    "tracker",
						Events:   []*gritzv1.AgentLinkEvent{{Type: "issue_comment"}},
						Autolink: []string{"https://github.com/o/r/issues/100", "https://github.com/o/r/issues/101"},
					},
				},
			}})

			// Act
			resp, err := h.Org.Client.CreateTask(t.Context(), &gritzv1.CreateTaskRequest{AgentId: agent.Id, Draft: draft})

			// Assert
			assert.NilError(t, err)
			links := h.Org.ListLinks(&gritzv1.ListLinksRequest{TaskId: resp.Task.Id})
			assert.DeepEqual(t,
				links,
				[]*gritzv1.TaskLink{
					{TaskId: resp.Task.Id, Relevance: "autolink", Url: "https://github.com/o/r/issues/100", Kind: "tracker", Claim: "tracker"},
					{TaskId: resp.Task.Id, Relevance: "autolink", Url: "https://github.com/o/r/issues/101", Kind: "tracker", Claim: "tracker"},
				},
				protocmp.Transform(),
				protocmp.IgnoreFields(&gritzv1.TaskLink{}, "id", "created_at"),
			)
			events := h.Org.ListEventsByTask(&gritzv1.ListEventsByTaskRequest{
				TaskId: resp.Task.Id,
				Types:  []string{model.EventTypeLink},
			})
			assert.DeepEqual(t,
				events,
				[]*gritzv1.Event{
					{TaskId: resp.Task.Id, Payload: &gritzv1.Event_Link{Link: &gritzv1.LinkPayload{
						LinkId: links[0].Id, Relevance: "autolink", Url: "https://github.com/o/r/issues/100", Kind: "tracker", Claim: "tracker",
					}}},
					{TaskId: resp.Task.Id, Payload: &gritzv1.Event_Link{Link: &gritzv1.LinkPayload{
						LinkId: links[1].Id, Relevance: "autolink", Url: "https://github.com/o/r/issues/101", Kind: "tracker", Claim: "tracker",
					}}},
				},
				protocmp.Transform(),
				protocmp.IgnoreFields(&gritzv1.Event{}, "id", "created_at"),
			)
			// A comment on an autolinked issue reaches the task.
			fired, err := h.Org.Client.TestEvent(t.Context(), &gritzv1.TestEventRequest{
				Source: "github",
				Type:   "issue_comment",
				Url:    "https://github.com/o/r/issues/101#issuecomment-1",
				Fire:   true,
			})
			assert.NilError(t, err)
			assert.DeepEqual(t,
				fired.Agents,
				[]*gritzv1.TestEventAgent{{
					AgentId:      agent.Id,
					TriggerIndex: -1,
					Deliveries:   []*gritzv1.TestEventDelivery{{TaskId: resp.Task.Id, Kind: "tracker"}},
				}},
				protocmp.Transform(),
				protocmp.IgnoreFields(&gritzv1.TestEventDelivery{}, "event_id"),
			)
		})
	}
}
