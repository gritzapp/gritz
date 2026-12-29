package a2aserver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"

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

// ProtocolVersion is the A2A version the endpoint speaks, the only value of
// the A2A-Version header it accepts.
const ProtocolVersion = "1.0"

// VersionHeader is the header, or query parameter, a client names its A2A
// version in.
const VersionHeader = "A2A-Version"

// Status messages and event texts the server writes.
const (
	noTaskMessage = "no gritz task accepted the message"
	cancelText    = "The A2A client canceled this A2A task. Stop working on it: it can no longer be updated."
)

// errForbidden reports that the caller's scopes don't allow the method.
var errForbidden = errors.New("permission denied")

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
	writeJSON(w, s.card(orgID, agent))
}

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
		writeResponse(w, nil, nil, jsonrpcError(CodeParseError, "Invalid JSON payload"))
		return
	}
	var req Request
	if err := json.Unmarshal(body, &req); err != nil {
		var syntax *json.SyntaxError
		if errors.As(err, &syntax) {
			writeResponse(w, nil, nil, jsonrpcError(CodeParseError, "Invalid JSON payload"))
		} else {
			writeResponse(w, nil, nil, jsonrpcError(CodeInvalidRequest, "Request payload validation error"))
		}
		return
	}
	if req.JSONRPC != "2.0" || req.Method == "" || len(req.ID) == 0 {
		writeResponse(w, req.ID, nil, jsonrpcError(CodeInvalidRequest, "Request payload validation error"))
		return
	}
	// A2A treats a request without a version as 0.3.
	version := r.Header.Get(VersionHeader)
	if version == "" {
		version = r.URL.Query().Get(VersionHeader)
	}
	if version != ProtocolVersion {
		writeResponse(w, req.ID, nil, a2aError(CodeVersionNotSupported, "VERSION_NOT_SUPPORTED",
			fmt.Sprintf("A2A version %q is not supported; send %s: %s", version, VersionHeader, ProtocolVersion)))
		return
	}

	result, err := s.call(ctx, caller, agent, req)
	var rpcErr *Error
	switch {
	case errors.Is(err, errForbidden):
		http.Error(w, "permission denied", http.StatusForbidden)
	case errors.As(err, &rpcErr):
		writeResponse(w, req.ID, nil, rpcErr)
	case err != nil:
		s.log.ErrorContext(ctx, "a2a request failed", "org_id", orgID, "agent_id", agent.ID, "method", req.Method, "err", err)
		writeResponse(w, req.ID, nil, jsonrpcError(CodeInternalError, "Internal error"))
	default:
		writeResponse(w, req.ID, result, nil)
	}
}

// call runs the request's method for the caller on agent. It returns an
// *Error for an A2A or JSON-RPC error, errForbidden when the caller's scopes
// don't allow the method, and any other error for an internal one.
func (s *Server) call(ctx context.Context, caller *apiauth.UserInfo, agent *model.Agent, req Request) (any, error) {
	switch req.Method {
	case "SendMessage":
		var p SendMessageRequest
		if err := authorize(caller, authscope.OpEventCreate, req.Params, &p); err != nil {
			return nil, err
		}
		return s.sendMessage(ctx, agent, p)
	case "GetTask":
		var p GetTaskRequest
		if err := authorize(caller, authscope.OpEventRead, req.Params, &p); err != nil {
			return nil, err
		}
		t, err := s.load(ctx, agent, p.ID)
		if err != nil {
			return nil, err
		}
		return toTask(t), nil
	case "CancelTask":
		var p CancelTaskRequest
		if err := authorize(caller, authscope.OpEventCreate, req.Params, &p); err != nil {
			return nil, err
		}
		return s.cancelTask(ctx, agent, p)
	case "SendStreamingMessage", "SubscribeToTask", "ListTasks":
		return nil, errUnsupportedOperation(req.Method + " is not supported")
	case "CreateTaskPushNotificationConfig", "GetTaskPushNotificationConfig",
		"ListTaskPushNotificationConfigs", "DeleteTaskPushNotificationConfig":
		return nil, a2aError(CodePushNotificationNotSupported, "PUSH_NOTIFICATION_NOT_SUPPORTED", "Push notifications are not supported")
	case "GetExtendedAgentCard":
		return nil, a2aError(CodeExtendedAgentCardNotConfig, "EXTENDED_AGENT_CARD_NOT_CONFIGURED", "The agent has no extended agent card")
	default:
		return nil, jsonrpcError(CodeMethodNotFound, "Method not found")
	}
}

