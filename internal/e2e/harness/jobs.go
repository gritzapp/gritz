package harness

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"
	"gotest.tools/v3/poll"

	"github.com/gritzapp/gritz/internal/server/eventqueue"
	"github.com/gritzapp/gritz/internal/store"
)

// queueSuffix sets this test process's queues apart: test processes share the
// database, and a client must not work another process's jobs.
var queueSuffix = "-e2e-" + uuid.NewString()

var (
	processOnce sync.Once
	processJobs *eventqueue.Client
	processErr  error
)

// startProcessJobs returns the test process's River client, shared by its
// harnesses and started by the first, whose st it enqueues through: every
// harness's store is on the one test pool. It works only this process's
// queues. A route job is worked by the harness whose org it routes in (see
// routeWorkers).
func startProcessJobs(st *store.Store) (*eventqueue.Client, error) {
	processOnce.Do(func() {
		processJobs, processErr = eventqueue.New(context.Background(), eventqueue.Options{
			Store:       st,
			DSN:         os.Getenv("TEST_DATABASE_URL"),
			Workers:     10,
			Log:         slog.New(slog.DiscardHandler),
			QueueSuffix: queueSuffix,
		})
		if processErr != nil {
			return
		}
		processJobs.AddWorker(routeDispatcher{})
		processErr = processJobs.Start()
	})
	return processJobs, processErr
}

// routeWorkers holds, by org ID, the route worker of the harness that created
// the org: its taskservice publishes to that harness's subscribers.
var routeWorkers sync.Map // int64 → *eventqueue.Worker

// routeDispatcher works a route job with the worker of its org's harness.
type routeDispatcher struct {
	river.WorkerDefaults[eventqueue.RouteArgs]
}

func (routeDispatcher) Work(ctx context.Context, job *river.Job[eventqueue.RouteArgs]) error {
	w, ok := routeWorkers.Load(job.Args.OrgID)
	if !ok {
		return fmt.Errorf("e2e: route job for org %d, which no harness of this process created", job.Args.OrgID)
	}
	return w.(*eventqueue.Worker).Work(ctx, job)
}

// drainEvents waits until every route job enqueued for the server's orgs is
// finished, so that what a webhook delivery routes can be asserted on.
func (s *Server) drainEvents() {
	s.t.Helper()
	s.mu.Lock()
	orgs := s.orgs
	s.mu.Unlock()
	poll.WaitOn(s.t, func(poll.LogT) poll.Result {
		var n int
		err := s.Store.WithTx(s.t.Context(), nil, func(tx pgx.Tx) error {
			return tx.QueryRow(s.t.Context(), `
				SELECT count(*) FROM `+store.RiverSchema+`.river_job
				WHERE kind = $1 AND queue = $2 AND (args->>'org_id')::bigint = ANY($3)
				AND finalized_at IS NULL`,
				eventqueue.RouteArgs{}.Kind(), eventqueue.QueueEvents+queueSuffix, orgs,
			).Scan(&n)
		})
		if err != nil {
			return poll.Error(err)
		}
		if n > 0 {
			return poll.Continue("%d route jobs unfinished", n)
		}
		return poll.Success()
	}, poll.WithTimeout(s.timeout), poll.WithDelay(10*time.Millisecond))
}
