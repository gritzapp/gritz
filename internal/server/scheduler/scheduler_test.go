package scheduler

import (
	"cmp"
	"context"
	"errors"
	"log/slog"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp/cmpopts"
	"github.com/gritzapp/gritz/internal/model"
	"github.com/gritzapp/gritz/internal/server/eventrouter"
	"github.com/gritzapp/gritz/internal/server/gritzevents"
	"github.com/gritzapp/gritz/internal/server/jobqueue"
	"github.com/gritzapp/gritz/internal/server/pubsub"
	"github.com/gritzapp/gritz/internal/server/taskservice"
	"github.com/gritzapp/gritz/internal/store"
	"github.com/gritzapp/gritz/internal/store/teststore"
	"github.com/jackc/pgx/v5"
	"go.uber.org/fx/fxtest"
	"gotest.tools/v3/assert"
	is "gotest.tools/v3/assert/cmp"
)

// claimAgent is the test store with the scheduler's claim narrowed to one
// agent's schedules, locked as ClaimDueSchedules locks the rows it claims: the
// test database is shared, so a real claim would take other tests' schedules.
// A non-nil advanceErr fails AdvanceSchedule.
type claimAgent struct {
	*store.Store
	orgID, agentID int64
	advanceErr     error
}

func (c claimAgent) ClaimDueSchedules(ctx context.Context, tx pgx.Tx, limit int) ([]*model.Schedule, error) {
	scheds, err := c.LockAgentSchedules(ctx, tx, c.orgID, c.agentID)
	if err != nil {
		return nil, err
	}
	var due []*model.Schedule
	for _, sched := range scheds {
		due = append(due, sched)
	}
	slices.SortFunc(due, func(a, b *model.Schedule) int { return cmp.Compare(a.ID, b.ID) })
	return due, nil
}

func (c claimAgent) AdvanceSchedule(ctx context.Context, tx pgx.Tx, id, orgID int64, adv store.ScheduleAdvance) error {
	if c.advanceErr != nil {
		return c.advanceErr
	}
	return c.Store.AdvanceSchedule(ctx, tx, id, orgID, adv)
}

// queue is the scheduler's Events, holding what each tick enqueues until the
// test drains it.
type queue struct {
	mu      sync.Mutex
	pending []jobqueue.RouteArgs
	routing *jobqueue.Routing
}

func (q *queue) EnqueueTx(_ context.Context, _ pgx.Tx, orgID int64, events []model.InputEvent) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	for _, input := range events {
		q.pending = append(q.pending, jobqueue.RouteArgs{OrgID: orgID, Event: input})
	}
	return nil
}

// drain routes the enqueued events, each in a transaction of its own, as the
// route jobs do.
func (q *queue) drain(t *testing.T) {
	t.Helper()
	q.mu.Lock()
	pending := q.pending
	q.pending = nil
	q.mu.Unlock()
	for _, args := range pending {
		_, err := q.routing.Route(t.Context(), args.OrgID, args.Event)
		assert.NilError(t, err)
	}
}

// newScheduler returns a Scheduler on st, claiming agent's schedules, the
// queue it enqueues to, and the publisher its task service publishes to.
func newScheduler(t *testing.T, st *store.Store, agent *model.Agent, advanceErr error) (*Scheduler, *queue, *pubsub.PublisherMock) {
	pub := &pubsub.PublisherMock{
		PublishFunc: func(context.Context, model.Notification) error { return nil },
	}
	tasks := taskservice.New(taskservice.Params{Store: st, Publisher: pub, LinkTypes: eventrouter.DefaultSchemaRegistry})
	routing := jobqueue.NewRouting(&eventrouter.Router{Log: slog.Default(), Store: st, Registry: eventrouter.DefaultSchemaRegistry}, tasks)
	routing.AddHook(gritzevents.Source, gritzevents.OutcomeHook(st))
	q := &queue{routing: routing}
	sc := New(Params{
		// The tests tick by hand; the loop never runs.
		Lifecycle: fxtest.NewLifecycle(t),
		Store:     claimAgent{Store: st, orgID: agent.OrgID, agentID: agent.ID, advanceErr: advanceErr},
		Tasks:     tasks,
		Events:    q,
	})
	return sc, q, pub
}

