package taskservice

import (
	"context"
	"fmt"
	"time"

	"github.com/gritzapp/gritz/internal/model"
)

// ApplyRunnerEvent folds a runner's report of the task ref into it. ev must
// be about that task. A report the task's state rejects (a stale run, a
// reconcile) leaves the task as it is and notifies nobody.
//
// A report that completes a run calls the hooks' RunCompleted, and when they
// return messages, the task gets them and starts again in the same fold:
// Running to Pending at the next version, as for a start queued behind the
// run. A report that fails the task calls TaskAbandoned.
func (tx *Tx) ApplyRunnerEvent(ctx context.Context, a Actor, ref Ref, ev *model.RunnerEvent) error {
	if ev.TaskID != ref.ID {
		panic(fmt.Sprintf("taskservice: ApplyRunnerEvent got an event of task %d for task %d", ev.TaskID, ref.ID))
	}
	task, err := tx.load(ctx, a, ref)
	if err != nil {
		return err
	}
	// The fold mutates the task in place (it can bump the version and clear
	// the command), so the original and updated tasks are logged side by side
	// to diagnose stale-vs-state rejections and read applied events as a
	// transition.
	from := task.Clone()
	applied := task.ApplyRunnerEvent(ev)
	tx.s.log.InfoContext(ctx, "runner event received",
		"task_id", ev.TaskID,
		"event", ev.Event,
		"version", ev.Version,
		"reason", ev.Reason,
		"applied", applied,
		"original", from,
		"updated", task,
	)
	if !applied {
		return nil
	}
	if err := tx.runHook(ctx, from, task); err != nil {
		return err
	}
	st := tx.s.store
	if err := st.UpdateTask(ctx, tx.sql, task); err != nil {
		return err
	}
	// The sandbox lifecycle event goes beside the status fold (status is the
	// materialized projection), then the command event when the fold changed
	// the command (a clear, or a server-issued stop).
	if lev, ok := ev.LifecycleEvent(task, from.Status); ok {
		if err := st.CreateEvent(ctx, tx.sql, lev); err != nil {
			return err
		}
	}
	if err := tx.writeCommandEvent(ctx, from, task); err != nil {
		return err
	}
	n := model.Notification{
		Type: "change",
		Resources: []model.NotificationResource{
			{Action: "updated", Type: "task", ID: task.ID},
			{Action: "appended", Type: "task_events", ID: task.ID},
		},
		OrgID:    ref.OrgID,
		Runner:   task.PendingRunner(),
		UserID:   a.UserID,
		ClientID: a.ClientID,
		Time:     time.Now(),
	}
	// Only a fold that changed the status to a terminal one speaks. Completed,
	// failed and cancelled are unambiguous and agent-actionable; the
	// non-terminal transitions (running, restarting, pending re-queue) don't
	// carry enough context to say anything useful, so the eventual terminal
	// event speaks for them. The terminal status is stamped on the
	// notification so subscribers like `gritz notify` can filter to outcomes
	// that need attention. A reset leaves a finished task as it was, and must
	// not announce its outcome again.
	if task.Status != from.Status {
		switch task.Status {
		case model.TaskStatusCompleted:
			n.TaskStatus = task.Status
			n.ChannelMessage = fmt.Sprintf("Task %d completed.", task.ID)
		case model.TaskStatusFailed:
			n.TaskStatus = task.Status
			n.ChannelMessage = fmt.Sprintf("Task %d failed.", task.ID)
		case model.TaskStatusCancelled:
			n.TaskStatus = task.Status
			n.ChannelMessage = fmt.Sprintf("Task %d cancelled.", task.ID)
		}
	}
	tx.Notify(n)
	return nil
}

// runHook tells the hooks of the fold from from to task, before task is
// written. A run that completed and is given messages starts again: the
// messages are written as wakes from the runner, as a start queued behind the
// run would have been.
func (tx *Tx) runHook(ctx context.Context, from, task *model.Task) error {
	switch {
	case from.Status == model.TaskStatusRunning && task.Status == model.TaskStatusCompleted:
		var msgs []Message
		for _, h := range tx.s.hooks {
			m, err := h.RunCompleted(ctx, tx, task)
			if err != nil {
				return fmt.Errorf("task hook: run completed: %w", err)
			}
			msgs = append(msgs, m...)
		}
		if len(msgs) == 0 {
			return nil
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
	case from.Status != model.TaskStatusFailed && task.Status == model.TaskStatusFailed:
		return tx.taskAbandoned(ctx, task)
	}
	return nil
}

// taskAbandoned tells the hooks that nothing will run task: it failed or was
// archived.
func (tx *Tx) taskAbandoned(ctx context.Context, task *model.Task) error {
	for _, h := range tx.s.hooks {
		if err := h.TaskAbandoned(ctx, tx, task); err != nil {
			return fmt.Errorf("task hook: task abandoned: %w", err)
		}
	}
	return nil
}
