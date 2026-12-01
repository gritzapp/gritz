package pagerdutyserver

import (
	"log/slog"
	"net/http"

	"github.com/gritzapp/gritz/internal/server/eventrouter"
	"github.com/gritzapp/gritz/internal/server/pubsub"
	"github.com/gritzapp/gritz/internal/store"
)

// Server handles the PagerDuty webhook route.
type Server struct {
	log       *slog.Logger
	store     *store.Store
	publisher pubsub.Publisher
}

// Options configures a Server.
type Options struct {
	Log       *slog.Logger
	Store     *store.Store
	Publisher pubsub.Publisher
}

// New returns a new Server.
func New(opts Options) *Server {
	log := opts.Log
	if log == nil {
		log = slog.Default()
	}
	return &Server{log: log, store: opts.Store, publisher: opts.Publisher}
}

// WebhookHandler returns the HTTP handler for PagerDuty v3 webhooks.
func (s *Server) WebhookHandler() http.Handler {
	return &WebhookHandler{
		Router: &eventrouter.Router{Log: s.log, Store: s.store, Publisher: s.publisher, Registry: eventrouter.DefaultSchemaRegistry},
		Store:  s.store,
	}
}
