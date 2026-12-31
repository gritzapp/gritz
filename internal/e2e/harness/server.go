package harness

import (
	"crypto/ed25519"
	"reflect"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/gritzapp/gritz/internal/auth/apiauth"
	"github.com/gritzapp/gritz/internal/auth/authscope"
	"github.com/gritzapp/gritz/internal/compat"
	"github.com/gritzapp/gritz/internal/gritzclient"
	"github.com/gritzapp/gritz/internal/model"
	gritzv1 "github.com/gritzapp/gritz/internal/proto/gritz/v1"
	"github.com/gritzapp/gritz/internal/proto/gritz/v1/gritzv1connect"
	"github.com/gritzapp/gritz/internal/server/jobqueue"
	"github.com/gritzapp/gritz/internal/server/jobqueue/testjobqueue"
	"github.com/gritzapp/gritz/internal/server/taskservice"
	"github.com/gritzapp/gritz/internal/store"
	"github.com/gritzapp/gritz/internal/store/teststore"
)

// The handler and client interfaces share their methods, so a ClientMock can
// stand in for the server's RPC implementation.
var _ gritzv1connect.GritzServiceHandler = (*gritzclient.ClientMock)(nil)

// Server is the harness's API server.
type Server struct {
	// URL is the server's base URL.
	URL string
	// Store is the server's store. It is an escape hatch only: use it to
	// arrange or assert state that no RPC can reach, and say why in a comment
	// where it is used. The call under test never goes through it.
	Store *store.Store

	t       *testing.T
	appKey  ed25519.PrivateKey
	tasks   *taskservice.Service
	timeout time.Duration
	mock    atomic.Pointer[gritzclient.ClientMock]
	// routes works the route jobs of the server's orgs.
	routes *jobqueue.Worker
	// deliveries works the delivery jobs of the server's orgs.
	deliveries *jobqueue.DeliverWorker
	// jobs enqueues the scheduler's events and lists the route and delivery
	// jobs drainEvents waits on.
	jobs *jobqueue.Client
}

// Client returns a client that calls the server with token.
func (s *Server) Client(token string) gritzclient.Client {
	return gritzclient.New(gritzclient.Options{Component: compat.CLI, BaseURL: s.URL, TokenSource: gritzclient.StaticToken(token)})
}

// CreateOrg creates an org with its own user, and registers the harness's
// workspace in it.
func (s *Server) CreateOrg() *Org {
	s.t.Helper()
	return s.createOrg(true)
}

// createOrg creates an org with its own user, registering the harness's
// workspace in it if register is set.
func (s *Server) createOrg(register bool) *Org {
	s.t.Helper()
	org := teststore.CreateOrg(s.t, s.Store, nil)
	user, err := s.Store.GetUser(s.t.Context(), nil, org.UserID)
	if err != nil {
		s.t.Fatal(err)
	}
	return s.newOrg(org.OrgID, user.ID, user.Email, register)
}

// newOrg returns the handle of org id, owned by the user ownerID, with a
// runner key, and registers the harness's workspace in it if register is set.
// The harness's runner registers it in the org it serves.
func (s *Server) newOrg(id int64, ownerID, ownerEmail string, register bool) *Org {
	s.t.Helper()
	owner := &Member{
		UserID: ownerID,
		Email:  ownerEmail,
		Client: s.Client(s.userToken(ownerID, id)),
	}
	o := &Org{
		ID:     id,
		Owner:  owner,
		Client: owner.Client,
		server: s,
	}
	testjobqueue.HandleRoutes(s.t, id, s.routes)
	testjobqueue.HandleDeliveries(s.t, id, s.deliveries)
	_, o.runnerKey = s.createKey(o.ID, "e2e-runner", authscope.Admin())
	o.runner = s.Client(o.runnerKey)
	if register {
		// Registered as the runner does on startup, so CreateTask finds the
		// workspace in an org no runner serves.
		o.RegisterWorkspaces(&gritzv1.RegisterWorkspacesRequest{
			RunnerId:   DefaultRunner,
			Workspaces: []*gritzv1.RegisteredWorkspace{{Name: DefaultWorkspace}},
		})
		o.createDefaultAgent(nil, nil)
	}
	return o
}

// createDefaultAgent creates the org's DefaultAgent with variables and
// features, once DefaultWorkspace is registered on DefaultRunner.
func (o *Org) createDefaultAgent(variables map[string]string, features []string) {
	o.server.t.Helper()
	o.DefaultAgent = o.CreateAgent(&gritzv1.CreateAgentRequest{Agent: &gritzv1.Agent{
		Name:      "default",
		Workspace: DefaultWorkspace,
		Runner:    DefaultRunner,
		Variables: variables,
		Features:  features,
	}})
}

// Mock installs m, replacing any previous mock: calls go to m's non-nil
// <Method>Func fields, and every method left nil goes to the real server.
// Mock(nil) removes it.
func (s *Server) Mock(m *gritzclient.ClientMock) {
	s.mock.Store(m)
}

// userToken returns the app JWT /auth/token issues the web UI for userID
// acting in orgID. A key would not do: keys carry no user.
func (s *Server) userToken(userID string, orgID int64) string {
	s.t.Helper()
	token, err := apiauth.SignAppToken(s.appKey, apiauth.NewAppClaims(&apiauth.UserInfo{ID: userID, OrgID: orgID}))
	if err != nil {
		s.t.Fatal(err)
	}
	return token
}

// createKey creates an xat_ key in orgID, as the --no-auth bootstrap does, and
// returns its id and raw token.
func (s *Server) createKey(orgID int64, name string, scopes authscope.Scopes) (string, string) {
	s.t.Helper()
	token, err := apiauth.GenerateKey()
	if err != nil {
		s.t.Fatal(err)
	}
	id := uuid.NewString()
	if err := s.Store.CreateKey(s.t.Context(), nil, &model.Key{
		ID:        id,
		Name:      name,
		TokenHash: apiauth.HashKey(token),
		OrgID:     orgID,
		Scopes:    scopes,
	}); err != nil {
		s.t.Fatal(err)
	}
	return id, token
}

// route wraps the server's RPC implementation: each call goes to the installed
// mock's method when its <Method>Func is set, and to real otherwise. It sits
// behind the auth and observability interceptors. It isn't an interceptor
// itself because an interceptor would have to wrap the mock's message in a
// *connect.Response[Res], and Res is only known by reflection.
func (s *Server) route(real gritzv1connect.GritzServiceHandler) gritzv1connect.GritzServiceHandler {
	router := &gritzclient.ClientMock{}
	fields := reflect.ValueOf(router).Elem()
	methods := reflect.TypeFor[gritzv1connect.GritzServiceHandler]()
	for i := range methods.NumMethod() {
		name := methods.Method(i).Name
		field := fields.FieldByName(name + "Func")
		if !field.IsValid() {
			panic("e2e: ClientMock has no " + name + "Func; regenerate client_moq.go")
		}
		realMethod := reflect.ValueOf(real).MethodByName(name)
		field.Set(reflect.MakeFunc(field.Type(), func(args []reflect.Value) []reflect.Value {
			if m := s.mock.Load(); m != nil && !reflect.ValueOf(m).Elem().FieldByName(name+"Func").IsNil() {
				return reflect.ValueOf(m).MethodByName(name).Call(args)
			}
			return realMethod.Call(args)
		}))
	}
	return router
}
