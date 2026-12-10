package server

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"

	"github.com/google/uuid"
	"github.com/gritzapp/gritz/internal/auth/apiauth"
	"github.com/gritzapp/gritz/internal/auth/authscope"
	"github.com/gritzapp/gritz/internal/auth/oauthflow"
	"github.com/gritzapp/gritz/internal/model"
	"github.com/gritzapp/gritz/internal/server/notifyserver"
	"github.com/gritzapp/gritz/internal/server/pubsub"
	"github.com/gritzapp/gritz/internal/server/shellserver"
	"github.com/gritzapp/gritz/internal/store"
	"go.uber.org/fx"
)

// Module provides the store's user resolver, key validator and session
// store, as the interfaces auth, OAuth, notifications and the shell relay
// take, and the Server from the supplied Config.
var Module = fx.Module("server",
	fx.Provide(
		fx.Annotate(NewStoreUserResolver,
			fx.As(fx.Self()),
			fx.As(new(apiauth.UserResolver)),
			fx.As(new(oauthflow.OrgResolver)),
			fx.As(new(notifyserver.OrgResolver)),
			fx.As(new(shellserver.OrgResolver)),
		),
		fx.Annotate(NewStoreKeyValidator, fx.As(new(apiauth.KeyValidator))),
		fx.Annotate(func(s *store.Store) *store.Store { return s }, fx.As(new(apiauth.SessionStore))),
		New,
	),
)

// DevUserModule provisions the --no-auth dev user, which every
// unauthenticated request acts as, and its xat_dev key, when the app is
// built. Include it only when the supplied apiauth.Config has a DevUser.
var DevUserModule = fx.Module("devuser",
	fx.Invoke(func(ctx context.Context, cfg apiauth.Config, resolver *StoreUserResolver, st *store.Store) error {
		slog.Warn("SSO authentication disabled, using dev user")
		user, err := resolver.Provision(ctx, cfg.DevUser)
		if err != nil {
			return fmt.Errorf("failed to provision dev user: %w", err)
		}
		// Provision a fixed dev API key so a local runner can authenticate
		// against the --no-auth server (the dev-user bypass only applies to
		// requests with no auth header, but the runner always sends a key).
		// keys.token_hash is UNIQUE, so on every restart after the first this
		// is a duplicate-key no-op — that is the idempotency mechanism.
		if err := st.CreateKey(ctx, nil, &model.Key{
			ID:        uuid.NewString(),
			Name:      "dev-runner",
			TokenHash: apiauth.HashKey("xat_dev"),
			OrgID:     user.DefaultOrgID,
			Scopes:    authscope.Admin(),
		}); err != nil {
			slog.Warn("failed to provision dev API key", "err", err)
		}
		return nil
	}),
)

// HTTPModule serves the Server on Config.Addr between start and stop. List it
// last, so that the server stops taking requests before anything else stops,
// and its shell sessions are cleaned up while the database is still open.
var HTTPModule = fx.Module("http",
	fx.Invoke(func(lc fx.Lifecycle, sd fx.Shutdowner, cfg Config, srv *Server, sub pubsub.Subscriber) {
		httpServer := &http.Server{Addr: cfg.Addr, Handler: srv.Handler()}
		// Shutdown waits for every request to finish, and an SSE stream
		// otherwise only ends when the pubsub stops, after this hook. Ending
		// the subscriptions ends the streams, and one that opens later fails
		// to subscribe.
		httpServer.RegisterOnShutdown(sub.CloseAll)
		lc.Append(fx.Hook{
			OnStart: func(ctx context.Context) error {
				// Listen here rather than in Serve's goroutine, so that an
				// address in use fails the start.
				ln, err := new(net.ListenConfig).Listen(ctx, "tcp", cfg.Addr)
				if err != nil {
					return fmt.Errorf("server error: %w", err)
				}
				slog.Info("starting server", "addr", cfg.Addr)
				go func() {
					if err := httpServer.Serve(ln); !errors.Is(err, http.ErrServerClosed) {
						slog.Error("server error", "err", err)
						if err := sd.Shutdown(fx.ExitCode(1)); err != nil {
							slog.Error("shutdown error", "err", err)
						}
					}
				}()
				return nil
			},
			OnStop: func(ctx context.Context) error {
				slog.Info("shutdown signal received")
				err := httpServer.Shutdown(ctx)
				// Shutdown doesn't track the shell legs' hijacked WebSocket
				// connections, so tear the sessions down here. Close returns
				// once each one's OnClose has cleared its task's
				// shell_session, so the task's next start runs the agent
				// instead of serving a shell for a session that is gone.
				srv.shell.Close()
				return err
			},
		})
	}),
)
