package jobqueue_test

import (
	"testing"
	"time"

	"github.com/google/go-cmp/cmp/cmpopts"
	"github.com/jackc/pgx/v5"
	"gotest.tools/v3/assert"

	"github.com/gritzapp/gritz/internal/model"
	"github.com/gritzapp/gritz/internal/server/eventrouter"
	"github.com/gritzapp/gritz/internal/server/jobqueue"
	"github.com/gritzapp/gritz/internal/server/jobqueue/testjobqueue"
	"github.com/gritzapp/gritz/internal/server/pubsub"
	"github.com/gritzapp/gritz/internal/server/taskservice"
	"github.com/gritzapp/gritz/internal/store/teststore"
)

// waitTimeout bounds the wait for a delivery job.
const waitTimeout = 30 * time.Second

func TestDeliverWorker(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		// args is the delivery, but for its org and task.
		args jobqueue.DeliverArgs
		// types are the event types to read back.
		types []string
		want  model.EventPayload
	}{
		{
			name: "message",
			args: jobqueue.DeliverArgs{
				Message: &model.MessagePayload{
					Text:    "Which branch?",
					Actor:   model.A2AActor,
					Details: map[string]string{"a2a_task_id": "t-1", "state": "input-required"},
				},
				Wake: true,
			},
			types: []string{model.EventTypeMessage},
			want: &model.MessagePayload{
				Text:    "Which branch?",
				Actor:   model.A2AActor,
				Details: map[string]string{"a2a_task_id": "t-1", "state": "input-required"},
			},
		},
		{
			name: "event",
			args: jobqueue.DeliverArgs{
				Event: &model.ExternalPayload{
					Source:      "a2a",
					EventType:   "status",
					Description: "The A2A task failed",
					Data:        "agent stopped without finishing",
					Details:     map[string]string{"a2a_task_id": "t-1", "state": "failed"},
				},
				Wake: true,
			},
			types: []string{model.EventTypeExternal},
			want: &model.ExternalPayload{
				Source:      "a2a",
				EventType:   "status",
				Description: "The A2A task failed",
				Data:        "agent stopped without finishing",
				Details:     map[string]string{"a2a_task_id": "t-1", "state": "failed"},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			// Arrange - a task whose run 3 completed.
			st := teststore.New(t)
			jobs := testjobqueue.New(t)
			tasks := taskservice.New(taskservice.Params{Store: st, Publisher: pubsub.NewLocalPubSub(), LinkTypes: eventrouter.DefaultSchemaRegistry})
			org := teststore.CreateOrg(t, st, nil)
			testjobqueue.HandleDeliveries(t, org.OrgID, jobqueue.NewDeliverWorker(tasks, jobs))
			task := teststore.CreateTask(t, st, org, &teststore.TaskOptions{Status: model.TaskStatusCompleted, Version: 3})
			args := tt.args
			args.OrgID = org.OrgID
			args.TaskID = task.ID

			// Act
			err := st.WithTx(t.Context(), nil, func(tx pgx.Tx) error {
				if err := jobs.DeliverTx(t.Context(), tx, args); err != nil {
					return err
				}
				return tx.Commit(t.Context())
			})
			assert.NilError(t, err)
			testjobqueue.WaitDeliveries(t, jobs, org.OrgID, waitTimeout)

			// Assert - the entry wakes the task into run 4.
			events, err := st.ListEventsByTask(t.Context(), nil, task.ID, org.OrgID, tt.types)
			assert.NilError(t, err)
			assert.DeepEqual(t,
				events,
				[]*model.Event{{TaskID: task.ID, OrgID: org.OrgID, Wake: true, Payload: tt.want}},
				cmpopts.IgnoreFields(model.Event{}, "ID", "CreatedAt", "XID"),
			)
			got, err := st.GetTask(t.Context(), nil, task.ID, org.OrgID)
			assert.NilError(t, err)
			assert.Equal(t, got.Status, model.TaskStatusPending)
			assert.Equal(t, got.Version, int64(4))
		})
	}
}

