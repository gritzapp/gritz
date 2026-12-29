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
	if !waiting {
		var ok bool
		if state, ok = protoconv.A2ATaskStateFromProto(req.State); !ok {
			return nil, connect.NewError(connect.CodeInvalidArgument, fmt.Errorf("invalid state %s", req.State))
		}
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
	case errors.Is(err, a2aservice.ErrTerminal), errors.Is(err, a2aservice.ErrCallerInactive):
		return nil, connect.NewError(connect.CodeFailedPrecondition, err)
	case err != nil:
		return nil, connect.NewError(connect.CodeInternal, err)
	}
	s.log.InfoContext(ctx, "a2a task updated", "a2a_task_id", id, "state", req.State)
	return &gritzv1.UpdateA2ATaskResponse{}, nil
}
