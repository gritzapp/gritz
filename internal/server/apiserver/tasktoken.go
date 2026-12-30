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
	caller := apiauth.MustCaller(ctx)
	if !caller.Scopes.Allow(authscope.OpTaskTokenCreate) {
		return nil, connect.NewError(connect.CodePermissionDenied, errors.New("cannot mint task tokens"))
	}
	// Reject an unrecognized capability outright rather than silently dropping it:
	// the runner and server must agree on the flag set, so an unknown flag is a bug
	// to surface, not a grant to discard.
	for _, c := range req.Capabilities {
		if !agentauth.ValidCapability(c) {
			return nil, connect.NewError(connect.CodeInvalidArgument, fmt.Errorf("invalid capability: %q", c))
		}
	}
	// Tenancy: the task must belong to the caller's org. An org-scoped read also
	// turns another org's task into NotFound rather than leaking its existence.
	task, err := s.store.GetTask(ctx, nil, req.TaskId, caller.OrgID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, connect.NewError(connect.CodeNotFound, fmt.Errorf("task %d not found", req.TaskId))
		}
		return nil, connect.NewError(connect.CodeInternal, err)
	}
	// The A2A capabilities, which ValidCapability refused in the request,
	// follow the work and not the agents' settings alone: a task that is
	// responsible for an a2atask can report on it, and one that started an
	// a2atask can answer and cancel it, whatever became of the settings
	// that let the a2atask be. The agent's list lets a task that hasn't
	// called yet start.
	capabilities := slices.Clone(req.Capabilities)
	agent, err := s.store.GetAgent(ctx, nil, task.OrgID, task.AgentID)
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, fmt.Errorf("agent %d: %w", task.AgentID, err))
	}
	serves, calls, err := s.store.GetTaskA2ARoles(ctx, nil, task.ID)
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, err)
	}
	if serves {
		capabilities = append(capabilities, agentauth.CapabilityA2A)
	}
	if calls || len(agent.A2AAgents) > 0 {
		capabilities = append(capabilities, agentauth.CapabilityA2ACall)
	}
	// The runner cannot widen the sandbox: the task identity comes from the row,
	// only the capability flags come from the request.
	scopes := agentauth.Scopes(agentauth.ScopeOptions{
		TaskID:       task.ID,
		Capabilities: capabilities,
	})
	token, err := apiauth.SignAppToken(s.appKey, apiauth.NewTaskTokenClaims(task.OrgID, task.ID, scopes))
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, err)
	}
	s.log.InfoContext(ctx, "task token minted")
	return &gritzv1.CreateTaskTokenResponse{Token: token, Capabilities: capabilities}, nil
}
