package a2aservice

import (
	"testing"

	"github.com/google/go-cmp/cmp/cmpopts"
	"github.com/google/uuid"
	"github.com/gritzapp/gritz/internal/model"
	"github.com/gritzapp/gritz/internal/server/eventrouter"
	"github.com/gritzapp/gritz/internal/server/pubsub"
	"github.com/gritzapp/gritz/internal/server/taskservice"
	"github.com/gritzapp/gritz/internal/store/teststore"
	"gotest.tools/v3/assert"
	"gotest.tools/v3/assert/cmp"
)

func TestStopCheck(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		// a2atask is the a2atask before the check. The completed task is
		// responsible for it, unless otherTask makes another task so.
		a2atask   model.A2ATask
		otherTask bool
		// resume applies a client's message before the check.
		resume  bool
		want    model.A2ATask
		restart bool
	}{
		{
			name:    "input required",
			a2atask: model.A2ATask{State: model.A2ATaskStateInputRequired, StatusMessage: "Which branch?"},
			want:    model.A2ATask{State: model.A2ATaskStateInputRequired, StatusMessage: "Which branch?"},
		},
		{
			name:    "wait declared in the completed run",
			a2atask: model.A2ATask{State: model.A2ATaskStateWorking, StatusMessage: "Waiting for CI.", WaitingRun: 3},
			want:    model.A2ATask{State: model.A2ATaskStateWorking, StatusMessage: "Waiting for CI.", WaitingRun: 3},
		},
		{
			name:    "wait declared in an earlier run",
			a2atask: model.A2ATask{State: model.A2ATaskStateWorking, StatusMessage: "Waiting for CI.", WaitingRun: 2},
			want:    model.A2ATask{State: model.A2ATaskStateWorking, StatusMessage: "Waiting for CI.", WaitingRun: 2, StopChecks: 1},
			restart: true,
		},
		{
			name:    "unreported",
			a2atask: model.A2ATask{State: model.A2ATaskStateWorking, StopChecks: 1},
			want:    model.A2ATask{State: model.A2ATaskStateWorking, StopChecks: 2},
			restart: true,
		},
		{
			name:    "unreported after two restarts",
			a2atask: model.A2ATask{State: model.A2ATaskStateWorking, StopChecks: 2},
			want:    model.A2ATask{State: model.A2ATaskStateFailed, StatusMessage: "agent stopped without finishing"},
		},
		{
			name:    "client message after two restarts",
			a2atask: model.A2ATask{State: model.A2ATaskStateInputRequired, StatusMessage: "Which branch?", StopChecks: 2},
			resume:  true,
			want:    model.A2ATask{State: model.A2ATaskStateWorking, StopChecks: 1},
			restart: true,
		},
		{
			name:      "another task's",
			a2atask:   model.A2ATask{State: model.A2ATaskStateWorking, StopChecks: 2},
			otherTask: true,
			want:      model.A2ATask{State: model.A2ATaskStateWorking, StopChecks: 2},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			// Arrange - the task's run 3 completes.
			s := teststore.New(t)
			tasks := taskservice.New(taskservice.Params{Store: s, Publisher: pubsub.NewLocalPubSub(), LinkTypes: eventrouter.DefaultSchemaRegistry})
			svc := &Service{store: s, tasks: tasks}
			org := teststore.CreateOrg(t, s, nil)
			prev := teststore.CreateTask(t, s, org, &teststore.TaskOptions{Status: model.TaskStatusRunning, Version: 3})
			task := prev.Clone()
			task.Status = model.TaskStatusCompleted
			a := tt.a2atask
			a.ID = uuid.New()
			a.OrgID = org.OrgID
			a.AgentID = prev.AgentID
			a.ContextID = "c-1"
			a.TaskID = prev.ID
			if tt.otherTask {
				a.TaskID = teststore.CreateTask(t, s, org, &teststore.TaskOptions{AgentID: prev.AgentID}).ID
			}
			if tt.resume {
				a.Resume()
			}
			assert.NilError(t, s.CreateA2ATask(t.Context(), nil, &a))

			// Act
			var events []*model.ExternalPayload
			err := tasks.InTx(t.Context(), func(tx *taskservice.Tx) error {
				var err error
				events, err = svc.TaskChanged(t.Context(), tx, prev, task)
				return err
			})

			// Assert
			assert.NilError(t, err)
			if tt.restart {
				assert.DeepEqual(t,
					events,
					[]*model.ExternalPayload{{
						Source:    "a2a",
						EventType: "unreported",
						URL:       "urn:gritz:a2a:context:c-1",
						Details:   map[string]string{"a2a_task_id": a.ID.String(), "context_id": "c-1"},
					}},
					cmpopts.IgnoreFields(model.ExternalPayload{}, "Description", "Data"),
				)
			} else {
				assert.Assert(t, cmp.Len(events, 0))
			}
			got, err := s.GetA2ATask(t.Context(), nil, a.ID, org.OrgID)
			assert.NilError(t, err)
			assert.Equal(t, got.State, tt.want.State)
			assert.Equal(t, got.StatusMessage, tt.want.StatusMessage)
			assert.Equal(t, got.WaitingRun, tt.want.WaitingRun)
			assert.Equal(t, got.StopChecks, tt.want.StopChecks)
		})
	}
}

