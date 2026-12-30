// Package e2e stands up gritz for one test and drives it as its users do (see
// docs/src/content/docs/proposals/implemented/e2e-harness.md).
package harness

import (
	"cmp"
	"context"
	"io"
	"log/slog"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"go.uber.org/fx"
	"go.uber.org/fx/fxtest"

	"github.com/gritzapp/gritz/internal/auth/apiauth"
	"github.com/gritzapp/gritz/internal/server"
	"github.com/gritzapp/gritz/internal/server/a2aserver"
	"github.com/gritzapp/gritz/internal/server/a2aservice"
	"github.com/gritzapp/gritz/internal/server/agentservice"
	"github.com/gritzapp/gritz/internal/server/atlassianserver"
	"github.com/gritzapp/gritz/internal/server/customserver"
	"github.com/gritzapp/gritz/internal/server/eventrouter"
	"github.com/gritzapp/gritz/internal/server/jobqueue"
	"github.com/gritzapp/gritz/internal/server/jobqueue/testjobqueue"
	"github.com/gritzapp/gritz/internal/server/notifyserver"
	"github.com/gritzapp/gritz/internal/server/pagerdutyserver"
	"github.com/gritzapp/gritz/internal/server/pubsub"
	"github.com/gritzapp/gritz/internal/server/taskservice"
	"github.com/gritzapp/gritz/internal/store/teststore"
)

// The runner and workspace CreateTask uses where its request leaves them unset.
const (
	DefaultRunner    = "e2e"
	DefaultWorkspace = "e2e"
)

// Options configures a Harness; zero values take defaults.
type Options struct {
	// Timeout bounds every wait; default 30s.
	Timeout time.Duration
	// Runner stands up h.Backend, h.Runner and h.Agent for the default org;
	// without it they are nil and the test may act as the runner with
	// Org.SubmitRunnerEvents.
	Runner *RunnerOptions
	// MaxOrgsPerUser caps the orgs a user can be a member of; the server's
	// default when zero.
	MaxOrgsPerUser int
}

// Harness is gritz for one test.
type Harness struct {
	// Server is the API server.
	Server *Server
	// Org is the default org, for tests that need only one.
	Org *Org
	// Backend is the local backend; nil unless Options.Runner.
	Backend *Backend
	// Runner is the runner serving Org; nil unless Options.Runner.
	Runner *Runner
	// Agent is the puppet agent's runs; nil unless Options.Runner.
	Agent *Agent
}

// New stands up a harness and registers its teardown with t.Cleanup.
func New(t *testing.T, opts *Options) *Harness {
	t.Helper()
	if opts == nil {
		opts = &Options{}
	}
	st := teststore.New(t)
	appKey, err := apiauth.CreateAppPrivateKey()
	if err != nil {
		t.Fatal(err)
	}
	jobs := testjobqueue.New(t)
	s := &Server{
		t:       t,
		Store:   st,
		appKey:  appKey,
		timeout: cmp.Or(opts.Timeout, 30*time.Second),
		jobs:    jobs,
	}
	// The server needs its own URL (the Atlassian webhook URL is built from
	// it); an unstarted test server has already bound its listener.
	ts := httptest.NewUnstartedServer(nil)
	t.Cleanup(ts.Close)
	baseURL := "http://" + ts.Listener.Addr().String()
	// The server's own modules, on the test's store and the process's job
	// queue client, supplied in place of their modules. The webhooks
	// enqueue their events, and the process's client routes them with this
	// harness's route worker (see testjobqueue.HandleRoutes); TestEvent fire
	// and FireSchedule route inline. Deliveries are worked the same way, by
	// this harness's delivery worker. The harness has no GitHub integration, so
	// only gritz's outcome hook.
	var srv *server.Server
	app := fxtest.New(t,
		fx.NopLogger,
		fx.Supply(
			fx.Annotate(t.Context(), fx.As(new(context.Context))),
			st,
			appKey,
			jobs,
			server.WrapAPI(s.route),
			server.Config{BaseURL: baseURL, MaxOrgsPerUser: opts.MaxOrgsPerUser},
			// A DevUser skips the OIDC discovery a real login needs. Like the
			// --no-auth dev user it holds no org and no scopes, so a request
			// without a token is authenticated but allowed nothing.
			apiauth.Config{DevUser: &apiauth.UserInfo{ID: "e2e-dev"}},
			atlassianserver.Config{BaseURL: baseURL},
			pagerdutyserver.Config{BaseURL: baseURL},
			// The harness serves no OAuth routes.
			a2aserver.Config{BaseURL: baseURL},
		),
		apiauth.Module,
		server.Module,
		pubsub.LocalModule,
		taskservice.Module,
		agentservice.Module,
		notifyserver.Module,
		eventrouter.Module,
		jobqueue.Module,
		customserver.Module,
		pagerdutyserver.Module,
		atlassianserver.Module,
		a2aservice.Module,
		a2aserver.Module,
		fx.Populate(&srv, &s.tasks, &s.routes, &s.deliveries),
	)
	app.RequireStart()
	t.Cleanup(app.RequireStop)
	ts.Config.Handler = srv.Handler()
	ts.Start()
	s.URL = ts.URL
	h := &Harness{Server: s, Org: s.createOrg(opts.Runner == nil)}
	// Cleanups run in reverse: remove the mocks; fail the runs left open; stop
	// the runner; destroy the sandboxes, killing their drivers, and remove the
	// root; close the agent's endpoint and the server.
	if opts.Runner != nil {
		log := newLog(t)
		h.Agent = newAgent(t, h.Org)
		h.Backend = newBackend(t, s.timeout, log)
		h.Runner = newRunner(t, h.Org, h.Backend, h.Agent, opts.Runner, log)
		h.Org.createDefaultAgent(opts.Runner.AgentVariables, opts.Runner.AgentFeatures)
		t.Cleanup(h.Agent.server.Close)
	}
	t.Cleanup(func() {
		s.Mock(nil)
		if h.Backend != nil {
			h.Backend.unmock()
		}
	})
	return h
}

// newLog returns a logger writing to t's output. A local backend's driver
// reapers may still log after the sandboxes are destroyed, so it drops what is
// written once the cleanup registered here has run, after the runner's and the
// backend's.
func newLog(t *testing.T) *slog.Logger {
	w := &testWriter{w: t.Output()}
	t.Cleanup(w.close)
	return slog.New(slog.NewTextHandler(w, nil))
}

type testWriter struct {
	mu     sync.Mutex
	w      io.Writer
	closed bool
}

func (w *testWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed {
		return len(p), nil
	}
	return w.w.Write(p)
}

func (w *testWriter) close() {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.closed = true
}
