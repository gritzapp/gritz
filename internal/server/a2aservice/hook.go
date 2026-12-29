package a2aservice

import (
	"context"
	"fmt"

	"github.com/gritzapp/gritz/internal/model"
	"github.com/gritzapp/gritz/internal/server/taskservice"
)

// The status messages of the open a2atasks of a task that just failed or was
// just archived.
const (
	taskFailedMessage   = "the gritz task working on this failed"
	taskArchivedMessage = "the gritz task working on this was archived"
)

// TaskChanged is the Service's taskservice.Hook. When the task just failed
// or was just archived, it fails the a2atasks the task is responsible for
// that are still open, working (waiting or not) or input-required: no run of
// the task will report on them again. It returns
// no messages, and any other change, a completed run included, returns
// without a query. It reads and writes only a2a_tasks, after the task's row
// lock.
func (s *Service) TaskChanged(ctx context.Context, tx *taskservice.Tx, prev, task *model.Task) ([]taskservice.Message, error) {
	var message string
	switch {
	case task.JustFailed(prev):
		message = taskFailedMessage
	case task.JustArchived(prev):
		message = taskArchivedMessage
	default:
		return nil, nil
	}
	open, err := s.store.ListOpenA2ATasksForUpdate(ctx, tx.SQL(), task.ID)
	if err != nil {
		return nil, fmt.Errorf("list open a2a tasks of task %d: %w", task.ID, err)
	}
	for _, t := range open {
		t.SetState(model.A2ATaskStateFailed, message)
		if err := s.store.UpdateA2ATask(ctx, tx.SQL(), t); err != nil {
			return nil, fmt.Errorf("fail a2a task %s: %w", t.ID, err)
		}
	}
	return nil, nil
}
