// Package a2aserver serves gritz agents to A2A clients: the agent card and
// the JSON-RPC endpoint. It speaks the protocol and leaves every change to
// an a2atask to a2aservice.
package a2aserver

import (
	"cmp"
	"log/slog"

	"github.com/gritzapp/gritz/internal/server/a2aservice"
	"github.com/gritzapp/gritz/internal/store"
	"go.uber.org/fx"
)

// Route is the mux pattern of the JSON-RPC endpoint.
const Route = "POST /a2a/{org}/{agent}"

// CardRoute is the mux pattern of the agent card.
const CardRoute = "GET /a2a/{org}/{agent}/.well-known/agent-card.json"

// Module provides the Server from the supplied Config.
var Module = fx.Module("a2aserver", fx.Provide(New))

// Config is the Server's settings.
type Config struct {
	// BaseURL is the server's public URL, for the card and the task URLs.
	BaseURL string
	// OAuth is whether the card offers the OAuth scheme: set when the server
	// serves the OAuth routes.
	OAuth bool
}

// Params are the dependencies of a Server.
type Params struct {
	fx.In

	Config Config
	Log    *slog.Logger `optional:"true"`
	Store  *store.Store
	A2A    *a2aservice.Service
}

// Server serves the A2A endpoint and the agent card.
type Server struct {
	cfg   Config
	log   *slog.Logger
	store *store.Store
	a2a   *a2aservice.Service
}

// New returns a new Server.
func New(params Params) *Server {
	return &Server{
		cfg:   params.Config,
		log:   cmp.Or(params.Log, slog.With("component", "a2aserver")),
		store: params.Store,
		a2a:   params.A2A,
	}
}
