package scheduler

import (
	"cmp"

	"github.com/gritzapp/gritz/internal/server/jobqueue"
	"github.com/gritzapp/gritz/internal/store"
	"go.uber.org/fx"
)

// Module registers the Scheduler as the worker of a tick job that the job
// queue's client inserts every Config.Interval. Include it only when the
// scheduler is enabled.
var Module = fx.Module("scheduler",
	fx.Provide(
		New,
		// Params take the store and the job queue as the narrow interfaces the
		// tests and the e2e harness substitute.
		fx.Private,
		func(st *store.Store) Store { return st },
		func(c *jobqueue.Client) Events { return c },
	),
	fx.Invoke(func(c *jobqueue.Client, cfg Config, s *Scheduler) {
		c.AddPeriodicWorker(cmp.Or(cfg.Interval, DefaultInterval), TickArgs{}, s)
	}),
)
