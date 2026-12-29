package a2aservice

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/gritzapp/gritz/internal/model"
	"github.com/gritzapp/gritz/internal/server/eventrouter"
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

// Send routes m: to a new a2atask in its context, or to the a2atask it
// names, which it resumes.
//
// A new a2atask is failed from the start when no task accepted the message.
// A continued one returns ErrNoTask, and nothing is written. Send also
// returns ErrInvalidContextID, ErrNotFound, ErrTerminal and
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
		ID:        uuid.New(),
		OrgID:     agent.OrgID,
		AgentID:   agent.ID,
		ContextID: m.ContextID,
		State:     model.A2ATaskStateWorking,
	}
	err := s.tasks.InTx(ctx, func(tx *taskservice.Tx) error {
		o, err := s.routing.RouteTx(ctx, tx, agent.OrgID, event(t, EventTypeMessage, "A2A message", m.Text))
		if err != nil {
			return err
		}
		taskID, err := s.responsible(ctx, tx, o, 0)
		if err != nil {
			return err
		}
		if taskID == 0 {
			t.SetState(model.A2ATaskStateFailed, noTaskMessage)
		} else {
			t.SetTask(taskID)
		}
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
		o, err := s.routing.RouteTx(ctx, tx, agent.OrgID, event(t, EventTypeMessage, "A2A message", m.Text))
		if err != nil {
			return err
		}
		// The a2atask may have turned terminal since it was read: check it
		// again under its lock, and roll the routing back if it did.
		t, err = s.store.GetA2ATaskForUpdate(ctx, tx.SQL(), t.ID, t.OrgID)
		if err != nil {
			return err
		}
		if t.State.IsTerminal() {
			return ErrTerminal
		}
		taskID, err := s.responsible(ctx, tx, o, t.TaskID)
		if err != nil {
			return err
		}
		if taskID == 0 {
			return ErrNoTask
		}
		t.Resume()
		t.SetTask(taskID)
		return s.store.UpdateA2ATask(ctx, tx.SQL(), t)
	})
	if err != nil {
		return nil, err
	}
	return t, nil
}

// Cancel cancels the agent's a2atask id, for its A2A client, and routes a
// cancel event to its context. A cancel that reaches no task still cancels
// the a2atask. It returns ErrNotFound, and ErrTerminal for an a2atask already
// in a terminal state.
func (s *Service) Cancel(ctx context.Context, agent *model.Agent, id uuid.UUID) (*model.A2ATask, error) {
	t, err := s.Get(ctx, agent, id)
	if err != nil {
		return nil, err
	}
	return s.cancel(ctx, t)
}

// CancelInOrg cancels the org's a2atask id, of any agent, for a user. It
// returns the errors of Cancel.
func (s *Service) CancelInOrg(ctx context.Context, orgID int64, id uuid.UUID) (*model.A2ATask, error) {
	t, err := s.store.GetA2ATask(ctx, nil, id, orgID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return s.cancel(ctx, t)
}

// cancel cancels t, read without a lock, and routes a cancel event to its
// context. The gritz tasks the event reaches carry on.
func (s *Service) cancel(ctx context.Context, t *model.A2ATask) (*model.A2ATask, error) {
	if t.State.IsTerminal() {
		return nil, ErrTerminal
	}
	err := s.tasks.InTx(ctx, func(tx *taskservice.Tx) error {
		if _, err := s.routing.RouteTx(ctx, tx, t.OrgID, event(t, EventTypeCancel, "A2A cancel", cancelText)); err != nil {
			return err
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
		t.SetState(model.A2ATaskStateCanceled, "")
		return s.store.UpdateA2ATask(ctx, tx.SQL(), t)
	})
	if err != nil {
		return nil, err
	}
	return t, nil
}

// event returns the event of type typ about the a2atask t, for its context.
// It carries no actor, so only public triggers and link kind entries admit
// it, and only t's agent's triggers are considered.
func event(t *model.A2ATask, typ, description, data string) model.InputEvent {
	return model.InputEvent{
		Source:      Source,
		Type:        typ,
		Description: description,
		Data:        data,
		URL:         t.ContextURL(),
		Details: map[string]string{
			"a2a_task_id": t.ID.String(),
			"context_id":  t.ContextID,
		},
		AgentID: t.AgentID,
	}
}

// responsible returns the task a routed message makes responsible for an
// a2atask whose responsible task is current (0 for none): the task a trigger
// created; otherwise current, if the event was delivered to it; otherwise the
// lowest-ID task it was delivered to. It returns 0 when the event reached no
// task. A task archived since the plan isn't a candidate: the route holds
// the row locks of the tasks it delivered to, so what is read here holds
// until the transaction ends.
func (s *Service) responsible(ctx context.Context, tx *taskservice.Tx, o eventrouter.RouteOutcome, current int64) (int64, error) {
	for _, m := range o.Triggers {
		if m.TaskID != 0 {
			return m.TaskID, nil
		}
	}
	var lowest int64
	// Deliveries are in ascending task ID.
	for _, d := range o.Deliveries {
		if d.EventID == 0 {
			continue
		}
		task, err := s.store.GetTask(ctx, tx.SQL(), d.TaskID, d.OrgID)
		if err != nil {
			return 0, fmt.Errorf("get delivered task %d: %w", d.TaskID, err)
		}
		if task.Archived {
			continue
		}
		if d.TaskID == current {
			return current, nil
		}
		if lowest == 0 {
			lowest = d.TaskID
		}
	}
	return lowest, nil
}
