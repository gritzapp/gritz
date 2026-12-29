package archiver

import (
	"github.com/gritzapp/gritz/internal/server/jobqueue"
	"go.uber.org/fx"
)

// Module registers the Archiver as the worker of a tick job that the job
// queue's client inserts every Config.Interval. Include it only when the
// archiver is enabled.
var Module = fx.Module("archiver",
	fx.Provide(New),
	fx.Invoke(func(c *jobqueue.Client, a *Archiver) {
		c.AddWorker(a)
		c.AddPeriodicJob(a.PeriodicJob())
	}),
)
