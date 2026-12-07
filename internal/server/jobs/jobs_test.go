package jobs_test

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/gritzapp/gritz/internal/server/jobs"
	"github.com/riverqueue/river"
	"gotest.tools/v3/assert"
)

type pingArgs struct{}

func (pingArgs) Kind() string { return "jobs_test_ping" }

type pingWorker struct {
	river.WorkerDefaults[pingArgs]
	done chan struct{}
}

func (w *pingWorker) Work(context.Context, *river.Job[pingArgs]) error {
	close(w.done)
	return nil
}

func TestNew(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	// Arrange - a queue of the test's own, so that no other client working
	// the shared database fetches its job.
	pool, err := jobs.OpenPool(t.Context(), dsn)
	assert.NilError(t, err)
	t.Cleanup(pool.Close)
	queue := "test_" + uuid.NewString()
	worker := &pingWorker{done: make(chan struct{})}
	workers := river.NewWorkers()
	river.AddWorker(workers, worker)
	client, err := jobs.New(jobs.Options{
		Pool:    pool,
		Workers: workers,
		Queues:  map[string]river.QueueConfig{queue: {MaxWorkers: 1}},
	})
	assert.NilError(t, err)

	// Act
	assert.NilError(t, client.Start(context.WithoutCancel(t.Context())))
	_, err = client.Insert(t.Context(), pingArgs{}, &river.InsertOpts{Queue: queue})
	assert.NilError(t, err)

	// Assert - the client works the job, from the river schema, and stops.
	select {
	case <-worker.done:
	case <-time.After(10 * time.Second):
		t.Fatal("job not worked")
	}
	var n int
	assert.NilError(t, pool.QueryRow(t.Context(),
		"SELECT count(*) FROM river.river_queue WHERE name = $1", queue).Scan(&n))
	assert.Equal(t, n, 1)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	assert.NilError(t, client.Stop(ctx))
}
