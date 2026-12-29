package githubserver

import (
	"github.com/gritzapp/gritz/internal/server/jobqueue"
	"go.uber.org/fx"
)

// Module provides the GitHub server from the supplied Config, adds its
// outcome hook and registers its reaction worker. Include it only when GitHub
// is configured.
var Module = fx.Module("githubserver",
	fx.Provide(New),
	fx.Invoke(func(r *jobqueue.Routing, gh *Server) { r.AddHook(Source, gh.OutcomeHook) }),
	fx.Invoke(func(c *jobqueue.Client, gh *Server) { c.AddWorker(gh.ReactionWorker()) }),
)
