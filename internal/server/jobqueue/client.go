package jobqueue

import (
	"cmp"
	"context"
	"fmt"
	"log/slog"
	"slices"
	"time"

	"github.com/gritzapp/gritz/internal/store"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"
	"go.uber.org/fx"
)

// Queue names. Set them only from an init function, before any client is
// built or job inserted: a test process gives its queues a unique name so
// that test processes sharing a database each work only their own jobs.
var (
	// QueueEvents routes events.
	QueueEvents = "events"
	// QueueReactions adds GitHub reactions, apart from routing so that a slow
	// GitHub API never delays it.
	QueueReactions = "reactions"
	// QueueSchedules fires due schedules, apart from routing so that a
	// backlog of route jobs never delays a fire.
	QueueSchedules = "schedules"
)

// queues returns the queues every client works. A function, not a variable:
// the names are read after init functions have set them.
func queues() []string {
	return []string{QueueEvents, QueueReactions, QueueSchedules}
}

// poolMaxConns caps the connections River's own queries take.
const poolMaxConns = 10

// Params are the River client's dependencies.
type Params struct {
	fx.In

	// Context bounds New's setup.
	Context context.Context
	// Lifecycle starts the client with the app and stops it softly.
	Lifecycle fx.Lifecycle
	Config    Config
	// Store runs Enqueue's transactions.
	Store *store.Store
	Log   *slog.Logger `optional:"true"`
}

// Config is the River client's settings.
type Config struct {
	DSN     string
	Workers int // max jobs worked at once per queue; above 0
}

// Client is the server's River client. It owns its pool, its worker bundle
// and the queue config.
type Client struct {
	store   *store.Store
	pool    *pgxpool.Pool
	workers *river.Workers
	river   *river.Client[pgx.Tx]
	started bool
}

// New returns a client on Config.DSN, in store.RiverSchema, and appends its
// Start and soft Stop to the Lifecycle. Its pool is its own,
// for River's fetch polling, LISTEN and maintenance: untraced, so that those
// queries don't each make a span, and capped. Jobs are still inserted and
// completed in the caller's transactions. The pool connects lazily.
func New(params Params) (*Client, error) {
	cfg := params.Config
	if cfg.Workers <= 0 {
		panic("jobqueue: New with no workers: every client works its queues")
	}
	poolcfg, err := pgxpool.ParseConfig(cfg.DSN)
	if err != nil {
		return nil, err
	}
	poolcfg.MaxConns = poolMaxConns
	pool, err := pgxpool.NewWithConfig(params.Context, poolcfg)
	if err != nil {
		return nil, err
	}
	workers := river.NewWorkers()
	qs := map[string]river.QueueConfig{}
	for _, q := range queues() {
		qs[q] = river.QueueConfig{MaxWorkers: cfg.Workers}
	}
	rc, err := river.NewClient(riverpgxv5.New(pool), &river.Config{
		Schema:  store.RiverSchema,
		Queues:  qs,
		Workers: workers,
		Logger:  cmp.Or(params.Log, slog.With("component", "jobs")),
	})
	if err != nil {
		pool.Close()
		return nil, err
	}
	c := &Client{
		store:   params.Store,
		pool:    pool,
		workers: workers,
		river:   rc,
	}
	// Start runs after every fx Invoke, so after every AddWorker.
	params.Lifecycle.Append(fx.StartStopHook(c.Start, c.Stop))
	return c, nil
}

// AddWorker registers w; call before Start.
func (c *Client) AddWorker[T river.JobArgs](w river.Worker[T]) {
	if c.started {
		panic("jobqueue: AddWorker after Start")
	}
	river.AddWorker(c.workers, w)
}

// periodicArgs are a periodic job's args, which name their queue.
type periodicArgs interface {
	river.JobArgs
	river.JobArgsWithInsertOpts
}

// AddPeriodicWorker registers w, and a periodic job that inserts args, with
// their InsertOpts, every interval. River runs periodic jobs on its elected
// leader only, so the cluster inserts one job per interval whatever its number
// of replicas, and any replica may work it. Call before Start.
func (c *Client) AddPeriodicWorker[T periodicArgs](interval time.Duration, args T, w river.Worker[T]) {
	c.AddWorker(w)
	opts := args.InsertOpts()
	checkQueue(args.Kind(), opts.Queue)
	c.river.PeriodicJobs().Add(river.NewPeriodicJob(
		river.PeriodicInterval(interval),
		func() (river.JobArgs, *river.InsertOpts) { return args, &opts },
		nil,
	))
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

// InsertTx inserts a job in tx, on the queue opts or the args' InsertOpts
// name. Every job names one of the client's queues: River would put it on its
// default queue, which no client works.
func (c *Client) InsertTx(ctx context.Context, tx pgx.Tx, args river.JobArgs, opts *river.InsertOpts) error {
	var o river.InsertOpts
	if opts != nil {
		o = *opts
	}
	if o.Queue == "" {
		if a, ok := args.(river.JobArgsWithInsertOpts); ok {
			o.Queue = a.InsertOpts().Queue
		}
	}
	checkQueue(args.Kind(), o.Queue)
	_, err := c.river.InsertTx(ctx, tx, args, &o)
	return err
}

// checkQueue panics unless queue is one the clients work.
func checkQueue(kind, queue string) {
	if !slices.Contains(queues(), queue) {
		panic(fmt.Sprintf("jobqueue: job kind %q inserted on queue %q, which no client works", kind, queue))
	}
}

// CompleteTx completes job in tx, so that the job completes when the
// worker's writes in tx commit. ctx must be the context River passed to the
// job's worker.
//
// On a job that is no longer running (River rescued a stalled run and another
// run completed it), River's JobCompleteTx returns the row without an error,
// so a stalled run still commits: such a job's writes apply twice.
func (c *Client) CompleteTx[T river.JobArgs](ctx context.Context, tx pgx.Tx, job *river.Job[T]) error {
	_, err := river.JobCompleteTx[*riverpgxv5.Driver](ctx, tx, job)
	return err
}
