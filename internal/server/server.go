package server

import (
	"cmp"
	"context"
	"crypto/ed25519"
	"log/slog"
	"net/http"

	"connectrpc.com/connect"
	"connectrpc.com/otelconnect"
	"github.com/gritzapp/gritz/internal/auth/apiauth"
	"github.com/gritzapp/gritz/internal/auth/oauthflow"
	"github.com/gritzapp/gritz/internal/compat"
	"github.com/gritzapp/gritz/internal/proto/gritz/v1/gritzv1connect"
	"github.com/gritzapp/gritz/internal/server/a2aserver"
	"github.com/gritzapp/gritz/internal/server/a2aservice"
	"github.com/gritzapp/gritz/internal/server/agentservice"
	"github.com/gritzapp/gritz/internal/server/apibadge"
	"github.com/gritzapp/gritz/internal/server/apiserver"
	"github.com/gritzapp/gritz/internal/server/atlassianserver"
	"github.com/gritzapp/gritz/internal/server/customserver"
	"github.com/gritzapp/gritz/internal/server/eventrouter"
	"github.com/gritzapp/gritz/internal/server/githubserver"
	"github.com/gritzapp/gritz/internal/server/jobqueue"

	// Registers the gritz source's link and event types.
	_ "github.com/gritzapp/gritz/internal/server/gritzevents"
	"github.com/gritzapp/gritz/internal/server/mcpserver"
	"github.com/gritzapp/gritz/internal/server/notifyserver"
	"github.com/gritzapp/gritz/internal/server/pagerdutyserver"
	"github.com/gritzapp/gritz/internal/server/pubsub"
	"github.com/gritzapp/gritz/internal/server/shellserver"
	"github.com/gritzapp/gritz/internal/server/taskservice"
	"github.com/gritzapp/gritz/internal/shell"
	"github.com/gritzapp/gritz/internal/shell/shellrelay"
	"github.com/gritzapp/gritz/internal/store"
	"github.com/gritzapp/gritz/internal/x/otelx"
	"github.com/justinas/alice"
	"go.uber.org/fx"
)

type Server struct {
	log       *slog.Logger
	api       gritzv1connect.GritzServiceHandler
	auth      *apiauth.Auth
	github    *githubserver.Server
	atlassian *atlassianserver.Server
	custom    *customserver.Server
	pagerduty *pagerdutyserver.Server
	baseURL   string
	oauth     *oauthflow.Auth
	cors      bool
	notify    *notifyserver.Server
	shell     *shellserver.Registry
	store     *store.Store
	a2a       *a2aserver.Server
}

// Params are the Server's dependencies. GitHub, Atlassian and OAuth are
// optional: the Server registers their routes only when they are set.
type Params struct {
	fx.In

	Config    Config
	Log       *slog.Logger `optional:"true"`
	Store     *store.Store
	Auth      *apiauth.Auth
	GitHub    *githubserver.Server    `optional:"true"`
	Atlassian *atlassianserver.Server `optional:"true"`
	Custom    *customserver.Server
	PagerDuty *pagerdutyserver.Server
	A2A       *a2aserver.Server
	A2ATasks  *a2aservice.Service
	OAuth     *oauthflow.Auth `optional:"true"`
	Publisher pubsub.Publisher
	Tasks     *taskservice.Service
	Agents    *agentservice.Service
	// Router plans TestEvent's dry run.
	Router *eventrouter.Router
	// Routing routes TestEvent's fire and FireSchedule, with the outcome
	// hooks.
	Routing *jobqueue.Routing
	Notify  *notifyserver.Server
	AppKey  ed25519.PrivateKey
	// OrgResolver authorizes cookie-authenticated (browser) operators on the
	// shell attach leg, the same way it does for the SSE stream.
	OrgResolver shellserver.OrgResolver
	// Wrap, when set, wraps the RPC implementation behind the Connect
	// interceptors and the MCP endpoint, so callers are authenticated before
	// it runs. Tests use it to mock RPCs.
	Wrap WrapAPI `optional:"true"`
}

// Config is the Server's settings.
type Config struct {
	// Addr is the address HTTPModule listens on.
	Addr string
	// BaseURL is the server's public URL.
	BaseURL string
	// CORS enables permissive CORS headers.
	CORS bool
	// MaxOrgsPerUser caps the orgs a user can be a member of.
	MaxOrgsPerUser int
}

