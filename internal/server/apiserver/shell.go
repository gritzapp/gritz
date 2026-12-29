package apiserver

import (
	"context"
	"errors"
	"fmt"

	"connectrpc.com/connect"
	"github.com/gritzapp/gritz/internal/auth/apiauth"
	"github.com/gritzapp/gritz/internal/auth/authscope"
	gritzv1 "github.com/gritzapp/gritz/internal/proto/gritz/v1"
	"github.com/gritzapp/gritz/internal/server/errconv"
	"github.com/gritzapp/gritz/internal/server/shellserver"
	"github.com/gritzapp/gritz/internal/server/taskservice"
	"github.com/gritzapp/gritz/internal/shell"
)

// OpenShell opens an interactive debug shell into a finished task's sandbox. It
// mints a rendezvous session, records it on the task's shell_session field, and
// issues a start so the runner relaunches the sandbox against the preserved disk
// — the re-spawned driver reads shell_session and serves the shell instead of
// running the agent. The operator then connects to GET /shell/{session_id}/attach
// and the relay bridges the two.
//
// Authorization mirrors RestartTask: opening a root shell into a sandbox is at
// least as powerful as restarting it, so it is gated on task-write.
func (s *Server) OpenShell(ctx context.Context, req *gritzv1.OpenShellRequest) (*gritzv1.OpenShellResponse, error) {
	caller := apiauth.MustCaller(ctx)
	// Coarse, fail-fast capability gate before entering the transaction (AllowOp
	// ignores predicates); the per-instance check runs inside the tx against the
	// row it already loads.
	if !caller.Scopes.AllowOp(authscope.OpTaskWrite) {
		return nil, connect.NewError(connect.CodePermissionDenied, errors.New("cannot write task"))
	}
	if s.shells == nil {
		return nil, connect.NewError(connect.CodeUnimplemented, errors.New("shell sessions are not configured"))
	}
	sessionID, err := shell.CreateSessionID()
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, err)
	}
	ref := taskservice.Ref{ID: req.TaskId, OrgID: caller.OrgID}
	err = s.tasks.InTx(ctx, func(tx *taskservice.Tx) error {
		// Register the rendezvous before the task starts, so a failure to
		// register aborts the transaction: nothing commits and nothing is
		// published. A session left registered by a transaction that fails
		// later hits its establishment timeout, and the close hook finds no
		// task holding it. The sandbox takes seconds to boot, so the session
		// is ready well before the driver dials.
		if err := s.shells.Seed(sessionID, caller.OrgID, req.TaskId); err != nil {
			return fmt.Errorf("register shell session: %w", err)
		}
		return tx.OpenShell(ctx, taskservice.Caller(caller), ref, sessionID)
	})
	if errors.Is(err, shellserver.ErrClosed) {
		return nil, connect.NewError(connect.CodeUnavailable, err)
	}
	if err != nil {
		return nil, errconv.TaskChange(err)
	}
	s.log.InfoContext(ctx, "shell session opened", "session", sessionID)
	return &gritzv1.OpenShellResponse{SessionId: sessionID}, nil
}
