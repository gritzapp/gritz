package apiserver

import (
	"context"
	"errors"
	"fmt"

	"connectrpc.com/connect"
	"github.com/google/uuid"
	"github.com/gritzapp/gritz/internal/auth/apiauth"
	"github.com/gritzapp/gritz/internal/auth/authscope"
	"github.com/gritzapp/gritz/internal/model"
	gritzv1 "github.com/gritzapp/gritz/internal/proto/gritz/v1"
	"github.com/gritzapp/gritz/internal/protoconv"
	"github.com/gritzapp/gritz/internal/server/a2aservice"
	"github.com/gritzapp/gritz/internal/store"
	"github.com/gritzapp/gritz/internal/x/pagination"
	"github.com/jackc/pgx/v5"
)

// UpdateA2ATask checks a2a_task.update on the calling task and hands the
// change to the a2a service.
func (s *Server) UpdateA2ATask(ctx context.Context, req *gritzv1.UpdateA2ATaskRequest) (*gritzv1.UpdateA2ATaskResponse, error) {
	caller := apiauth.MustCaller(ctx)
	if !caller.Scopes.AllowOp(authscope.OpA2ATaskUpdate) {
		return nil, connect.NewError(connect.CodePermissionDenied, errors.New("cannot update a2a tasks"))
	}
	if req.Message == "" {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("message is required"))
	}
	// Waiting isn't a state of the a2atask: it is a2aservice.Wait.
	waiting := req.State == gritzv1.A2ATaskState_A2A_TASK_STATE_WAITING
	var state model.A2ATaskState
	switch req.State {
	case gritzv1.A2ATaskState_A2A_TASK_STATE_COMPLETED, gritzv1.A2ATaskState_A2A_TASK_STATE_FAILED,
		gritzv1.A2ATaskState_A2A_TASK_STATE_INPUT_REQUIRED, gritzv1.A2ATaskState_A2A_TASK_STATE_REJECTED:
		state, _ = protoconv.A2ATaskStateFromProto(req.State)
	case gritzv1.A2ATaskState_A2A_TASK_STATE_WAITING:
	default:
		return nil, connect.NewError(connect.CodeInvalidArgument, fmt.Errorf("invalid state %s", req.State))
	}
	// An ID that isn't a UUID names no a2atask.
	id, err := uuid.Parse(req.A2ATaskId)
	if err != nil {
		return nil, connect.NewError(connect.CodeNotFound, a2aservice.ErrNotFound)
	}
	// The task is read for its scope attributes; the service locks it and
	// checks it again.
	task, err := s.store.GetTask(ctx, nil, req.TaskId, caller.OrgID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, connect.NewError(connect.CodeNotFound, fmt.Errorf("task %d not found", req.TaskId))
	}
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, err)
	}
	if !caller.Scopes.Allow(authscope.OpA2ATaskUpdate, task.ScopeAttr()...) {
		return nil, connect.NewError(connect.CodePermissionDenied, errors.New("cannot update a2a tasks"))
	}
	if waiting {
		err = s.a2a.Wait(ctx, caller.OrgID, task.ID, id, req.Message)
	} else {
		err = s.a2a.Update(ctx, caller.OrgID, task.ID, id, state, req.Message)
	}
	switch {
	case errors.Is(err, a2aservice.ErrNotFound):
		return nil, connect.NewError(connect.CodeNotFound, err)
	case errors.Is(err, a2aservice.ErrTerminal):
		return nil, connect.NewError(connect.CodeFailedPrecondition, err)
	case err != nil:
		return nil, connect.NewError(connect.CodeInternal, err)
	}
	s.log.InfoContext(ctx, "a2a task updated", "a2a_task_id", id, "state", req.State)
	return &gritzv1.UpdateA2ATaskResponse{}, nil
}

// GetA2ATask returns an a2atask of the caller's org.
func (s *Server) GetA2ATask(ctx context.Context, req *gritzv1.GetA2ATaskRequest) (*gritzv1.GetA2ATaskResponse, error) {
	caller := apiauth.MustCaller(ctx)
	if !caller.Scopes.Allow(authscope.OpA2ATaskRead) {
		return nil, connect.NewError(connect.CodePermissionDenied, errors.New("cannot read a2a tasks"))
	}
	// An ID that isn't a UUID names no a2atask.
	id, err := uuid.Parse(req.Id)
	if err != nil {
		return nil, connect.NewError(connect.CodeNotFound, a2aservice.ErrNotFound)
	}
	e, err := s.store.GetA2ATaskEntry(ctx, nil, id, caller.OrgID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, connect.NewError(connect.CodeNotFound, a2aservice.ErrNotFound)
	}
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, err)
	}
	return &gritzv1.GetA2ATaskResponse{A2ATask: protoconv.A2ATaskToProto(e.A2ATask, e.TaskVersion)}, nil
}

