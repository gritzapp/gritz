// Package jobs runs the server's River client, shared by every job kind.
package jobs

import (
	"context"
	"log/slog"

	"github.com/gritzapp/gritz/internal/store"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"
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

// Options configures the server's River client.
type Options struct {
	DSN     string
	Workers int // max jobs worked at once per queue; 0 is insert-only
	Log     *slog.Logger
}

// Client is the server's River client. It owns its pool, its worker bundle
// and the queue config.
type Client struct {
	log     *slog.Logger
	pool    *pgxpool.Pool
	workers *river.Workers
	river   *river.Client[pgx.Tx]
	// insertOnly is set when no queue is worked: Start and Stop leave the
	// River client alone.
	insertOnly bool
	started    bool
}

// New returns a client on dsn, in store.RiverSchema. Its pool is its own,
// for River's fetch polling, LISTEN and maintenance: untraced, so that those
// queries don't each make a span, and capped. Jobs are still inserted and
// completed in the caller's transactions. The pool connects lazily.
func New(ctx context.Context, opts Options) (*Client, error) {
	cfg, err := pgxpool.ParseConfig(opts.DSN)
	if err != nil {
		return nil, err
	}
	cfg.MaxConns = poolMaxConns
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, err
	}
	var queues map[string]river.QueueConfig
	if opts.Workers > 0 {
		queues = map[string]river.QueueConfig{
			QueueEvents:    {MaxWorkers: opts.Workers},
			QueueReactions: {MaxWorkers: opts.Workers},
		}
	}
	workers := river.NewWorkers()
	rc, err := river.NewClient(riverpgxv5.New(pool), &river.Config{
		Schema:  store.RiverSchema,
		Queues:  queues,
		Workers: workers,
		Logger:  opts.Log,
	})
	if err != nil {
		pool.Close()
		return nil, err
	}
	return &Client{
		log:        opts.Log,
		pool:       pool,
		workers:    workers,
		river:      rc,
		insertOnly: queues == nil,
	}, nil
}

// AddWorker registers w; call before Start.
func (c *Client) AddWorker[T river.JobArgs](w river.Worker[T]) {
	if c.started {
		panic("jobs: AddWorker after Start")
	}
	river.AddWorker(c.workers, w)
}

// Start works the queues; on an insert-only client it does nothing.
func (c *Client) Start() error {
	c.started = true
	if c.insertOnly {
		c.log.Info("jobs client is insert-only (0 workers)")
		return nil
	}
	// Not the caller's context: cancelling Start's context is River's hard
	// stop, which cancels running jobs. Stop stops softly instead.
	return c.river.Start(context.Background())
}

// Stop lets running jobs finish, then closes the pool.
func (c *Client) Stop(ctx context.Context) error {
	if !c.insertOnly {
		if err := c.river.Stop(ctx); err != nil {
			return err
		}
	}
	c.pool.Close()
	return nil
}

// InsertTx inserts a job in tx.
func (c *Client) InsertTx(ctx context.Context, tx pgx.Tx, args river.JobArgs, opts *river.InsertOpts) error {
	_, err := c.river.InsertTx(ctx, tx, args, opts)
	return err
}

// CompleteTx completes job in tx. ctx must be the context River passed to
// the job's worker.
func (c *Client) CompleteTx[T river.JobArgs](ctx context.Context, tx pgx.Tx, job *river.Job[T]) error {
	_, err := river.JobCompleteTx[*riverpgxv5.Driver](ctx, tx, job)
	return err
}
