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

// Call is a message from a gritz task, the caller, to another task of its
// org. Exactly one of AgentID, Message.ContextID and Message.TaskID says
// where it goes, except that a message to an a2atask may also name the
// a2atask's context.
type Call struct {
	// OrgID and TaskID name the caller task.
	OrgID  int64
	TaskID int64
	// AgentID is the agent a new gritz task is created of, for a new
	// a2atask. 0 with Message.ContextID or Message.TaskID.
	AgentID int64
	// Message is the message. Its ContextID is the context ID of any other
	// unarchived task of the org.
	Message Message
}

// Callable returns the agents the org's task taskID may call: the live
// agents its own agent lists in its A2AAgents, by name, without their
// schedules.
func (s *Service) Callable(ctx context.Context, orgID, taskID int64) ([]*model.Agent, error) {
	return s.store.ListCallableAgents(ctx, nil, orgID, taskID)
}

// Call sends the caller's message to another task of its org, from the
// caller's agent and task, records it on the caller's own timeline,
// addressed to that task, and returns the a2atask.
//
//   - A message to an a2atask the caller started goes to its gritz task,
//     which it resumes. It needs nothing of the agents' settings: work under
//     way is carried on whatever became of them.
//   - A message with a context ID starts an a2atask on the unarchived task
//     of the org that has that context ID, of whatever agent, whoever
//     created it. The context ID is all the caller needs: its agent's
//     A2AAgents isn't consulted, and the task's agent needn't have A2A on.
//   - A message with an agent creates a gritz task of the agent, which the
//     caller's agent must list in its A2AAgents, and starts an a2atask on
//     it.
//
// Call returns ErrNotCallable for an archived caller and for an agent the
// caller may not call, ErrContextNotFound for a context ID that isn't a task
// of the org, ErrContextArchived for one of an archived task, ErrSelf for
// the caller's own context ID,
// ErrNotFound for an a2atask the caller didn't start, and Send's ErrTerminal
// and ErrContextMismatch.
func (s *Service) Call(ctx context.Context, c Call) (*model.A2ATask, error) {
	if c.AgentID != 0 && (c.Message.ContextID != "" || c.Message.TaskID != uuid.Nil) {
		panic("a2aservice: Call with an agent and a context or an a2atask")
	}
	// What the message names is read before any row is locked: it says
	// which other task's row the transaction locks, and so in which order
	// (see the package doc). Neither read can go stale in what it is used
	// for: an a2atask's caller and task, and a context's task, never change.
	var continued *model.A2ATask
	var target *model.Task
	var other int64
	var err error
	switch {
	case c.Message.TaskID != uuid.Nil:
		continued, err = s.getForCaller(ctx, c.OrgID, c.TaskID, c.Message.TaskID)
		if err != nil {
			return nil, err
		}
		other = continued.TaskID
	case c.Message.ContextID != "":
		target, err = s.resolveContext(ctx, c.OrgID, c.Message.ContextID)
		if err != nil {
			return nil, err
		}
		if target.ID == c.TaskID {
			return nil, ErrSelf
		}
		other = target.ID
	}
	return s.tasks.InTxValue(ctx, func(tx *taskservice.Tx) (*model.A2ATask, error) {
		// The other task's row is locked here only when it comes first.
		// When it comes second, what delivers the message locks it.
		if other != 0 && other < c.TaskID {
			if _, err := s.store.GetTaskForUpdate(ctx, tx.SQL(), other, c.OrgID); err != nil {
				return nil, fmt.Errorf("lock task %d: %w", other, err)
			}
		}
		// The caller's row: its archiving must come wholly before this or
		// after it.
		caller, err := s.store.GetTaskForUpdate(ctx, tx.SQL(), c.TaskID, c.OrgID)
		if err != nil {
			return nil, fmt.Errorf("lock task %d: %w", c.TaskID, err)
		}
		if caller.Archived {
			return nil, fmt.Errorf("task %d is archived: %w", caller.ID, ErrNotCallable)
		}
		var t *model.A2ATask
		switch {
		case continued != nil:
			t, err = s.continueTask(ctx, tx, continued, c.Message)
		case target != nil:
			if target, err = s.lockTarget(ctx, tx, target); err == nil {
				t, err = s.startOnTask(ctx, tx, target, caller, c.Message.Text)
			}
		default:
			t, err = s.startCall(ctx, tx, caller, c)
		}
		if err != nil {
			return nil, err
		}
		if err := s.sent(ctx, tx, t, c.Message.Text); err != nil {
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
	t, err := s.getForCaller(ctx, orgID, taskID, id)
	if err != nil {
		return nil, err
	}
	return s.cancelOpen(ctx, t, false)
}

// getForCaller returns the a2atask id that the org's task taskID started,
// read without a lock: an a2atask's caller never changes. It returns ErrNotFound with one answer for
// an a2atask that doesn't exist and one of another client: a task learns
// nothing of work that isn't its own.
func (s *Service) getForCaller(ctx context.Context, orgID, taskID int64, id uuid.UUID) (*model.A2ATask, error) {
	notFound := fmt.Errorf("task %d did not start an A2A task %s: %w", taskID, id, ErrNotFound)
	t, err := s.store.GetA2ATask(ctx, nil, id, orgID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, notFound
	}
	if err != nil {
		return nil, err
	}
	if t.CallerTaskID != taskID {
		return nil, notFound
	}
	return t, nil
}

// startCall creates a gritz task of the agent c.AgentID, which the caller's
// agent must list, starts the a2atask of c on it, and returns the a2atask.
// The caller of startCall holds the row of the unarchived caller task, so
// the caller's agent is live: an agent can't be deleted while an unarchived
// task belongs to it. It returns ErrNotCallable.
func (s *Service) startCall(ctx context.Context, tx *taskservice.Tx, caller *model.Task, c Call) (*model.A2ATask, error) {
	callerAgent, err := s.store.GetAgent(ctx, tx.SQL(), c.OrgID, caller.AgentID)
	if err != nil {
		return nil, fmt.Errorf("agent %d: %w", caller.AgentID, err)
	}
	notListed := fmt.Errorf("agent %d is not on the list of agents the agent of task %d can call: %w", c.AgentID, caller.ID, ErrNotCallable)
	if !slices.Contains(callerAgent.A2AAgents, c.AgentID) {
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
	t, err := s.startOnNewTask(ctx, tx, agent, caller, c.Message.Text)
	if errors.Is(err, taskservice.ErrAgentDeleted) {
		return nil, notListed
	}
	if err != nil {
		return nil, err
	}
	return t, nil
}

// sent records the message text that t's caller task just sent on the
// caller's own timeline, addressed to t's responsible task. The caller of
// sent holds the caller task's row.
func (s *Service) sent(ctx context.Context, tx *taskservice.Tx, t *model.A2ATask, text string) error {
	ref := taskservice.Ref{ID: t.CallerTaskID, OrgID: t.OrgID}
	if err := tx.Reply(ctx, taskservice.Actor{Actor: model.TaskActor}, ref, taskservice.Message{
		Text:    text,
		To:      t.Worker(),
		Details: t.CallerDetails(),
	}); err != nil {
		return fmt.Errorf("record message of a2a task %s on task %d: %w", t.ID, t.CallerTaskID, err)
	}
	return nil
}
