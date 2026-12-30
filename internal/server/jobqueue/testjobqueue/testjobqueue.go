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

	"github.com/gritzapp/gritz/internal/server/a2aservice"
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
// HandleRoutes registered for its org. New skips the test if
// TEST_DATABASE_URL is not set.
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
		client.AddWorker(noticeDispatcher{})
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

// noticeWorkers holds, by org ID, the worker HandleA2ANotices registered.
var noticeWorkers syncx.Map[int64, *a2aservice.Worker]

// HandleA2ANotices makes w work the A2A notice jobs of orgID until t ends.
func HandleA2ANotices(t *testing.T, orgID int64, w *a2aservice.Worker) {
	if _, loaded := noticeWorkers.LoadOrStore(orgID, w); loaded {
		panic(fmt.Sprintf("testjobqueue: org %d already has an A2A notice worker", orgID))
	}
	t.Cleanup(func() { noticeWorkers.Delete(orgID) })
}

// noticeDispatcher works an A2A notice job with the worker registered for
// its org.
type noticeDispatcher struct {
	river.WorkerDefaults[a2aservice.NoticeArgs]
}

func (noticeDispatcher) Work(ctx context.Context, job *river.Job[a2aservice.NoticeArgs]) error {
	w, ok := noticeWorkers.Load(job.Args.OrgID)
	if !ok {
		return fmt.Errorf("testjobqueue: A2A notice job for org %d, which has no notice worker", job.Args.OrgID)
	}
	return w.Work(ctx, job)
}

// WaitRoutes waits until every route job enqueued in orgID is finished. A
// route job that has failed an attempt fails the test with its error.
func WaitRoutes(t *testing.T, c *jobqueue.Client, orgID int64, timeout time.Duration) {
	t.Helper()
	poll.WaitOn(t, func(poll.LogT) poll.Result {
		var n int
		for job, err := range c.UnfinishedJobs(t.Context(), jobqueue.RouteArgs{}.Kind()) {
			if err != nil {
				return poll.Error(err)
			}
			var args jobqueue.RouteArgs
			if err := json.Unmarshal(job.EncodedArgs, &args); err != nil {
				return poll.Error(err)
			}
			if args.OrgID != orgID {
				continue
			}
			if len(job.Errors) > 0 {
				e := slicex.At(job.Errors, -1)
				return poll.Error(fmt.Errorf("route job %d failed attempt %d: %s", job.ID, e.Attempt, e.Error))
			}
			n++
		}
		if n > 0 {
			return poll.Continue("%d route jobs unfinished", n)
		}
		return poll.Success()
	}, poll.WithTimeout(timeout), poll.WithDelay(10*time.Millisecond))
}
