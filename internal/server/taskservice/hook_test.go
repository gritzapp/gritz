package taskservice_test

import (
	"context"
	"errors"
	"testing"
	"time"

	gocmp "github.com/google/go-cmp/cmp"
	"github.com/gritzapp/gritz/internal/model"
	"github.com/gritzapp/gritz/internal/server/eventrouter"
	"github.com/gritzapp/gritz/internal/server/pubsub"
	"github.com/gritzapp/gritz/internal/server/taskservice"
	"github.com/gritzapp/gritz/internal/store"
	"github.com/gritzapp/gritz/internal/store/teststore"
	"gotest.tools/v3/assert"
)

// call is one call of a recordingHook: the method, and the task as the hook
// saw it.
type call struct {
	method   string
	taskID   int64
	status   model.TaskStatus
	version  int64
	archived bool
}

// recordingHook records its calls, and returns messages from RunCompleted
// and err from both methods.
type recordingHook struct {
	calls    []call
	messages []taskservice.Message
	err      error
}

func (h *recordingHook) RunCompleted(_ context.Context, _ *taskservice.Tx, task *model.Task) ([]taskservice.Message, error) {
	h.calls = append(h.calls, call{"RunCompleted", task.ID, task.Status, task.Version, task.Archived})
	return h.messages, h.err
}

func (h *recordingHook) TaskAbandoned(_ context.Context, _ *taskservice.Tx, task *model.Task) error {
	h.calls = append(h.calls, call{"TaskAbandoned", task.ID, task.Status, task.Version, task.Archived})
	return h.err
}

func newService(st *store.Store, hook taskservice.Hook, pub pubsub.Publisher) *taskservice.Service {
	if pub == nil {
		pub = pubsub.NewLocalPubSub()
	}
	return taskservice.New(taskservice.Params{Store: st, Publisher: pub, LinkTypes: eventrouter.DefaultSchemaRegistry, Hook: hook})
}

func applyRunnerEvent(t *testing.T, s *taskservice.Service, task *model.Task, ev *model.RunnerEvent) error {
	t.Helper()
	ev.TaskID = task.ID
	return s.InTx(t.Context(), func(tx *taskservice.Tx) error {
		return tx.ApplyRunnerEvent(t.Context(), taskservice.Actor{Actor: model.RunnerActor}, taskservice.Ref{ID: task.ID, OrgID: task.OrgID}, ev)
	})
}

// TestApplyRunnerEvent_Hook asserts which method each fold calls, with the
// task as it is after the fold.
func TestApplyRunnerEvent_Hook(t *testing.T) {
	t.Parallel()
	st := teststore.New(t)
	org := teststore.CreateOrg(t, st, nil)
	tests := []struct {
		name    string
		status  model.TaskStatus
		command model.TaskCommand
		event   model.RunnerEvent
		want    []call
	}{
		{
			name:   "run completed",
			status: model.TaskStatusRunning,
			event:  model.RunnerEvent{Event: model.RunnerEventStopped, Version: 2},
			want:   []call{{method: "RunCompleted", status: model.TaskStatusCompleted, version: 2}},
		},
		{
			name:   "running task failed",
			status: model.TaskStatusRunning,
			event:  model.RunnerEvent{Event: model.RunnerEventFailed, Version: 2},
			want:   []call{{method: "TaskAbandoned", status: model.TaskStatusFailed, version: 2}},
		},
		{
			name:    "pending task failed",
			status:  model.TaskStatusPending,
			command: model.TaskCommandStart,
			event:   model.RunnerEvent{Event: model.RunnerEventFailed, Version: 2},
			want:    []call{{method: "TaskAbandoned", status: model.TaskStatusFailed, version: 2}},
		},
		{
			name:    "cancelling task failed",
			status:  model.TaskStatusCancelling,
			command: model.TaskCommandStop,
			event:   model.RunnerEvent{Event: model.RunnerEventFailed, Version: 2},
			want:    []call{{method: "TaskAbandoned", status: model.TaskStatusFailed, version: 2}},
		},
		{
			// The run boundary of a start queued behind the run: the next
			// run's exit is the one that completes.
			name:    "queued start",
			status:  model.TaskStatusRunning,
			command: model.TaskCommandStart,
			event:   model.RunnerEvent{Event: model.RunnerEventStopped, Version: 2},
		},
		{
			name:    "cancel",
			status:  model.TaskStatusCancelling,
			command: model.TaskCommandStop,
			event:   model.RunnerEvent{Event: model.RunnerEventStopped, Version: 2},
		},
		{
			name:   "started",
			status: model.TaskStatusPending, command: model.TaskCommandStart,
			event: model.RunnerEvent{Event: model.RunnerEventStarted, Version: 2},
		},
		{
			name:   "reset",
			status: model.TaskStatusCompleted,
			event:  model.RunnerEvent{Event: model.RunnerEventReset, Version: 2},
		},
		{
			name:   "stale stopped",
			status: model.TaskStatusRunning,
			event:  model.RunnerEvent{Event: model.RunnerEventStopped, Version: 1},
		},
		{
			name:   "stale failed",
			status: model.TaskStatusRunning,
			event:  model.RunnerEvent{Event: model.RunnerEventFailed, Version: 1},
		},
		{
			name:   "duplicate stopped",
			status: model.TaskStatusCompleted,
			event:  model.RunnerEvent{Event: model.RunnerEventStopped, Version: 2},
		},
		{
			name:   "duplicate failed",
			status: model.TaskStatusFailed,
			event:  model.RunnerEvent{Event: model.RunnerEventFailed, Version: 2},
		},
		{
			name:   "reconcile",
			status: model.TaskStatusRunning,
			event:  model.RunnerEvent{Event: model.RunnerEventStopped, Version: 2, Reconcile: true},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			// Arrange
			task := teststore.CreateTask(t, st, org, &teststore.TaskOptions{Status: tt.status, Version: 2})
			if tt.command != model.TaskCommandNone {
				task.Command = tt.command
				assert.NilError(t, st.UpdateTask(t.Context(), nil, task))
			}
			hook := &recordingHook{}
			s := newService(st, hook, nil)

			// Act
			err := applyRunnerEvent(t, s, task, &tt.event)

			// Assert
			assert.NilError(t, err)
			for i := range tt.want {
				tt.want[i].taskID = task.ID
			}
			assert.DeepEqual(t, hook.calls, tt.want, cmpCall)
		})
	}
}

