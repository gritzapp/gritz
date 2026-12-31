package apiserver

import (
	"context"
	"errors"
	"fmt"

	"connectrpc.com/connect"
	"github.com/gritzapp/gritz/internal/auth/apiauth"
	"github.com/gritzapp/gritz/internal/auth/authscope"
	"github.com/gritzapp/gritz/internal/model"
	gritzv1 "github.com/gritzapp/gritz/internal/proto/gritz/v1"
	"github.com/gritzapp/gritz/internal/protoconv"
	"github.com/gritzapp/gritz/internal/server/errconv"
	"github.com/gritzapp/gritz/internal/server/taskservice"
	"github.com/gritzapp/gritz/internal/store"
	"github.com/gritzapp/gritz/internal/taskvar"
	"github.com/gritzapp/gritz/internal/x/pagination"
	"github.com/gritzapp/gritz/internal/x/slicex"
	"github.com/jackc/pgx/v5"
)

func (s *Server) ListTasks(ctx context.Context, req *gritzv1.ListTasksRequest) (*gritzv1.ListTasksResponse, error) {
	caller := apiauth.MustCaller(ctx)
	if !caller.Scopes.Allow(authscope.OpTaskRead) {
		return nil, connect.NewError(connect.CodePermissionDenied, errors.New("cannot list tasks"))
	}
	page, err := s.store.ListTasksPage(ctx, nil, store.ListTasksPageParams{
		OrgID:     caller.OrgID,
		PageSize:  req.PageSize,
		PageToken: req.PageToken,
		Archived:  req.Archived,
		AgentIDs:  req.AgentIds,
	})
	if err != nil {
		code := connect.CodeInternal
		if errors.Is(err, pagination.ErrInvalidRequest) {
			code = connect.CodeInvalidArgument
		}
		return nil, connect.NewError(code, err)
	}
	resp := &gritzv1.ListTasksResponse{
		Tasks:         make([]*gritzv1.Task, len(page.Items)),
		NextPageToken: page.NextToken,
	}
	for i, t := range page.Items {
		resp.Tasks[i] = protoconv.TaskToProto(t, s.baseURL)
	}
	return resp, nil
}

func (s *Server) CreateTask(ctx context.Context, req *gritzv1.CreateTaskRequest) (*gritzv1.CreateTaskResponse, error) {
	caller := apiauth.MustCaller(ctx)
	// Coarse, fail-fast capability gate before the agent read (AllowOp ignores
	// predicates); the narrow create scope is checked on the agent's target.
	if !caller.Scopes.AllowOp(authscope.OpTaskCreate) {
		return nil, connect.NewError(connect.CodePermissionDenied, errors.New("cannot create task"))
	}
	agent, err := s.store.GetAgent(ctx, nil, caller.OrgID, req.AgentId)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, connect.NewError(connect.CodeNotFound, fmt.Errorf("agent %d not found", req.AgentId))
		}
		return nil, connect.NewError(connect.CodeInternal, err)
	}
	// No task row exists yet, so authorize directly on the agent's target — the
	// narrow create scope (workspace/runner) a privileged caller holds. The
	// literal task.archived:"false" satisfies the minted scope's archived
	// predicate: a freshly created task is never archived.
	if !caller.Scopes.Allow(authscope.OpTaskCreate,
		authscope.WithTaskWorkspace(agent.Workspace),
		authscope.WithTaskRunner(agent.Runner),
		authscope.WithTaskArchived(false),
	) {
		return nil, connect.NewError(connect.CodePermissionDenied, errors.New("cannot create task"))
	}
	// The agent was checked against its workspace when it was saved, but the
	// workspace may have been unregistered or changed its declarations since.
	ws, err := s.store.GetWorkspace(ctx, nil, agent.Runner, agent.Workspace, caller.OrgID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, connect.NewError(connect.CodeFailedPrecondition, fmt.Errorf("agent %d: workspace %q not found on runner %q", agent.ID, agent.Workspace, agent.Runner))
		}
		return nil, connect.NewError(connect.CodeInternal, err)
	}
	variables, err := taskvar.Resolve(ws.Variables, agent.Variables)
	if err != nil {
		return nil, connect.NewError(connect.CodeFailedPrecondition, fmt.Errorf("agent %d: workspace %q: %w", agent.ID, agent.Workspace, err))
	}
	if err := ws.CheckFeatures(agent.Features); err != nil {
		return nil, connect.NewError(connect.CodeFailedPrecondition, fmt.Errorf("agent %d: workspace %q: %w", agent.ID, agent.Workspace, err))
	}
	task, err := s.tasks.InTxValue(ctx, func(tx *taskservice.Tx) (*model.Task, error) {
		return tx.Create(ctx, taskservice.Caller(caller), taskservice.CreateParams{
			Agent:     agent,
			Name:      req.Name,
			Variables: variables,
			Draft:     req.Draft,
			Messages: slicex.Map(req.Messages, func(m *gritzv1.MessageInput) taskservice.Message {
				return taskservice.Message{Text: m.Text}
			}),
		})
	})
	if err != nil {
		if errors.Is(err, taskservice.ErrAgentDeleted) {
			return nil, connect.NewError(connect.CodeNotFound, fmt.Errorf("agent %d not found", agent.ID))
		}
		return nil, connect.NewError(connect.CodeInternal, err)
	}
	return &gritzv1.CreateTaskResponse{
		Task: protoconv.TaskToProto(task, s.baseURL),
	}, nil
}

