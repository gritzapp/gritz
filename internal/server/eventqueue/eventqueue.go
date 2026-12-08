// Package eventqueue routes events through the server's job queue: producers
// insert one route job per org an event reaches, and a worker routes each job
// in one transaction that also completes it.
package eventqueue

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"

	"github.com/gritzapp/gritz/internal/model"
	"github.com/gritzapp/gritz/internal/server/eventrouter"
	"github.com/gritzapp/gritz/internal/server/jobs"
	"github.com/gritzapp/gritz/internal/server/taskservice"
	"github.com/gritzapp/gritz/internal/store"
)

const (
	// maxAttempts is a route job's retry budget. With River's default backoff
	// (attempt^4 seconds) the last attempt runs about 6 minutes after the
	// first; an event routed later than that is worth less than a visible
	// failure.
	maxAttempts = 5
	// timeout caps each attempt. A route job is a handful of queries.
	timeout = 30 * time.Second
)

// RouteArgs is one event, to be routed in one org. With a Key, it is unique by
// (OrgID, Key) for as long as River keeps the job.
type RouteArgs struct {
	OrgID int64 `json:"org_id" river:"unique"`
	// Key identifies the event within the sender's deliveries; "" for none.
	Key   string           `json:"key" river:"unique"`
	Event model.InputEvent `json:"event"`
}

// Kind names the job kind.
func (RouteArgs) Kind() string { return "route_events" }

// InsertOpts puts route jobs on the events queue with their retry budget.
func (RouteArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: jobs.QueueEvents, MaxAttempts: maxAttempts}
}

// Enqueuer inserts route jobs.
type Enqueuer struct {
	store *store.Store
	jobs  *jobs.Client
}

// NewEnqueuer returns an Enqueuer using st to resolve orgs and c to insert jobs.
func NewEnqueuer(st *store.Store, c *jobs.Client) *Enqueuer {
	return &Enqueuer{store: st, jobs: c}
}

// Enqueue inserts one route job per event per org it reaches, in its own
// transaction (see EnqueueTx).
func (e *Enqueuer) Enqueue(ctx context.Context, key string, events []model.InputEvent) error {
	return e.store.WithTx(ctx, nil, func(tx pgx.Tx) error {
		if err := e.EnqueueTx(ctx, tx, key, events); err != nil {
			return err
		}
		return tx.Commit(ctx)
	})
}

// EnqueueTx inserts one route job per event per org it reaches (see
// store.ListEventOrgs), in tx. Events with no URL name no resource and route
// nowhere, so they get no job. key is the sender's delivery ID, which makes
// the jobs unique per org: with more than one event, each job's key is key
// and the event's index. "" inserts them with no uniqueness.
func (e *Enqueuer) EnqueueTx(ctx context.Context, tx pgx.Tx, key string, events []model.InputEvent) error {
	if len(events) == 0 {
		panic("eventqueue: Enqueue of no events")
	}
	var opts *river.InsertOpts
	if key != "" {
		opts = &river.InsertOpts{UniqueOpts: river.UniqueOpts{ByArgs: true}}
	}
	for i, input := range events {
		if input.URL == "" {
			continue
		}
		orgs, err := e.store.ListEventOrgs(ctx, tx, input.UserID, input.Orgs)
		if err != nil {
			return fmt.Errorf("list event orgs: %w", err)
		}
		eventKey := key
		if key != "" && len(events) > 1 {
			eventKey = fmt.Sprintf("%s/%d", key, i)
		}
		for _, orgID := range orgs {
			if err := e.jobs.InsertTx(ctx, tx, RouteArgs{OrgID: orgID, Key: eventKey, Event: input}, opts); err != nil {
				return fmt.Errorf("insert route job for org %d: %w", orgID, err)
			}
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

// NewRouting returns a Routing routing with r, writing through tasks, and
// running hooks by event source.
func NewRouting(r *eventrouter.Router, tasks *taskservice.Service, hooks map[string]OutcomeHook) *Routing {
	return &Routing{router: r, tasks: tasks, hooks: hooks}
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
	jobs    *jobs.Client
}

// NewWorker returns a Worker routing with r and completing its jobs with c.
func NewWorker(r *Routing, c *jobs.Client) *Worker {
	return &Worker{routing: r, jobs: c}
}

// Work runs RouteTx and completes the job, in one transaction: the job's
// writes and its completion commit together, so a failed attempt leaves
// nothing written and a completed job is not run again. Any error rolls
// everything back and leaves the job to River's retries. A run that stalls
// past River's rescue still commits (see jobs.Client.CompleteTx).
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