// cmpCall compares calls by their fields.
var cmpCall = gocmp.AllowUnexported(call{})

// TestApplyRunnerEvent_RunCompletedRestarts asserts that messages from
// RunCompleted restart the task in the same fold: Running to Pending at the
// next version, with the messages as the runner's wakes, and no completed
// notification.
func TestApplyRunnerEvent_RunCompletedRestarts(t *testing.T) {
	t.Parallel()
	// Arrange
	st := teststore.New(t)
	org := teststore.CreateOrg(t, st, nil)
	task := teststore.CreateTask(t, st, org, &teststore.TaskOptions{Status: model.TaskStatusRunning, Version: 1, Runner: "r1"})
	hook := &recordingHook{messages: []taskservice.Message{{Text: "Report on your work."}, {Text: "Then stop."}}}
	pub := pubsub.NewLocalPubSub()
	notifications, unsubscribe, err := pub.Subscribe(t.Context(), org.OrgID)
	assert.NilError(t, err)
	defer unsubscribe()
	s := newService(st, hook, pub)

	// Act
	err = applyRunnerEvent(t, s, task, &model.RunnerEvent{Event: model.RunnerEventStopped, Version: 1})

	// Assert - the hook saw the run that completed.
	assert.NilError(t, err)
	assert.DeepEqual(t, hook.calls, []call{{method: "RunCompleted", taskID: task.ID, status: model.TaskStatusCompleted, version: 1}}, cmpCall)
	got, err := st.GetTask(t.Context(), nil, task.ID, org.OrgID)
	assert.NilError(t, err)
	assert.Equal(t, got.Status, model.TaskStatusPending)
	assert.Equal(t, got.Command, model.TaskCommandStart)
	assert.Equal(t, got.Version, int64(2))
	events, err := st.ListEventsByTask(t.Context(), nil, task.ID, org.OrgID, nil)
	assert.NilError(t, err)
	var gotEvents []model.Event
	for _, e := range events {
		gotEvents = append(gotEvents, model.Event{Wake: e.Wake, Payload: e.Payload})
	}
	assert.DeepEqual(t, gotEvents, []model.Event{
		{Wake: true, Payload: &model.MessagePayload{Text: "Report on your work.", Actor: model.RunnerActor}},
		{Wake: true, Payload: &model.MessagePayload{Text: "Then stop.", Actor: model.RunnerActor}},
		{Payload: &model.LifecyclePayload{
			Kind:       model.LifecycleKindSandboxExited,
			Actor:      model.RunnerActor,
			FromStatus: model.TaskStatusRunning.Label(),
			ToStatus:   model.TaskStatusPending.Label(),
		}},
		{Payload: &model.CommandPayload{Command: model.TaskCommandStart, Version: 2, Runner: "r1", Workspace: "default"}},
	})
	select {
	case n := <-notifications:
		assert.Equal(t, n.TaskStatus, model.TaskStatusUnspecified)
		assert.Equal(t, n.ChannelMessage, "")
		assert.Equal(t, n.Runner, "r1")
	case <-time.After(5 * time.Second):
		t.Fatal("no notification")
	}
}