// WrapAPI wraps the RPC implementation.
type WrapAPI func(gritzv1connect.GritzServiceHandler) gritzv1connect.GritzServiceHandler

func New(params Params) *Server {
	log := cmp.Or(params.Log, slog.Default())
	shell := shellserver.New(shellserver.Options{
		Log:              log,
		EstablishTimeout: shellrelay.DefaultEstablishTimeout,
		IdleTimeout:      shellrelay.DefaultIdleTimeout,
		// When a debug-shell rendezvous tears down, clear the task's
		// shell_session so a later restart of that task boots the agent rather
		// than another shell. Best effort: log a warning on error, never fail
		// teardown on it.
		OnClose: func(session string, orgID int64) {
			err := params.Tasks.InTx(context.Background(), func(tx *taskservice.Tx) error {
				return tx.ClearShellSession(context.Background(), session, orgID)
			})
			if err != nil {
				log.Warn("failed to clear shell_session", "session", session, "org", orgID, "err", err)
			}
		},
		OrgResolver: params.OrgResolver,
	})
	apiOpts := apiserver.Options{
		Log:            log,
		Store:          params.Store,
		BaseURL:        params.Config.BaseURL,
		Publisher:      params.Publisher,
		Tasks:          params.Tasks,
		Agents:         params.Agents,
		Atlassian:      params.Atlassian,
		PagerDuty:      params.PagerDuty,
		AppKey:         params.AppKey,
		Shells:         shell,
		MaxOrgsPerUser: params.Config.MaxOrgsPerUser,
		Router:         params.Router,
		Routing:        params.Routing,
		A2A:            params.A2ATasks,
	}
	// Only populate GitHub when configured: assigning a typed-nil
	// *githubserver.Server into the interface field would make
	// apiserver's s.github != nil ("configured") check spuriously true.
	if params.GitHub != nil {
		apiOpts.GitHub = params.GitHub
	}
	var api gritzv1connect.GritzServiceHandler = apiserver.New(apiOpts)
	if params.Wrap != nil {
		api = params.Wrap(api)
	}
	return &Server{
		log:       log,
		api:       api,
		auth:      params.Auth,
		github:    params.GitHub,
		atlassian: params.Atlassian,
		custom:    params.Custom,
		pagerduty: params.PagerDuty,
		baseURL:   params.Config.BaseURL,
		oauth:     params.OAuth,
		cors:      params.Config.CORS,
		notify:    params.Notify,
		shell:     shell,
		store:     params.Store,
		a2a:       params.A2A,
	}
}

