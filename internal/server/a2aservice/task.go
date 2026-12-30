package a2aservice

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/gritzapp/gritz/internal/model"
	"github.com/gritzapp/gritz/internal/server/jobqueue"
	"github.com/gritzapp/gritz/internal/server/taskservice"
	"github.com/jackc/pgx/v5"
)

// cancelText is the data of a cancel event. An A2A client or a gritz user
// may have canceled the a2atask.
const cancelText = "This A2A task was canceled. Stop working on it: it can no longer be updated."

// Message is a client's message to an agent.
type Message struct {
	// TaskID is the a2atask the message continues, or uuid.Nil for a new
	// one.
	TaskID uuid.UUID
	// ContextID is the message's context. Empty is a new context for a new
	// a2atask, and the a2atask's own for a continued one.
	ContextID string
	// Text is the message's text.
	Text string
}

// Get returns the agent's a2atask id, read without a lock. It returns
// ErrNotFound when the agent has no such a2atask.
func (s *Service) Get(ctx context.Context, agent *model.Agent, id uuid.UUID) (*model.A2ATask, error) {
	t, err := s.store.GetA2ATask(ctx, nil, id, agent.OrgID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if t.AgentID != agent.ID {
		return nil, ErrNotFound
	}
	return t, nil
}

// Send hands m to a gritz task of the agent, as a message from the A2A
// client that wakes it: a message to an a2atask goes to its gritz task,
// which it resumes; a new a2atask goes to the unarchived gritz task already
// handling its context, if there is one, and otherwise to a new gritz task
// of the agent, started with the agent's prompt.
//
// Send returns ErrInvalidContextID, ErrNotFound, ErrTerminal and
// ErrContextMismatch.
func (s *Service) Send(ctx context.Context, agent *model.Agent, m Message) (*model.A2ATask, error) {
	if m.TaskID == uuid.Nil {
		return s.start(ctx, agent, m)
	}
	return s.continueTask(ctx, agent, m)
}

func (s *Service) start(ctx context.Context, agent *model.Agent, m Message) (*model.A2ATask, error) {
	if m.ContextID == "" {
		m.ContextID = uuid.NewString()
	} else if !contextIDPattern.MatchString(m.ContextID) {
		return nil, ErrInvalidContextID
	}
	t := &model.A2ATask{
		ID:           uuid.New(),
		OrgID:        agent.OrgID,
		AgentID:      agent.ID,
		ContextID:    m.ContextID,
		FirstMessage: m.Text,
		State:        model.A2ATaskStateWorking,
	}
	err := s.tasks.InTx(ctx, func(tx *taskservice.Tx) error {
		// The context's lock orders the first messages of its new a2atasks,
		// so that of two at once, the second finds the gritz task the first
		// created instead of creating another.
		if err := s.store.LockA2AContext(ctx, tx.SQL(), agent.ID, t.ContextID); err != nil {
			return fmt.Errorf("lock context: %w", err)
		}
		message := taskservice.Message{Text: m.Text, Details: map[string]string{
			"a2a_task_id": t.ID.String(),
			"context_id":  t.ContextID,
		}}
		taskID, err := s.store.GetA2AContextTaskForUpdate(ctx, tx.SQL(), agent.ID, t.ContextID)
		switch {
		case err == nil:
			if _, err := tx.Update(ctx, actor, taskservice.Ref{ID: taskID, OrgID: agent.OrgID}, taskservice.UpdateParams{
				AddMessages: []taskservice.Message{message},
				Start:       true,
			}); err != nil {
				return fmt.Errorf("message task %d: %w", taskID, err)
			}
		case errors.Is(err, pgx.ErrNoRows):
			// The task is created, and the agent's prompt written, by the
			// router, as for other tasks created automatically; only the
			// client's message is the client's.
			var messages []taskservice.Message
			if agent.Prompt != "" {
				messages = append(messages, taskservice.Message{Text: agent.Prompt})
			}
			message.Actor = model.A2AActor
			task, err := tx.Create(ctx, taskservice.RouterActor, taskservice.CreateParams{
				Agent:    agent,
				Messages: append(messages, message),
				ChannelMessage: func(task *model.Task) string {
					return fmt.Sprintf("Task %d created by agent %q for an A2A message", task.ID, agent.Name)
				},
			})
			if err != nil {
				return fmt.Errorf("create task of agent %d: %w", agent.ID, err)
			}
			taskID = task.ID
		default:
			return fmt.Errorf("find the context's task: %w", err)
		}
		t.TaskID = taskID
		return s.store.CreateA2ATask(ctx, tx.SQL(), t)
	})
	if err != nil {
		return nil, err
	}
	return t, nil
}

func (s *Service) continueTask(ctx context.Context, agent *model.Agent, m Message) (*model.A2ATask, error) {
	t, err := s.Get(ctx, agent, m.TaskID)
	if err != nil {
		return nil, err
	}
	if t.State.IsTerminal() {
		return nil, ErrTerminal
	}
	if m.ContextID != "" && m.ContextID != t.ContextID {
		return nil, ErrContextMismatch
	}
	err = s.tasks.InTx(ctx, func(tx *taskservice.Tx) error {
		// The gritz task's row is locked before the a2atask's.
		if _, err := tx.Update(ctx, actor, taskservice.Ref{ID: t.TaskID, OrgID: t.OrgID}, taskservice.UpdateParams{
			AddMessages: []taskservice.Message{{Text: m.Text, Details: map[string]string{
				"a2a_task_id": t.ID.String(),
				"context_id":  t.ContextID,
			}}},
			Start: true,
		}); err != nil {
			return fmt.Errorf("message task %d: %w", t.TaskID, err)
		}
		// The a2atask may have turned terminal since it was read: check it
		// again under its lock, and roll the message back if it did.
		t, err = s.store.GetA2ATaskForUpdate(ctx, tx.SQL(), t.ID, t.OrgID)
		if err != nil {
			return err
		}
		if t.State.IsTerminal() {
			return ErrTerminal
		}
		t.Resume()
		return s.store.UpdateA2ATask(ctx, tx.SQL(), t)
	})
	if err != nil {
		return nil, err
	}
	return t, nil
}

// Cancel cancels t, for its A2A client or a user. Its gritz task gets a
// cancel event that doesn't wake it: the task carries on, and its agent reads
// the cancel when its next run starts. The event is delivered by a job
// enqueued with the cancel, so a cancel locks only the a2atask's row and
// never a task's. The caller has checked its access to t, which it read
// without a lock; Cancel checks t's state again under the row lock. Cancel
// returns ErrTerminal for an a2atask in a terminal state.
func (s *Service) Cancel(ctx context.Context, t *model.A2ATask) (*model.A2ATask, error) {
	if t.State.IsTerminal() {
		return nil, ErrTerminal
	}
	err := s.tasks.InTx(ctx, func(tx *taskservice.Tx) error {
		// As in continueTask: check again under the lock.
		var err error
		t, err = s.store.GetA2ATaskForUpdate(ctx, tx.SQL(), t.ID, t.OrgID)
		if err != nil {
			return err
		}
		if t.State.IsTerminal() {
			return ErrTerminal
		}
		t.SetState(model.A2ATaskStateCanceled, "")
		if err := s.store.UpdateA2ATask(ctx, tx.SQL(), t); err != nil {
			return err
		}
		if err := s.jobs.DeliverTx(ctx, tx.SQL(), jobqueue.DeliverArgs{
			OrgID:  t.OrgID,
			TaskID: t.TaskID,
			Event:  cancelEvent(t),
		}); err != nil {
			return fmt.Errorf("deliver cancel to task %d: %w", t.TaskID, err)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return t, nil
}

// cancelEvent is the cancel event of t, for its gritz task.
func cancelEvent(t *model.A2ATask) *model.ExternalPayload {
	return &model.ExternalPayload{
		Source:      Source,
		EventType:   EventTypeCancel,
		Description: "A2A cancel",
		Data:        cancelText,
		Details: map[string]string{
			"a2a_task_id": t.ID.String(),
			"context_id":  t.ContextID,
		},
	}
}