// TestApplyRunnerEvent_HookError asserts an error from the hook fails the
// report, and the fold rolls back with it.
func TestApplyRunnerEvent_HookError(t *testing.T) {
	t.Parallel()
	// Arrange
	st := teststore.New(t)
	org := teststore.CreateOrg(t, st, nil)
	task := teststore.CreateTask(t, st, org, &teststore.TaskOptions{Status: model.TaskStatusRunning, Version: 1})
	hookErr := errors.New("boom")
	s := newService(st, &recordingHook{err: hookErr}, nil)

	// Act
	err := applyRunnerEvent(t, s, task, &model.RunnerEvent{Event: model.RunnerEventFailed, Version: 1})

	// Assert
	assert.ErrorIs(t, err, hookErr)
	got, err := st.GetTask(t.Context(), nil, task.ID, org.OrgID)
	assert.NilError(t, err)
	assert.Equal(t, got.Status, model.TaskStatusRunning)
}

// TestArchive_Hook asserts an archive calls TaskAbandoned with the archived
// task, and a refused one calls nothing.
func TestArchive_Hook(t *testing.T) {
	t.Parallel()
	st := teststore.New(t)
	org := teststore.CreateOrg(t, st, nil)
	tests := []struct {
		name   string
		status model.TaskStatus
		want   []call
	}{
		{"completed", model.TaskStatusCompleted, []call{{method: "TaskAbandoned", status: model.TaskStatusCompleted, version: 1, archived: true}}},
		{"cancelled", model.TaskStatusCancelled, []call{{method: "TaskAbandoned", status: model.TaskStatusCancelled, version: 1, archived: true}}},
		{"running", model.TaskStatusRunning, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			// Arrange
			task := teststore.CreateTask(t, st, org, &teststore.TaskOptions{Status: tt.status, Version: 1})
			hook := &recordingHook{}
			s := newService(st, hook, nil)

			// Act
			err := s.InTx(t.Context(), func(tx *taskservice.Tx) error {
				_, err := tx.Archive(t.Context(), taskservice.Actor{Actor: model.UserActor("test")}, taskservice.Ref{ID: task.ID, OrgID: org.OrgID})
				return err
			})

			// Assert
			if tt.want == nil {
				assert.ErrorIs(t, err, taskservice.ErrInvalidTransition)
			} else {
				assert.NilError(t, err)
			}
			for i := range tt.want {
				tt.want[i].taskID = task.ID
			}
			assert.DeepEqual(t, hook.calls, tt.want, cmpCall)
		})
	}
}

// TestAutoArchive_Hook asserts an auto-archive calls TaskAbandoned only when
// it archives the task.
func TestAutoArchive_Hook(t *testing.T) {
	t.Parallel()
	st := teststore.New(t)
	org := teststore.CreateOrg(t, st, nil)
	tests := []struct {
		name     string
		status   model.TaskStatus
		archived bool
		version  int64
		want     []call
	}{
		{name: "archives", status: model.TaskStatusCompleted, version: 1, want: []call{{method: "TaskAbandoned", status: model.TaskStatusCompleted, version: 1, archived: true}}},
		{name: "already archived", status: model.TaskStatusCompleted, archived: true, version: 1},
		{name: "another version", status: model.TaskStatusCompleted, version: 2},
		{name: "not archivable", status: model.TaskStatusRunning, version: 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			// Arrange
			task := teststore.CreateTask(t, st, org, &teststore.TaskOptions{Status: tt.status, Version: 1})
			if tt.archived {
				task.Archived = true
				assert.NilError(t, st.UpdateTask(t.Context(), nil, task))
			}
			hook := &recordingHook{}
			s := newService(st, hook, nil)

			// Act
			archived, err := s.InTxValue(t.Context(), func(tx *taskservice.Tx) (bool, error) {
				return tx.AutoArchive(t.Context(), taskservice.Ref{ID: task.ID, OrgID: org.OrgID}, tt.version)
			})

			// Assert
			assert.NilError(t, err)
			assert.Equal(t, archived, tt.want != nil)
			for i := range tt.want {
				tt.want[i].taskID = task.ID
			}
			assert.DeepEqual(t, hook.calls, tt.want, cmpCall)
		})
	}
}
