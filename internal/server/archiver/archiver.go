// Package archiver archives terminal tasks whose auto_archive deadline has
// elapsed, from a periodic tick job.
//
// Each tick job asks the store for a small batch of due tasks and archives
// them through the task service, like the manual ArchiveTask handler, so the
// same "change" notification fires and the archive event reaches the task's
// runner, which destroys its sandbox.
package archiver

import (
	"cmp"
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/gritzapp/gritz/internal/server/jobqueue"
	"github.com/gritzapp/gritz/internal/server/taskservice"
	"github.com/gritzapp/gritz/internal/store"
	"github.com/riverqueue/river"
	"go.uber.org/fx"
)

// DefaultInterval is how often a tick job is inserted when no override is set.
const DefaultInterval = time.Minute

// DefaultBatchSize is the maximum number of tasks archived per tick.
const DefaultBatchSize = 100

// TickArgs is the periodic tick job's args: a job archives one batch of due
// tasks.
type TickArgs struct{}

// Kind names the job kind.
func (TickArgs) Kind() string { return "archive_tasks" }

// InsertOpts puts tick jobs on the archive queue with a single attempt: the
// next tick is the retry, and the tasks a failed tick left stay due.
func (TickArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: jobqueue.QueueArchive, MaxAttempts: 1}
}

// Archiver is the tick job's worker: it archives terminal tasks past their
// auto_archive deadline.
type Archiver struct {
	river.WorkerDefaults[TickArgs]

	store     *store.Store
	tasks     *taskservice.Service
	interval  time.Duration
	batchSize int
	log       *slog.Logger
}

// Params are the Archiver's dependencies.
type Params struct {
	fx.In

	Config Config
	Store  *store.Store
	Tasks  *taskservice.Service
	Log    *slog.Logger `optional:"true"`
}

// Config is the Archiver's settings. Interval and BatchSize fall back to
// DefaultInterval / DefaultBatchSize when unset.
type Config struct {
	Interval  time.Duration
	BatchSize int
}

// New returns a new Archiver. Store and Tasks are required.
func New(params Params) *Archiver {
	if params.Store == nil || params.Tasks == nil {
		panic("archiver: New requires a Store and Tasks")
	}
	a := &Archiver{
		store:     params.Store,
		tasks:     params.Tasks,
		interval:  cmp.Or(params.Config.Interval, DefaultInterval),
		batchSize: cmp.Or(params.Config.BatchSize, DefaultBatchSize),
		log:       cmp.Or(params.Log, slog.With("component", "archiver")),
	}
	return a
}

// PeriodicJob returns the tick job, which inserts TickArgs, on their
// InsertOpts, every interval. The Archiver works it.
func (a *Archiver) PeriodicJob() *river.PeriodicJob {
	return river.NewPeriodicJob(
		river.PeriodicInterval(a.interval),
		func() (river.JobArgs, *river.InsertOpts) { return TickArgs{}, nil },
		nil,
	)
}

// Work runs one Tick.
func (a *Archiver) Work(ctx context.Context, _ *river.Job[TickArgs]) error {
	return a.Tick(ctx)
}

// Timeout caps each tick job. A tick archives a bounded batch.
func (a *Archiver) Timeout(*river.Job[TickArgs]) time.Duration { return time.Minute }

// Tick performs one batch of archive work. Exported so tests can drive it
// deterministically.
func (a *Archiver) Tick(ctx context.Context) error {
	due, err := a.store.ListTasksDueForArchive(ctx, nil, a.batchSize)
	if err != nil {
		return fmt.Errorf("list tasks due for archive: %w", err)
	}
	if len(due) == 0 {
		return nil
	}
	var archived int
	for _, d := range due {
		if err := ctx.Err(); err != nil {
			return err
		}
		ok, err := a.archive(ctx, d)
		if err != nil {
			a.log.Warn("archiver failed to archive task", "id", d.ID, "err", err)
			continue
		}
		if ok {
			archived++
		}
	}
	if archived > 0 {
		a.log.Info("archiver archived tasks", "count", archived)
	}
	return nil
}

// archive auto-archives the task through the task service. The version is
// read from the candidate list; if it no longer matches (because the task was
// restarted or already archived between the list and the update), the archive
// is skipped silently.
func (a *Archiver) archive(ctx context.Context, due store.TaskDueForArchive) (bool, error) {
	return a.tasks.InTxValue(ctx, func(tx *taskservice.Tx) (bool, error) {
		return tx.AutoArchive(ctx, taskservice.Ref{ID: due.ID, OrgID: due.OrgID}, due.Version)
	})
}
