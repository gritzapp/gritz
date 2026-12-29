package a2aserver

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"iter"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/a2aproject/a2a-go/v2/a2a"
	"github.com/a2aproject/a2a-go/v2/a2asrv"
	"github.com/google/uuid"
	"github.com/gritzapp/gritz/internal/auth/apiauth"
	"github.com/gritzapp/gritz/internal/auth/authscope"
	"github.com/gritzapp/gritz/internal/model"
	"github.com/gritzapp/gritz/internal/server/eventrouter"
	"github.com/gritzapp/gritz/internal/server/taskservice"
	"github.com/jackc/pgx/v5"
)

// maxRequestBytes caps the size of a JSON-RPC request.
const maxRequestBytes = 1 << 20

// Status messages and event texts the server writes.
const (
	noTaskMessage = "no gritz task accepted the message"
	cancelText    = "The A2A client canceled this A2A task. Stop working on it: it can no longer be updated."
)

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
// or in another org, or it has no a2a:message trigger.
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
	if !slices.ContainsFunc(agent.Triggers, func(t model.AgentTrigger) bool {
		return t.Source == Source && t.Type == EventTypeMessage
	}) {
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

// requestHandler serves the A2A methods for one published agent. Methods
// return an *a2a.Error for anything the client gets wrong; any other error
// is an internal one.
type requestHandler struct {
	s     *Server
	agent *model.Agent
}

var _ a2asrv.RequestHandler = (*requestHandler)(nil)

// GetTask returns the a2atask, read without a lock.
func (h *requestHandler) GetTask(ctx context.Context, req *a2a.GetTaskRequest) (*a2a.Task, error) {
	t, err := h.load(ctx, req.ID)
	if err != nil {
		return nil, err
	}
	return toTask(t), nil
}

// SendMessage routes a client's message: to a new a2atask in its context, or
// to the a2atask it names.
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
	text, err := messageText(m.Parts)
	if err != nil {
		return nil, err
	}
	var t *model.A2ATask
	if m.TaskID == "" {
		t, err = h.newTask(ctx, m.ContextID, text)
	} else {
		t, err = h.continueTask(ctx, m, text)
	}
	if err != nil {
		return nil, err
	}
	return toTask(t), nil
}

// messageText returns the text of a message's parts, joined with blank lines.
// Only text parts are supported.
func messageText(parts a2a.ContentParts) (string, error) {
	if len(parts) == 0 {
		return "", a2a.NewError(a2a.ErrInvalidParams, "message.parts is required")
	}
	var texts []string
	for _, part := range parts {
		// A null part decodes to nil.
		if part == nil {
			return "", a2a.NewError(a2a.ErrInvalidParams, "message.parts has a null part")
		}
		text, ok := part.Content.(a2a.Text)
		if !ok {
			return "", a2a.NewError(a2a.ErrUnsupportedContentType, "only text parts are supported")
		}
		texts = append(texts, string(text))
	}
	return strings.Join(texts, "\n\n"), nil
}

// newTask creates an a2atask in the context, or a new one when contextID is
// empty, and routes the message to it. The a2atask is failed from the start
// when no task accepted the message.
func (h *requestHandler) newTask(ctx context.Context, contextID, text string) (*model.A2ATask, error) {
	if contextID == "" {
		contextID = a2a.NewContextID()
	} else if !contextIDPattern.MatchString(contextID) {
		return nil, a2a.NewError(a2a.ErrInvalidParams, "message.contextId must match "+contextIDPattern.String())
	}
	t := &model.A2ATask{
		ID:        uuid.New(),
		OrgID:     h.agent.OrgID,
		AgentID:   h.agent.ID,
		ContextID: contextID,
		State:     model.A2ATaskStateWorking,
	}
	err := h.s.tasks.InTx(ctx, func(tx *taskservice.Tx) error {
		o, err := h.s.routing.RouteTx(ctx, tx, h.agent.OrgID, event(t, EventTypeMessage, "A2A message", text))
		if err != nil {
			return err
		}
		taskID, err := h.s.responsible(ctx, tx, o, 0)
		if err != nil {
			return err
		}
		if taskID == 0 {
			t.SetState(model.A2ATaskStateFailed, noTaskMessage)
		} else {
			t.SetTask(taskID)
		}
		return h.s.store.CreateA2ATask(ctx, tx.SQL(), t)
	})
	if err != nil {
		return nil, err
	}
	return t, nil
}