// TestScheduler_Tick_FiresDueSchedule is the happy path: a due schedule claimed
// in the tick enqueues its schedule.fired event and advances next_run_at to the
// first occurrence after now (skip-only); routing the event, its agent's
// trigger creates one task (the event, a created event attributed to
// RouterActor, then the agent's prompt and the trigger's as separate
// instructions, each only when set) and records it as the schedule's last
// task; the change notifications are published after each transaction.
func TestScheduler_Tick_FiresDueSchedule(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name          string
		agentPrompt   string
		triggerPrompt string
		want          []string
	}{
		{name: "neither"},
		{name: "agent only", agentPrompt: "Bump outdated dependencies.", want: []string{"Bump outdated dependencies."}},
		{name: "trigger only", triggerPrompt: "Start with Go modules.", want: []string{"Start with Go modules."}},
		{
			name:          "both",
			agentPrompt:   "Bump outdated dependencies.",
			triggerPrompt: "Start with Go modules.",
			want:          []string{"Bump outdated dependencies.", "Start with Go modules."},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			ctx := t.Context()
			st := teststore.New(t)
			org := teststore.CreateOrg(t, st, nil)

			before := time.Now()
			// A stale next_run_at three days back: the fire must realign to the future
			// rather than to the occurrence after the stored time.
			stale := before.Add(-72 * time.Hour)
			agent := teststore.CreateAgent(t, st, org, &model.Agent{
				Name:        "deps",
				Workspace:   "w",
				Runner:      "r",
				Prompt:      tt.agentPrompt,
				AutoArchive: time.Hour,
				Variables:   map[string]string{"JIRA_ISSUE": "APP-142"},
				Features:    []string{"jira", "codex"},
				Triggers: []model.AgentTrigger{{
					Source:     gritzevents.Source,
					Type:       gritzevents.EventTypeScheduleFired,
					Conditions: []model.Condition{{Attr: "name", Op: "equals", Value: "nightly"}},
					Prompt:     tt.triggerPrompt,
				}},
				Schedules: []*model.Schedule{{
					Name:      "nightly",
					CronExpr:  "0 9 * * *",
					Timezone:  "UTC",
					Enabled:   true,
					NextRunAt: &stale,
				}},
			})
			sched := agent.Schedules[0]

			sc, q, pub := newScheduler(t, st, agent, nil)
			assert.NilError(t, sc.Tick(ctx))

			// The tick advanced the schedule (not disabled): next_run_at
			// realigns to the future, and there is no task until the event is
			// routed.
			got, err := st.GetAgent(ctx, nil, org.OrgID, agent.ID)
			assert.NilError(t, err)
			assert.Assert(t, is.Len(got.Schedules, 1))
			adv := got.Schedules[0]
			assert.Equal(t, adv.ID, sched.ID)
			assert.Assert(t, adv.Enabled)
			assert.Assert(t, adv.NextRunAt != nil)
			assert.Assert(t, adv.NextRunAt.After(before), "next_run_at must realign to the future (skip-only)")
			assert.Assert(t, adv.LastRunAt != nil)
			assert.Assert(t, adv.LastTaskID == nil)
			tasks, err := st.ListTasks(ctx, nil, org.OrgID)
			assert.NilError(t, err)
			assert.Assert(t, is.Len(tasks, 0))

			q.drain(t)

			// Exactly one pending/start task of the agent, with its template, named
			// like any other triggered task.
			tasks, err = st.ListTasks(ctx, nil, org.OrgID)
			assert.NilError(t, err)
			assert.Assert(t, is.Len(tasks, 1))
			task := tasks[0]
			assert.DeepEqual(t, task, &model.Task{
				ID:          task.ID,
				Runner:      "r",
				Workspace:   "w",
				Status:      model.TaskStatusPending,
				Command:     model.TaskCommandStart,
				Version:     1,
				OrgID:       org.OrgID,
				AgentID:     agent.ID,
				AutoArchive: time.Hour,
				Variables:   map[string]string{"JIRA_ISSUE": "APP-142"},
				Features:    []string{"jira", "codex"},
			}, cmpopts.IgnoreFields(model.Task{}, "CreatedAt", "UpdatedAt"))

			// The schedule.fired event, the created event (RouterActor) and the
			// start command, then one waking router message per prompt.
			want := []*model.Event{
				{
					TaskID: task.ID,
					OrgID:  org.OrgID,
					Payload: &model.ExternalPayload{
						Description: `Schedule "nightly" fired`,
						URL:         gritzevents.ScheduleURL(sched.ID),
						Source:      gritzevents.Source,
						EventType:   gritzevents.EventTypeScheduleFired,
					},
				},
				{
					TaskID: task.ID,
					OrgID:  org.OrgID,
					Payload: &model.LifecyclePayload{
						Kind:     model.LifecycleKindCreated,
						Actor:    model.RouterActor,
						ToStatus: model.TaskStatusPending.Label(),
					},
				},
				{
					TaskID: task.ID,
					OrgID:  org.OrgID,
					Payload: &model.CommandPayload{
						Command:   model.TaskCommandStart,
						Version:   1,
						Runner:    "r",
						Workspace: "w",
					},
				},
			}
			for _, text := range tt.want {
				want = append(want, &model.Event{
					TaskID:  task.ID,
					OrgID:   org.OrgID,
					Wake:    true,
					Payload: &model.MessagePayload{Text: text, Actor: model.RouterActor},
				})
			}
			events, err := st.ListEventsByTask(ctx, nil, task.ID, org.OrgID, nil)
			assert.NilError(t, err)
			assert.DeepEqual(t, events, want, cmpopts.IgnoreFields(model.Event{}, "ID", "CreatedAt", "XID"))

			// The routing recorded the task as the schedule's last.
			got, err = st.GetAgent(ctx, nil, org.OrgID, agent.ID)
			assert.NilError(t, err)
			assert.Assert(t, is.Len(got.Schedules, 1))
			assert.DeepEqual(t, got.Schedules[0], &model.Schedule{
				ID:         adv.ID,
				OrgID:      adv.OrgID,
				Name:       adv.Name,
				AgentID:    adv.AgentID,
				CronExpr:   adv.CronExpr,
				Timezone:   adv.Timezone,
				Enabled:    adv.Enabled,
				NextRunAt:  adv.NextRunAt,
				LastRunAt:  adv.LastRunAt,
				LastTaskID: &task.ID,
			})

			// The change notifications are published after each transaction:
			// the tick's agent, whose schedule's run state moved, then the
			// routing's task, and its agent again, whose schedule's last task
			// moved.
			pubCalls := pub.PublishCalls()
			assert.Assert(t, is.Len(pubCalls, 3))
			for _, c := range pubCalls {
				assert.Equal(t, c.N.OrgID, org.OrgID)
			}
			assert.DeepEqual(t, pubCalls[0].N.Resources, []model.NotificationResource{
				{Action: "updated", Type: "agent", ID: agent.ID},
			})
			assert.DeepEqual(t, pubCalls[1].N.Resources, []model.NotificationResource{
				{Action: "created", Type: "task", ID: task.ID},
				{Action: "appended", Type: "task_events", ID: task.ID},
			})
			assert.DeepEqual(t, pubCalls[2].N.Resources, []model.NotificationResource{
				{Action: "updated", Type: "agent", ID: agent.ID},
			})
		})
	}
}

