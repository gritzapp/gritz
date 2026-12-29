package taskservice

import (
	"context"
	"fmt"
	"time"

	"github.com/gritzapp/gritz/internal/model"
)

// Attach appends an external event to a task and, when wake is set, starts it.
// It loads the task for update either way, so a deleted task is ErrNotFound.
// An event that doesn't wake leaves the task as it is: the task sees it the
// next time something else wakes it. A wake writes no lifecycle event, since
// the external event already records why the task woke; restarted lifecycle
// events are reserved for user restarts, which have no such event. The
// notification carries a channel message only when the event restarts a task
// that had finished its run, so the agent channel stays silent for a running
// or queued task.
func (tx *Tx) Attach(ctx context.Context, ref Ref, ev *model.ExternalPayload, wake bool) (*model.Event, error) {
	event := &model.Event{
		TaskID:  ref.ID,
		OrgID:   ref.OrgID,
		Wake:    wake,
		Payload: ev,
	}
	n := model.Notification{
		Type:  "change",
		OrgID: ref.OrgID,
		Time:  time.Now(),
	}
	if wake {
		from, task, err := tx.apply(ctx, RouterActor, ref, func(task *model.Task) error {
			if err := tx.s.store.CreateEvent(ctx, tx.sql, event); err != nil {
				return err
			}
			task.Start()
			return nil
		})
		if err != nil {
			return nil, err
		}
		if err := tx.save(ctx, from, task); err != nil {
			return nil, err
		}
		if err := tx.writeCommandEvent(ctx, from, task); err != nil {
			return nil, err
		}
		n.Runner = task.PendingRunner()
		if from.IsDone() {
			n.ChannelMessage = fmt.Sprintf("Task %d woken by event %d: %s (%s)", task.ID, event.ID, ev.Description, ev.URL)
		}
	} else {
		if _, err := tx.load(ctx, RouterActor, ref); err != nil {
			return nil, err
		}
		if err := tx.s.store.CreateEvent(ctx, tx.sql, event); err != nil {
			return nil, err
		}
	}
	n.Resources = []model.NotificationResource{
		{Action: "updated", Type: "task", ID: ref.ID},
		{Action: "updated", Type: "event", ID: event.ID},
		{Action: "appended", Type: "task_events", ID: ref.ID},
	}
	tx.Notify(n)
	return event, nil
}
