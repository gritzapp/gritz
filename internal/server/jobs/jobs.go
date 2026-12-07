// Package jobs builds the server's River client, shared by every job kind.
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

// Client is the server's River client, shared by every job kind.
type Client = river.Client[pgx.Tx]

// Options configures the server's River client.
type Options struct {
	Pool    *pgxpool.Pool  // untraced, capped pool for River's own queries (OpenPool)
	Workers *river.Workers // every registered worker
	Queues  map[string]river.QueueConfig
	Log     *slog.Logger
}

// OpenPool returns the pool for River's own queries on dsn: its fetch
// fallback polling, LISTEN and maintenance. It isn't traced, so that those
// queries don't each make a span, and it is capped. Jobs are still inserted
// and completed in the store's transactions. The pool connects lazily.
func OpenPool(ctx context.Context, dsn string) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, err
	}
	cfg.MaxConns = poolMaxConns
	return pgxpool.NewWithConfig(ctx, cfg)
}

// Queues returns the server's queues, each working up to workers jobs at
// once. With 0 workers it returns nil, which makes the client insert-only.
func Queues(workers int) map[string]river.QueueConfig {
	if workers == 0 {
		return nil
	}
	return map[string]river.QueueConfig{
		QueueEvents:    {MaxWorkers: workers},
		QueueReactions: {MaxWorkers: workers},
	}
}

// New returns a River client on the riverpgxv5 driver, in store.RiverSchema.
// With no Queues it is insert-only and must not be started.
func New(opts Options) (*Client, error) {
	return river.NewClient(riverpgxv5.New(opts.Pool), &river.Config{
		Schema:  store.RiverSchema,
		Queues:  opts.Queues,
		Workers: opts.Workers,
		Logger:  opts.Log,
	})
}
