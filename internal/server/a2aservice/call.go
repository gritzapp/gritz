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

// Callable returns the agents the org's task taskID may call: the live
// agents its own agent lists in its A2AAgents, by name, without their
// schedules.
func (s *Service) Callable(ctx context.Context, orgID, taskID int64) ([]*model.Agent, error) {
	return s.store.ListCallableAgents(ctx, nil, orgID, taskID)
}

// Call sends the caller's message to the agent's task, from the caller's
// agent and task, records it on the caller's own timeline, addressed to the
// agent's task, and returns the a2atask.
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
// ErrNotCallable for an agent the caller may not call and for an archived
// caller, and Send's ErrInvalidContextID, ErrTerminal and ErrContextMismatch.
func (s *Service) Call(ctx context.Context, c Call) (*model.A2ATask, error) {
	var open *model.A2ATask
	if c.Message.TaskID != uuid.Nil {
		var err error
		open, err = s.getCall(ctx, c.OrgID, c.TaskID, c.Message.TaskID)
		if err != nil {
			return nil, err
		}
	}
	return s.tasks.InTxValue(ctx, func(tx *taskservice.Tx) (*model.A2ATask, error) {
		// The caller's row is locked first: its archiving must come wholly
		// before this or after it, and the lock orders the caller's first
		// messages in a context, as the context's lock does for an outside
		// client. The responsible task's row is locked second, which is the
		// order of their IDs (see the package doc).
		caller, callerAgent, err := s.lockCaller(ctx, tx, c.OrgID, c.TaskID)
		if err != nil {
			return nil, err
		}
		client := model.A2ATaskActor(callerAgent.Name, caller.ID)
		var t *model.A2ATask
		var agent *model.Agent
		if open != nil {
			t, err = s.continueTask(ctx, tx, open, c.Message, client)
			if err != nil {
				return nil, err
			}
			// The a2atask is open, so its responsible task isn't archived,
			// and that task's agent is live.
			agent, err = s.store.GetAgent(ctx, tx.SQL(), t.OrgID, t.AgentID)
			if err != nil {
				return nil, fmt.Errorf("agent %d: %w", t.AgentID, err)
			}
		} else {
			t, agent, err = s.startCall(ctx, tx, caller, callerAgent, client, c)
			if err != nil {
				return nil, err
			}
		}
		if err := s.sent(ctx, tx, t, agent, c.Message.Text); err != nil {
			return nil, err
		}
		return t, nil
	})
}

// CancelCall cancels the a2atask id for the caller task taskID that started
// it, as Cancel does for an outside client: the a2atask's gritz task gets the
// cancel event and carries on. The caller gets no entry for its own cancel.
// CancelCall locks only the a2atask's row. It returns ErrNotFound for an
// a2atask the caller didn't start, and ErrTerminal for one in a terminal
// state, which is every a2atask an archived caller started.
func (s *Service) CancelCall(ctx context.Context, orgID, taskID int64, id uuid.UUID) (*model.A2ATask, error) {
	t, err := s.getCall(ctx, orgID, taskID, id)
	if err != nil {
		return nil, err
	}
	return s.cancelOpen(ctx, t, false)
}

// getCall returns the a2atask id that the org's task taskID started, read
// without a lock: an a2atask's caller never changes. It returns ErrNotFound
// with one answer for an a2atask that doesn't exist and one of another
// client: a task learns nothing of work that isn't its own.
func (s *Service) getCall(ctx context.Context, orgID, taskID int64, id uuid.UUID) (*model.A2ATask, error) {
	t, err := s.store.GetA2ATask(ctx, nil, id, orgID)
	if errors.Is(err, pgx.ErrNoRows) || err == nil && t.CallerTaskID != taskID {
		return nil, fmt.Errorf("task %d did not start an A2A task %s: %w", taskID, id, ErrNotFound)
	}
	if err != nil {
		return nil, err
	}
	return t, nil
}

// startCall starts the a2atask of c at c.AgentID, which the caller's agent
// must list, as a message from client, the caller's actor. It returns the
// a2atask and its agent. The caller of startCall holds the caller task's
// row. It returns ErrNotCallable and ErrInvalidContextID.
func (s *Service) startCall(ctx context.Context, tx *taskservice.Tx, caller *model.Task, callerAgent *model.Agent, client model.Actor, c Call) (*model.A2ATask, *model.Agent, error) {
	notListed := fmt.Errorf("agent %d is not on the list of agents the agent of task %d can call: %w", c.AgentID, caller.ID, ErrNotCallable)
	if !slices.Contains(callerAgent.A2AAgents, c.AgentID) {
		return nil, nil, notListed
	}
	agent, err := s.store.GetAgent(ctx, tx.SQL(), c.OrgID, c.AgentID)
	if errors.Is(err, pgx.ErrNoRows) {
		// Deleted since it was listed.
		return nil, nil, notListed
	}
	if err != nil {
		return nil, nil, fmt.Errorf("agent %d: %w", c.AgentID, err)
	}
	t, err := newA2ATask(agent, caller.ID, c.Message)
	if err != nil {
		return nil, nil, err
	}
	if err := s.start(ctx, tx, agent, t, client); err != nil {
		if errors.Is(err, taskservice.ErrAgentDeleted) {
			return nil, nil, notListed
		}
		return nil, nil, err
	}
	return t, agent, nil
}

// lockCaller locks the row of the caller task taskID and returns it with its
// agent, which is live: an agent can't be deleted while an unarchived task
// belongs to it. It returns ErrNotCallable for an archived caller.
func (s *Service) lockCaller(ctx context.Context, tx *taskservice.Tx, orgID, taskID int64) (*model.Task, *model.Agent, error) {
	caller, err := s.store.GetTaskForUpdate(ctx, tx.SQL(), taskID, orgID)
	if err != nil {
		return nil, nil, fmt.Errorf("lock task %d: %w", taskID, err)
	}
	if caller.Archived {
		return nil, nil, fmt.Errorf("task %d is archived: %w", caller.ID, ErrNotCallable)
	}
	agent, err := s.store.GetAgent(ctx, tx.SQL(), orgID, caller.AgentID)
	if err != nil {
		return nil, nil, fmt.Errorf("agent %d: %w", caller.AgentID, err)
	}
	return caller, agent, nil
}

// sent records the message text that t's caller task just sent on the
// caller's own timeline, addressed to t's responsible task, a task of agent.
// The caller of sent holds the caller task's row.
func (s *Service) sent(ctx context.Context, tx *taskservice.Tx, t *model.A2ATask, agent *model.Agent, text string) error {
	ref := taskservice.Ref{ID: t.CallerTaskID, OrgID: t.OrgID}
	if err := tx.Reply(ctx, taskservice.Actor{Actor: model.TaskActor}, ref, taskservice.Message{
		Text:    text,
		To:      model.A2ATaskActor(agent.Name, t.TaskID),
		Details: t.Details(),
	}); err != nil {
		return fmt.Errorf("record message of a2a task %s on task %d: %w", t.ID, t.CallerTaskID, err)
	}
	return nil
}