// TestScheduler_Tick_DisablesInvalidSchedule covers the invalid-at-fire-time edge
// case: when Next fails (a timezone that can no longer be resolved) the due
// occurrence still fires, then the schedule is advanced with a nil next_run_at,
// which disables it — and no report event is emitted.
func TestScheduler_Tick_DisablesInvalidSchedule(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	st := teststore.New(t)
	org := teststore.CreateOrg(t, st, nil)

	past := time.Now().Add(-time.Hour)
	agent := teststore.CreateAgent(t, st, org, &model.Agent{
		Triggers: []model.AgentTrigger{{Source: gritzevents.Source, Type: gritzevents.EventTypeScheduleFired}},
		Schedules: []*model.Schedule{{
			Name:      "nightly",
			CronExpr:  "0 9 * * *",
			Timezone:  "Nowhere/Bad",
			Enabled:   true,
			NextRunAt: &past,
		}},
	})

	sc, q, _ := newScheduler(t, st, agent, nil)
	assert.NilError(t, sc.Tick(ctx))
	q.drain(t)

	// The due occurrence still fired, and no report event was emitted.
	tasks, err := st.ListTasks(ctx, nil, org.OrgID)
	assert.NilError(t, err)
	assert.Assert(t, is.Len(tasks, 1))
	events, err := st.ListEventsByTask(ctx, nil, tasks[0].ID, org.OrgID, nil)
	assert.NilError(t, err)
	for _, ev := range events {
		_, isReport := ev.Payload.(*model.ReportPayload)
		assert.Assert(t, !isReport, "the invalid-fire path must not emit a report event")
	}

	// Disabled: advanced with no next occurrence.
	got, err := st.GetAgent(ctx, nil, org.OrgID, agent.ID)
	assert.NilError(t, err)
	assert.Assert(t, is.Len(got.Schedules, 1))
	adv := got.Schedules[0]
	assert.Assert(t, !adv.Enabled, "an unresolvable schedule must be disabled")
	assert.Assert(t, adv.NextRunAt == nil, "an unresolvable schedule must be disabled")
	assert.Assert(t, adv.LastTaskID != nil, "the fire that triggered the disable is still recorded")
	assert.Equal(t, *adv.LastTaskID, tasks[0].ID)
}

// TestScheduler_Tick_ErrorPropagatesWithoutPublishing proves publish-after-commit:
// a store error inside the transaction propagates out of Tick, and nothing is
// published or created.
func TestScheduler_Tick_ErrorPropagatesWithoutPublishing(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	st := teststore.New(t)
	org := teststore.CreateOrg(t, st, nil)

	past := time.Now().Add(-time.Hour)
	agent := teststore.CreateAgent(t, st, org, &model.Agent{
		Triggers: []model.AgentTrigger{{Source: gritzevents.Source, Type: gritzevents.EventTypeScheduleFired}},
		Schedules: []*model.Schedule{{
			CronExpr:  "* * * * *",
			Timezone:  "UTC",
			Enabled:   true,
			NextRunAt: &past,
		}},
	})
	boom := errors.New("boom")

	sc, _, pub := newScheduler(t, st, agent, boom)
	err := sc.Tick(ctx)
	assert.ErrorIs(t, err, boom)
	assert.Assert(t, is.Len(pub.PublishCalls(), 0), "a failed tick must not publish")
	tasks, err := st.ListTasks(ctx, nil, org.OrgID)
	assert.NilError(t, err)
	assert.Assert(t, is.Len(tasks, 0), "a failed tick must not create a task")
}
