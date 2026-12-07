// Package scheduler runs a periodic background loop that fires recurring
// schedules: each tick it claims the schedules whose next_run_at has passed and,
// for each, routes a schedule.fired event through the event router, whose
// triggers create the tasks, then advances next_run_at to the following
// occurrence.
//
// The worker is structurally the archiver (internal/server/archiver): a single
// Run(ctx) goroutine ticking on a time.Ticker, each tick processing a bounded
// batch. The one difference that matters is the claim: schedules are claimed with
// FOR UPDATE SKIP LOCKED and both the fire and the advance commit in the same
// transaction, so a schedule fires exactly once even with several schedulers
// ticking at the same instant (a duplicated fire would be a duplicated real task
// run, not an idempotent no-op). See
// docs/src/content/docs/proposals/implemented/scheduled-tasks.md.
package scheduler

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/gritzapp/gritz/internal/model"
	"github.com/gritzapp/gritz/internal/server/eventrouter"
	"github.com/gritzapp/gritz/internal/server/gritzevents"
	"github.com/gritzapp/gritz/internal/server/taskservice"
	"github.com/gritzapp/gritz/internal/store"
	"github.com/jackc/pgx/v5"
)

// Store is the subset of *store.Store the scheduler uses. *store.Store
// satisfies it; tests narrow the claim to their own schedules.
type Store interface {
	ClaimDueSchedules(ctx context.Context, tx pgx.Tx, limit int) ([]*model.Schedule, error)
	AdvanceSchedule(ctx context.Context, tx pgx.Tx, id int64, orgID int64, adv store.ScheduleAdvance) error
	LockResource(ctx context.Context, tx pgx.Tx, orgID int64, url string) error
}

// DefaultInterval is how often the scheduler tick fires when no override is set.
// A 10s tick bounds firing latency to well under the minute-resolution cron grid
// while keeping DB load negligible (the partial index makes each scan
// index-only).
const DefaultInterval = 10 * time.Second

// DefaultBatchSize is the maximum number of distinct schedules fired per tick.
const DefaultBatchSize = 100

// Scheduler periodically fires due schedules into real task runs.
type Scheduler struct {
	store     Store
	tasks     *taskservice.Service
	router    *eventrouter.Router
	interval  time.Duration
	batchSize int
	log       *slog.Logger
}

// Options configures the Scheduler.
type Options struct {
	Store Store
	Tasks *taskservice.Service
	// Router routes each occurrence's schedule.fired event.
	Router    *eventrouter.Router
	Interval  time.Duration
	BatchSize int
	Log       *slog.Logger
}

// New returns a new Scheduler. Store, Tasks and Router are required. Interval and
// BatchSize fall back to DefaultInterval / DefaultBatchSize when unset.
func New(opts Options) *Scheduler {
	if opts.Store == nil || opts.Tasks == nil || opts.Router == nil {
		panic("scheduler: New requires a Store, Tasks and a Router")
	}
	return &Scheduler{
		store:     opts.Store,
		tasks:     opts.Tasks,
		router:    opts.Router,
		interval:  cmp.Or(opts.Interval, DefaultInterval),
		batchSize: cmp.Or(opts.BatchSize, DefaultBatchSize),
		log:       cmp.Or(opts.Log, slog.Default()),
	}
}

// Run blocks until ctx is cancelled, calling Tick at the configured interval.
func (s *Scheduler) Run(ctx context.Context) error {
	t := time.NewTicker(s.interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-t.C:
			if err := s.Tick(ctx); err != nil && !errors.Is(err, context.Canceled) {
				s.log.Error("scheduler tick failed", "err", err)
			}
		}
	}
}

// Tick fires one bounded batch of due schedules. Claiming and firing happen in a
// single transaction: ClaimDueSchedules holds a FOR UPDATE SKIP LOCKED lock on
// each claimed row for the transaction's lifetime, and each fire advances the
// row's next_run_at past now before commit, so on commit the locks release and
// the rows are no longer due. A crash (or error) before commit rolls the whole
// tick back and the rows stay due for the next tick — at-least-once claim, made
// exactly-once by pairing the advance with the fire. The fires' notifications
// are published only after commit, so a subscriber that reacts (the Web UI, the
// runner wake channel) never observes a task the tick later rolled back.
// Exported so tests (and ad-hoc callers) can drive the loop deterministically.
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

// fire routes one occurrence of sched inside tx, holding the lock of the
// schedule's resource in its org until tx ends: its schedule.fired event is
// delivered to the tasks linked to the schedule, and its agent's matching
// trigger creates a task, then the schedule advances to its next occurrence.
// The next fire is computed as the first occurrence strictly after now, never
// after the stored next_run_at, so any occurrences missed while the scheduler
// was down collapse into this single fire (skip-only, never backfill).
func (s *Scheduler) fire(ctx context.Context, tx *taskservice.Tx, sched *model.Schedule) error {
	now := time.Now()
	input := gritzevents.ScheduleEvent(sched)
	resource, err := s.router.Resource(ctx, tx.SQL(), sched.OrgID, input)
	if err != nil {
		return fmt.Errorf("resource: %w", err)
	}
	if err := s.store.LockResource(ctx, tx.SQL(), sched.OrgID, resource); err != nil {
		return fmt.Errorf("lock resource: %w", err)
	}
	outcomes, err := s.router.Route(ctx, tx, sched.OrgID, []model.InputEvent{input})
	if err != nil {
		return fmt.Errorf("route: %w", err)
	}

	// The event's triggers are its agent's alone, so a created task is the
	// schedule's.
	adv := store.ScheduleAdvance{LastRunAt: new(now.UTC())}
	for _, o := range outcomes {
		for _, m := range o.Triggers {
			if m.TaskID != 0 {
				adv.LastTaskID = &m.TaskID
			}
		}
	}
	if next, err := sched.Next(now); err != nil {
		// The spec was valid when written, so this only happens if the tz database
		// dropped the schedule's timezone under us, or the expression's dates ran
		// out. Rather than let the row wedge as
		// permanently due, leave NextRunAt nil, which disables it, so the claim
		// query skips it. The due occurrence still fired above — routing its event
		// never needed Next(); only advancing did.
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
