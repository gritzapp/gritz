package apiserver

import (
	"cmp"
	"context"
	"crypto/ed25519"
	"errors"
	"log/slog"

	"connectrpc.com/connect"
	"github.com/gritzapp/gritz/internal/auth/apiauth"
	"github.com/gritzapp/gritz/internal/model"
	gritzv1 "github.com/gritzapp/gritz/internal/proto/gritz/v1"
	"github.com/gritzapp/gritz/internal/proto/gritz/v1/gritzv1connect"
	"github.com/gritzapp/gritz/internal/protoconv"
	"github.com/gritzapp/gritz/internal/server/a2aservice"
	"github.com/gritzapp/gritz/internal/server/agentservice"
	"github.com/gritzapp/gritz/internal/server/atlassianserver"
	"github.com/gritzapp/gritz/internal/server/eventrouter"
	"github.com/gritzapp/gritz/internal/server/jobqueue"
	"github.com/gritzapp/gritz/internal/server/pagerdutyserver"
	"github.com/gritzapp/gritz/internal/server/pubsub"
	"github.com/gritzapp/gritz/internal/server/taskservice"
	"github.com/gritzapp/gritz/internal/store"
	"github.com/gritzapp/gritz/internal/version"
	"github.com/gritzapp/gritz/internal/x/slicex"
)

//go:generate go tool moq -out github_moq_test.go . GithubServer

// GithubServer is the subset of *githubserver.Server the apiserver depends on.
// It is an interface so LinkGitHubInstallation's membership check can be mocked
// in tests without a real GitHub App.
type GithubServer interface {
	AppInstallURL() string
	VerifyInstallationAccess(ctx context.Context, installationID int64, user *model.User) error
}

type Server struct {
	gritzv1connect.UnimplementedGritzServiceHandler
	log       *slog.Logger
	store     *store.Store
	baseURL   string
	publisher pubsub.Publisher
	atlassian *atlassianserver.Server
	pagerduty *pagerdutyserver.Server
	github    GithubServer
	// appKey signs the app JWTs minted by CreateTaskToken; it is the same key the
	// auth layer uses for every other app JWT, so the minted token verifies on the
	// normal VerifyAppToken path.
	appKey ed25519.PrivateKey
	// shells registers debug-shell rendezvous sessions for OpenShell. May be nil
	// in tests that don't exercise OpenShell.
	shells ShellRegistry
	// router runs the shared read-only matcher (Router.Plan) for TestEvent's
	// dry-run path. May be nil in tests that don't exercise TestEvent; the
	// handler errors if it's called without one.
	router *eventrouter.Router
	// routing routes TestEvent's fire and FireSchedule in a transaction of
	// their own, running the same outcome hooks as the event queue.
	routing *jobqueue.Routing
	// tasks makes task changes.
	tasks *taskservice.Service
	// agents makes agent changes.
	agents *agentservice.Service
	// a2a makes a2atask changes.
	a2a *a2aservice.Service
	// maxOrgsPerUser caps the orgs a user can be a member of. CreateOrg and
	// AddOrgMember refuse to add a membership beyond it.
	maxOrgsPerUser int
}

// ShellRegistry registers a debug-shell rendezvous session so the driver and
// operator legs can meet on the relay. Backed by *shellserver.Registry in
// production; an interface here keeps apiserver testable without the relay.
type ShellRegistry interface {
	Seed(id string, orgID, taskID int64) error
}

type Options struct {
	Log       *slog.Logger
	Store     *store.Store
	BaseURL   string
	Publisher pubsub.Publisher
	Atlassian *atlassianserver.Server
	PagerDuty *pagerdutyserver.Server
	GitHub    GithubServer
	AppKey    ed25519.PrivateKey
	Shells    ShellRegistry
	Router    *eventrouter.Router
	Routing   *jobqueue.Routing
	Tasks     *taskservice.Service
	Agents    *agentservice.Service
	A2A       *a2aservice.Service
	// MaxOrgsPerUser defaults to DefaultMaxOrgsPerUser when zero.
	MaxOrgsPerUser int
}

// DefaultMaxOrgsPerUser is the default cap on the orgs a user can be a member of.
const DefaultMaxOrgsPerUser = 20

func New(opts Options) *Server {
	return &Server{
		log:            cmp.Or(opts.Log, slog.Default()),
		store:          opts.Store,
		baseURL:        opts.BaseURL,
		publisher:      opts.Publisher,
		atlassian:      opts.Atlassian,
		pagerduty:      opts.PagerDuty,
		github:         opts.GitHub,
		appKey:         opts.AppKey,
		shells:         opts.Shells,
		router:         opts.Router,
		routing:        opts.Routing,
		tasks:          opts.Tasks,
		agents:         opts.Agents,
		a2a:            opts.A2A,
		maxOrgsPerUser: cmp.Or(opts.MaxOrgsPerUser, DefaultMaxOrgsPerUser),
	}
}

func (s *Server) publish(n model.Notification) {
	if n.Ignore {
		return
	}
	if s.publisher == nil {
		return
	}
	if err := s.publisher.Publish(context.Background(), n); err != nil {
		s.log.Warn("failed to publish notification", "err", err, "type", n.Type, "resources", n.Resources)
	}
}

func (s *Server) Ping(ctx context.Context, req *gritzv1.PingRequest) (*gritzv1.PingResponse, error) {
	return &gritzv1.PingResponse{
		Version: version.String(),
	}, nil
}

// GetCaller returns the org the request is authenticated against. It reads no
// user, so it serves every kind of caller, API keys included.
func (s *Server) GetCaller(ctx context.Context, req *gritzv1.GetCallerRequest) (*gritzv1.GetCallerResponse, error) {
	caller := apiauth.MustCaller(ctx)
	org, err := s.store.GetOrg(ctx, nil, caller.OrgID)
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, err)
	}
	return &gritzv1.GetCallerResponse{Org: protoconv.OrgToProto(org)}, nil
}

func (s *Server) GetProfile(ctx context.Context, req *gritzv1.GetProfileRequest) (*gritzv1.GetProfileResponse, error) {
	u := apiauth.Caller(ctx)
	if u == nil {
		return nil, connect.NewError(connect.CodeUnauthenticated, errors.New("not authenticated"))
	}
	orgs, err := s.store.ListOrgsByMember(ctx, nil, u.ID)
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, err)
	}
	user, err := s.store.GetUser(ctx, nil, u.ID)
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, err)
	}
	return &gritzv1.GetProfileResponse{
		Profile: &gritzv1.Profile{
			Id:    u.ID,
			Email: u.Email,
			Name:  u.Name,
		},
		DefaultOrgId:     user.DefaultOrgID,
		GithubAccount:    protoconv.UserToGitHubAccountProto(user),
		AtlassianAccount: protoconv.UserToAtlassianAccountProto(user),
		Orgs:             slicex.Map(orgs, protoconv.OrgToProto),
	}, nil
}
