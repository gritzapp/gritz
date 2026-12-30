package apiserver

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"connectrpc.com/connect"
	"github.com/gritzapp/gritz/internal/auth/agentauth"
	"github.com/gritzapp/gritz/internal/auth/apiauth"
	"github.com/gritzapp/gritz/internal/auth/authscope"
	"github.com/gritzapp/gritz/internal/model"
	gritzv1 "github.com/gritzapp/gritz/internal/proto/gritz/v1"
	"github.com/jackc/pgx/v5"
)

// CreateTaskToken mints a narrow app JWT for a task. The runner calls it instead
// of signing a token itself: it supplies only the task id and the workspace
// capability flags, and the server derives the task's workspace/runner/org from
// the authoritative task row (never the request) before minting the scopes. The
// minted token is an ordinary apiauth.AppClaims signed with the server's app key,
// so it verifies on the normal app-JWT path; its authority lives entirely in its
// narrow scopes. See
// docs/src/content/docs/proposals/implemented/eliminate-runner-socket-proxy.md
// §1/§2/§7.
func (s *Server) CreateTaskToken(ctx context.Context, req *gritzv1.CreateTaskTokenRequest) (*gritzv1.CreateTaskTokenResponse, error) {
	token, _, _, err := s.mintTaskToken(ctx, req.TaskId, req.Capabilities)
	if err != nil {
		return nil, err
	}
	return &gritzv1.CreateTaskTokenResponse{Token: token}, nil
}

// mintTaskToken is CreateTaskToken. It adds CapabilityA2A to the requested
// capabilities when the task's agent has A2A on, and also returns the task
// and the capabilities the token was minted with. Its errors are connect
// errors.
func (s *Server) mintTaskToken(ctx context.Context, taskID int64, capabilities []string) (string, *model.Task, []string, error) {
	caller := apiauth.MustCaller(ctx)
	if !caller.Scopes.Allow(authscope.OpTaskTokenCreate) {
		return "", nil, nil, connect.NewError(connect.CodePermissionDenied, errors.New("cannot mint task tokens"))
	}
	// Reject an unrecognized capability outright rather than silently dropping it:
	// the runner and server must agree on the flag set, so an unknown flag is a bug
	// to surface, not a grant to discard.
	for _, c := range capabilities {
		if !agentauth.ValidCapability(c) {
			return "", nil, nil, connect.NewError(connect.CodeInvalidArgument, fmt.Errorf("invalid capability: %q", c))
		}
	}
	// Tenancy: the task must belong to the caller's org. An org-scoped read also
	// turns another org's task into NotFound rather than leaking its existence.
	task, err := s.store.GetTask(ctx, nil, taskID, caller.OrgID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", nil, nil, connect.NewError(connect.CodeNotFound, fmt.Errorf("task %d not found", taskID))
		}
		return "", nil, nil, connect.NewError(connect.CodeInternal, err)
	}
	// The agent's A2A setting is the only grant of CapabilityA2A, which
	// ValidCapability refused in the request.
	a2a, err := s.store.AgentA2A(ctx, nil, task.OrgID, task.AgentID)
	if err != nil {
		return "", nil, nil, connect.NewError(connect.CodeInternal, fmt.Errorf("agent %d: %w", task.AgentID, err))
	}
	if a2a {
		capabilities = append(slices.Clone(capabilities), agentauth.CapabilityA2A)
	}
	// The runner cannot widen the sandbox: the task identity and its agent's
	// settings come from the rows, only the workspace's capability flags from
	// the request.
	scopes := agentauth.Scopes(agentauth.ScopeOptions{
		TaskID:       task.ID,
		Capabilities: capabilities,
	})
	token, err := apiauth.SignAppToken(s.appKey, apiauth.NewTaskTokenClaims(task.OrgID, task.ID, scopes))
	if err != nil {
		return "", nil, nil, connect.NewError(connect.CodeInternal, err)
	}
	s.log.InfoContext(ctx, "task token minted")
	return token, task, capabilities, nil
}
