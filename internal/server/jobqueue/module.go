package jobqueue

import (
	"github.com/gritzapp/gritz/internal/server/gritzevents"
	"github.com/gritzapp/gritz/internal/store"
	"go.uber.org/fx"
)

// Module provides the Routing and the route Worker, and adds the gritz
// source's outcome hook. It takes the Client from the graph: ClientModule's, or one the e2e
// harness supplies.
var Module = fx.Module("jobqueue",
	fx.Provide(
		NewRouting,
		NewWorker,
	),
	fx.Invoke(func(r *Routing, st *store.Store) { r.AddHook(gritzevents.Source, gritzevents.OutcomeHook(st)) }),
)

// ClientModule provides the Client from the supplied Config, started with the
// app and stopped softly, and registers the route Worker with it.
var ClientModule = fx.Module("jobqueue_client",
	fx.Provide(New),
	fx.Invoke(func(c *Client, w *Worker) { c.AddWorker(w) }),
)
