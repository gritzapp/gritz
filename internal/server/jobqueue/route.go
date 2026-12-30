// Package jobqueue runs the server's River client, shared by every job kind,
// and routes events through it: producers insert one route job per event for
// an org, and a worker routes each job in one transaction that also completes
// it. It also delivers single entries to tasks (see DeliverArgs), for a
// change that owes another task a message or an event.
package jobqueue

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"

	"github.com/gritzapp/gritz/internal/model"
	"github.com/gritzapp/gritz/internal/server/eventrouter"
	"github.com/gritzapp/gritz/internal/server/taskservice"
)

const (
	// maxAttempts is a route job's retry budget. With River's default backoff
	// (attempt^4 seconds) the last attempt runs about 6 minutes after the
	// first; an event routed later than that is worth less than a visible
	// failure.
	maxAttempts = 5
	// timeout caps each attempt of a route job and of a delivery. Either is
	// a handful of queries.
	timeout = 30 * time.Second
)

// RouteArgs is one event, to be routed in one org. With a Key, it is unique by
// (OrgID, Key) for as long as River keeps the job.
type RouteArgs struct {
	OrgID int64 `json:"org_id" river:"unique"`
	// Key is the event's Key.
	Key   string           `json:"key" river:"unique"`
	Event model.InputEvent `json:"event"`
}

// Kind names the job kind.
func (RouteArgs) Kind() string { return "route_events" }

// InsertOpts puts route jobs on the events queue with their retry budget.
func (RouteArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: QueueEvents, MaxAttempts: maxAttempts}
}

// Enqueue inserts one route job per event for orgID, in its own transaction
// (see EnqueueTx).
func (c *Client) Enqueue(ctx context.Context, orgID int64, events []model.InputEvent) error {
	return c.store.WithTx(ctx, nil, func(tx pgx.Tx) error {
		if err := c.EnqueueTx(ctx, tx, orgID, events); err != nil {
			return err
		}
		return tx.Commit(ctx)
	})
}

// EnqueueTx inserts one route job per event for orgID, in tx. Events with no
// URL name no resource and route nowhere, so they get no job. An event with a
// Key inserts a job unique by orgID and that key.
func (c *Client) EnqueueTx(ctx context.Context, tx pgx.Tx, orgID int64, events []model.InputEvent) error {
	if len(events) == 0 {
		panic("jobqueue: Enqueue of no events")
	}
	for _, input := range events {
		if input.URL == "" {
			continue
		}
		var opts *river.InsertOpts
		if input.Key != "" {
			opts = &river.InsertOpts{UniqueOpts: river.UniqueOpts{ByArgs: true}}
		}
		if err := c.InsertTx(ctx, tx, RouteArgs{OrgID: orgID, Key: input.Key, Event: input}, opts); err != nil {
			return fmt.Errorf("insert route job: %w", err)
		}
	}
	return nil
}

// OutcomeHook runs in the routing transaction for each routed event of its
// source that has a delivery or a trigger match. It does no I/O beyond tx:
// anything slow or external is a follow-up job it inserts in tx. An error
// rolls the routing back.
type OutcomeHook func(ctx context.Context, tx *taskservice.Tx, o eventrouter.RouteOutcome) error

// Routing is the routing body shared by the worker and the inline callers.
type Routing struct {
	router *eventrouter.Router
	tasks  *taskservice.Service
	hooks  map[string]OutcomeHook
}

// NewRouting returns a Routing with no outcome hooks; AddHook adds them.
func NewRouting(router *eventrouter.Router, tasks *taskservice.Service) *Routing {
	return &Routing{router: router, tasks: tasks, hooks: map[string]OutcomeHook{}}
}

// AddHook makes hook the outcome hook of source's events. Hooks are added
// while the app is built, before anything is routed; a source has at most
// one.
func (r *Routing) AddHook(source string, hook OutcomeHook) {
	if _, dup := r.hooks[source]; dup {
		panic(fmt.Sprintf("jobqueue: two outcome hooks for source %q", source))
	}
	r.hooks[source] = hook
}

// RouteTx routes the event in orgID (Router.Route takes the resource lock)
// and runs its outcome hook, in tx. On an error the caller must roll tx back.
func (r *Routing) RouteTx(ctx context.Context, tx *taskservice.Tx, orgID int64, input model.InputEvent) (eventrouter.RouteOutcome, error) {
	o, err := r.router.Route(ctx, tx, orgID, input)
	if err != nil {
		return eventrouter.RouteOutcome{}, err
	}
	if len(o.Deliveries) == 0 && len(o.Triggers) == 0 {
		return o, nil
	}
	if hook, ok := r.hooks[input.Source]; ok {
		if err := hook(ctx, tx, o); err != nil {
			return eventrouter.RouteOutcome{}, fmt.Errorf("%s outcome hook: %w", input.Source, err)
		}
	}
	return o, nil
}

// Route runs RouteTx in a transaction of its own, for callers that need the
// outcome synchronously (TestEvent fire, FireSchedule).
func (r *Routing) Route(ctx context.Context, orgID int64, input model.InputEvent) (eventrouter.RouteOutcome, error) {
	return r.tasks.InTxValue(ctx, func(tx *taskservice.Tx) (eventrouter.RouteOutcome, error) {
		return r.RouteTx(ctx, tx, orgID, input)
	})
}

// Worker routes RouteArgs jobs.
type Worker struct {
	river.WorkerDefaults[RouteArgs]
	routing *Routing
	jobs    *Client
}

// NewWorker returns a Worker routing with r and completing its jobs with c.
func NewWorker(r *Routing, c *Client) *Worker {
	return &Worker{routing: r, jobs: c}
}

// Work runs RouteTx and completes the job, in one transaction: the job's
// writes and its completion commit together, so a failed attempt leaves
// nothing written and a completed job is not run again. Any error rolls
// everything back and leaves the job to River's retries. A run that stalls
// past River's rescue still commits (see Client.CompleteTx).
func (w *Worker) Work(ctx context.Context, job *river.Job[RouteArgs]) error {
	return w.routing.tasks.InTx(ctx, func(tx *taskservice.Tx) error {
		if _, err := w.routing.RouteTx(ctx, tx, job.Args.OrgID, job.Args.Event); err != nil {
			return err
		}
		return w.jobs.CompleteTx(ctx, tx.SQL(), job)
	})
}

// Timeout caps each attempt.
func (w *Worker) Timeout(*river.Job[RouteArgs]) time.Duration { return timeout }
