package taskservice

import (
	"context"
	"fmt"
	"time"

	"github.com/gritzapp/gritz/internal/model"
)

// Attach appends an external event to a task and, when wake is set, starts it.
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
	resources := func() []model.NotificationResource {
		return []model.NotificationResource{
			{Action: "updated", Type: "task", ID: ref.ID},
			{Action: "updated", Type: "event", ID: event.ID},
			{Action: "appended", Type: "task_events", ID: ref.ID},
		}
	}
	if !wake {
		if err := tx.s.store.CreateEvent(ctx, tx.sql, event); err != nil {
			return nil, err
		}
		tx.Notify(model.Notification{
			Type:      "change",
			OrgID:     ref.OrgID,
			Time:      time.Now(),
			Resources: resources(),
		})
		return event, nil
	}
	_, err := tx.change(ctx, RouterActor, ref, func(task *model.Task) (record, error) {
		if err := tx.s.store.CreateEvent(ctx, tx.sql, event); err != nil {
			return record{}, err
		}
		wasDone := task.IsDone()
		task.Start()
		rec := record{resources: resources()}
		if wasDone {
			rec.message = fmt.Sprintf("Task %d woken by event %d: %s (%s)", task.ID, event.ID, ev.Description, ev.URL)
		}
		return rec, nil
	})
	if err != nil {
		return nil, err
	}
	return event, nil
}
