// Package testjobqueue provides a River client for tests.
package testjobqueue

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/riverqueue/river"
	"gotest.tools/v3/poll"

	"github.com/gritzapp/gritz/internal/server/jobqueue"
	"github.com/gritzapp/gritz/internal/store/teststore"
	"github.com/gritzapp/gritz/internal/x/fxx"
	"github.com/gritzapp/gritz/internal/x/slicex"
	"github.com/gritzapp/gritz/internal/x/syncx"
)

// init sets this test process's queues apart: test processes share the
// database, and a client must not work another process's jobs.
func init() {
	if !testing.Testing() {
		panic("testjobqueue: linked outside a test binary")
	}
	suffix := "-test-" + uuid.NewString()
	jobqueue.QueueEvents += suffix
	jobqueue.QueueDeliveries += suffix
	jobqueue.QueueReactions += suffix
	jobqueue.QueueSchedules += suffix
	jobqueue.QueueArchive += suffix
	jobqueue.QueueSweep += suffix
}

var (
	startOnce sync.Once
	client    *jobqueue.Client
	startErr  error
)

// New returns the test process's River client, started by the first call
// and never stopped: it goes away with the process. It enqueues through a
// teststore store, whose pool every test of the process shares, and works
// only this process's queues. A route job is worked by the worker
// HandleRoutes registered for its org, and a delivery job by the one
// HandleDeliveries registered. New skips the test if TEST_DATABASE_URL is
// not set.
func New(t *testing.T) *jobqueue.Client {
	t.Helper()
	st := teststore.New(t)
	// Not a sync.OnceValues: the client needs the store, which only
	// teststore.New(t) hands out.
	startOnce.Do(func() {
		client, startErr = jobqueue.New(jobqueue.Params{
			Context:   context.Background(),
			Lifecycle: fxx.NopLifecycle,
			Config: jobqueue.Config{
				DSN:     os.Getenv("TEST_DATABASE_URL"),
				Workers: 10,
			},
			Store: st,
			Log:   slog.New(slog.DiscardHandler),
		})
		if startErr != nil {
			return
		}
		client.AddWorker(dispatcher{})
		client.AddWorker(deliverDispatcher{})
		startErr = client.Start()
	})
	if startErr != nil {
		t.Fatal(startErr)
	}
	return client
}

// routeWorkers holds, by org ID, the worker HandleRoutes registered.
var routeWorkers syncx.Map[int64, *jobqueue.Worker]

// HandleRoutes makes w work the route jobs of orgID until t ends.
func HandleRoutes(t *testing.T, orgID int64, w *jobqueue.Worker) {
	if _, loaded := routeWorkers.LoadOrStore(orgID, w); loaded {
		panic(fmt.Sprintf("testjobqueue: org %d already has a route worker", orgID))
	}
	t.Cleanup(func() { routeWorkers.Delete(orgID) })
}

// dispatcher works a route job with the worker registered for its org.
type dispatcher struct {
	river.WorkerDefaults[jobqueue.RouteArgs]
}

func (dispatcher) Work(ctx context.Context, job *river.Job[jobqueue.RouteArgs]) error {
	w, ok := routeWorkers.Load(job.Args.OrgID)
	if !ok {
		return fmt.Errorf("testjobqueue: route job for org %d, which has no route worker", job.Args.OrgID)
	}
	return w.Work(ctx, job)
}

// deliverWorkers holds, by org ID, the worker HandleDeliveries registered.
var deliverWorkers syncx.Map[int64, *jobqueue.DeliverWorker]

// HandleDeliveries makes w work the delivery jobs of orgID until t ends.
func HandleDeliveries(t *testing.T, orgID int64, w *jobqueue.DeliverWorker) {
	if _, loaded := deliverWorkers.LoadOrStore(orgID, w); loaded {
		panic(fmt.Sprintf("testjobqueue: org %d already has a delivery worker", orgID))
	}
	t.Cleanup(func() { deliverWorkers.Delete(orgID) })
}

// deliverDispatcher works a delivery job with the worker registered for its
// org.
type deliverDispatcher struct {
	river.WorkerDefaults[jobqueue.DeliverArgs]
}

func (deliverDispatcher) Work(ctx context.Context, job *river.Job[jobqueue.DeliverArgs]) error {
	w, ok := deliverWorkers.Load(job.Args.OrgID)
	if !ok {
		return fmt.Errorf("testjobqueue: delivery job for org %d, which has no delivery worker", job.Args.OrgID)
	}
	return w.Work(ctx, job)
}

// WaitRoutes waits until every route job enqueued in orgID is finished. A
// route job that has failed an attempt fails the test with its error.
func WaitRoutes(t *testing.T, c *jobqueue.Client, orgID int64, timeout time.Duration) {
	t.Helper()
	wait(t, c, jobqueue.RouteArgs{}.Kind(), "route", orgID, timeout)
}

// WaitDeliveries waits until every delivery job enqueued in orgID is
// finished. A delivery job that has failed an attempt fails the test with
// its error.
func WaitDeliveries(t *testing.T, c *jobqueue.Client, orgID int64, timeout time.Duration) {
	t.Helper()
	wait(t, c, jobqueue.DeliverArgs{}.Kind(), "delivery", orgID, timeout)
}

// wait waits until every job of kind enqueued in orgID is finished; name
// names the kind in its messages. Both kinds carry their org as org_id.
func wait(t *testing.T, c *jobqueue.Client, kind, name string, orgID int64, timeout time.Duration) {
	t.Helper()
	poll.WaitOn(t, func(poll.LogT) poll.Result {
		var n int
		for job, err := range c.UnfinishedJobs(t.Context(), kind) {
			if err != nil {
				return poll.Error(err)
			}
			var args struct {
				OrgID int64 `json:"org_id"`
			}
			if err := json.Unmarshal(job.EncodedArgs, &args); err != nil {
				return poll.Error(err)
			}
			if args.OrgID != orgID {
				continue
			}
			if len(job.Errors) > 0 {
				e := slicex.At(job.Errors, -1)
				return poll.Error(fmt.Errorf("%s job %d failed attempt %d: %s", name, job.ID, e.Attempt, e.Error))
			}
			n++
		}
		if n > 0 {
			return poll.Continue("%d %s jobs unfinished", n, name)
		}
		return poll.Success()
	}, poll.WithTimeout(timeout), poll.WithDelay(10*time.Millisecond))
}
