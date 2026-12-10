// Package scheduler fires recurring schedules from a River periodic job: each
// tick job it claims the schedules whose next_run_at has passed and,
// for each, enqueues a schedule.fired event, which a route job delivers and
// whose triggers create the tasks, then advances next_run_at to the following
// occurrence.
//
// River's elected leader inserts one tick job per interval, and any replica
// works it, each tick processing a bounded batch. Schedules are claimed with
// FOR UPDATE SKIP LOCKED and both the enqueued event and the advance commit in
// the same transaction, so a schedule fires exactly once even with several
// ticks worked at the same instant (a duplicated fire would be a duplicated real
// task run, not an idempotent no-op). See
// docs/src/content/docs/proposals/implemented/scheduled-tasks.md.
package scheduler

import (
	"cmp"
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/gritzapp/gritz/internal/model"
	"github.com/gritzapp/gritz/internal/server/gritzevents"
	"github.com/gritzapp/gritz/internal/server/jobqueue"
	"github.com/gritzapp/gritz/internal/server/taskservice"
	"github.com/gritzapp/gritz/internal/store"
	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"
	"go.uber.org/fx"
)

// Store is the subset of *store.Store the scheduler uses. *store.Store
// satisfies it; tests narrow the claim to their own schedules.
type Store interface {
	ClaimDueSchedules(ctx context.Context, tx pgx.Tx, limit int) ([]*model.Schedule, error)
	AdvanceSchedule(ctx context.Context, tx pgx.Tx, id int64, orgID int64, adv store.ScheduleAdvance) error
}

// Events enqueues events for routing. *jobqueue.Client satisfies it.
type Events interface {
	EnqueueTx(ctx context.Context, tx pgx.Tx, orgID int64, events []model.InputEvent) error
}

// DefaultInterval is how often a tick job is inserted when no override is set.
// A 10s tick bounds firing latency to well under the minute-resolution cron grid
// while keeping DB load negligible (the partial index makes each scan
// index-only).
const DefaultInterval = 10 * time.Second

// DefaultBatchSize is the maximum number of distinct schedules fired per tick.
const DefaultBatchSize = 100

// TickArgs is the periodic tick job's args: a job fires one batch of due
// schedules.
type TickArgs struct{}

// Kind names the job kind.
func (TickArgs) Kind() string { return "fire_schedules" }

// InsertOpts puts tick jobs on the schedules queue with a single attempt: the
// next tick is the retry, and a failed tick rolls back, leaving its schedules
// due.
func (TickArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: jobqueue.QueueSchedules, MaxAttempts: 1}
}

// Scheduler is the tick job's worker: it fires due schedules into real task
// runs.
type Scheduler struct {
	river.WorkerDefaults[TickArgs]

	store     Store
	tasks     *taskservice.Service
	events    Events
	interval  time.Duration
	batchSize int
	log       *slog.Logger
}

// Params are the Scheduler's dependencies.
type Params struct {
	fx.In

	Config Config
	Store  Store
	Tasks  *taskservice.Service
	// Events enqueues each occurrence's schedule.fired event.
	Events Events
	Log    *slog.Logger `optional:"true"`
}

// Config is the Scheduler's settings. Interval (how often a tick job is
// inserted) and BatchSize fall back to DefaultInterval / DefaultBatchSize when
// unset.
type Config struct {
	Interval  time.Duration
	BatchSize int
}

// New returns a new Scheduler. Store, Tasks and Events are required.
func New(params Params) *Scheduler {
	if params.Store == nil || params.Tasks == nil || params.Events == nil {
		panic("scheduler: New requires a Store, Tasks and Events")
	}
	s := &Scheduler{
		store:     params.Store,
		tasks:     params.Tasks,
		events:    params.Events,
		interval:  cmp.Or(params.Config.Interval, DefaultInterval),
		batchSize: cmp.Or(params.Config.BatchSize, DefaultBatchSize),
		log:       cmp.Or(params.Log, slog.With("component", "scheduler")),
	}
	return s
}

