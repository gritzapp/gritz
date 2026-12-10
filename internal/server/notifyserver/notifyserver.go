// Package notifyserver serves the SSE endpoint that fans out
// pubsub notifications to connected clients.
//
//go:generate go tool moq -out org_resolver_moq_test.go . OrgResolver
package notifyserver

import (
	"cmp"
	"context"
	"log/slog"
	"net/http"

	"github.com/gritzapp/gritz/internal/server/pubsub"
	"go.uber.org/fx"
)

// OrgResolver validates that a user can subscribe to the requested org and
// returns the resolved org id (e.g. the user's default if 0 was passed).
type OrgResolver interface {
	ResolveOrg(ctx context.Context, userID string, orgID int64) (int64, error)
}

// Server handles SSE subscriptions backed by a pubsub.Subscriber.
type Server struct {
	log         *slog.Logger
	subscriber  pubsub.Subscriber
	orgResolver OrgResolver

	// closing is closed by Close, ending every stream.
	closing chan struct{}
}

// Params configures a Server.
type Params struct {
	fx.In

	Log         *slog.Logger `optional:"true"`
	Subscriber  pubsub.Subscriber
	OrgResolver OrgResolver
}

// New returns a new Server.
func New(params Params) *Server {
	return &Server{
		log:         cmp.Or(params.Log, slog.Default()),
		subscriber:  params.Subscriber,
		orgResolver: params.OrgResolver,
		closing:     make(chan struct{}),
	}
}

// Close ends every current and later stream, so that a server shutting down
// doesn't wait on them; clients reconnect and resync. Call it once.
func (s *Server) Close() {
	close(s.closing)
}

// Handler returns the Server-Sent Events HTTP handler. The caller is
// responsible for wrapping it with authentication middleware that populates
// apiauth.UserInfo in the request context.
func (s *Server) Handler() http.Handler {
	return http.HandlerFunc(s.handleSSE)
}