// TestStopCheck_Lapsed completes a run that left one a2atask unreported and
// declared a wait on another: the restart gets an event for each, since the
// wait won't count for the next run.
func TestStopCheck_Lapsed(t *testing.T) {
	t.Parallel()
	// Arrange - the task's run 3 completes.
	s := teststore.New(t)
	tasks := taskservice.New(taskservice.Params{Store: s, Publisher: pubsub.NewLocalPubSub(), LinkTypes: eventrouter.DefaultSchemaRegistry})
	svc := &Service{store: s, tasks: tasks}
	org := teststore.CreateOrg(t, s, nil)
	prev := teststore.CreateTask(t, s, org, &teststore.TaskOptions{Status: model.TaskStatusRunning, Version: 3})
	task := prev.Clone()
	task.Status = model.TaskStatusCompleted
	unreported := &model.A2ATask{
		ID: uuid.New(), OrgID: org.OrgID, AgentID: prev.AgentID, ContextID: "c-1", TaskID: prev.ID,
		State: model.A2ATaskStateWorking,
	}
	waiting := &model.A2ATask{
		ID: uuid.New(), OrgID: org.OrgID, AgentID: prev.AgentID, ContextID: "c-2", TaskID: prev.ID,
		State: model.A2ATaskStateWorking, StatusMessage: "Waiting for CI.", WaitingRun: 3,
	}
	assert.NilError(t, s.CreateA2ATask(t.Context(), nil, unreported))
	assert.NilError(t, s.CreateA2ATask(t.Context(), nil, waiting))

	// Act
	var events []*model.ExternalPayload
	err := tasks.InTx(t.Context(), func(tx *taskservice.Tx) error {
		var err error
		events, err = svc.TaskChanged(t.Context(), tx, prev, task)
		return err
	})

	// Assert - one event each, in a2atask ID order.
	assert.NilError(t, err)
	want := []*model.ExternalPayload{
		{
			Source:    "a2a",
			EventType: "unreported",
			URL:       "urn:gritz:a2a:context:c-1",
			Details:   map[string]string{"a2a_task_id": unreported.ID.String(), "context_id": "c-1"},
		},
		{
			Source:    "a2a",
			EventType: "unreported",
			URL:       "urn:gritz:a2a:context:c-2",
			Details:   map[string]string{"a2a_task_id": waiting.ID.String(), "context_id": "c-2"},
		},
	}
	if waiting.ID.String() < unreported.ID.String() {
		want[0], want[1] = want[1], want[0]
	}
	assert.DeepEqual(t, events, want, cmpopts.IgnoreFields(model.ExternalPayload{}, "Description", "Data"))
	got, err := s.GetA2ATask(t.Context(), nil, waiting.ID, org.OrgID)
	assert.NilError(t, err)
	assert.Equal(t, got.StopChecks, 0)
	assert.Equal(t, got.WaitingRun, int64(3))
}
