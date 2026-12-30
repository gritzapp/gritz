package a2aservice

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/google/uuid"
	"github.com/gritzapp/gritz/internal/model"
	"github.com/gritzapp/gritz/internal/server/taskservice"
	"github.com/jackc/pgx/v5"
)

// Call is a message from a gritz task, the caller, to an agent of its org.
type Call struct {
	// OrgID and TaskID name the caller task.
	OrgID  int64
	TaskID int64
	// AgentID is the agent a new a2atask goes to. A message to an a2atask
	// goes to the a2atask's agent, and needs none.
	AgentID int64
	// Message is the message. Its ContextID is one of the caller's own
	// contexts with the agent: no outside client or other task shares it.
	Message Message
}

// Callable returns the agents the task may call: the live agents its own
// agent lists in its A2AAgents, by name. It returns ErrNotFound when the org
// has no such task.
func (s *Service) Callable(ctx context.Context, orgID, taskID int64) ([]*model.Agent, error) {
	task, err := s.store.GetTask(ctx, nil, taskID, orgID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	allowed, err := s.callable(ctx, nil, task)
	if err != nil || len(allowed) == 0 {
		return nil, err
	}
	agents, err := s.store.ListAgents(ctx, nil, orgID)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(agents, func(a *model.Agent) bool { return !slices.Contains(allowed, a.ID) }), nil
}

// callable returns the IDs the task's agent lists in its A2AAgents, as saved:
// none for a deleted agent.
func (s *Service) callable(ctx context.Context, tx pgx.Tx, task *model.Task) ([]int64, error) {
	agent, err := s.store.GetAgent(ctx, tx, task.OrgID, task.AgentID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("agent %d: %w", task.AgentID, err)
	}
	return agent.A2AAgents, nil
}

// Call sends the caller's message to the agent's task as an A2A client's,
// from the caller's agent and task, records it on the caller's own timeline,
// and returns the a2atask. The caller is told, and woken, when the a2atask
// needs input or ends for any reason (see Worker).
//
// A message to an a2atask the caller started goes to its gritz task, which
// it resumes. It needs nothing of the agents' settings: work under way is
// carried on whatever became of them. Any other message starts an a2atask at
// Call.AgentID, which the caller's agent must list in its A2AAgents, and
// goes to the unarchived gritz task already handling its context for the
// caller, if there is one, and otherwise to a new gritz task of the agent.
// The agent needn't have A2A on.
//
// Call returns ErrNotFound for an a2atask the caller didn't start,
// ErrNotCallable for an agent the caller may not call, and Send's
// ErrInvalidContextID, ErrTerminal and ErrContextMismatch.
func (s *Service) Call(ctx context.Context, c Call) (*model.A2ATask, error) {
	if c.Message.TaskID != uuid.Nil {
		t, err := s.getCall(ctx, c.OrgID, c.TaskID, c.Message.TaskID)
		if err != nil {
			return nil, err
		}
		// continueTask locks the caller's row, to write the message to its
		// timeline. If the caller is archived meanwhile, the a2atask is
		// canceled under its row lock, where continueTask checks it again.
		return s.continueTask(ctx, t, c.Message)
	}
	return s.tasks.InTxValue(ctx, func(tx *taskservice.Tx) (*model.A2ATask, error) {
		// The caller's row is locked first: the a2atask's row references it,
		// and its archiving, which cancels the a2atasks it started, must
		// come wholly before this or after it. It also orders the caller's
		// first messages in a context, as the context's lock does for an
		// outside client. The responsible task's row is locked second,
		// which is the order of their IDs (see the package doc).
		caller, err := s.store.GetTaskForUpdate(ctx, tx.SQL(), c.TaskID, c.OrgID)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		if err != nil {
			return nil, fmt.Errorf("lock task %d: %w", c.TaskID, err)
		}
		if caller.Archived {
			return nil, fmt.Errorf("task %d is archived: %w", caller.ID, ErrNotCallable)
		}
		allowed, err := s.callable(ctx, tx.SQL(), caller)
		if err != nil {
			return nil, err
		}
		notListed := fmt.Errorf("agent %d is not on the list of agents the agent of task %d can call: %w", c.AgentID, caller.ID, ErrNotCallable)
		if !slices.Contains(allowed, c.AgentID) {
			return nil, notListed
		}
		agent, err := s.store.GetAgent(ctx, tx.SQL(), c.OrgID, c.AgentID)
		if errors.Is(err, pgx.ErrNoRows) {
			// Deleted since it was listed.
			return nil, notListed
		}
		if err != nil {
			return nil, fmt.Errorf("agent %d: %w", c.AgentID, err)
		}
		t, err := newA2ATask(agent, caller.ID, c.Message)
		if err != nil {
			return nil, err
		}
		if err := s.start(ctx, tx, agent, t); err != nil {
			if errors.Is(err, taskservice.ErrAgentDeleted) {
				return nil, notListed
			}
			return nil, err
		}
		return t, nil
	})
}

// CancelCall cancels the a2atask id for the caller task that started it, as
// Cancel does for an outside client: its gritz task gets the cancel event and
// carries on. The caller gets no notice of its own cancel. It returns
// ErrNotFound for an a2atask the caller didn't start, and ErrTerminal.
func (s *Service) CancelCall(ctx context.Context, orgID, taskID int64, id uuid.UUID) (*model.A2ATask, error) {
	t, err := s.getCall(ctx, orgID, taskID, id)
	if err != nil {
		return nil, err
	}
	return s.cancel(ctx, t, true)
}

// getCall returns the a2atask id that the task taskID started, read without
// a lock, or ErrNotFound. An a2atask's caller never changes.
func (s *Service) getCall(ctx context.Context, orgID, taskID int64, id uuid.UUID) (*model.A2ATask, error) {
	// One answer for an a2atask that doesn't exist and one of another
	// client: a task learns nothing of work that isn't its own.
	notStarted := fmt.Errorf("task %d did not start an A2A task %s: %w", taskID, id, ErrNotFound)
	t, err := s.get(ctx, orgID, id)
	if errors.Is(err, ErrNotFound) {
		return nil, notStarted
	}
	if err != nil {
		return nil, err
	}
	if t.CallerTaskID != taskID {
		return nil, notStarted
	}
	return t, nil
}
