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
// the task taskID. state is completed, failed, rejected or input-required,
// and message is the status message.
//
// The task must be responsible for the a2atask. Update returns ErrNotFound
// when it isn't, or when the org has no such a2atask, and ErrTerminal for an
// a2atask in a terminal state, which is every a2atask of a task that failed
// or was archived.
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
// taskID, with reason as its status message. It returns the errors of
// Update.
func (s *Service) Wait(ctx context.Context, orgID, taskID int64, id uuid.UUID, reason string) error {
	return s.update(ctx, orgID, taskID, id, func(task *model.Task, t *model.A2ATask) {
		t.Wait(task.Version, reason)
	})
}

// update locks the task, then the a2atask, checks the task may change it,
// applies f, writes it and records the report on the task's timeline. The
// task's row is locked first, as everywhere.
func (s *Service) update(ctx context.Context, orgID, taskID int64, id uuid.UUID, f func(task *model.Task, t *model.A2ATask)) error {
	return s.tasks.InTx(ctx, func(tx *taskservice.Tx) error {
		task, err := s.store.GetTaskForUpdate(ctx, tx.SQL(), taskID, orgID)
		if err != nil {
			return fmt.Errorf("lock task %d: %w", taskID, err)
		}
		t, err := s.store.GetA2ATaskForUpdate(ctx, tx.SQL(), id, orgID)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if t.TaskID != task.ID {
			return ErrNotFound
		}
		if t.State.IsTerminal() {
			return fmt.Errorf("a2a task is %s: %w", t.State, ErrTerminal)
		}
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
