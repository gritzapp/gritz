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

// cancelText is the data of a cancel event. The a2atask's client or a gritz
// user may have canceled it, or its caller task was archived.
const cancelText = "This A2A task was canceled. Stop working on it: it can no longer be updated."

// Message is a client's message to an agent, an outside client's or a
// caller task's.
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

// Get returns the a2atask id of the agent's outside clients, read without a
// lock. It returns ErrNotFound when the agent has no such a2atask, which
// includes one a gritz task started: only its caller is its client.
func (s *Service) Get(ctx context.Context, agent *model.Agent, id uuid.UUID) (*model.A2ATask, error) {
	t, err := s.store.GetA2ATask(ctx, nil, id, agent.OrgID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if t.AgentID != agent.ID || t.CallerTaskID != 0 {
		return nil, ErrNotFound
	}
	return t, nil
}

// Send hands m to a gritz task of the agent, as a message from the outside
// A2A client that wakes it: a message to an a2atask goes to its gritz task,
// which it resumes; a new a2atask goes to the unarchived gritz task already
// handling its context for outside clients, if there is one, and otherwise
// to a new gritz task of the agent, started with the agent's prompt.
//
// Send returns ErrInvalidContextID, ErrNotFound, ErrTerminal and
// ErrContextMismatch.
func (s *Service) Send(ctx context.Context, agent *model.Agent, m Message) (*model.A2ATask, error) {
	if m.TaskID != uuid.Nil {
		t, err := s.Get(ctx, agent, m.TaskID)
		if err != nil {
			return nil, err
		}
		return s.tasks.InTxValue(ctx, func(tx *taskservice.Tx) (*model.A2ATask, error) {
			return s.continueTask(ctx, tx, t, m)
		})
	}
	t, err := newA2ATask(agent, nil, m)
	if err != nil {
		return nil, err
	}
	err = s.tasks.InTx(ctx, func(tx *taskservice.Tx) error {
		// The context's lock orders the first messages of its new a2atasks,
		// so that of two at once, the second finds the gritz task the first
		// created instead of creating another.
		if err := s.store.LockA2AContext(ctx, tx.SQL(), agent.ID, t.ContextID); err != nil {
			return fmt.Errorf("lock context: %w", err)
		}
		return s.start(ctx, tx, agent, t)
	})
	if err != nil {
		return nil, err
	}
	return t, nil
}

// newA2ATask returns the working a2atask m starts at the agent for the
// caller task, or for an outside client when caller is nil. It isn't
// written, and has no gritz task yet (see start). It returns
// ErrInvalidContextID.
func newA2ATask(agent *model.Agent, caller *model.Task, m Message) (*model.A2ATask, error) {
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
	if caller != nil {
		t.CallerAgentID = caller.AgentID
		t.CallerTaskID = caller.ID
	}
	return t, nil
}

// start hands t's first message to the gritz task handling its context for
// its client, or to a new one, as a message from its client that wakes it,
// and writes t with that task as its responsible task. The caller of start holds
// what orders the context's first messages: the context's lock for an
// outside client, the caller task's row for a caller.
func (s *Service) start(ctx context.Context, tx *taskservice.Tx, agent *model.Agent, t *model.A2ATask) error {
	caller := t.Caller()
	message := taskservice.Message{Text: t.FirstMessage, Details: t.Details()}
	taskID, err := s.store.GetA2AContextTaskForUpdate(ctx, tx.SQL(), agent.ID, t.CallerTaskID, t.ContextID)
	switch {
	case err == nil:
		if _, err := tx.Update(ctx, taskservice.Actor{Actor: caller}, taskservice.Ref{ID: taskID, OrgID: agent.OrgID}, taskservice.UpdateParams{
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
		message.Actor = caller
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
}

// continueTask hands m to the gritz task of the open a2atask t, which its
// client read without a lock, as a message from its client that wakes it,
// and resumes t. It returns t as it locked and wrote it. The caller of
// continueTask has checked that t is the client's, and holds whatever tasks
// row comes before the responsible task's.
func (s *Service) continueTask(ctx context.Context, tx *taskservice.Tx, t *model.A2ATask, m Message) (*model.A2ATask, error) {
	if t.State.IsTerminal() {
		return nil, ErrTerminal
	}
	if m.ContextID != "" && m.ContextID != t.ContextID {
		return nil, ErrContextMismatch
	}
	// The responsible task's row is locked before the a2atask's.
	if _, err := tx.Update(ctx, taskservice.Actor{Actor: t.Caller()}, taskservice.Ref{ID: t.TaskID, OrgID: t.OrgID}, taskservice.UpdateParams{
		AddMessages: []taskservice.Message{{Text: m.Text, Details: t.Details()}},
		Start:       true,
	}); err != nil {
		return nil, fmt.Errorf("message task %d: %w", t.TaskID, err)
	}
	// The a2atask may have turned terminal since it was read: check it
	// again under its lock, and roll the message back if it did.
	t, err := s.store.GetA2ATaskForUpdate(ctx, tx.SQL(), t.ID, t.OrgID)
	if err != nil {
		return nil, err
	}
	if t.State.IsTerminal() {
		return nil, ErrTerminal
	}
	t.Resume()
	if err := s.store.UpdateA2ATask(ctx, tx.SQL(), t); err != nil {
		return nil, err
	}
	return t, nil
}

// Cancel cancels t, for its outside A2A client or a user. Its gritz task gets
// a cancel event that doesn't wake it: the task carries on, and its agent
// reads the cancel when its next run starts. A caller task, whose a2atask
// only a user can cancel here, is told and woken (its own cancel is
// CancelCall). Both entries are delivered by jobs enqueued with the cancel,
// so a cancel locks only the a2atask's row and never a task's. The caller
// has checked its access to t, which it read without a lock; Cancel checks
// t's state again under the row lock. Cancel returns ErrTerminal for an
// a2atask in a terminal state.
func (s *Service) Cancel(ctx context.Context, t *model.A2ATask) (*model.A2ATask, error) {
	return s.cancelOpen(ctx, t, true)
}

// cancelOpen cancels t, which its client or a user read without a lock, in
// a transaction of its own that locks only t's row. tell says whether t's
// caller task, if it has one, is told: it is unless it is the one canceling.
// It returns t as it wrote it, and ErrTerminal for an a2atask in a terminal
// state.
func (s *Service) cancelOpen(ctx context.Context, t *model.A2ATask, tell bool) (*model.A2ATask, error) {
	if t.State.IsTerminal() {
		return nil, ErrTerminal
	}
	return s.tasks.InTxValue(ctx, func(tx *taskservice.Tx) (*model.A2ATask, error) {
		// As in continueTask: check again under the lock.
		t, err := s.store.GetA2ATaskForUpdate(ctx, tx.SQL(), t.ID, t.OrgID)
		if err != nil {
			return nil, err
		}
		if t.State.IsTerminal() {
			return nil, ErrTerminal
		}
		if err := s.cancel(ctx, tx, t); err != nil {
			return nil, err
		}
		if tell && t.CallerTaskID != 0 {
			if err := s.jobs.DeliverTx(ctx, tx.SQL(), jobqueue.DeliverArgs{
				OrgID:  t.OrgID,
				TaskID: t.CallerTaskID,
				Event:  statusEvent(t),
				Wake:   true,
			}); err != nil {
				return nil, fmt.Errorf("deliver cancel of a2a task %s to task %d: %w", t.ID, t.CallerTaskID, err)
			}
		}
		return t, nil
	})
}

// cancel moves the open a2atask t, whose row tx holds, to canceled, and
// enqueues the cancel event of its responsible task, which doesn't wake it.
// Every cancel goes through it: a client's, a user's, and the archiving of
// t's caller task. The event is delivered by a job because no cancel holds
// the responsible task's row: an archiving caller holds its own, which comes
// before it in the lock order.
func (s *Service) cancel(ctx context.Context, tx *taskservice.Tx, t *model.A2ATask) error {
	t.SetState(model.A2ATaskStateCanceled, "")
	if err := s.store.UpdateA2ATask(ctx, tx.SQL(), t); err != nil {
		return fmt.Errorf("cancel a2a task %s: %w", t.ID, err)
	}
	if err := s.jobs.DeliverTx(ctx, tx.SQL(), jobqueue.DeliverArgs{
		OrgID:  t.OrgID,
		TaskID: t.TaskID,
		Event: &model.ExternalPayload{
			Source:      Source,
			EventType:   EventTypeCancel,
			Description: "A2A cancel",
			Data:        cancelText,
			Details:     t.Details(),
		},
	}); err != nil {
		return fmt.Errorf("deliver cancel of a2a task %s to task %d: %w", t.ID, t.TaskID, err)
	}
	return nil
}
