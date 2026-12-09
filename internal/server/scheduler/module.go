package scheduler

import (
	"github.com/gritzapp/gritz/internal/server/jobqueue"
	"github.com/gritzapp/gritz/internal/store"
	"go.uber.org/fx"
)

// Module runs the schedule loop between start and stop, with the supplied
// Config. Include it only when the scheduler is enabled.
var Module = fx.Module("scheduler",
	fx.Provide(
		New,
		// Params take the store and the job queue as the narrow interfaces the
		// tests and the e2e harness substitute.
		fx.Private,
		func(st *store.Store) Store { return st },
		func(c *jobqueue.Client) Events { return c },
	),
	// Nothing else takes the Scheduler: build it, so that its loop runs.
	fx.Invoke(func(*Scheduler) {}),
)
