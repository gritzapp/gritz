package apiserver

import (
	"context"
	"errors"

	"connectrpc.com/connect"
	"github.com/gritzapp/gritz/internal/auth/apiauth"
	"github.com/gritzapp/gritz/internal/auth/authscope"
	gritzv1 "github.com/gritzapp/gritz/internal/proto/gritz/v1"
	"github.com/gritzapp/gritz/internal/protoconv"
	"github.com/gritzapp/gritz/internal/server/errconv"
	"github.com/gritzapp/gritz/internal/server/taskservice"
	"github.com/gritzapp/gritz/internal/store"
	"github.com/gritzapp/gritz/internal/x/pagination"
	"github.com/gritzapp/gritz/internal/x/slicex"
)

func (s *Server) SubmitRunnerEvents(ctx context.Context, req *gritzv1.SubmitRunnerEventsRequest) (*gritzv1.SubmitRunnerEventsResponse, error) {
	caller := apiauth.MustCaller(ctx)
	// Coarse, fail-fast capability gate (AllowOp ignores predicates); each event
	// is authorized per-instance inside its transaction against the row it loads.
	if !caller.Scopes.AllowOp(authscope.OpTaskWrite) {
		return nil, connect.NewError(connect.CodePermissionDenied, errors.New("cannot submit runner events"))
	}
	// One transaction per event: a partial-batch failure is acceptable (this RPC
	// is runner-facing, and coarse/admin callers pass every instance check
	// anyway).
	actor := taskservice.User(caller)
	for _, pbEvent := range req.Events {
		event := protoconv.RunnerEventFromProto(pbEvent)
		ref := taskservice.Ref{ID: event.TaskID, OrgID: caller.OrgID}
		err := s.tasks.InTx(ctx, func(tx *taskservice.Tx) error {
			return tx.ApplyRunnerEvent(ctx, actor, ref, &event)
		})
		if errors.Is(err, taskservice.ErrPermissionDenied) {
			return nil, connect.NewError(connect.CodePermissionDenied, errors.New("cannot submit runner events"))
		}
		if err != nil {
			return nil, errconv.TaskChange(err, event.TaskID)
		}
	}
	return &gritzv1.SubmitRunnerEventsResponse{}, nil
}

func (s *Server) ListRunnerEvents(ctx context.Context, req *gritzv1.ListRunnerEventsRequest) (*gritzv1.ListRunnerEventsResponse, error) {
	caller := apiauth.MustCaller(ctx)
	// The read is scoped to the runner's tasks, so the runner identity is the
	// instance attribute: a key scoped to one runner can read only its events.
	if !caller.Scopes.Allow(authscope.OpTaskRead, authscope.WithTaskRunner(req.Runner)) {
		return nil, connect.NewError(connect.CodePermissionDenied, errors.New("cannot list runner events"))
	}
	if req.Runner == "" {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("runner is required"))
	}
	page, err := s.store.ListRunnerEvents(ctx, nil, store.ListRunnerEventsParams{
		OrgID:     caller.OrgID,
		Runner:    req.Runner,
		PageSize:  req.PageSize,
		PageToken: req.PageToken,
	})
	if err != nil {
		code := connect.CodeInternal
		if errors.Is(err, pagination.ErrInvalidRequest) {
			code = connect.CodeInvalidArgument
		}
		return nil, connect.NewError(code, err)
	}
	return &gritzv1.ListRunnerEventsResponse{
		Events:        slicex.Map(page.Items, protoconv.EventToProto),
		NextPageToken: page.NextToken,
		More:          page.More,
	}, nil
}
