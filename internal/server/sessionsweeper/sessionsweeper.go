// Package sessionsweeper deletes expired web UI auth sessions from a periodic
// tick job. Reads already treat an expired session as missing, so the sweep
// only reclaims space.
package sessionsweeper

import (
	"cmp"
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/gritzapp/gritz/internal/server/jobqueue"
	"github.com/gritzapp/gritz/internal/store"
	"github.com/riverqueue/river"
	"go.uber.org/fx"
)

// Interval is how often a tick job is inserted.
const Interval = time.Hour

// TickArgs is the periodic tick job's args: a job deletes every expired
// session.
type TickArgs struct{}

// Kind names the job kind.
func (TickArgs) Kind() string { return "sweep_auth_sessions" }

// InsertOpts puts tick jobs on the sweep queue with a single attempt: the
// next tick is the retry, and the sessions a failed tick left stay expired.
func (TickArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: jobqueue.QueueSweep, MaxAttempts: 1}
}

// Sweeper is the tick job's worker: it deletes expired sessions.
type Sweeper struct {
	river.WorkerDefaults[TickArgs]

	store *store.Store
	log   *slog.Logger
}

// Params are the Sweeper's dependencies.
type Params struct {
	fx.In

	Store *store.Store
	Log   *slog.Logger `optional:"true"`
}

// New returns a new Sweeper. Store is required.
func New(params Params) *Sweeper {
	if params.Store == nil {
		panic("sessionsweeper: New requires a Store")
	}
	return &Sweeper{
		store: params.Store,
		log:   cmp.Or(params.Log, slog.With("component", "sessionsweeper")),
	}
}

// PeriodicJob returns the tick job, which inserts TickArgs, on their
// InsertOpts, every Interval. The Sweeper works it.
func (s *Sweeper) PeriodicJob() *river.PeriodicJob {
	return river.NewPeriodicJob(
		river.PeriodicInterval(Interval),
		func() (river.JobArgs, *river.InsertOpts) { return TickArgs{}, nil },
		nil,
	)
}

// Work deletes every expired session.
func (s *Sweeper) Work(ctx context.Context, _ *river.Job[TickArgs]) error {
	n, err := s.store.DeleteExpiredAuthSessions(ctx)
	if err != nil {
		return fmt.Errorf("delete expired auth sessions: %w", err)
	}
	if n > 0 {
		s.log.Info("deleted expired auth sessions", "count", n)
	}
	return nil
}

// Timeout caps each tick job.
func (s *Sweeper) Timeout(*river.Job[TickArgs]) time.Duration { return time.Minute }
