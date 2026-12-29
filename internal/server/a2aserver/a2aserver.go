// Package a2aserver serves gritz agents to A2A clients. A2A messages and
// cancels arrive as external events of source a2a, about the context they
// belong to, and reach tasks through the agents' triggers and link kinds.
package a2aserver

import (
	"cmp"
	"log/slog"

	"github.com/gritzapp/gritz/internal/server/jobqueue"
	"github.com/gritzapp/gritz/internal/server/taskservice"
	"github.com/gritzapp/gritz/internal/store"
	"go.uber.org/fx"
)

// Source is the event source of A2A messages and cancels.
const Source = "a2a"

// LinkTypeContext is the link type of an A2A context's URN.
const LinkTypeContext = "a2a.context"

// Event types set on model.InputEvent.Type.
const (
	EventTypeMessage = "message"
	EventTypeCancel  = "cancel"
)

// Route is the mux pattern of the JSON-RPC endpoint.
const Route = "POST /a2a/{org}/{agent}"

// CardRoute is the mux pattern of the agent card.
const CardRoute = "GET /a2a/{org}/{agent}/.well-known/agent-card.json"

// Module provides the Server from the supplied Config.
var Module = fx.Module("a2aserver", fx.Provide(New))

// Config is the Server's settings.
type Config struct {
	// BaseURL is the server's public URL, for the card.
	BaseURL string
	// OAuth is whether the card offers the OAuth scheme: set when the server
	// serves the OAuth routes.
	OAuth bool
}

// Params are the dependencies of a Server.
type Params struct {
	fx.In

	Config  Config
	Log     *slog.Logger `optional:"true"`
	Store   *store.Store
	Tasks   *taskservice.Service
	Routing *jobqueue.Routing
}

// Server serves the A2A endpoint and owns the a2a_tasks table.
type Server struct {
	cfg     Config
	log     *slog.Logger
	store   *store.Store
	tasks   *taskservice.Service
	routing *jobqueue.Routing
}

// New returns a new Server.
func New(params Params) *Server {
	return &Server{
		cfg:     params.Config,
		log:     cmp.Or(params.Log, slog.With("component", "a2aserver")),
		store:   params.Store,
		tasks:   params.Tasks,
		routing: params.Routing,
	}
}
