// Package customserver accepts events of an org's custom event types and
// routes them like the built-in GitHub and Atlassian events.
package customserver

import (
	"cmp"
	"log/slog"
	"net/http"

	"github.com/gritzapp/gritz/internal/server/eventrouter"
	"github.com/gritzapp/gritz/internal/server/taskservice"
	"github.com/gritzapp/gritz/internal/store"
)

// Server handles the custom event webhook route.
type Server struct {
	log   *slog.Logger
	store *store.Store
	tasks *taskservice.Service
}

// Options configures a Server.
type Options struct {
	Log   *slog.Logger
	Store *store.Store
	Tasks *taskservice.Service
}

// New returns a new Server.
func New(opts Options) *Server {
	return &Server{
		log:   cmp.Or(opts.Log, slog.Default()),
		store: opts.Store,
		tasks: opts.Tasks,
	}
}

// WebhookHandler returns the HTTP handler for custom events. A custom source
// has no channel back to the sender, so its router has no OnRouteOutcome: the
// response's routed count is the sender's feedback.
func (s *Server) WebhookHandler() http.Handler {
	return &WebhookHandler{
		Router: &eventrouter.Sync{
			Router: &eventrouter.Router{Log: s.log, Store: s.store, Registry: eventrouter.DefaultSchemaRegistry},
			Tasks:  s.tasks,
		},
		Store: s.store,
	}
}
