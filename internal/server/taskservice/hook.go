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
	// transaction and before the row is written. It isn't called when
	// nothing changed, such as for a rejected runner report or an
	// AutoArchive that archives nothing.
	//
	// It may return messages only when task.JustCompleted(prev): the task
	// then gets the messages of every hook as wakes, in hook order, and
	// starts again once instead of completing. Messages for any other change
	// panic.
	TaskChanged(ctx context.Context, tx *Tx, prev, task *model.Task) ([]Message, error)
}

// taskChanged tells the hooks that task changed from prev, before task is
// written. When they return messages for a completed run, the task starts
// again: the messages are written as wakes from the runner, as a start queued
// behind the run would have been.
func (tx *Tx) taskChanged(ctx context.Context, prev, task *model.Task) error {
	var msgs []Message
	for _, h := range tx.s.hooks {
		m, err := h.TaskChanged(ctx, tx, prev, task)
		if err != nil {
			return fmt.Errorf("task hook: %w", err)
		}
		msgs = append(msgs, m...)
	}
	if len(msgs) == 0 {
		return nil
	}
	if !task.JustCompleted(prev) {
		panic(fmt.Sprintf("taskservice: a hook returned messages for task %d's change from %s to %s, which didn't complete it", task.ID, prev.Status, task.Status))
	}
	for _, m := range msgs {
		if err := tx.s.store.CreateEvent(ctx, tx.sql, &model.Event{
			TaskID:  task.ID,
			OrgID:   task.OrgID,
			Wake:    true,
			Payload: &model.MessagePayload{Text: m.Text, Actor: model.RunnerActor},
		}); err != nil {
			return err
		}
	}
	if !task.Start() {
		panic(fmt.Sprintf("taskservice: completed task %d cannot start", task.ID))
	}
	return nil
}
