package eventrouter_test

import (
	"context"
	"errors"
	"log/slog"
	"testing"

	"github.com/gritzapp/gritz/internal/model"
	"github.com/gritzapp/gritz/internal/server/eventrouter"
	"github.com/gritzapp/gritz/internal/server/pubsub"
	"github.com/gritzapp/gritz/internal/server/taskservice"
	"github.com/gritzapp/gritz/internal/store"
	"github.com/gritzapp/gritz/internal/store/teststore"
	"github.com/jackc/pgx/v5"
	"gotest.tools/v3/assert"
	"gotest.tools/v3/assert/cmp"
)

// applyFixture is an org where a pull_request_comment on url is delivered,
// waking them, to two finished tasks of a watcher, and creates a task of each
// of two responders.
type applyFixture struct {
	store      *store.Store
	org        *teststore.Org
	pub        *pubsub.PublisherMock
	router     *eventrouter.Router
	input      model.InputEvent
	watching   [2]*model.Task
	responders [2]*model.Agent
}

func newApplyFixture(t *testing.T) *applyFixture {
	t.Helper()
	const url = "https://github.com/o/r/pull/1"
	s := teststore.New(t)
	org := teststore.CreateOrg(t, s, nil)
	watcher := teststore.CreateAgent(t, s, org, &model.Agent{
		Name:  "watcher",
		Links: []model.AgentLink{{Type: "github.pr", Events: []model.AgentLinkEvent{{Type: "pull_request_comment", Wake: true}}}},
	})
	f := &applyFixture{store: s, org: org}
	for i := range f.watching {
		f.watching[i] = teststore.CreateTask(t, s, org, &teststore.TaskOptions{
			AgentID: watcher.ID,
			Status:  model.TaskStatusCompleted,
			Links:   []teststore.LinkOptions{{URL: url, Kind: "github.pr"}},
		})
	}
	for i, name := range []string{"responder-a", "responder-b"} {
		f.responders[i] = teststore.CreateAgent(t, s, org, &model.Agent{
			Name:     name,
			Triggers: []model.AgentTrigger{{Source: "github", Type: "pull_request_comment"}},
		})
	}
	f.pub = &pubsub.PublisherMock{
		PublishFunc: func(_ context.Context, _ model.Notification) error { return nil },
	}
	f.router = &eventrouter.Router{Log: slog.Default(), Store: s, Tasks: taskservice.New(taskservice.Options{Store: s, Publisher: f.pub}), Registry: registry}
	f.input = model.InputEvent{
		Source: "github",
		Type:   "pull_request_comment",
		URL:    url,
		UserID: org.UserID,
	}
	return f
}

// published returns the task each published notification is about.
func (f *applyFixture) published() []int64 {
	var ids []int64
	for _, n := range f.pub.PublishedNotifications() {
		ids = append(ids, n.Resources[0].ID)
	}
	return ids
}

func TestApplySkipsTaskAndAgentDeletedSincePlan(t *testing.T) {
	t.Parallel()
	// Arrange - plan, then delete one delivered task and one matched agent.
	f := newApplyFixture(t)
	ctx := t.Context()
	plan, err := f.router.Plan(ctx, f.input)
	assert.NilError(t, err)
	assert.Assert(t, cmp.Len(plan.Deliveries, 2))
	assert.Assert(t, cmp.Len(plan.Triggers, 2))
	kept, deleted := f.watching[0], f.watching[1]
	assert.NilError(t, f.store.DeleteTask(ctx, nil, deleted.ID, f.org.OrgID))
	live, gone := f.responders[0], f.responders[1]
	assert.NilError(t, f.store.WithTx(ctx, nil, func(tx pgx.Tx) error {
		if err := f.store.DeleteAgent(ctx, tx, f.org.OrgID, gone.ID); err != nil {
			return err
		}
		return tx.Commit(ctx)
	}))

	// Act
	outcomes, err := f.router.Tasks.InTxValue(ctx, func(tx *taskservice.Tx) ([]eventrouter.RouteOutcome, error) {
		return f.router.Apply(ctx, tx, f.input, plan)
	})

	// Assert - the rest of the plan commits, and only its notifications
	// publish.
	assert.NilError(t, err)
	assert.Assert(t, cmp.Len(outcomes, 1))
	o := outcomes[0]
	assert.Assert(t, cmp.Len(o.Deliveries, 2))
	assert.Equal(t, o.Deliveries[0].TaskID, kept.ID)
	assert.Assert(t, o.Deliveries[0].EventID != 0)
	assert.Equal(t, o.Deliveries[1].TaskID, deleted.ID)
	assert.Equal(t, o.Deliveries[1].EventID, int64(0))
	assert.Assert(t, cmp.Len(o.Triggers, 2))
	assert.Equal(t, o.Triggers[0].Agent.ID, live.ID)
	assert.Assert(t, o.Triggers[0].TaskID != 0)
	assert.Equal(t, o.Triggers[1].Agent.ID, gone.ID)
	assert.Equal(t, o.Triggers[1].TaskID, int64(0))

	woken, err := f.store.GetTask(ctx, nil, kept.ID, f.org.OrgID)
	assert.NilError(t, err)
	assert.Equal(t, woken.Status, model.TaskStatusPending)
	created, err := f.store.GetTask(ctx, nil, o.Triggers[0].TaskID, f.org.OrgID)
	assert.NilError(t, err)
	assert.Equal(t, created.AgentID, live.ID)
	assert.DeepEqual(t, f.published(), []int64{kept.ID, created.ID})
}

func TestApplyRolledBackWritesAndPublishesNothing(t *testing.T) {
	t.Parallel()
	// Arrange
	f := newApplyFixture(t)
	ctx := t.Context()
	plan, err := f.router.Plan(ctx, f.input)
	assert.NilError(t, err)
	errAbort := errors.New("abort")

	// Act - the caller's transaction fails after Apply.
	var outcomes []eventrouter.RouteOutcome
	err = f.router.Tasks.InTx(ctx, func(tx *taskservice.Tx) error {
		var err error
		outcomes, err = f.router.Apply(ctx, tx, f.input, plan)
		assert.NilError(t, err)
		return errAbort
	})

	// Assert - Apply wrote the plan in the caller's transaction, and none of
	// it survives the rollback.
	assert.ErrorIs(t, err, errAbort)
	assert.Assert(t, cmp.Len(outcomes, 1))
	assert.Assert(t, outcomes[0].Created())
	assert.Assert(t, outcomes[0].Woke())
	tasks, err := f.store.ListTasks(ctx, nil, f.org.OrgID)
	assert.NilError(t, err)
	assert.Assert(t, cmp.Len(tasks, len(f.watching)))
	for _, task := range tasks {
		assert.Equal(t, task.Status, model.TaskStatusCompleted)
	}
	for _, task := range f.watching {
		events, err := f.store.ListEventsByTask(ctx, nil, task.ID, f.org.OrgID, nil)
		assert.NilError(t, err)
		for _, ev := range events {
			_, external := ev.Payload.(*model.ExternalPayload)
			assert.Assert(t, !external, "task %d has an external event", task.ID)
		}
	}
	assert.Assert(t, cmp.Len(f.pub.PublishedNotifications(), 0))
}