// continueTask routes the message to the a2atask m names, and resumes it. If
// no task accepts the message, nothing is written.
func (h *requestHandler) continueTask(ctx context.Context, m *a2a.Message, text string) (*model.A2ATask, error) {
	t, err := h.load(ctx, m.TaskID)
	if err != nil {
		return nil, err
	}
	if t.State.IsTerminal() {
		return nil, errTerminalMessage()
	}
	if m.ContextID != "" && m.ContextID != t.ContextID {
		return nil, a2a.NewError(a2a.ErrInvalidParams, "message.contextId is not the task's context")
	}
	err = h.s.tasks.InTx(ctx, func(tx *taskservice.Tx) error {
		o, err := h.s.routing.RouteTx(ctx, tx, h.agent.OrgID, event(t, EventTypeMessage, "A2A message", text))
		if err != nil {
			return err
		}
		// The a2atask may have turned terminal since it was read: check it
		// again under its lock, and roll the routing back if it did.
		t, err = h.s.store.GetA2ATaskForUpdate(ctx, tx.SQL(), t.ID, t.OrgID)
		if err != nil {
			return err
		}
		if t.State.IsTerminal() {
			return errTerminalMessage()
		}
		taskID, err := h.s.responsible(ctx, tx, o, t.TaskID)
		if err != nil {
			return err
		}
		if taskID == 0 {
			return a2a.NewError(a2a.ErrInternalError, noTaskMessage)
		}
		t.Resume()
		t.SetTask(taskID)
		return h.s.store.UpdateA2ATask(ctx, tx.SQL(), t)
	})
	if err != nil {
		return nil, err
	}
	return t, nil
}

func errTerminalMessage() error {
	return a2a.NewError(a2a.ErrUnsupportedOperation, "task is in a terminal state and cannot accept messages")
}

// CancelTask cancels the a2atask and routes a cancel event to its context.
// A cancel that reaches no task still cancels the a2atask.
func (h *requestHandler) CancelTask(ctx context.Context, req *a2a.CancelTaskRequest) (*a2a.Task, error) {
	t, err := h.load(ctx, req.ID)
	if err != nil {
		return nil, err
	}
	if t.State.IsTerminal() {
		return nil, a2a.ErrTaskNotCancelable
	}
	err = h.s.tasks.InTx(ctx, func(tx *taskservice.Tx) error {
		if _, err := h.s.routing.RouteTx(ctx, tx, h.agent.OrgID, event(t, EventTypeCancel, "A2A cancel", cancelText)); err != nil {
			return err
		}
		// As in continueTask: check again under the lock.
		t, err = h.s.store.GetA2ATaskForUpdate(ctx, tx.SQL(), t.ID, t.OrgID)
		if err != nil {
			return err
		}
		if t.State.IsTerminal() {
			return a2a.ErrTaskNotCancelable
		}
		t.SetState(model.A2ATaskStateCanceled, "")
		return h.s.store.UpdateA2ATask(ctx, tx.SQL(), t)
	})
	if err != nil {
		return nil, err
	}
	return toTask(t), nil
}

// ListTasks is not supported.
func (h *requestHandler) ListTasks(context.Context, *a2a.ListTasksRequest) (*a2a.ListTasksResponse, error) {
	return nil, a2a.ErrUnsupportedOperation
}

// SendStreamingMessage is not supported.
func (h *requestHandler) SendStreamingMessage(context.Context, *a2a.SendMessageRequest) iter.Seq2[a2a.Event, error] {
	return unsupportedStream
}

// SubscribeToTask is not supported.
func (h *requestHandler) SubscribeToTask(context.Context, *a2a.SubscribeToTaskRequest) iter.Seq2[a2a.Event, error] {
	return unsupportedStream
}

func unsupportedStream(yield func(a2a.Event, error) bool) {
	yield(nil, a2a.ErrUnsupportedOperation)
}

// GetTaskPushConfig is not supported.
func (h *requestHandler) GetTaskPushConfig(context.Context, *a2a.GetTaskPushConfigRequest) (*a2a.PushConfig, error) {
	return nil, a2a.ErrPushNotificationNotSupported
}