// ListA2ATasks pages through the a2atasks of the caller's org, newest first.
func (s *Server) ListA2ATasks(ctx context.Context, req *gritzv1.ListA2ATasksRequest) (*gritzv1.ListA2ATasksResponse, error) {
	caller := apiauth.MustCaller(ctx)
	if !caller.Scopes.Allow(authscope.OpA2ATaskRead) {
		return nil, connect.NewError(connect.CodePermissionDenied, errors.New("cannot list a2a tasks"))
	}
	// A context ID that isn't a UUID is no task's.
	if req.ContextId != "" {
		if _, err := uuid.Parse(req.ContextId); err != nil {
			return &gritzv1.ListA2ATasksResponse{}, nil
		}
	}
	page, err := s.store.ListA2ATasksPage(ctx, nil, store.ListA2ATasksPageParams{
		OrgID:     caller.OrgID,
		PageSize:  req.PageSize,
		PageToken: req.PageToken,
		TaskID:    req.TaskId,
		CallerID:  req.CallerTaskId,
		RelatedID: req.RelatedTaskId,
		AgentID:   req.AgentId,
		ContextID: req.ContextId,
	})
	if err != nil {
		code := connect.CodeInternal
		if errors.Is(err, pagination.ErrInvalidRequest) {
			code = connect.CodeInvalidArgument
		}
		return nil, connect.NewError(code, err)
	}
	resp := &gritzv1.ListA2ATasksResponse{NextPageToken: page.NextToken}
	for _, e := range page.Items {
		resp.A2ATasks = append(resp.A2ATasks, protoconv.A2ATaskToProto(e.A2ATask, e.TaskVersion))
	}
	return resp, nil
}

// CancelA2ATask cancels an a2atask of the caller's org through the a2a
// service, as its A2A client's CancelTask does.
func (s *Server) CancelA2ATask(ctx context.Context, req *gritzv1.CancelA2ATaskRequest) (*gritzv1.CancelA2ATaskResponse, error) {
	caller := apiauth.MustCaller(ctx)
	if !caller.Scopes.Allow(authscope.OpA2ATaskWrite) {
		return nil, connect.NewError(connect.CodePermissionDenied, errors.New("cannot cancel a2a tasks"))
	}
	// An ID that isn't a UUID names no a2atask.
	id, err := uuid.Parse(req.Id)
	if err != nil {
		return nil, connect.NewError(connect.CodeNotFound, a2aservice.ErrNotFound)
	}
	t, err := s.store.GetA2ATask(ctx, nil, id, caller.OrgID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, connect.NewError(connect.CodeNotFound, a2aservice.ErrNotFound)
	}
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, err)
	}
	t, err = s.a2a.Cancel(ctx, t)
	switch {
	case errors.Is(err, a2aservice.ErrTerminal):
		return nil, connect.NewError(connect.CodeFailedPrecondition, err)
	case err != nil:
		return nil, connect.NewError(connect.CodeInternal, err)
	}
	s.log.InfoContext(ctx, "a2a task canceled", "a2a_task_id", id)
	// A canceled a2atask isn't waiting, whatever its task's version.
	return &gritzv1.CancelA2ATaskResponse{A2ATask: protoconv.A2ATaskToProto(t, 0)}, nil
}

// callingTask checks a2a_task.call on the task taskID, which a task's token
// has for its own task only, and returns the caller. The task is read for
// its scope attributes; the service locks it and checks it again.
func (s *Server) callingTask(ctx context.Context, taskID int64) (*apiauth.UserInfo, error) {
	caller := apiauth.MustCaller(ctx)
	if !caller.Scopes.AllowOp(authscope.OpA2ATaskCall) {
		return nil, connect.NewError(connect.CodePermissionDenied, errors.New("cannot call a2a agents"))
	}
	task, err := s.store.GetTask(ctx, nil, taskID, caller.OrgID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, connect.NewError(connect.CodeNotFound, fmt.Errorf("task %d not found", taskID))
	}
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, err)
	}
	if !caller.Scopes.Allow(authscope.OpA2ATaskCall, task.ScopeAttr()...) {
		return nil, connect.NewError(connect.CodePermissionDenied, fmt.Errorf("cannot call a2a agents as task %d", task.ID))
	}
	return caller, nil
}

// ListA2AAgents lists the agents the calling task may send A2A messages to.
func (s *Server) ListA2AAgents(ctx context.Context, req *gritzv1.ListA2AAgentsRequest) (*gritzv1.ListA2AAgentsResponse, error) {
	caller, err := s.callingTask(ctx, req.TaskId)
	if err != nil {
		return nil, err
	}
	agents, err := s.a2a.Callable(ctx, caller.OrgID, req.TaskId)
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, err)
	}
	resp := &gritzv1.ListA2AAgentsResponse{}
	for _, a := range agents {
		resp.Agents = append(resp.Agents, &gritzv1.A2AAgent{Id: a.ID, Name: a.Name, Description: a.Description})
	}
	return resp, nil
}