func (s *Server) GetTask(ctx context.Context, req *gritzv1.GetTaskRequest) (*gritzv1.GetTaskResponse, error) {
	caller := apiauth.MustCaller(ctx)
	// Coarse, fail-fast capability gate before the DB read. AllowOp ignores
	// predicates, so a narrow task.read:{task.id:N} holder still passes here; this
	// only rejects callers lacking the op entirely.
	if !caller.Scopes.AllowOp(authscope.OpTaskRead) {
		return nil, connect.NewError(connect.CodePermissionDenied, errors.New("cannot read task"))
	}
	task, err := s.store.GetTask(ctx, nil, req.Id, caller.OrgID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, connect.NewError(connect.CodeNotFound, fmt.Errorf("task %d not found", req.Id))
		}
		return nil, connect.NewError(connect.CodeInternal, err)
	}
	// The real instance check, after the row is loaded.
	if !caller.Scopes.Allow(authscope.OpTaskRead, task.ScopeAttr()...) {
		return nil, connect.NewError(connect.CodePermissionDenied, errors.New("cannot read task"))
	}
	resp := &gritzv1.GetTaskResponse{Task: protoconv.TaskToProto(task, s.baseURL)}
	// The card of the task's agent, for the task's prompt. Only an archived
	// task's agent can be deleted.
	agent, err := s.store.GetAgent(ctx, nil, caller.OrgID, task.AgentID)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
	case err != nil:
		return nil, connect.NewError(connect.CodeInternal, err)
	case agent.A2A:
		resp.A2ACardUrl = model.A2ACardURL(s.baseURL, agent.OrgID, agent.ID)
	}
	return resp, nil
}

func (s *Server) UpdateTask(ctx context.Context, req *gritzv1.UpdateTaskRequest) (*gritzv1.UpdateTaskResponse, error) {
	caller := apiauth.MustCaller(ctx)
	// Coarse, fail-fast capability gate before entering the transaction (AllowOp
	// ignores predicates); the per-instance check runs in the transaction against
	// the row it loads.
	if !caller.Scopes.AllowOp(authscope.OpTaskWrite) {
		return nil, connect.NewError(connect.CodePermissionDenied, errors.New("cannot write task"))
	}
	// A task writes to its own timeline with Reply; letting it add messages
	// here would make an inbound message from the task.
	if len(req.AddMessages) > 0 && caller.TaskID != 0 {
		return nil, connect.NewError(connect.CodePermissionDenied, errors.New("a task cannot add messages to a task; use Reply"))
	}
	p := taskservice.UpdateParams{
		Name:  req.Name,
		Start: req.Start,
		AddMessages: slicex.Map(req.AddMessages, func(m *gritzv1.MessageInput) taskservice.Message {
			return taskservice.Message{Text: m.Text}
		}),
	}
	if req.AutoArchive != nil {
		d := req.AutoArchive.AsDuration()
		p.AutoArchive = &d
	}
	ref := taskservice.Ref{ID: req.Id, OrgID: caller.OrgID}
	err := s.tasks.InTx(ctx, func(tx *taskservice.Tx) error {
		_, err := tx.Update(ctx, taskservice.Caller(caller), ref, p)
		return err
	})
	if err != nil {
		return nil, errconv.TaskChange(err)
	}
	return &gritzv1.UpdateTaskResponse{}, nil
}

