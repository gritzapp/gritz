package a2aserver

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"

	"github.com/a2aproject/a2a-go/v2/a2a"
	"github.com/a2aproject/a2a-go/v2/a2asrv"
	"github.com/google/uuid"
	"github.com/gritzapp/gritz/internal/auth/apiauth"
	"github.com/gritzapp/gritz/internal/auth/authscope"
	"github.com/gritzapp/gritz/internal/model"
	"github.com/gritzapp/gritz/internal/server/a2aservice"
	"github.com/gritzapp/gritz/internal/x/a2ax"
	"github.com/jackc/pgx/v5"
)

// maxRequestBytes caps the size of a JSON-RPC request.
const maxRequestBytes = 1 << 20

// methodScopes are the scopes the methods that do something need. The other
// methods return an error to anyone.
var methodScopes = map[string][]string{
	"SendMessage": authscope.OpEventCreate,
	"CancelTask":  authscope.OpEventCreate,
	"GetTask":     authscope.OpEventRead,
}

// Handler serves the JSON-RPC endpoint. It must be mounted on Route behind
// apiauth's RequireResourceAuth.
func (s *Server) Handler() http.Handler {
	return http.HandlerFunc(s.serveRPC)
}

// CardHandler serves the agent card. It must be mounted on CardRoute, and is
// public.
func (s *Server) CardHandler() http.Handler {
	return http.HandlerFunc(s.serveCard)
}