func (s *Server) Handler() http.Handler {
	mux := otelx.NewMux("gritz")
	// Health check for load balancers (public)
	mux.Handle("GET /healthz", HealthHandler(s.log, s.store))
	// shields.io endpoint badge for a task (public)
	mux.Handle(apibadge.Route, apibadge.Handler())
	// App JWT token endpoint (cookie-authenticated)
	mux.Handle("/auth/token", alice.New(s.auth.CheckAuth()).Then(s.auth.HandleToken()))
	// Auth routes (login, callback, logout)
	mux.Handle("/auth/", s.auth.Handler())
	// Connect RPC API (protected)
	// HTTP middleware checks auth and attaches UserInfo to context
	// Connect interceptor enforces auth with proper RPC error responses
	otelInterceptor, err := otelconnect.NewInterceptor()
	if err != nil {
		s.log.Error("failed to create otelconnect interceptor", "err", err)
	}
	path, handler := gritzv1connect.NewGritzServiceHandler(s.api,
		connect.WithInterceptors(otelInterceptor, RequestContextInterceptor(), compat.ServerInterceptor(), apiauth.RequireUserInterceptor(), apiauth.ObservabilityInterceptor()),
	)
	mux.Handle(path, alice.New(s.auth.CheckAuth()).Then(handler))
	// SSE endpoint (protected)
	if s.notify != nil {
		mux.Handle("/events", alice.New(checkCompat, s.auth.CheckAuth()).Then(s.notify.Handler()))
	}
	// GitHub App routes (conditionally registered)
	if s.github != nil {
		link := s.github.OAuthLink()
		mux.Handle("/github/login", alice.New(s.auth.RequireAuth()).ThenFunc(link.HandleLogin))
		mux.Handle("/github/callback", alice.New(s.auth.RequireAuth()).ThenFunc(link.HandleCallback))
		mux.Handle("/webhook/github", s.github.WebhookHandler())
	}
	// Atlassian OAuth routes (conditionally registered)
	if s.atlassian != nil {
		link := s.atlassian.OAuthLink()
		mux.Handle("/atlassian/login", alice.New(s.auth.RequireAuth()).ThenFunc(link.HandleLogin))
		mux.Handle("/atlassian/callback", alice.New(s.auth.RequireAuth()).ThenFunc(link.HandleCallback))
		mux.Handle("/webhook/atlassian", s.atlassian.WebhookHandler())
	}
	// PagerDuty webhooks (public: each delivery is signed with a secret the
	// org stored)
	mux.Handle("POST /webhook/pagerduty", s.pagerduty.WebhookHandler())
	// Custom event routes (Bearer auth only: no cookie session, no login
	// redirect; conditionally registered)
	if s.custom != nil {
		mux.Handle("POST /webhook/custom", alice.New(s.auth.RequireBearerAuth()).Then(s.custom.WebhookHandler()))
	}
	// OAuth 2.1 endpoints (public, conditionally registered)
	if s.oauth != nil {
		mux.HandleFunc("/.well-known/oauth-authorization-server", s.oauth.HandleMetadata)
		mux.HandleFunc("/.well-known/oauth-protected-resource", s.oauth.HandleResourceMetadata)
		mux.HandleFunc("/oauth/register", s.oauth.HandleRegister)
		mux.HandleFunc("/oauth/authorize", s.oauth.HandleAuthorize)
		mux.HandleFunc("/oauth/token", s.oauth.HandleToken)
	}
	// Shell rendezvous relay (step 2 of the driver reverse shell, #1113).
	// The driver leg rides Bearer auth with its task token. The operator (attach)
	// leg serves two clients: the CLI with a Bearer token whose org claim must
	// match the session's owning org, and the browser with a same-origin
	// WebSocket that carries only the cookie session (no Authorization header).
	// So the attach route mirrors the /events SSE wiring — CheckAuth() populates
	// the caller but does not redirect, so an unauthenticated WebSocket gets a
	// clean pre-upgrade 401 rather than a 302 to the login page.
	mux.Handle(shell.DriverRoute, alice.New(checkCompat, s.auth.RequireAuth()).Then(s.shell.DriverHandler()))
	mux.Handle(shell.AttachRoute, alice.New(checkCompat, s.auth.CheckAuth()).Then(s.shell.AttachHandler()))
	// MCP endpoint: an OAuth protected resource, so a request without a valid
	// Bearer token gets a 401 whose WWW-Authenticate challenge points the MCP
	// client at the protected resource metadata, not a login redirect.
	resourceAuth := s.auth.RequireResourceAuth(s.baseURL + "/.well-known/oauth-protected-resource")
	mux.Handle("/mcp", alice.New(resourceAuth).Then(mcpserver.Handler(s.api)))
	// A2A endpoint: the agent card is public, since a client reads it before
	// it has a token; the JSON-RPC route is a protected resource like /mcp.
	mux.Handle(a2aserver.CardRoute, s.a2a.CardHandler())
	mux.Handle(a2aserver.Route, alice.New(resourceAuth).Then(s.a2a.Handler()))
	// React UI (SPA with client-side routing, protected by cookie auth)
	mux.Handle("/ui/", http.StripPrefix("/ui", s.auth.RequireAuth()(WebUI())))
	mux.Handle("/", http.RedirectHandler("/ui/", http.StatusFound))
	return mux.Handler(s.handleCORS)
}

// handleCORS adds permissive CORS headers to all responses when CORS is enabled.
func (s *Server) handleCORS(next http.Handler) http.Handler {
	if !s.cors {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, MCP-Protocol-Version, A2A-Version")
		w.Header().Set("Access-Control-Expose-Headers", "Traceresponse")
		if r.Method == http.MethodOptions {
			return
		}
		next.ServeHTTP(w, r)
	})
}

// checkCompat answers 400 with compat.Check's message to a request from a
// gritz client the server no longer accepts. It guards the routes outside the
// Connect API that gritz binaries call, and runs before any SSE stream or
// WebSocket upgrade starts so the client can read the response.
func checkCompat(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := compat.Check(r.Header); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		next.ServeHTTP(w, r)
	})
}
