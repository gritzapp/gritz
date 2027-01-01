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
// org.
type Call struct {
	// OrgID and TaskID name the caller task.
	OrgID  int64
	TaskID int64
	// AgentID is the agent a new gritz task is created of, when the message
	// names neither a context nor an a2atask.
	AgentID int64
	// Message is the message. Its ContextID is that of any other unarchived
	// task of the org.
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
// A message to an a2atask the caller started goes to its gritz task, which
// it resumes. A message with a context ID starts an a2atask on the
// unarchived task of the org that has it, of whatever agent. Neither needs
// anything of the agents' settings. Any other message starts an a2atask on a
// new gritz task of Call.AgentID, which the caller's agent must list in its
// A2AAgents. The agent needn't have A2A on.
//
// Call returns ErrNotCallable for an archived caller, whatever it names,
// and for an agent the caller may not call, ErrSelf for the caller's own
// context ID, ErrNotFound for an a2atask the caller didn't start, and Send's
// ErrTerminal, ErrContextMismatch, ErrContextNotFound and
// ErrContextArchived.
func (s *Service) Call(ctx context.Context, c Call) (*model.A2ATask, error) {
	return s.send(ctx, nil, c)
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
// read without a lock: an a2atask's caller never changes. It returns
// ErrNotFound with one answer for an a2atask that doesn't exist and one of
// another client: a task learns nothing of work that isn't its own.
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

// startCall starts the a2atask of c on a new task of c.AgentID, which the
// caller's agent must list, and returns it. The caller of startCall holds
// the row of the unarchived caller task, so the caller's agent is live: an
// agent can't be deleted while an unarchived task belongs to it. It returns
// ErrNotCallable.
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
	t, err := s.start(ctx, tx, agent, nil, caller, c.Message.Text)
	if errors.Is(err, taskservice.ErrAgentDeleted) {
		return nil, notListed
	}
	return t, err
}

// sent records the message text that t's caller task just sent on the
// caller's own timeline, addressed to t's responsible task. The caller of
// sent holds the caller task's row.
func (s *Service) sent(ctx context.Context, tx *taskservice.Tx, t *model.A2ATask, text string) error {
	ref := taskservice.Ref{ID: t.CallerTaskID, OrgID: t.OrgID}
	if err := tx.Reply(ctx, taskservice.Actor{Actor: model.TaskActor}, ref, taskservice.Message{
		Text:    text,
		To:      t.Worker(),
		Details: t.Details(),
	}); err != nil {
		return fmt.Errorf("record message of a2a task %s on task %d: %w", t.ID, t.CallerTaskID, err)
	}
	return nil
}