// authorize checks the caller holds op and decodes params into p.
func authorize(caller *apiauth.UserInfo, op []string, params json.RawMessage, p any) error {
	if !caller.Scopes.Allow(op) {
		return errForbidden
	}
	if err := json.Unmarshal(params, p); err != nil {
		return jsonrpcError(CodeInvalidParams, "Invalid parameters: "+err.Error())
	}
	return nil
}

// sendMessage routes a client's message: to a new a2atask in its context, or
// to the a2atask it names.
func (s *Server) sendMessage(ctx context.Context, agent *model.Agent, p SendMessageRequest) (SendMessageResponse, error) {
	m := p.Message
	switch {
	case m == nil:
		return SendMessageResponse{}, jsonrpcError(CodeInvalidParams, "Invalid parameters: message is required")
	case m.MessageID == "":
		return SendMessageResponse{}, jsonrpcError(CodeInvalidParams, "Invalid parameters: message.messageId is required")
	case m.Role != RoleUser:
		return SendMessageResponse{}, jsonrpcError(CodeInvalidParams, "Invalid parameters: message.role must be "+RoleUser)
	}
	text, err := messageText(m.Parts)
	if err != nil {
		return SendMessageResponse{}, err
	}
	var t *model.A2ATask
	if m.TaskID == "" {
		t, err = s.newTask(ctx, agent, m.ContextID, text)
	} else {
		t, err = s.continueTask(ctx, agent, m, text)
	}
	if err != nil {
		return SendMessageResponse{}, err
	}
	return SendMessageResponse{Task: toTask(t)}, nil
}

// messageText returns the text of a message's parts, joined with blank lines.
// Only text parts are supported.
func messageText(parts []Part) (string, error) {
	if len(parts) == 0 {
		return "", jsonrpcError(CodeInvalidParams, "Invalid parameters: message.parts is required")
	}
	var texts []string
	for _, part := range parts {
		if part.Raw != nil || part.URL != nil || part.Data != nil {
			return "", a2aError(CodeContentTypeNotSupported, "CONTENT_TYPE_NOT_SUPPORTED", "Only text parts are supported")
		}
		if part.Text == nil {
			return "", jsonrpcError(CodeInvalidParams, "Invalid parameters: a part has no content")
		}
		texts = append(texts, *part.Text)
	}
	return strings.Join(texts, "\n\n"), nil
}

// newTask creates an a2atask in the context, or a new one when contextID is
// empty, and routes the message to it. The a2atask is failed from the start
// when no task accepted the message.
func (s *Server) newTask(ctx context.Context, agent *model.Agent, contextID, text string) (*model.A2ATask, error) {
	if contextID == "" {
		contextID = uuid.NewString()
	} else if !contextIDPattern.MatchString(contextID) {
		return nil, jsonrpcError(CodeInvalidParams, "Invalid parameters: message.contextId must match "+contextIDPattern.String())
	}
	t := &model.A2ATask{
		ID:        uuid.New(),
		OrgID:     agent.OrgID,
		AgentID:   agent.ID,
		ContextID: contextID,
		State:     model.A2ATaskStateWorking,
	}
	err := s.tasks.InTx(ctx, func(tx *taskservice.Tx) error {
		o, err := s.routing.RouteTx(ctx, tx, agent.OrgID, event(t, EventTypeMessage, "A2A message", text))
		if err != nil {
			return err
		}
		taskID, err := s.responsible(ctx, tx, o, 0)
		if err != nil {
			return err
		}
		if taskID == 0 {
			t.SetState(model.A2ATaskStateFailed, noTaskMessage)
		} else {
			t.SetTask(taskID)
		}
		return s.store.CreateA2ATask(ctx, tx.SQL(), t)
	})
	if err != nil {
		return nil, err
	}
	return t, nil
}

