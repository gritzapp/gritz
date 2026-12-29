package taskservice

import (
	"context"
	"fmt"

	"github.com/gritzapp/gritz/internal/model"
)

// Hook is told of every change the Service makes to an existing task, in the
// transaction that makes it. Hooks are called in the order they were added
// (see Service.AddHook), and the first error stops the rest and fails the
// change. What a change means is named on the task (model.Task.JustCompleted,
// JustFailed, JustArchived), so a hook interprets no status itself.
type Hook interface {
	// TaskChanged is called after task changed from prev, in the change's
	// transaction, after the change's lifecycle event is written and before
	// the row is written, so events a hook writes follow the lifecycle event
	// on the timeline. It isn't called when nothing changed, such as for a
	// rejected runner report or an AutoArchive that archives nothing.
	//
	// It may return external events only when task.JustCompleted(prev): the
	// task then gets the events of every hook as wakes, in hook order, and
	// starts again once instead of completing. Events for any other change
	// panic.
	TaskChanged(ctx context.Context, tx *Tx, prev, task *model.Task) ([]*model.ExternalPayload, error)
}

// changed tells the hooks that task changed from prev, after the change's
// lifecycle event is written and before task is. When they return external
// events for a completed run, the task starts again: the events are written
// as wakes, and the task goes back to pending as for a start queued behind
// the run.
func (tx *Tx) changed(ctx context.Context, prev, task *model.Task) error {
	var events []*model.ExternalPayload
	for _, h := range tx.s.hooks {
		evs, err := h.TaskChanged(ctx, tx, prev, task)
		if err != nil {
			return fmt.Errorf("task hook: %w", err)
		}
		events = append(events, evs...)
	}
	if len(events) == 0 {
		return nil
	}
	if !task.JustCompleted(prev) {
		panic(fmt.Sprintf("taskservice: a hook returned events for task %d's change from %s to %s, which didn't complete it", task.ID, prev.Status, task.Status))
	}
	for _, ev := range events {
		if err := tx.s.store.CreateEvent(ctx, tx.sql, &model.Event{
			TaskID:  task.ID,
			OrgID:   task.OrgID,
			Wake:    true,
			Payload: ev,
		}); err != nil {
			return err
		}
	}
	if !task.Start() {
		panic(fmt.Sprintf("taskservice: completed task %d cannot start", task.ID))
	}
	return nil
}
