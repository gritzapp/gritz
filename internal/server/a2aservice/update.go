package a2aservice

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/gritzapp/gritz/internal/model"
	"github.com/gritzapp/gritz/internal/server/taskservice"
	"github.com/jackc/pgx/v5"
)

// Update applies the agent's state change to the a2atask id, on behalf of
// the task taskID, which becomes its responsible task. state is completed,
// failed, rejected or input-required, and message is the status message.
//
// The task must be responsible for the a2atask or hold an enabled link to its
// context. Update returns ErrNotFound when it is neither, or when the org has
// no such a2atask; ErrCallerInactive when the task has never run or is
// archived or failed; and ErrTerminal for an a2atask in a terminal state.
func (s *Service) Update(ctx context.Context, orgID, taskID int64, id uuid.UUID, state model.A2ATaskState, message string) error {
	switch state {
	case model.A2ATaskStateCompleted, model.A2ATaskStateFailed, model.A2ATaskStateRejected, model.A2ATaskStateInputRequired:
	default:
		panic("a2aservice: Update to " + string(state))
	}
	return s.update(ctx, orgID, taskID, id, func(_ *model.Task, t *model.A2ATask) {
		t.SetState(state, message)
	})
}

// Wait marks the a2atask id as waiting for the current run of the task
// taskID, which becomes its responsible task, with reason as its status
// message. It returns the errors of Update.
func (s *Service) Wait(ctx context.Context, orgID, taskID int64, id uuid.UUID, reason string) error {
	return s.update(ctx, orgID, taskID, id, func(task *model.Task, t *model.A2ATask) {
		t.Wait(task.Version, reason)
	})
}

// update locks the task, then the a2atask, checks the task may change it,
// makes the task responsible for it, applies f, writes it and records the
// report on the task's timeline.
//
// The task's row is locked first because the a2atask may move to it from
// another task: holding it serializes the move with the task's own archive
// or failure, in which the task hook closes the a2atasks the task is
// responsible for, so the move either lands first and is closed with the
// rest, or finds the task closed.
func (s *Service) update(ctx context.Context, orgID, taskID int64, id uuid.UUID, f func(task *model.Task, t *model.A2ATask)) error {
	return s.tasks.InTx(ctx, func(tx *taskservice.Tx) error {
		task, err := s.store.GetTaskForUpdate(ctx, tx.SQL(), taskID, orgID)
		if err != nil {
			return fmt.Errorf("lock task %d: %w", taskID, err)
		}
		if task.Version == 0 || task.Archived || task.Status == model.TaskStatusFailed {
			return ErrCallerInactive
		}
		t, err := s.store.GetA2ATaskForUpdate(ctx, tx.SQL(), id, orgID)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if t.TaskID != task.ID {
			linked, err := s.store.TaskHasEnabledLink(ctx, tx.SQL(), task.ID, t.ContextURL())
			if err != nil {
				return err
			}
			if !linked {
				return ErrNotFound
			}
		}
		if t.State.IsTerminal() {
			return fmt.Errorf("a2a task is %s: %w", t.State, ErrTerminal)
		}
		t.SetTask(task.ID)
		f(task, t)
		if err := s.store.UpdateA2ATask(ctx, tx.SQL(), t); err != nil {
			return err
		}
		// The report is a message from the task, like a reply: it doesn't
		// wake the task and isn't in its agent's brief.
		state := string(t.State)
		if t.WaitingRun != 0 {
			state = "waiting"
		}
		if err := s.store.CreateEvent(ctx, tx.SQL(), &model.Event{
			TaskID: task.ID,
			OrgID:  orgID,
			Payload: &model.MessagePayload{
				Text:  t.StatusMessage,
				Actor: model.TaskActor,
				Details: map[string]string{
					"a2a_task_id": t.ID.String(),
					"context_id":  t.ContextID,
					"state":       state,
				},
			},
		}); err != nil {
			return fmt.Errorf("record report on a2a task %s: %w", t.ID, err)
		}
		tx.Notify(model.Notification{
			Type:      "change",
			Resources: []model.NotificationResource{{Action: "appended", Type: "task_events", ID: task.ID}},
			OrgID:     orgID,
			Time:      time.Now(),
		})
		return nil
	})
}
