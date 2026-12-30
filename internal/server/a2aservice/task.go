package a2aservice

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/gritzapp/gritz/internal/model"
	"github.com/gritzapp/gritz/internal/server/taskservice"
	"github.com/jackc/pgx/v5"
)

// cancelText is the data of a cancel event. An A2A client, the gritz task
// that started the a2atask or a gritz user may have canceled it.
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
	t, err := s.get(ctx, agent.OrgID, id)
	if err != nil {
		return nil, err
	}
	if t.AgentID != agent.ID || t.CallerTaskID != 0 {
		return nil, ErrNotFound
	}
	return t, nil
}

// get returns the org's a2atask id, read without a lock, or ErrNotFound.
func (s *Service) get(ctx context.Context, orgID int64, id uuid.UUID) (*model.A2ATask, error) {
	t, err := s.store.GetA2ATask(ctx, nil, id, orgID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return t, nil
}

// Send hands m to a gritz task of the agent, as a message from the outside
// A2A client that wakes it: a message to an a2atask goes to its gritz task,
// which it resumes; a new a2atask goes to the unarchived gritz task already
// handling its context, if there is one, and otherwise to a new gritz task
// of the agent, started with the agent's prompt.
//
// Send returns ErrInvalidContextID, ErrNotFound, ErrTerminal and
// ErrContextMismatch.
func (s *Service) Send(ctx context.Context, agent *model.Agent, m Message) (*model.A2ATask, error) {
	if m.TaskID != uuid.Nil {
		t, err := s.Get(ctx, agent, m.TaskID)
		if err != nil {
			return nil, err
		}
		return s.continueTask(ctx, t, m)
	}
	t, err := newA2ATask(agent, 0, m)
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
// caller task callerTaskID, or for an outside client when it is 0. It isn't
// written, and has no gritz task yet (see start).
func newA2ATask(agent *model.Agent, callerTaskID int64, m Message) (*model.A2ATask, error) {
	if m.ContextID == "" {
		m.ContextID = uuid.NewString()
	} else if !contextIDPattern.MatchString(m.ContextID) {
		return nil, ErrInvalidContextID
	}
	return &model.A2ATask{
		ID:           uuid.New(),
		OrgID:        agent.OrgID,
		AgentID:      agent.ID,
		ContextID:    m.ContextID,
		CallerTaskID: callerTaskID,
		FirstMessage: m.Text,
		State:        model.A2ATaskStateWorking,
	}, nil
}

// start hands t's first message to the gritz task handling its context, or
// to a new one, as a message from t's client, and writes t with that task as
// its responsible task. A caller task's message is also recorded on its own
// timeline. The caller of start holds what orders the context's first
// messages: the context's lock for an outside client, the caller task's row
// for a caller.
func (s *Service) start(ctx context.Context, tx *taskservice.Tx, agent *model.Agent, t *model.A2ATask) error {
	client, err := s.client(ctx, tx.SQL(), t)
	if err != nil {
		return err
	}
	message := taskservice.Message{Text: t.FirstMessage, Details: details(t)}
	taskID, err := s.store.GetA2AContextTaskForUpdate(ctx, tx.SQL(), agent.ID, t.CallerTaskID, t.ContextID)
	switch {
	case err == nil:
		if _, err := tx.Update(ctx, taskservice.Actor{Actor: client}, taskservice.Ref{ID: taskID, OrgID: agent.OrgID}, taskservice.UpdateParams{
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
		message.Actor = client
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
	if err := s.store.CreateA2ATask(ctx, tx.SQL(), t); err != nil {
		return err
	}
	return s.sent(ctx, tx, t, t.FirstMessage)
}

// sent records the message text that t's caller task just sent on the
// caller's own timeline, addressed to t's responsible task. The caller of
// sent holds the caller task's row. It does nothing for an outside client.
func (s *Service) sent(ctx context.Context, tx *taskservice.Tx, t *model.A2ATask, text string) error {
	if t.CallerTaskID == 0 {
		return nil
	}
	to, err := s.responsible(ctx, tx.SQL(), t)
	if err != nil {
		return err
	}
	return s.say(ctx, tx, t.CallerTaskID, t, to, text, "")
}

// continueTask hands m to the gritz task of the open a2atask t, which its
// client (an outside client or its caller) read without a lock, as a message
// from the client, and resumes t. A caller task's message is also recorded
// on its own timeline, in the same transaction.
func (s *Service) continueTask(ctx context.Context, t *model.A2ATask, m Message) (*model.A2ATask, error) {
	if t.State.IsTerminal() {
		return nil, ErrTerminal
	}
	if m.ContextID != "" && m.ContextID != t.ContextID {
		return nil, ErrContextMismatch
	}
	err := s.tasks.InTx(ctx, func(tx *taskservice.Tx) error {
		// The tasks' rows are locked before the a2atask's: the caller's,
		// whose timeline the message is written to, then the responsible
		// task's.
		if t.CallerTaskID != 0 {
			if _, err := s.store.GetTaskForUpdate(ctx, tx.SQL(), t.CallerTaskID, t.OrgID); err != nil {
				return fmt.Errorf("lock task %d: %w", t.CallerTaskID, err)
			}
		}
		client, err := s.client(ctx, tx.SQL(), t)
		if err != nil {
			return err
		}
		if _, err := tx.Update(ctx, taskservice.Actor{Actor: client}, taskservice.Ref{ID: t.TaskID, OrgID: t.OrgID}, taskservice.UpdateParams{
			AddMessages: []taskservice.Message{{Text: m.Text, Details: details(t)}},
			Start:       true,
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
		if err := s.save(ctx, tx, t); err != nil {
			return err
		}
		return s.sent(ctx, tx, t, m.Text)
	})
	if err != nil {
		return nil, err
	}
	return t, nil
}

// Cancel cancels t, for its outside A2A client or a user, and adds a cancel
// event to its gritz task without waking it: the task carries on, and its
// agent reads the cancel when its next run starts. A caller task is told,
// since it wasn't the one to cancel (see CancelCall). The caller of Cancel
// has checked its access to t, which it read without a lock; Cancel checks
// t's state again under the row lock. Cancel returns ErrTerminal for an
// a2atask in a terminal state.
func (s *Service) Cancel(ctx context.Context, t *model.A2ATask) (*model.A2ATask, error) {
	return s.cancel(ctx, t, false)
}

// cancelEvent is the cancel event of t, for its gritz task.
func cancelEvent(t *model.A2ATask) *model.ExternalPayload {
	return &model.ExternalPayload{
		Source:      Source,
		EventType:   EventTypeCancel,
		Description: "A2A cancel",
		Data:        cancelText,
		Details:     details(t),
	}
}

func (s *Service) cancel(ctx context.Context, t *model.A2ATask, byCaller bool) (*model.A2ATask, error) {
	if t.State.IsTerminal() {
		return nil, ErrTerminal
	}
	err := s.tasks.InTx(ctx, func(tx *taskservice.Tx) error {
		if _, err := tx.Attach(ctx, taskservice.Ref{ID: t.TaskID, OrgID: t.OrgID}, cancelEvent(t), false); err != nil {
			return fmt.Errorf("add cancel to task %d: %w", t.TaskID, err)
		}
		// As in continueTask: check again under the lock.
		var err error
		t, err = s.store.GetA2ATaskForUpdate(ctx, tx.SQL(), t.ID, t.OrgID)
		if err != nil {
			return err
		}
		if t.State.IsTerminal() {
			return ErrTerminal
		}
		if byCaller {
			t.CancelByCaller()
		} else {
			t.SetState(model.A2ATaskStateCanceled, "")
		}
		return s.save(ctx, tx, t)
	})
	if err != nil {
		return nil, err
	}
	return t, nil
}
