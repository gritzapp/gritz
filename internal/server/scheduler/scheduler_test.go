package scheduler

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp/cmpopts"
	"github.com/gritzapp/gritz/internal/domain"
	"github.com/gritzapp/gritz/internal/server/pubsub"
	"github.com/gritzapp/gritz/internal/server/taskservice"
	"github.com/gritzapp/gritz/internal/store"
	"github.com/gritzapp/gritz/internal/store/teststore"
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

func (c claimAgent) ClaimDueSchedules(ctx context.Context, tx *sql.Tx, limit int) ([]*domain.Schedule, error) {
	scheds, err := c.LockAgentSchedules(ctx, tx, c.orgID, c.agentID)
	if err != nil {
		return nil, err
	}
	var due []*domain.Schedule
	for _, sched := range scheds {
		due = append(due, sched)
	}
	slices.SortFunc(due, func(a, b *domain.Schedule) int { return cmp.Compare(a.ID, b.ID) })
	return due, nil
}

func (c claimAgent) AdvanceSchedule(ctx context.Context, tx *sql.Tx, id, orgID int64, adv store.ScheduleAdvance) error {
	if c.advanceErr != nil {
		return c.advanceErr
	}
	return c.Store.AdvanceSchedule(ctx, tx, id, orgID, adv)
}

// newScheduler returns a Scheduler on st, claiming agent's schedules, and the
// publisher its task service publishes to.
func newScheduler(st *store.Store, agent *domain.Agent, advanceErr error) (*Scheduler, *pubsub.PublisherMock) {
	pub := &pubsub.PublisherMock{
		PublishFunc: func(context.Context, domain.Notification) error { return nil },
	}
	sc := New(Options{
		Store: claimAgent{Store: st, orgID: agent.OrgID, agentID: agent.ID, advanceErr: advanceErr},
		Tasks: taskservice.New(taskservice.Options{Store: st, Publisher: pub}),
	})
	return sc, pub
}

