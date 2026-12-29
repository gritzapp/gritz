package a2aservice

import (
	"slices"
	"strings"
	"testing"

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
		// a2atask is the a2atask before the check; TaskID 0 makes the
		// completed task responsible for it.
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
			var msgs []taskservice.Message
			err := tasks.InTx(t.Context(), func(tx *taskservice.Tx) error {
				var err error
				msgs, err = svc.TaskChanged(t.Context(), tx, prev, task)
				return err
			})

			// Assert
			assert.NilError(t, err)
			if tt.restart {
				assert.Assert(t, cmp.Len(msgs, 1))
			} else {
				assert.Assert(t, cmp.Len(msgs, 0))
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

// TestStopCheck_Prompt checks the restart prompt: it lists the a2atasks the
// check counted and those waiting as of the completed run, and gives the
// highest count among them.
func TestStopCheck_Prompt(t *testing.T) {
	t.Parallel()
	// Arrange - run 3 of the task completes with one a2atask unreported a
	// second time, one waiting as of that run, one waiting since run 2, and
	// one input-required.
	s := teststore.New(t)
	tasks := taskservice.New(taskservice.Params{Store: s, Publisher: pubsub.NewLocalPubSub(), LinkTypes: eventrouter.DefaultSchemaRegistry})
	svc := &Service{store: s, tasks: tasks}
	org := teststore.CreateOrg(t, s, nil)
	prev := teststore.CreateTask(t, s, org, &teststore.TaskOptions{Status: model.TaskStatusRunning, Version: 3})
	task := prev.Clone()
	task.Status = model.TaskStatusCompleted
	var created []*model.A2ATask
	for _, a := range []model.A2ATask{
		{ContextID: "c-1", State: model.A2ATaskStateWorking, StopChecks: 1},
		{ContextID: "c-1", State: model.A2ATaskStateWorking, StatusMessage: "PR #42 is open, waiting for it to merge", WaitingRun: 3},
		{ContextID: "c-2", State: model.A2ATaskStateWorking, StatusMessage: "Waiting for CI.", WaitingRun: 2},
		{ContextID: "c-2", State: model.A2ATaskStateInputRequired, StatusMessage: "Which branch?"},
	} {
		a.ID = uuid.New()
		a.OrgID = org.OrgID
		a.AgentID = prev.AgentID
		a.TaskID = prev.ID
		assert.NilError(t, s.CreateA2ATask(t.Context(), nil, &a))
		created = append(created, &a)
	}

	// Act
	var msgs []taskservice.Message
	err := tasks.InTx(t.Context(), func(tx *taskservice.Tx) error {
		var err error
		msgs, err = svc.TaskChanged(t.Context(), tx, prev, task)
		return err
	})

	// Assert - listed by ID, as the check reads them.
	assert.NilError(t, err)
	listed := created[:3]
	slices.SortFunc(listed, func(a, b *model.A2ATask) int { return strings.Compare(a.ID.String(), b.ID.String()) })
	line := func(a *model.A2ATask) string {
		l := "- " + a.ID.String() + " (context " + a.ContextID + ", opened " + a.CreatedAt.UTC().Format("2006-01-02 15:04") + " UTC"
		if a.WaitingRun != 0 {
			l += `, was waiting: "` + a.StatusMessage + `"`
		}
		return l + ")\n"
	}
	assert.DeepEqual(t, msgs, []taskservice.Message{{Text: `Your run ended, but these A2A tasks are still open and the client is still
waiting on them:

` + line(listed[0]) + line(listed[1]) + line(listed[2]) + `
Before you stop again, call update_a2a_task for each one:

- completed, failed or rejected, if it is finished. failed is the honest
  answer when you tried and could not finish: say what you tried and what
  stopped you.
- input-required, if you need something from the client.
- waiting, if you are stopping until something else happens. Say what.

This is reminder 2 of 2. After the second, an a2atask you leave unreported
is marked failed.
`}})
}