// GetA2AAddress returns what others need to send A2A work to the calling
// task: its context ID, and its agent's endpoint and card while the agent is
// published over A2A.
func (s *Server) GetA2AAddress(ctx context.Context, req *gritzv1.GetA2AAddressRequest) (*gritzv1.GetA2AAddressResponse, error) {
	caller, err := s.callingTask(ctx, req.TaskId)
	if err != nil {
		return nil, err
	}
	task, err := s.store.GetTask(ctx, nil, req.TaskId, caller.OrgID)
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, err)
	}
	resp := &gritzv1.GetA2AAddressResponse{ContextId: task.ContextID}
	// Only an archived task's agent can be deleted, and it is published
	// nowhere.
	agent, err := s.store.GetAgent(ctx, nil, caller.OrgID, task.AgentID)
	if errors.Is(err, pgx.ErrNoRows) {
		return resp, nil
	}
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, err)
	}
	if agent.A2A {
		resp.A2A = true
		resp.Url = model.A2AURL(s.baseURL, agent.OrgID, agent.ID)
		resp.CardUrl = model.A2ACardURL(s.baseURL, agent.OrgID, agent.ID)
	}
	return resp, nil
}

// SendA2AMessage checks a2a_task.call on the calling task and hands its
// message to the a2a service, which checks what the task may send to.
func (s *Server) SendA2AMessage(ctx context.Context, req *gritzv1.SendA2AMessageRequest) (*gritzv1.SendA2AMessageResponse, error) {
	caller, err := s.callingTask(ctx, req.TaskId)
	if err != nil {
		return nil, err
	}
	if req.Text == "" {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("text is required"))
	}
	m := a2aservice.Message{ContextID: req.ContextId, Text: req.Text}
	switch {
	case req.A2ATaskId != "":
		// An ID that isn't a UUID names no a2atask.
		if m.TaskID, err = uuid.Parse(req.A2ATaskId); err != nil || m.TaskID == uuid.Nil {
			return nil, connect.NewError(connect.CodeNotFound, fmt.Errorf("%q is not an A2A task ID: %w", req.A2ATaskId, a2aservice.ErrNotFound))
		}
		if req.AgentId != 0 {
			return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("agent_id cannot be set with a2a_task_id"))
		}
	case req.ContextId != "":
		if req.AgentId != 0 {
			return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("agent_id cannot be set with context_id: a context ID names the task, and agent_id starts a new one"))
		}
	case req.AgentId == 0:
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("agent_id, context_id or a2a_task_id is required"))
	}
	t, err := s.a2a.Call(ctx, a2aservice.Call{
		OrgID:   caller.OrgID,
		TaskID:  req.TaskId,
		AgentID: req.AgentId,
		Message: m,
	})
	switch {
	case errors.Is(err, a2aservice.ErrNotFound), errors.Is(err, a2aservice.ErrContextNotFound):
		return nil, connect.NewError(connect.CodeNotFound, err)
	case errors.Is(err, a2aservice.ErrNotCallable):
		return nil, connect.NewError(connect.CodePermissionDenied, err)
	case errors.Is(err, a2aservice.ErrTerminal):
		return nil, connect.NewError(connect.CodeFailedPrecondition, err)
	case errors.Is(err, a2aservice.ErrSelf), errors.Is(err, a2aservice.ErrContextMismatch):
		return nil, connect.NewError(connect.CodeInvalidArgument, err)
	case err != nil:
		return nil, connect.NewError(connect.CodeInternal, err)
	}
	s.log.InfoContext(ctx, "a2a message sent by task", "a2a_task_id", t.ID, "agent_id", t.AgentID)
	// Just started or resumed: working, with no wait.
	return &gritzv1.SendA2AMessageResponse{A2ATask: protoconv.A2ATaskToProto(t, 0)}, nil
}

// CancelA2ACall checks a2a_task.call on the calling task and has the a2a
// service cancel an a2atask it started.
func (s *Server) CancelA2ACall(ctx context.Context, req *gritzv1.CancelA2ACallRequest) (*gritzv1.CancelA2ACallResponse, error) {
	caller, err := s.callingTask(ctx, req.TaskId)
	if err != nil {
		return nil, err
	}
	// An ID that isn't a UUID names no a2atask.
	id, err := uuid.Parse(req.A2ATaskId)
	if err != nil {
		return nil, connect.NewError(connect.CodeNotFound, fmt.Errorf("%q is not an A2A task ID: %w", req.A2ATaskId, a2aservice.ErrNotFound))
	}
	t, err := s.a2a.CancelCall(ctx, caller.OrgID, req.TaskId, id)
	switch {
	case errors.Is(err, a2aservice.ErrNotFound):
		return nil, connect.NewError(connect.CodeNotFound, err)
	case errors.Is(err, a2aservice.ErrTerminal):
		return nil, connect.NewError(connect.CodeFailedPrecondition, err)
	case err != nil:
		return nil, connect.NewError(connect.CodeInternal, err)
	}
	s.log.InfoContext(ctx, "a2a task canceled by its caller", "a2a_task_id", id)
	// A canceled a2atask isn't waiting, whatever its task's version.
	return &gritzv1.CancelA2ACallResponse{A2ATask: protoconv.A2ATaskToProto(t, 0)}, nil
}
