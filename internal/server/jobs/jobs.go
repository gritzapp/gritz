// Package jobs runs the server's River client, shared by every job kind.
package jobs

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/gritzapp/gritz/internal/store"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"
	"github.com/riverqueue/river/rivertype"
)

// Queue names.
const (
	// QueueEvents routes events.
	QueueEvents = "events"
	// QueueReactions adds GitHub reactions, apart from routing so that a slow
	// GitHub API never delays it.
	QueueReactions = "reactions"
)

// poolMaxConns caps the connections River's own queries take.
const poolMaxConns = 10

// rescueAfter is how long a job may stay running before River rescues it for
// another attempt: well above any worker's timeout, so only a job whose
// replica died or stalled is rescued.
const rescueAfter = 5 * time.Minute

// ErrNotRunning is returned by CompleteTx when the job is no longer running at
// the worker's attempt: River rescued it and another run completed it or took
// it over. The worker's transaction must roll back.
var ErrNotRunning = errors.New("jobs: job is no longer running at this attempt")

// Options configures the server's River client.
type Options struct {
	DSN     string
	Workers int // max jobs worked at once per queue; above 0
	Log     *slog.Logger
}

// Client is the server's River client. It owns its pool, its worker bundle
// and the queue config.
type Client struct {
	pool    *pgxpool.Pool
	workers *river.Workers
	river   *river.Client[pgx.Tx]
	started bool
}

// New returns a client on dsn, in store.RiverSchema. Its pool is its own,
// for River's fetch polling, LISTEN and maintenance: untraced, so that those
// queries don't each make a span, and capped. Jobs are still inserted and
// completed in the caller's transactions. The pool connects lazily.
func New(ctx context.Context, opts Options) (*Client, error) {
	if opts.Workers <= 0 {
		panic("jobs: New with no workers: every client works its queues")
	}
	cfg, err := pgxpool.ParseConfig(opts.DSN)
	if err != nil {
		return nil, err
	}
	cfg.MaxConns = poolMaxConns
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, err
	}
	workers := river.NewWorkers()
	rc, err := river.NewClient(riverpgxv5.New(pool), &river.Config{
		Schema: store.RiverSchema,
		Queues: map[string]river.QueueConfig{
			QueueEvents:    {MaxWorkers: opts.Workers},
			QueueReactions: {MaxWorkers: opts.Workers},
		},
		RescueStuckJobsAfter: rescueAfter,
		Workers:              workers,
		Logger:               opts.Log,
	})
	if err != nil {
		pool.Close()
		return nil, err
	}
	return &Client{
		pool:    pool,
		workers: workers,
		river:   rc,
	}, nil
}

// AddWorker registers w; call before Start.
func (c *Client) AddWorker[T river.JobArgs](w river.Worker[T]) {
	if c.started {
		panic("jobs: AddWorker after Start")
	}
	river.AddWorker(c.workers, w)
}

// Start works the queues. River refuses to start with no worker registered.
func (c *Client) Start() error {
	c.started = true
	// Not the caller's context: cancelling Start's context is River's hard
	// stop, which cancels running jobs. Stop stops softly instead.
	return c.river.Start(context.Background())
}

// Stop lets running jobs finish, then closes the pool.
func (c *Client) Stop(ctx context.Context) error {
	if err := c.river.Stop(ctx); err != nil {
		return err
	}
	c.pool.Close()
	return nil
}

// InsertTx inserts a job in tx.
func (c *Client) InsertTx(ctx context.Context, tx pgx.Tx, args river.JobArgs, opts *river.InsertOpts) error {
	_, err := c.river.InsertTx(ctx, tx, args, opts)
	return err
}

// CompleteTx completes job in tx, so that the job completes exactly when the
// worker's writes in tx commit. ctx must be the context River passed to the
// job's worker.
//
// It first locks the job's row and returns ErrNotRunning unless the job is
// still running at this run's attempt. River's JobCompleteTx alone doesn't
// make a job apply once: on a job that is no longer running it returns the
// row without an error. Two runs of one job only overlap when River rescued
// a stalled run and fetched the job again, at the next attempt; whichever
// completes second, or the stale run, finds the row changed once the other's
// transaction ends, and must roll its writes back.
func (c *Client) CompleteTx[T river.JobArgs](ctx context.Context, tx pgx.Tx, job *river.Job[T]) error {
	var state rivertype.JobState
	var attempt int
	err := tx.QueryRow(ctx, fmt.Sprintf(
		"SELECT state::text, attempt FROM %s.river_job WHERE id = $1 FOR UPDATE", pgx.Identifier{store.RiverSchema}.Sanitize(),
	), job.ID).Scan(&state, &attempt)
	if err != nil {
		return fmt.Errorf("lock job %d: %w", job.ID, err)
	}
	if state != rivertype.JobStateRunning || attempt != job.Attempt {
		return fmt.Errorf("%w: job %d is %s at attempt %d, this run is attempt %d", ErrNotRunning, job.ID, state, attempt, job.Attempt)
	}
	_, err = river.JobCompleteTx[*riverpgxv5.Driver](ctx, tx, job)
	return err
}
