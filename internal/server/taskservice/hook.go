package taskservice

import (
	"context"

	"github.com/gritzapp/gritz/internal/model"
)

// Hook is told of the changes to a task that matter to work tracked beside
// it, in the transaction that makes them: after the task is changed and
// before its row is written. The Service decides what counts as each
// transition; a Hook is never handed a status to interpret. Hooks are
// called in the order they were added (see Service.AddHook), and the first
// error stops the rest and fails the change.
type Hook interface {
	// RunCompleted is called when a runner's report moved task from Running
	// to Completed: its run exited on its own, with no command queued. task
	// is still at the version of the run that completed. Every hook is
	// called, and when any returns messages, the task gets all of them as
	// wakes, in hook order, and starts again once instead of completing.
	RunCompleted(ctx context.Context, tx *Tx, task *model.Task) ([]Message, error)
	// TaskAbandoned is called when a runner's report moved task to Failed, or
	// task was archived: nothing will run it.
	TaskAbandoned(ctx context.Context, tx *Tx, task *model.Task) error
}
