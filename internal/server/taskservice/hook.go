package taskservice

import (
	"context"

	"github.com/gritzapp/gritz/internal/model"
)

// Hook is told of the changes to a task that matter to work tracked beside
// it, in the transaction that makes them: after the task is changed and
// before its row is written. The Service decides what counts as each
// transition; a Hook is never handed a status to interpret. An error from a
// method fails the change that called it.
type Hook interface {
	// RunCompleted is called when a runner's report moved task from Running
	// to Completed: its run exited on its own, with no command queued. task
	// is still at the version of the run that completed. With messages, the
	// task gets them as wakes and starts again instead of completing.
	RunCompleted(ctx context.Context, tx *Tx, task *model.Task) ([]Message, error)
	// TaskAbandoned is called when a runner's report moved task to Failed, or
	// task was archived: nothing will run it.
	TaskAbandoned(ctx context.Context, tx *Tx, task *model.Task) error
}

// nopHook is the Hook of a Service given none.
type nopHook struct{}

func (nopHook) RunCompleted(context.Context, *Tx, *model.Task) ([]Message, error) { return nil, nil }

func (nopHook) TaskAbandoned(context.Context, *Tx, *model.Task) error { return nil }
