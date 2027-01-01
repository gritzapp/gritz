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

// Message is a client's message, an outside client's or a caller task's.
type Message struct {
	// TaskID is the a2atask the message continues, or uuid.Nil for a new
	// one.
	TaskID uuid.UUID
	// ContextID is the context ID of the gritz task a new a2atask goes to.
	// Empty is a new gritz task, and the a2atask's own for a continued one.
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
// which it resumes; a new a2atask goes to the unarchived gritz task of the
// agent that has the message's context ID, and with no context ID to a new
// gritz task of the agent, started with the agent's prompt.
//
// Send returns ErrNotFound, ErrTerminal, ErrContextMismatch,
// ErrContextNotFound, ErrContextAgent and ErrContextArchived.
func (s *Service) Send(ctx context.Context, agent *model.Agent, m Message) (*model.A2ATask, error) {
	return s.send(ctx, agent, Call{OrgID: agent.OrgID, Message: m})
}

// send is Send and Call: it hands c.Message to its task for an outside
// client of agent, or for the caller task c.TaskID when agent is nil.
func (s *Service) send(ctx context.Context, agent *model.Agent, c Call) (*model.A2ATask, error) {
	// The task the message goes to is found before any row is locked, so
	// that lockTasks can order the locks. An a2atask's task and a task's
	// context ID never change, so an unlocked read is safe.
	m := c.Message
	var continued *model.A2ATask
	var targetID int64
	switch {
	case m.TaskID != uuid.Nil:
		var err error
		if agent != nil {
			continued, err = s.Get(ctx, agent, m.TaskID)
		} else {
			continued, err = s.getForCaller(ctx, c.OrgID, c.TaskID, m.TaskID)
		}
		if err != nil {
			return nil, err
		}
		targetID = continued.TaskID
	case m.ContextID != "":
		target, err := s.contextTask(ctx, c.OrgID, m.ContextID)
		switch {
		case err != nil:
			return nil, err
		case agent != nil && target.AgentID != agent.ID:
			return nil, ErrContextAgent
		case target.ID == c.TaskID:
			return nil, ErrSelf
		}
		targetID = target.ID
	}
	return s.tasks.InTxValue(ctx, func(tx *taskservice.Tx) (*model.A2ATask, error) {
		caller, target, err := s.lockTasks(ctx, tx, c.OrgID, c.TaskID, targetID)
		if err != nil {
			return nil, err
		}
		var t *model.A2ATask
		switch {
		case caller != nil && caller.Archived:
			return nil, fmt.Errorf("task %d is archived: %w", caller.ID, ErrNotCallable)
		case continued != nil:
			t, err = s.continueTask(ctx, tx, continued, m)
		case target != nil && target.Archived:
			return nil, ErrContextArchived
		case target == nil && caller != nil:
			t, err = s.startCall(ctx, tx, caller, c)
		default:
			t, err = s.start(ctx, tx, agent, target, caller, m.Text)
		}
		if err != nil || caller == nil {
			return t, err
		}
		return t, s.sent(ctx, tx, t, m.Text)
	})
}

// contextTask returns the org's task with the context ID, read without a
// lock. It returns ErrContextNotFound when the org has none.
func (s *Service) contextTask(ctx context.Context, orgID int64, contextID string) (*model.Task, error) {
	id, err := uuid.Parse(contextID)
	if err != nil {
		return nil, ErrContextNotFound
	}
	task, err := s.store.GetTaskByContextID(ctx, nil, orgID, id.String())
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrContextNotFound
	}
	return task, err
}

// lockTasks locks the rows of the org's tasks callerID and targetID, in
// ascending ID, and returns them: either may be the older (see the package
// doc). An ID of 0 is no task, returned as nil.
func (s *Service) lockTasks(ctx context.Context, tx *taskservice.Tx, orgID, callerID, targetID int64) (caller, target *model.Task, err error) {
	tasks := map[int64]*model.Task{}
	for _, id := range []int64{min(callerID, targetID), max(callerID, targetID)} {
		if id == 0 {
			continue
		}
		if tasks[id], err = s.store.GetTaskForUpdate(ctx, tx.SQL(), id, orgID); err != nil {
			return nil, nil, fmt.Errorf("lock task %d: %w", id, err)
		}
	}
	return tasks[callerID], tasks[targetID], nil
}

// start starts an a2atask with text as its first message, for the caller
// task, or for an outside client when caller is nil: on the unarchived task
// target, whose row its caller holds, or on a new task of agent when target
// is nil. The message is the client's and wakes the task.
func (s *Service) start(ctx context.Context, tx *taskservice.Tx, agent *model.Agent, target, caller *model.Task, text string) (*model.A2ATask, error) {
	t := &model.A2ATask{
		ID:           uuid.New(),
		FirstMessage: text,
		State:        model.A2ATaskStateWorking,
	}
	if caller != nil {
		t.CallerAgentID = caller.AgentID
		t.CallerTaskID = caller.ID
	}
	message := taskservice.Message{Text: text, Details: t.Details()}
	if target != nil {
		if _, err := tx.Update(ctx, taskservice.Actor{Actor: t.Caller()}, taskservice.Ref{ID: target.ID, OrgID: target.OrgID}, taskservice.UpdateParams{
			AddMessages: []taskservice.Message{message},
			Start:       true,
		}); err != nil {
			return nil, fmt.Errorf("message task %d: %w", target.ID, err)
		}
	} else {
		// The task is created, and the agent's prompt written, by the
		// router, as for other tasks created automatically; only the
		// client's message is the client's.
		var messages []taskservice.Message
		if agent.Prompt != "" {
			messages = append(messages, taskservice.Message{Text: agent.Prompt})
		}
		message.Actor = t.Caller()
		var err error
		target, err = tx.Create(ctx, taskservice.RouterActor, taskservice.CreateParams{
			Agent:    agent,
			Messages: append(messages, message),
			ChannelMessage: func(task *model.Task) string {
				return fmt.Sprintf("Task %d created by agent %q for an A2A message", task.ID, agent.Name)
			},
		})
		if err != nil {
			return nil, fmt.Errorf("create task of agent %d: %w", agent.ID, err)
		}
	}
	t.OrgID, t.AgentID, t.TaskID, t.ContextID = target.OrgID, target.AgentID, target.ID, target.ContextID
	return t, s.store.CreateA2ATask(ctx, tx.SQL(), t)
}

// continueTask hands m to the gritz task of the open a2atask t, which its
// client read without a lock, as a message from its client that wakes it,
// and resumes t. It returns t as it locked and wrote it. The caller of
// continueTask has checked that t is the client's, and holds the
// responsible task's row.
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
