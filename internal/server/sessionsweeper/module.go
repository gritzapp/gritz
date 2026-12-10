package sessionsweeper

import (
	"github.com/gritzapp/gritz/internal/server/jobqueue"
	"go.uber.org/fx"
)

// Module registers the Sweeper as the worker of a tick job that the job
// queue's client inserts every Interval. Include it only when SSO auth is on:
// under --no-auth no session is ever stored.
var Module = fx.Module("sessionsweeper",
	fx.Provide(New),
	fx.Invoke(func(c *jobqueue.Client, s *Sweeper) {
		c.AddWorker(s)
		c.AddPeriodicJob(s.PeriodicJob())
	}),
)