// PeriodicJob returns the tick job, which inserts TickArgs, on their
// InsertOpts, every interval. The Scheduler works it.
func (s *Scheduler) PeriodicJob() *river.PeriodicJob {
	return river.NewPeriodicJob(
		river.PeriodicInterval(s.interval),
		func() (river.JobArgs, *river.InsertOpts) { return TickArgs{}, nil },
		nil,
	)
}

// Work runs one Tick.
func (s *Scheduler) Work(ctx context.Context, _ *river.Job[TickArgs]) error {
	return s.Tick(ctx)
}

// Timeout caps each tick job. A tick is one transaction over a bounded batch.
func (s *Scheduler) Timeout(*river.Job[TickArgs]) time.Duration { return time.Minute }

// Tick fires one bounded batch of due schedules. Claiming and firing happen in a
// single transaction: ClaimDueSchedules holds a FOR UPDATE SKIP LOCKED lock on
// each claimed row for the transaction's lifetime, and each fire advances the
// row's next_run_at past now before commit, so on commit the locks release and
// the rows are no longer due. A crash (or error) before commit rolls the whole
// tick back and the rows stay due for the next tick job — at-least-once claim, made
// exactly-once by pairing the advance with the enqueued event. Routing is the
// route job's, so a failure to route is retried by the queue and never rolls
// the tick back. The fires' notifications are published only after commit.
// Exported so tests (and ad-hoc callers) can fire schedules deterministically.
func (s *Scheduler) Tick(ctx context.Context) error {
	var fired int
	err := s.tasks.InTx(ctx, func(tx *taskservice.Tx) error {
		due, err := s.store.ClaimDueSchedules(ctx, tx.SQL(), s.batchSize)
		if err != nil {
			return fmt.Errorf("claim due schedules: %w", err)
		}
		for _, sched := range due {
			if err := s.fire(ctx, tx, sched); err != nil {
				return fmt.Errorf("fire schedule %d: %w", sched.ID, err)
			}
		}
		fired = len(due)
		return nil
	})
	if err != nil {
		return err
	}
	if fired > 0 {
		s.log.Info("scheduler fired schedules", "count", fired)
	}
	return nil
}

// fire enqueues one occurrence of sched inside tx: its schedule.fired event,
// which a route job delivers to the tasks linked to the schedule and whose
// agent's matching trigger creates a task, then the schedule advances to its
// next occurrence, with no last task until the job records it (see
// gritzevents.OutcomeHook). The next fire is computed as the first occurrence
// strictly after now, never after the stored next_run_at, so any occurrences
// missed while the scheduler was down collapse into this single fire
// (skip-only, never backfill).
func (s *Scheduler) fire(ctx context.Context, tx *taskservice.Tx, sched *model.Schedule) error {
	now := time.Now().UTC()
	input := gritzevents.ScheduleEvent(sched, now)
	if err := s.events.EnqueueTx(ctx, tx.SQL(), sched.OrgID, []model.InputEvent{input}); err != nil {
		return fmt.Errorf("enqueue: %w", err)
	}

	adv := store.ScheduleAdvance{LastRunAt: &now}
	if next, err := sched.Next(now); err != nil {
		// The spec was valid when written, so this only happens if the tz database
		// dropped the schedule's timezone under us, or the expression's dates ran
		// out. Rather than let the row wedge as
		// permanently due, leave NextRunAt nil, which disables it, so the claim
		// query skips it. The due occurrence still fired above — enqueueing its
		// event never needed Next(); only advancing did.
		s.log.Error("scheduler disabling schedule with unresolvable next occurrence", "id", sched.ID, "err", err)
	} else {
		adv.NextRunAt = &next
	}
	if err := s.store.AdvanceSchedule(ctx, tx.SQL(), sched.ID, sched.OrgID, adv); err != nil {
		return err
	}

	// The fire moves the schedule's last and next run, which its agent shows.
	tx.Notify(model.Notification{
		Type:      "change",
		Resources: []model.NotificationResource{{Action: "updated", Type: "agent", ID: sched.AgentID}},
		OrgID:     sched.OrgID,
		Time:      time.Now(),
	})
	return nil
}
