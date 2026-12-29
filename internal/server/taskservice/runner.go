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
// A report that completes a run, and is given events by the hooks, starts
// the task again in the same fold: Running to Pending at the next version,
// as for a start queued behind the run. Its lifecycle event still records
// Running to Completed, the fold the hooks responded to.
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
	// The sandbox lifecycle event records the fold (status is the
	// materialized projection) and goes first, so the events the hooks write
	// in response follow it. The hooks then run before the row is written,
	// since their events can start the task again; the lifecycle event keeps
	// the fold's to-status either way. The command event comes last, when the
	// change issued a command (a clear, a server-issued stop, or a hook's
	// start).
	st := tx.s.store
	if lev, ok := ev.LifecycleEvent(task, from.Status); ok {
		if err := st.CreateEvent(ctx, tx.sql, lev); err != nil {
			return err
		}
	}
	if err := tx.changed(ctx, from, task); err != nil {
		return err
	}
	if err := st.UpdateTask(ctx, tx.sql, task); err != nil {
		return err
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
