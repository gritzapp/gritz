// Package customserver accepts events of an org's custom event types and
// routes them like the built-in GitHub and Atlassian events.
package customserver

import (
	"cmp"
	"log/slog"
	"net/http"

	"github.com/gritzapp/gritz/internal/server/jobqueue"
	"github.com/gritzapp/gritz/internal/store"
)

// Server handles the custom event webhook route.
type Server struct {
	log   *slog.Logger
	store *store.Store
	jobs  *jobqueue.Client
}

// Options configures a Server.
type Options struct {
	Log   *slog.Logger
	Store *store.Store
	Jobs  *jobqueue.Client
}

// New returns a new Server.
func New(opts Options) *Server {
	return &Server{
		log:   cmp.Or(opts.Log, slog.Default()),
		store: opts.Store,
		jobs:  opts.Jobs,
	}
}

// WebhookHandler returns the HTTP handler for custom events.
func (s *Server) WebhookHandler() http.Handler {
	return &WebhookHandler{Events: s.jobs, Store: s.store}
}
