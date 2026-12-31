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
// applies f, writes it and records the report on the task's timeline, as a
// message to the a2atask's client. A caller task is told of every report but
// a wait, which isn't waiting on it. The task's row is locked first, as
// everywhere, and no other task's is locked.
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
		// The report is the task's reply to the a2atask's client.
		ref := taskservice.Ref{ID: task.ID, OrgID: orgID}
		if err := tx.Reply(ctx, taskservice.Actor{Actor: model.TaskActor}, ref, taskservice.Message{
			Text:    t.StatusMessage,
			To:      t.Caller(),
			Details: t.ReportDetails(),
		}); err != nil {
			return fmt.Errorf("record report on a2a task %s: %w", t.ID, err)
		}
		if t.State == model.A2ATaskStateWorking {
			// waiting
			return nil
		}
		if t.CallerTaskID != 0 {
			if err := s.jobs.DeliverTx(ctx, tx.SQL(), jobqueue.DeliverArgs{
				OrgID:   t.OrgID,
				TaskID:  t.CallerTaskID,
				Message: &model.MessagePayload{Actor: t.Worker(), Text: t.StatusMessage, Details: t.CallerReportDetails()},
				Wake:    true,
			}); err != nil {
				return fmt.Errorf("deliver report on a2a task %s to task %d: %w", t.ID, t.CallerTaskID, err)
			}
		}
		return nil
	})
}
