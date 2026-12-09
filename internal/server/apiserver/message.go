package apiserver

import (
	"context"
	"errors"

	"connectrpc.com/connect"
	"github.com/gritzapp/gritz/internal/auth/apiauth"
	gritzv1 "github.com/gritzapp/gritz/internal/proto/gritz/v1"
	"github.com/gritzapp/gritz/internal/server/errconv"
	"github.com/gritzapp/gritz/internal/server/taskservice"
)

// Reply adds a message from the task to its own timeline. Only the task's own
// token may reply; every other caller writes messages with UpdateTask.
func (s *Server) Reply(ctx context.Context, req *gritzv1.ReplyRequest) (*gritzv1.ReplyResponse, error) {
	caller := apiauth.MustCaller(ctx)
	if caller.TaskID == 0 || caller.TaskID != req.TaskId {
		return nil, connect.NewError(connect.CodePermissionDenied, errors.New("only the task's own token may reply"))
	}
	if req.Text == "" {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("text is required"))
	}
	ref := taskservice.Ref{ID: req.TaskId, OrgID: caller.OrgID}
	if err := s.tasks.InTx(ctx, func(tx *taskservice.Tx) error {
		return tx.Reply(ctx, taskservice.Caller(caller), ref, taskservice.Message{Text: req.Text})
	}); err != nil {
		return nil, errconv.TaskChange(err)
	}
	return &gritzv1.ReplyResponse{}, nil
}
