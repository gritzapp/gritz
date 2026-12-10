package harness

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/riverqueue/river"
	"gotest.tools/v3/poll"

	"github.com/gritzapp/gritz/internal/server/jobqueue"
	"github.com/gritzapp/gritz/internal/store"
	"github.com/gritzapp/gritz/internal/x/fxx"
)

// init sets this test process's queues apart: test processes share the
// database, and a client must not work another process's jobs.
func init() {
	if !testing.Testing() {
		panic("harness: linked outside a test binary")
	}
	suffix := "-e2e-" + uuid.NewString()
	jobqueue.QueueEvents += suffix
	jobqueue.QueueReactions += suffix
	jobqueue.QueueSchedules += suffix
	jobqueue.QueueArchive += suffix
}

var (
	processOnce sync.Once
	processJobs *jobqueue.Client
	processErr  error
)

// startProcessJobs returns the test process's River client, shared by its
// harnesses and started by the first, whose st it enqueues through: every
// harness's store is on the one test pool. It works only this process's
// queues. A route job is worked by the harness whose org it routes in (see
// routeWorkers).
func startProcessJobs(st *store.Store) (*jobqueue.Client, error) {
	processOnce.Do(func() {
		processJobs, processErr = jobqueue.New(jobqueue.Params{
			Context: context.Background(),
			// Started below and never stopped: no app owns it.
			Lifecycle: fxx.NopLifecycle,
			Config: jobqueue.Config{
				DSN:     os.Getenv("TEST_DATABASE_URL"),
				Workers: 10,
			},
			Store: st,
			Log:   slog.New(slog.DiscardHandler),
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
var routeWorkers sync.Map // int64 → *jobqueue.Worker

// routeDispatcher works a route job with the worker of its org's harness.
type routeDispatcher struct {
	river.WorkerDefaults[jobqueue.RouteArgs]
}

func (routeDispatcher) Work(ctx context.Context, job *river.Job[jobqueue.RouteArgs]) error {
	w, ok := routeWorkers.Load(job.Args.OrgID)
	if !ok {
		return fmt.Errorf("e2e: route job for org %d, which no harness of this process created", job.Args.OrgID)
	}
	return w.(*jobqueue.Worker).Work(ctx, job)
}

// drainEvents waits until every route job enqueued for the server's orgs is
// finished, so that what a webhook delivery routes can be asserted on. A
// route job that has failed an attempt fails the test with its error.
func (s *Server) drainEvents() {
	s.t.Helper()
	s.mu.Lock()
	orgs := s.orgs
	s.mu.Unlock()
	poll.WaitOn(s.t, func(poll.LogT) poll.Result {
		jobs, err := s.jobs.UnfinishedJobs(s.t.Context(), jobqueue.RouteArgs{}.Kind())
		if err != nil {
			return poll.Error(err)
		}
		var n int
		for _, job := range jobs {
			var args jobqueue.RouteArgs
			if err := json.Unmarshal(job.EncodedArgs, &args); err != nil {
				return poll.Error(err)
			}
			if !slices.Contains(orgs, args.OrgID) {
				continue
			}
			if len(job.Errors) > 0 {
				e := job.Errors[len(job.Errors)-1]
				return poll.Error(fmt.Errorf("route job %d for org %d failed attempt %d: %s", job.ID, args.OrgID, e.Attempt, e.Error))
			}
			n++
		}
		if n > 0 {
			return poll.Continue("%d route jobs unfinished", n)
		}
		return poll.Success()
	}, poll.WithTimeout(s.timeout), poll.WithDelay(10*time.Millisecond))
}
