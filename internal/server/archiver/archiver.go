// Package archiver runs a periodic background loop that archives terminal
// tasks whose auto_archive deadline has elapsed.
//
// The worker is a single goroutine; each tick it asks the store for a small
// batch of due tasks and archives them through the task service, like the
// manual ArchiveTask handler, so the same "change" notification fires and the
// archive event reaches the task's runner, which destroys its sandbox.
package archiver

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/gritzapp/gritz/internal/server/taskservice"
	"github.com/gritzapp/gritz/internal/store"
	"github.com/gritzapp/gritz/internal/x/fxx"
	"go.uber.org/fx"
)

// DefaultInterval is how often the archiver tick fires when no override is set.
const DefaultInterval = time.Minute

// DefaultBatchSize is the maximum number of tasks archived per tick.
const DefaultBatchSize = 100

// Archiver periodically archives terminal tasks past their auto_archive deadline.
type Archiver struct {
	store     *store.Store
	tasks     *taskservice.Service
	interval  time.Duration
	batchSize int
	log       *slog.Logger
}

// Params are the Archiver's dependencies.
type Params struct {
	fx.In

	// Lifecycle runs the loop between start and stop.
	Lifecycle fx.Lifecycle
	Config    Config
	Store     *store.Store
	Tasks     *taskservice.Service
	Log       *slog.Logger `optional:"true"`
}

// Config is the Archiver's settings. Interval and BatchSize fall back to
// DefaultInterval / DefaultBatchSize when unset.
type Config struct {
	Interval  time.Duration
	BatchSize int
}

// New returns a new Archiver, and appends its loop to the Lifecycle. Store
// and Tasks are required.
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
	fxx.AppendLoop(params.Lifecycle, a.log, "archiver", a.Run)
	return a
}

// Run blocks until ctx is cancelled, calling Tick at the configured interval.
func (a *Archiver) Run(ctx context.Context) error {
	t := time.NewTicker(a.interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-t.C:
			if err := a.Tick(ctx); err != nil && !errors.Is(err, context.Canceled) {
				a.log.Error("archiver tick failed", "err", err)
			}
		}
	}
}

// Tick performs one batch of archive work. Exported so tests (and ad-hoc
// callers) can drive the loop deterministically.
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
