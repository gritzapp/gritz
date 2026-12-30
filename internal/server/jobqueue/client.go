package jobqueue

import (
	"cmp"
	"context"
	"iter"
	"log/slog"

	"github.com/gritzapp/gritz/internal/store"
	"github.com/gritzapp/gritz/internal/x/otelx"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"
	"github.com/riverqueue/river/rivertype"
	"github.com/riverqueue/rivercontrib/otelriver"
	"go.uber.org/fx"
)

// Queue names. Set them only from an init function, before any client is
// built or job inserted: a test process gives its queues a unique name so
// that test processes sharing a database each work only their own jobs.
var (
	// QueueEvents routes events.
	QueueEvents = "events"
	// QueueDeliveries delivers entries to tasks, apart from routing so that a
	// backlog of route jobs never delays a wake-up.
	QueueDeliveries = "deliveries"
	// QueueReactions adds GitHub reactions, apart from routing so that a slow
	// GitHub API never delays it.
	QueueReactions = "reactions"
	// QueueSchedules fires due schedules, apart from routing so that a
	// backlog of route jobs never delays a fire.
	QueueSchedules = "schedules"
	// QueueArchive auto-archives tasks, apart from routing so that a backlog
	// of route jobs never delays an archive.
	QueueArchive = "archive"
	// QueueSweep deletes expired rows, apart from routing so that a backlog
	// of route jobs never delays a sweep.
	QueueSweep = "sweep"
)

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
	// Store runs Enqueue's transactions and locks a delivery's task.
	Store *store.Store
	// Telemetry is taken so that OpenTelemetry is set up before, and shut
	// down after, the client: the last jobs' spans are still exported.
	Telemetry *otelx.Provider
	Log       *slog.Logger `optional:"true"`
}

// Config is the River client's settings.
type Config struct {
	DSN     string
	Workers int // max jobs worked at once on each of the events, deliveries and reactions queues (the others work one); above 0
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
// completed in the caller's transactions. River's OpenTelemetry plugin spans
// each insert and each attempt, which the worker's store queries nest under,
// and emits River's job and fetch metrics; it traces no River query. Each job
// carries its inserter's trace context, and its work span links to it. The
// pool connects lazily.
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
	rc, err := river.NewClient(riverpgxv5.New(pool), &river.Config{
		Schema: store.RiverSchema,
		Queues: map[string]river.QueueConfig{
			QueueEvents:     {MaxWorkers: cfg.Workers},
			QueueDeliveries: {MaxWorkers: cfg.Workers},
			QueueReactions:  {MaxWorkers: cfg.Workers},
			QueueSchedules:  {MaxWorkers: 1},
			QueueArchive:    {MaxWorkers: 1},
			QueueSweep:      {MaxWorkers: 1},
		},
		Workers: workers,
		Plugins: []rivertype.Plugin{otelriver.NewMiddleware(&otelriver.MiddlewareConfig{
			DurationUnit:                "ms",
			EnableTracePropagation:      true,
			EnableWorkSpanJobKindSuffix: true,
		})},
		Logger: cmp.Or(params.Log, slog.With("component", "jobs")),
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

// AddPeriodicJob adds job; register its args' worker with AddWorker. River
// runs periodic jobs on its elected leader only, so the cluster inserts one
// job per interval whatever its number of replicas, and any replica may work
// it. Call before Start.
func (c *Client) AddPeriodicJob(job *river.PeriodicJob) {
	if c.started {
		panic("jobqueue: AddPeriodicJob after Start")
	}
	c.river.PeriodicJobs().Add(job)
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
	_, err := c.river.InsertTx(ctx, tx, args, &o)
	return err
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

// UnfinishedJobs yields the jobs of kind on the client's queues that River
// has yet to finalize, oldest first, fetching them a page at a time. An error
// is yielded once and ends the sequence. It exists for the e2e harness, which
// waits on them.
func (c *Client) UnfinishedJobs(ctx context.Context, kind string) iter.Seq2[*rivertype.JobRow, error] {
	return func(yield func(*rivertype.JobRow, error) bool) {
		const page = 1000
		params := river.NewJobListParams().
			Kinds(kind).
			Queues(QueueEvents, QueueDeliveries, QueueReactions, QueueSchedules, QueueArchive, QueueSweep).
			States(
				rivertype.JobStateAvailable,
				rivertype.JobStatePending,
				rivertype.JobStateScheduled,
				rivertype.JobStateRunning,
				rivertype.JobStateRetryable,
			).
			First(page)
		for {
			res, err := c.river.JobList(ctx, params)
			if err != nil {
				yield(nil, err)
				return
			}
			for _, job := range res.Jobs {
				if !yield(job, nil) {
					return
				}
			}
			if len(res.Jobs) < page {
				return
			}
			params = params.After(res.LastCursor)
		}
	}
}
