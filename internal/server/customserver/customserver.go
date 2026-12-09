// Package customserver accepts events of an org's custom event types and
// routes them like the built-in GitHub and Atlassian events.
package customserver

import (
	"cmp"
	"log/slog"
	"net/http"

	"github.com/gritzapp/gritz/internal/server/jobqueue"
	"github.com/gritzapp/gritz/internal/store"
	"go.uber.org/fx"
)

// Server handles the custom event webhook route.
type Server struct {
	log   *slog.Logger
	store *store.Store
	jobs  *jobqueue.Client
}

// Params configures a Server.
type Params struct {
	fx.In

	Log   *slog.Logger `optional:"true"`
	Store *store.Store
	Jobs  *jobqueue.Client
}

// New returns a new Server.
func New(params Params) *Server {
	return &Server{
		log:   cmp.Or(params.Log, slog.Default()),
		store: params.Store,
		jobs:  params.Jobs,
	}
}

// WebhookHandler returns the HTTP handler for custom events.
func (s *Server) WebhookHandler() http.Handler {
	return &WebhookHandler{Events: s.jobs, Store: s.store}
}
