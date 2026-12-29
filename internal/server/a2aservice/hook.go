package a2aservice

import (
	"context"
	"fmt"

	"github.com/gritzapp/gritz/internal/model"
	"github.com/gritzapp/gritz/internal/server/taskservice"
)

// The status messages of the a2atasks a task leaves open when nothing will run
// it again.
const (
	taskFailedMessage   = "the gritz task working on this failed"
	taskArchivedMessage = "the gritz task working on this was archived"
)

// RunCompleted is the Service's taskservice.Hook method for a completed run.
// It lets the task complete: it returns no messages.
func (s *Service) RunCompleted(context.Context, *taskservice.Tx, *model.Task) ([]taskservice.Message, error) {
	return nil, nil
}

// TaskAbandoned is the Service's taskservice.Hook method for a failed or
// archived task. It fails the a2atasks task is responsible for that are
// still open, working (waiting or not) or input-required: no run of task will
// report on them again. It reads and writes only a2a_tasks, after the task's
// row lock.
func (s *Service) TaskAbandoned(ctx context.Context, tx *taskservice.Tx, task *model.Task) error {
	open, err := s.store.ListOpenA2ATasksForUpdate(ctx, tx.SQL(), task.ID)
	if err != nil {
		return fmt.Errorf("list open a2a tasks of task %d: %w", task.ID, err)
	}
	message := taskFailedMessage
	if task.Archived {
		message = taskArchivedMessage
	}
	for _, t := range open {
		t.SetState(model.A2ATaskStateFailed, message)
		if err := s.store.UpdateA2ATask(ctx, tx.SQL(), t); err != nil {
			return fmt.Errorf("fail a2a task %s: %w", t.ID, err)
		}
	}
	return nil
}