// TestDeliverWorker_Archived delivers to a task archived since the delivery
// was owed: the entry is on its timeline, and it isn't woken.
func TestDeliverWorker_Archived(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		// args is the delivery, but for its org and task.
		args jobqueue.DeliverArgs
		// types are the event types to read back.
		types []string
		want  model.EventPayload
	}{
		{
			name: "message",
			args: jobqueue.DeliverArgs{
				Message: &model.MessagePayload{Text: "Done.", Actor: model.A2AActor},
				Wake:    true,
			},
			types: []string{model.EventTypeMessage},
			want:  &model.MessagePayload{Text: "Done.", Actor: model.A2AActor},
		},
		{
			name: "event",
			args: jobqueue.DeliverArgs{
				Event: &model.ExternalPayload{Source: "a2a", EventType: "status", Description: "The A2A task failed"},
				Wake:  true,
			},
			types: []string{model.EventTypeExternal},
			want:  &model.ExternalPayload{Source: "a2a", EventType: "status", Description: "The A2A task failed"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			// Arrange - a completed task, archived.
			st := teststore.New(t)
			jobs := testjobqueue.New(t)
			tasks := taskservice.New(taskservice.Params{Store: st, Publisher: pubsub.NewLocalPubSub(), LinkTypes: eventrouter.DefaultSchemaRegistry})
			org := teststore.CreateOrg(t, st, nil)
			testjobqueue.HandleDeliveries(t, org.OrgID, jobqueue.NewDeliverWorker(tasks, jobs))
			task := teststore.CreateTask(t, st, org, &teststore.TaskOptions{Status: model.TaskStatusCompleted, Version: 3})
			err := tasks.InTx(t.Context(), func(tx *taskservice.Tx) error {
				_, err := tx.Archive(t.Context(), taskservice.Actor{Actor: model.UserActor("owner")}, taskservice.Ref{ID: task.ID, OrgID: org.OrgID})
				return err
			})
			assert.NilError(t, err)
			args := tt.args
			args.OrgID = org.OrgID
			args.TaskID = task.ID

			// Act
			err = st.WithTx(t.Context(), nil, func(tx pgx.Tx) error {
				if err := jobs.DeliverTx(t.Context(), tx, args); err != nil {
					return err
				}
				return tx.Commit(t.Context())
			})
			assert.NilError(t, err)
			testjobqueue.WaitDeliveries(t, jobs, org.OrgID, waitTimeout)

			// Assert - the entry is written without a wake.
			events, err := st.ListEventsByTask(t.Context(), nil, task.ID, org.OrgID, tt.types)
			assert.NilError(t, err)
			assert.DeepEqual(t,
				events,
				[]*model.Event{{TaskID: task.ID, OrgID: org.OrgID, Payload: tt.want}},
				cmpopts.IgnoreFields(model.Event{}, "ID", "CreatedAt", "XID"),
			)
			got, err := st.GetTask(t.Context(), nil, task.ID, org.OrgID)
			assert.NilError(t, err)
			assert.Equal(t, got.Status, model.TaskStatusCompleted)
			assert.Equal(t, got.Version, int64(3))
		})
	}
}

// TestDeliverWorker_MissingTask delivers to a task that doesn't exist: the
// job completes on its first attempt.
func TestDeliverWorker_MissingTask(t *testing.T) {
	t.Parallel()
	// Arrange - a task of another org, so the org has no task of that ID.
	st := teststore.New(t)
	jobs := testjobqueue.New(t)
	tasks := taskservice.New(taskservice.Params{Store: st, Publisher: pubsub.NewLocalPubSub(), LinkTypes: eventrouter.DefaultSchemaRegistry})
	org := teststore.CreateOrg(t, st, nil)
	testjobqueue.HandleDeliveries(t, org.OrgID, jobqueue.NewDeliverWorker(tasks, jobs))
	other := teststore.CreateTask(t, st, teststore.CreateOrg(t, st, nil), nil)

	// Act
	err := st.WithTx(t.Context(), nil, func(tx pgx.Tx) error {
		if err := jobs.DeliverTx(t.Context(), tx, jobqueue.DeliverArgs{
			OrgID:  org.OrgID,
			TaskID: other.ID,
			Event:  &model.ExternalPayload{Source: "a2a", EventType: "cancel", Description: "A2A cancel"},
			Wake:   true,
		}); err != nil {
			return err
		}
		return tx.Commit(t.Context())
	})

	// Assert - WaitDeliveries fails the test on a failed attempt. Nothing is
	// written to the other org's task.
	assert.NilError(t, err)
	testjobqueue.WaitDeliveries(t, jobs, org.OrgID, waitTimeout)
	events, err := st.ListEventsByTask(t.Context(), nil, other.ID, other.OrgID, nil)
	assert.NilError(t, err)
	assert.Equal(t, len(events), 0)
}