// publishedAgent returns the agent the request's path names in orgID, or nil
// when it isn't published over A2A: the ID is unknown, the agent is deleted
// or in another org, or it has A2A off.
func (s *Server) publishedAgent(r *http.Request, orgID int64) (*model.Agent, error) {
	agentID, err := strconv.ParseInt(r.PathValue("agent"), 10, 64)
	if err != nil {
		return nil, nil
	}
	agent, err := s.store.GetAgent(r.Context(), nil, orgID, agentID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !agent.A2A {
		return nil, nil
	}
	return agent, nil
}

func (s *Server) serveCard(w http.ResponseWriter, r *http.Request) {
	orgID, err := strconv.ParseInt(r.PathValue("org"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	agent, err := s.publishedAgent(r, orgID)
	if err != nil {
		s.log.ErrorContext(r.Context(), "failed to load agent", "org_id", orgID, "err", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	if agent == nil {
		http.NotFound(w, r)
		return
	}
	a2asrv.NewStaticAgentCardHandler(s.card(orgID, agent)).ServeHTTP(w, r)
}

// serveRPC answers 404 for an agent that isn't published to the caller and
// 403 for a method the caller's scopes don't allow, as HTTP statuses, before
// the SDK's JSON-RPC handler sees the request: from inside it, either would
// become a JSON-RPC error.
func (s *Server) serveRPC(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	caller := apiauth.MustCaller(ctx)
	// A key or a token is bound to one org: another org's agents don't
	// exist for the caller.
	orgID, err := strconv.ParseInt(r.PathValue("org"), 10, 64)
	if err != nil || orgID != caller.OrgID {
		http.NotFound(w, r)
		return
	}
	agent, err := s.publishedAgent(r, orgID)
	if err != nil {
		s.log.ErrorContext(ctx, "failed to load agent", "org_id", orgID, "err", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	if agent == nil {
		http.NotFound(w, r)
		return
	}

	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxRequestBytes))
	if err != nil {
		if errors.As(err, new(*http.MaxBytesError)) {
			http.Error(w, "request too large", http.StatusRequestEntityTooLarge)
		} else {
			http.Error(w, "failed to read request", http.StatusBadRequest)
		}
		return
	}
	// A body this can't read as a request is left to the SDK, which answers
	// it with the JSON-RPC error.
	var req struct {
		Method string `json:"method"`
	}
	if json.Unmarshal(body, &req) == nil {
		if op, ok := methodScopes[req.Method]; ok && !caller.Scopes.Allow(op) {
			http.Error(w, "permission denied", http.StatusForbidden)
			return
		}
	}
	r.Body = io.NopCloser(bytes.NewReader(body))

	// The intercepted handler checks the request's A2A-Version against the
	// one the JSON-RPC handler serves, and the sanitizer logs any error that
	// isn't an A2A error and answers it as an internal one.
	a2asrv.NewJSONRPCHandler(&a2asrv.InterceptedHandler{
		Handler:      &requestHandler{s: s, agent: agent},
		Interceptors: []a2asrv.CallInterceptor{a2asrv.NewErrorSanitizer()},
		Logger:       s.log.With("org_id", orgID, "agent_id", agent.ID),
	}).ServeHTTP(w, r)
}

// requestHandler serves SendMessage, GetTask and CancelTask for one
// published agent. They return an *a2a.Error for anything the client gets
// wrong; any other error is an internal one.
type requestHandler struct {
	// UnimplementedHandler answers the methods the endpoint doesn't support.
	a2ax.UnimplementedHandler

	s     *Server
	agent *model.Agent
}

var _ a2asrv.RequestHandler = (*requestHandler)(nil)

// GetTask returns the a2atask.
func (h *requestHandler) GetTask(ctx context.Context, req *a2a.GetTaskRequest) (*a2a.Task, error) {
	id, err := taskID(req.ID)
	if err != nil {
		return nil, err
	}
	t, err := h.s.a2a.Get(ctx, h.agent, id)
	if err != nil {
		return nil, toError(err)
	}
	return h.s.toTask(t), nil
}

// SendMessage hands a client's message to the a2a service: to the a2atask it
// names, to a new a2atask on the gritz task whose context ID it names, or to
// a new a2atask on a new gritz task.
func (h *requestHandler) SendMessage(ctx context.Context, req *a2a.SendMessageRequest) (a2a.SendMessageResult, error) {
	m := req.Message
	switch {
	case m == nil:
		return nil, a2a.NewError(a2a.ErrInvalidParams, "message is required")
	case m.ID == "":
		return nil, a2a.NewError(a2a.ErrInvalidParams, "message.messageId is required")
	case m.Role != a2a.MessageRoleUser:
		return nil, a2a.NewError(a2a.ErrInvalidParams, "message.role must be "+a2a.MessageRoleUser.String())
	}
	text, err := a2ax.Text(m.Parts)
	if err != nil {
		return nil, err
	}
	msg := a2aservice.Message{ContextID: m.ContextID, Text: text}
	if m.TaskID != "" {
		if msg.TaskID, err = taskID(m.TaskID); err != nil {
			return nil, err
		}
	}
	t, err := h.s.a2a.Send(ctx, h.agent, msg)
	switch {
	case errors.Is(err, a2aservice.ErrTerminal):
		return nil, a2a.NewError(a2a.ErrUnsupportedOperation, "task is in a terminal state and cannot accept messages")
	case err != nil:
		return nil, toError(err)
	}
	return h.s.toTask(t), nil
}

// CancelTask cancels the a2atask.
func (h *requestHandler) CancelTask(ctx context.Context, req *a2a.CancelTaskRequest) (*a2a.Task, error) {
	id, err := taskID(req.ID)
	if err != nil {
		return nil, err
	}
	t, err := h.s.a2a.Get(ctx, h.agent, id)
	if err != nil {
		return nil, toError(err)
	}
	t, err = h.s.a2a.Cancel(ctx, t)
	switch {
	case errors.Is(err, a2aservice.ErrTerminal):
		return nil, a2a.ErrTaskNotCancelable
	case err != nil:
		return nil, toError(err)
	}
	return h.s.toTask(t), nil
}

// taskID parses a client's task ID. One that isn't a UUID names no a2atask,
// and neither does the nil UUID, which a2aservice.Message reads as none.
func taskID(raw a2a.TaskID) (uuid.UUID, error) {
	id, err := uuid.Parse(string(raw))
	if err != nil || id == uuid.Nil {
		return uuid.Nil, a2a.ErrTaskNotFound
	}
	return id, nil
}

// toError maps the a2a service's errors to A2A errors. Any other error is
// returned as is, for the sanitizer to log and answer as an internal one.
func toError(err error) error {
	switch {
	case errors.Is(err, a2aservice.ErrNotFound):
		return a2a.ErrTaskNotFound
	// A2A has no error for a context a message can't go to: each is an
	// invalid parameter that says why.
	case errors.Is(err, a2aservice.ErrContextNotFound):
		return a2a.NewError(a2a.ErrInvalidParams, "message.contextId is not a known context: leave it out to start a new one")
	case errors.Is(err, a2aservice.ErrContextArchived):
		return a2a.NewError(a2a.ErrInvalidParams, "message.contextId is the context of an archived task, which takes no more messages")
	case errors.Is(err, a2aservice.ErrContextAgent):
		return a2a.NewError(a2a.ErrInvalidParams, "message.contextId is a context of another agent: send the message to that agent's endpoint")
	case errors.Is(err, a2aservice.ErrContextMismatch):
		return a2a.NewError(a2a.ErrInvalidParams, "message.contextId is not the task's context")
	}
	return err
}

// wireStates maps an a2atask's state to its A2A TaskState.
var wireStates = map[model.A2ATaskState]a2a.TaskState{
	model.A2ATaskStateWorking:       a2a.TaskStateWorking,
	model.A2ATaskStateInputRequired: a2a.TaskStateInputRequired,
	model.A2ATaskStateCompleted:     a2a.TaskStateCompleted,
	model.A2ATaskStateFailed:        a2a.TaskStateFailed,
	model.A2ATaskStateCanceled:      a2a.TaskStateCanceled,
	model.A2ATaskStateRejected:      a2a.TaskStateRejected,
}

// taskURLKey is the key of an A2A task's metadata that holds the web UI URL
// of the gritz task responsible for it.
const taskURLKey = "gritz_task_url"

// toTask returns t as a client sees it: its status message, while it has
// one, as an agent message of its context and task, and its gritz task's URL
// in its metadata. Its history and artifacts are always empty.
func (s *Server) toTask(t *model.A2ATask) *a2a.Task {
	state, ok := wireStates[t.State]
	if !ok {
		panic("a2aserver: a2atask " + t.ID.String() + " in unknown state " + string(t.State))
	}
	updated := t.UpdatedAt
	task := &a2a.Task{
		ID:        a2a.TaskID(t.ID.String()),
		ContextID: t.ContextID,
		Status:    a2a.TaskStatus{State: state, Timestamp: &updated},
		Metadata:  map[string]any{taskURLKey: model.TaskURL(s.cfg.BaseURL, t.TaskID, t.OrgID)},
	}
	if t.StatusMessage != "" {
		task.Status.Message = &a2a.Message{
			ID:        t.StatusMessageID.String(),
			ContextID: t.ContextID,
			TaskID:    task.ID,
			Role:      a2a.MessageRoleAgent,
			Parts:     a2a.ContentParts{a2a.NewTextPart(t.StatusMessage)},
		}
	}
	return task
}