// ListTaskPushConfigs is not supported.
func (h *requestHandler) ListTaskPushConfigs(context.Context, *a2a.ListTaskPushConfigRequest) (*a2a.ListTaskPushConfigResponse, error) {
	return nil, a2a.ErrPushNotificationNotSupported
}

// CreateTaskPushConfig is not supported.
func (h *requestHandler) CreateTaskPushConfig(context.Context, *a2a.PushConfig) (*a2a.PushConfig, error) {
	return nil, a2a.ErrPushNotificationNotSupported
}

// DeleteTaskPushConfig is not supported.
func (h *requestHandler) DeleteTaskPushConfig(context.Context, *a2a.DeleteTaskPushConfigRequest) error {
	return a2a.ErrPushNotificationNotSupported
}

// GetExtendedAgentCard is not supported: the agent has no extended card.
func (h *requestHandler) GetExtendedAgentCard(context.Context, *a2a.GetExtendedAgentCardRequest) (*a2a.AgentCard, error) {
	return nil, a2a.ErrExtendedCardNotConfigured
}

// load reads the agent's a2atask by ID, without a lock. An ID that isn't a
// UUID, or names no a2atask of the agent, is not found.
func (h *requestHandler) load(ctx context.Context, rawID a2a.TaskID) (*model.A2ATask, error) {
	id, err := uuid.Parse(string(rawID))
	if err != nil {
		return nil, a2a.ErrTaskNotFound
	}
	t, err := h.s.store.GetA2ATask(ctx, nil, id, h.agent.OrgID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, a2a.ErrTaskNotFound
	}
	if err != nil {
		return nil, err
	}
	if t.AgentID != h.agent.ID {
		return nil, a2a.ErrTaskNotFound
	}
	return t, nil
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

// toTask returns t as a client sees it: its status message, while it has
// one, as an agent message of its context and task. Its history and
// artifacts are always empty.
func toTask(t *model.A2ATask) *a2a.Task {
	state, ok := wireStates[t.State]
	if !ok {
		panic("a2aserver: a2atask " + t.ID.String() + " in unknown state " + string(t.State))
	}
	updated := t.UpdatedAt
	task := &a2a.Task{
		ID:        a2a.TaskID(t.ID.String()),
		ContextID: t.ContextID,
		Status:    a2a.TaskStatus{State: state, Timestamp: &updated},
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

// event returns the event of type typ about the a2atask t, for its context.
// It carries no actor, so only public triggers and link kind entries admit
// it, and only t's agent's triggers are considered.
func event(t *model.A2ATask, typ, description, data string) model.InputEvent {
	return model.InputEvent{
		Source:      Source,
		Type:        typ,
		Description: description,
		Data:        data,
		URL:         t.ContextURL(),
		Details: map[string]string{
			"a2a_task_id": t.ID.String(),
			"context_id":  t.ContextID,
		},
		AgentID: t.AgentID,
	}
}

// responsible returns the task a routed message makes responsible for an
// a2atask whose responsible task is current (0 for none): the task a trigger
// created; otherwise current, if the event was delivered to it; otherwise the
// lowest-ID task it was delivered to. It returns 0 when the event reached no
// task. A task archived since the plan isn't a candidate: the route holds
// the row locks of the tasks it delivered to, so what is read here holds
// until the transaction ends.
func (s *Server) responsible(ctx context.Context, tx *taskservice.Tx, o eventrouter.RouteOutcome, current int64) (int64, error) {
	for _, m := range o.Triggers {
		if m.TaskID != 0 {
			return m.TaskID, nil
		}
	}
	var lowest int64
	// Deliveries are in ascending task ID.
	for _, d := range o.Deliveries {
		if d.EventID == 0 {
			continue
		}
		task, err := s.store.GetTask(ctx, tx.SQL(), d.TaskID, d.OrgID)
		if err != nil {
			return 0, fmt.Errorf("get delivered task %d: %w", d.TaskID, err)
		}
		if task.Archived {
			continue
		}
		if d.TaskID == current {
			return current, nil
		}
		if lowest == 0 {
			lowest = d.TaskID
		}
	}
	return lowest, nil
}
