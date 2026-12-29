package a2aservice

import (
	"context"
	"fmt"

	"github.com/gritzapp/gritz/internal/model"
	"github.com/gritzapp/gritz/internal/server/taskservice"
	"github.com/gritzapp/gritz/internal/store"
)

// The status messages of the a2atasks a task leaves open when nothing will run
// it again.
const (
	taskFailedMessage   = "the gritz task working on this failed"
	taskArchivedMessage = "the gritz task working on this was archived"
)

// Hook is the taskservice.Hook that keeps a task's a2atasks in step with it.
// It is built from the store alone, apart from the Service, because the
// Service needs the taskservice.Service that needs the Hook. It reads and
// writes only a2a_tasks, in the task service's transaction, after the task's
// row lock.
type Hook struct {
	store *store.Store
}

// NewHook returns a Hook on st.
func NewHook(st *store.Store) *Hook {
	return &Hook{store: st}
}

// RunCompleted lets the task complete: it returns no messages.
func (h *Hook) RunCompleted(context.Context, *taskservice.Tx, *model.Task) ([]taskservice.Message, error) {
	return nil, nil
}

// TaskAbandoned fails the a2atasks task is responsible for that are still
// open, working (waiting or not) or input-required: no run of task will
// report on them again.
func (h *Hook) TaskAbandoned(ctx context.Context, tx *taskservice.Tx, task *model.Task) error {
	open, err := h.store.ListOpenA2ATasksForUpdate(ctx, tx.SQL(), task.ID)
	if err != nil {
		return fmt.Errorf("list open a2a tasks of task %d: %w", task.ID, err)
	}
	message := taskFailedMessage
	if task.Archived {
		message = taskArchivedMessage
	}
	for _, t := range open {
		t.SetState(model.A2ATaskStateFailed, message)
		if err := h.store.UpdateA2ATask(ctx, tx.SQL(), t); err != nil {
			return fmt.Errorf("fail a2a task %s: %w", t.ID, err)
		}
	}
	return nil
}