// continueTask routes the message to the a2atask m names, and resumes it. If
// no task accepts the message, nothing is written.
func (s *Server) continueTask(ctx context.Context, agent *model.Agent, m *Message, text string) (*model.A2ATask, error) {
	t, err := s.load(ctx, agent, m.TaskID)
	if err != nil {
		return nil, err
	}
	if t.State.IsTerminal() {
		return nil, errTerminalMessage()
	}
	if m.ContextID != "" && m.ContextID != t.ContextID {
		return nil, jsonrpcError(CodeInvalidParams, "Invalid parameters: message.contextId is not the task's context")
	}
	err = s.tasks.InTx(ctx, func(tx *taskservice.Tx) error {
		o, err := s.routing.RouteTx(ctx, tx, agent.OrgID, event(t, EventTypeMessage, "A2A message", text))
		if err != nil {
			return err
		}
		// The a2atask may have turned terminal since it was read: check it
		// again under its lock, and roll the routing back if it did.
		t, err = s.store.GetA2ATaskForUpdate(ctx, tx.SQL(), t.ID, t.OrgID)
		if err != nil {
			return err
		}
		if t.State.IsTerminal() {
			return errTerminalMessage()
		}
		taskID, err := s.responsible(ctx, tx, o, t.TaskID)
		if err != nil {
			return err
		}
		if taskID == 0 {
			return jsonrpcError(CodeInternalError, "Internal error: "+noTaskMessage)
		}
		t.Resume()
		t.SetTask(taskID)
		return s.store.UpdateA2ATask(ctx, tx.SQL(), t)
	})
	if err != nil {
		return nil, err
	}
	return t, nil
}

func errTerminalMessage() *Error {
	return errUnsupportedOperation("Task is in a terminal state and cannot accept messages")
}

// cancelTask cancels the a2atask and routes a cancel event to its context.
// A cancel that reaches no task still cancels the a2atask.
func (s *Server) cancelTask(ctx context.Context, agent *model.Agent, p CancelTaskRequest) (Task, error) {
	t, err := s.load(ctx, agent, p.ID)
	if err != nil {
		return Task{}, err
	}
	if t.State.IsTerminal() {
		return Task{}, errTaskNotCancelable()
	}
	err = s.tasks.InTx(ctx, func(tx *taskservice.Tx) error {
		if _, err := s.routing.RouteTx(ctx, tx, agent.OrgID, event(t, EventTypeCancel, "A2A cancel", cancelText)); err != nil {
			return err
		}
		// As in continueTask: check again under the lock.
		t, err = s.store.GetA2ATaskForUpdate(ctx, tx.SQL(), t.ID, t.OrgID)
		if err != nil {
			return err
		}
		if t.State.IsTerminal() {
			return errTaskNotCancelable()
		}
		t.SetState(model.A2ATaskStateCanceled, "")
		return s.store.UpdateA2ATask(ctx, tx.SQL(), t)
	})
	if err != nil {
		return Task{}, err
	}
	return toTask(t), nil
}

// load reads the agent's a2atask by ID, without a lock. An ID that isn't a
// UUID, or names no a2atask of the agent, is TaskNotFoundError.
func (s *Server) load(ctx context.Context, agent *model.Agent, rawID string) (*model.A2ATask, error) {
	id, err := uuid.Parse(rawID)
	if err != nil {
		return nil, errTaskNotFound()
	}
	t, err := s.store.GetA2ATask(ctx, nil, id, agent.OrgID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, errTaskNotFound()
	}
	if err != nil {
		return nil, err
	}
	if t.AgentID != agent.ID {
		return nil, errTaskNotFound()
	}
	return t, nil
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

// writeResponse writes a JSON-RPC response with result or rpcErr. A request
// whose ID couldn't be read is answered with a null ID.
func writeResponse(w http.ResponseWriter, id json.RawMessage, result any, rpcErr *Error) {
	if len(id) == 0 {
		id = json.RawMessage("null")
	}
	resp := Response{JSONRPC: "2.0", ID: id, Error: rpcErr}
	if rpcErr == nil {
		data, err := json.Marshal(result)
		if err != nil {
			panic(fmt.Sprintf("a2aserver: marshal result: %v", err))
		}
		resp.Result = data
	}
	writeJSON(w, resp)
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}