// TestScheduler_Tick_FiresDueSchedule is the happy path: a due schedule claimed
// in the tick creates one task of its agent (a created event attributed to
// ScheduleActor, then the agent's prompt and the schedule's as separate
// instructions, each only when set), advances next_run_at to the first occurrence after
// now (skip-only), and the change notifications are published after the
// transaction.
func TestScheduler_Tick_FiresDueSchedule(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name           string
		agentPrompt    string
		schedulePrompt string
		want           []string
	}{
		{name: "neither"},
		{name: "agent only", agentPrompt: "Bump outdated dependencies.", want: []string{"Bump outdated dependencies."}},
		{name: "schedule only", schedulePrompt: "Start with Go modules.", want: []string{"Start with Go modules."}},
		{
			name:           "both",
			agentPrompt:    "Bump outdated dependencies.",
			schedulePrompt: "Start with Go modules.",
			want:           []string{"Bump outdated dependencies.", "Start with Go modules."},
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
			agent := teststore.CreateAgent(t, st, org, &domain.Agent{
				Name:        "deps",
				Workspace:   "w",
				Runner:      "r",
				Prompt:      tt.agentPrompt,
				AutoArchive: time.Hour,
				Variables:   map[string]string{"JIRA_ISSUE": "APP-142"},
				Features:    []string{"jira", "codex"},
				Schedules: []*domain.Schedule{{
					Name:      "nightly",
					CronExpr:  "0 9 * * *",
					Timezone:  "UTC",
					Enabled:   true,
					NextRunAt: &stale,
					Prompt:    tt.schedulePrompt,
				}},
			})
			sched := agent.Schedules[0]

			sc, pub := newScheduler(st, agent, nil)
			assert.NilError(t, sc.Tick(ctx))

			// Exactly one pending/start task of the agent, with its template and the
			// schedule's name.
			tasks, err := st.ListTasks(ctx, nil, org.OrgID)
			assert.NilError(t, err)
			assert.Assert(t, is.Len(tasks, 1))
			task := tasks[0]
			assert.DeepEqual(t, task, &domain.Task{
				ID:          task.ID,
				Name:        "nightly",
				Runner:      "r",
				Workspace:   "w",
				Status:      domain.TaskStatusPending,
				Command:     domain.TaskCommandStart,
				Version:     1,
				OrgID:       org.OrgID,
				AgentID:     agent.ID,
				AutoArchive: time.Hour,
				Variables:   map[string]string{"JIRA_ISSUE": "APP-142"},
				Features:    []string{"jira", "codex"},
			}, cmpopts.IgnoreFields(domain.Task{}, "CreatedAt", "UpdatedAt"))

			// The created event first (ScheduleActor) and the start command, then one
			// wake instruction event per prompt.
			want := []*domain.Event{
				{
					TaskID: task.ID,
					OrgID:  org.OrgID,
					Payload: &domain.LifecyclePayload{
						Kind:     domain.LifecycleKindCreated,
						Actor:    domain.ScheduleActor,
						ToStatus: domain.TaskStatusPending.Label(),
					},
				},
				{
					TaskID: task.ID,
					OrgID:  org.OrgID,
					Payload: &domain.CommandPayload{
						Command:   domain.TaskCommandStart,
						Version:   1,
						Runner:    "r",
						Workspace: "w",
					},
				},
			}
			for _, text := range tt.want {
				want = append(want, &domain.Event{
					TaskID:  task.ID,
					OrgID:   org.OrgID,
					Wake:    true,
					Payload: &domain.InstructionPayload{Text: text},
				})
			}
			events, err := st.ListEventsByTask(ctx, nil, task.ID, org.OrgID, nil)
			assert.NilError(t, err)
			assert.DeepEqual(t, events, want, cmpopts.IgnoreFields(domain.Event{}, "ID", "CreatedAt", "XID"))

			// The schedule is advanced (not disabled): next_run_at realigns to the future
			// and last_task_id points at the new task.
			got, err := st.GetAgent(ctx, nil, org.OrgID, agent.ID)
			assert.NilError(t, err)
			assert.Assert(t, is.Len(got.Schedules, 1))
			adv := got.Schedules[0]
			assert.Equal(t, adv.ID, sched.ID)
			assert.Assert(t, adv.Enabled)
			assert.Assert(t, adv.NextRunAt != nil)
			assert.Assert(t, adv.NextRunAt.After(before), "next_run_at must realign to the future (skip-only)")
			assert.Assert(t, adv.LastTaskID != nil)
			assert.Equal(t, *adv.LastTaskID, task.ID)

			// The change notifications are published after the transaction: the
			// task's, then the agent's, whose schedule's run state moved.
			pubCalls := pub.PublishCalls()
			assert.Assert(t, is.Len(pubCalls, 2))
			assert.Equal(t, pubCalls[0].N.OrgID, org.OrgID)
			assert.DeepEqual(t, pubCalls[0].N.Resources, []domain.NotificationResource{
				{Action: "created", Type: "task", ID: task.ID},
				{Action: "appended", Type: "task_events", ID: task.ID},
			})
			assert.Equal(t, pubCalls[1].N.OrgID, org.OrgID)
			assert.DeepEqual(t, pubCalls[1].N.Resources, []domain.NotificationResource{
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
	agent := teststore.CreateAgent(t, st, org, &domain.Agent{
		Schedules: []*domain.Schedule{{
			Name:      "nightly",
			CronExpr:  "0 9 * * *",
			Timezone:  "Nowhere/Bad",
			Enabled:   true,
			NextRunAt: &past,
		}},
	})

	sc, _ := newScheduler(st, agent, nil)
	assert.NilError(t, sc.Tick(ctx))

	// The due occurrence still fired, and no report event was emitted.
	tasks, err := st.ListTasks(ctx, nil, org.OrgID)
	assert.NilError(t, err)
	assert.Assert(t, is.Len(tasks, 1))
	events, err := st.ListEventsByTask(ctx, nil, tasks[0].ID, org.OrgID, nil)
	assert.NilError(t, err)
	for _, ev := range events {
		_, isReport := ev.Payload.(*domain.ReportPayload)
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
// a store error inside the transaction propagates out of Tick, the task the
// fire created rolls back with it, and nothing is published.
func TestScheduler_Tick_ErrorPropagatesWithoutPublishing(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	st := teststore.New(t)
	org := teststore.CreateOrg(t, st, nil)

	past := time.Now().Add(-time.Hour)
	agent := teststore.CreateAgent(t, st, org, &domain.Agent{
		Schedules: []*domain.Schedule{{
			CronExpr:  "* * * * *",
			Timezone:  "UTC",
			Enabled:   true,
			NextRunAt: &past,
		}},
	})
	boom := errors.New("boom")

	sc, pub := newScheduler(st, agent, boom)
	err := sc.Tick(ctx)
	assert.ErrorIs(t, err, boom)
	assert.Assert(t, is.Len(pub.PublishCalls(), 0), "a failed tick must not publish")
	tasks, err := st.ListTasks(ctx, nil, org.OrgID)
	assert.NilError(t, err)
	assert.Assert(t, is.Len(tasks, 0), "a failed tick must not create a task")
}