func (s *Server) ArchiveTask(ctx context.Context, req *gritzv1.ArchiveTaskRequest) (*gritzv1.ArchiveTaskResponse, error) {
	caller := apiauth.MustCaller(ctx)
	// Coarse, fail-fast capability gate before entering the transaction (AllowOp
	// ignores predicates); the per-instance check runs in the transaction against
	// the row it loads.
	if !caller.Scopes.AllowOp(authscope.OpTaskWrite) {
		return nil, connect.NewError(connect.CodePermissionDenied, errors.New("cannot write task"))
	}
	ref := taskservice.Ref{ID: req.Id, OrgID: caller.OrgID}
	err := s.tasks.InTx(ctx, func(tx *taskservice.Tx) error {
		_, err := tx.Archive(ctx, taskservice.Caller(caller), ref)
		return err
	})
	if err != nil {
		return nil, errconv.TaskChange(err)
	}
	return &gritzv1.ArchiveTaskResponse{}, nil
}

func (s *Server) UnarchiveTask(ctx context.Context, req *gritzv1.UnarchiveTaskRequest) (*gritzv1.UnarchiveTaskResponse, error) {
	caller := apiauth.MustCaller(ctx)
	// Coarse, fail-fast capability gate before entering the transaction (AllowOp
	// ignores predicates); the per-instance check runs in the transaction against
	// the row it loads.
	if !caller.Scopes.AllowOp(authscope.OpTaskWrite) {
		return nil, connect.NewError(connect.CodePermissionDenied, errors.New("cannot write task"))
	}
	ref := taskservice.Ref{ID: req.Id, OrgID: caller.OrgID}
	err := s.tasks.InTx(ctx, func(tx *taskservice.Tx) error {
		_, err := tx.Unarchive(ctx, taskservice.Caller(caller), ref)
		return err
	})
	if err != nil {
		return nil, errconv.TaskChange(err)
	}
	return &gritzv1.UnarchiveTaskResponse{}, nil
}

func (s *Server) CancelTask(ctx context.Context, req *gritzv1.CancelTaskRequest) (*gritzv1.CancelTaskResponse, error) {
	caller := apiauth.MustCaller(ctx)
	// Coarse, fail-fast capability gate before entering the transaction (AllowOp
	// ignores predicates); the per-instance check runs in the transaction against
	// the row it loads.
	if !caller.Scopes.AllowOp(authscope.OpTaskWrite) {
		return nil, connect.NewError(connect.CodePermissionDenied, errors.New("cannot write task"))
	}
	ref := taskservice.Ref{ID: req.Id, OrgID: caller.OrgID}
	err := s.tasks.InTx(ctx, func(tx *taskservice.Tx) error {
		_, err := tx.Cancel(ctx, taskservice.Caller(caller), ref)
		return err
	})
	if err != nil {
		return nil, errconv.TaskChange(err)
	}
	return &gritzv1.CancelTaskResponse{}, nil
}

func (s *Server) RestartTask(ctx context.Context, req *gritzv1.RestartTaskRequest) (*gritzv1.RestartTaskResponse, error) {
	caller := apiauth.MustCaller(ctx)
	// Coarse, fail-fast capability gate before entering the transaction (AllowOp
	// ignores predicates); the per-instance check runs in the transaction against
	// the row it loads.
	if !caller.Scopes.AllowOp(authscope.OpTaskWrite) {
		return nil, connect.NewError(connect.CodePermissionDenied, errors.New("cannot write task"))
	}
	ref := taskservice.Ref{ID: req.Id, OrgID: caller.OrgID}
	err := s.tasks.InTx(ctx, func(tx *taskservice.Tx) error {
		_, err := tx.Restart(ctx, taskservice.Caller(caller), ref)
		return err
	})
	if err != nil {
		return nil, errconv.TaskChange(err)
	}
	return &gritzv1.RestartTaskResponse{}, nil
}

// ResetSandbox asks the task's runner to delete its sandbox, so that the next
// start creates a fresh one. Only a finished task with no command in flight can
// be reset; its status and version are unchanged.
func (s *Server) ResetSandbox(ctx context.Context, req *gritzv1.ResetSandboxRequest) (*gritzv1.ResetSandboxResponse, error) {
	caller := apiauth.MustCaller(ctx)
	// Coarse, fail-fast capability gate before entering the transaction (AllowOp
	// ignores predicates); the per-instance check runs in the transaction against
	// the row it loads.
	if !caller.Scopes.AllowOp(authscope.OpTaskWrite) {
		return nil, connect.NewError(connect.CodePermissionDenied, errors.New("cannot write task"))
	}
	ref := taskservice.Ref{ID: req.TaskId, OrgID: caller.OrgID}
	err := s.tasks.InTx(ctx, func(tx *taskservice.Tx) error {
		_, err := tx.Reset(ctx, taskservice.Caller(caller), ref)
		return err
	})
	if err != nil {
		return nil, errconv.TaskChange(err)
	}
	return &gritzv1.ResetSandboxResponse{}, nil
}
