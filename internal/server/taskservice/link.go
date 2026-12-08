package taskservice

import (
	"context"
	"fmt"
	"time"

	"github.com/gritzapp/gritz/internal/model"
)

// CreateLink links the task to a resource. newLink builds the link from the
// loaded task, once it is authorized and known to be unarchived; its errors
// are returned as they are. The link's row and the link event recording it
// are written together, since the event is the timeline source of truth and
// task_links its projection.
func (tx *Tx) CreateLink(ctx context.Context, a Actor, ref Ref, newLink func(task *model.Task) (*model.Link, error)) (*model.Link, error) {
	task, err := tx.load(ctx, a, ref)
	if err != nil {
		return nil, err
	}
	if task.Archived {
		return nil, fmt.Errorf("task %d is archived: %w", task.ID, ErrInvalidTransition)
	}
	link, err := newLink(task)
	if err != nil {
		return nil, err
	}
	link.TaskID = task.ID
	if err := tx.s.store.CreateLink(ctx, tx.sql, link); err != nil {
		return nil, err
	}
	if err := tx.s.store.CreateEvent(ctx, tx.sql, &model.Event{
		TaskID:  task.ID,
		OrgID:   task.OrgID,
		Payload: link.EventPayload(),
	}); err != nil {
		return nil, err
	}
	tx.notifyLink(a, task, "created", link.ID)
	return link, nil
}

// DisableLink disables the task's enabled link linkID and writes the link
// event recording it. It returns pgx.ErrNoRows when the task has no enabled
// link with that id.
func (tx *Tx) DisableLink(ctx context.Context, a Actor, ref Ref, linkID int64) (*model.Link, error) {
	task, err := tx.load(ctx, a, ref)
	if err != nil {
		return nil, err
	}
	if task.Archived {
		return nil, fmt.Errorf("task %d is archived: %w", task.ID, ErrInvalidTransition)
	}
	link, err := tx.s.store.DisableLink(ctx, tx.sql, task.ID, linkID)
	if err != nil {
		return nil, err
	}
	if err := tx.s.store.CreateEvent(ctx, tx.sql, &model.Event{
		TaskID:  task.ID,
		OrgID:   task.OrgID,
		Payload: link.DisableEventPayload(),
	}); err != nil {
		return nil, err
	}
	tx.notifyLink(a, task, "updated", link.ID)
	return link, nil
}

// notifyLink queues the change notification of the task's link linkID.
func (tx *Tx) notifyLink(a Actor, task *model.Task, action string, linkID int64) {
	tx.Notify(model.Notification{
		Type: "change",
		Resources: []model.NotificationResource{
			{Action: action, Type: "task_links", ID: task.ID},
			{Action: action, Type: "link", ID: linkID},
		},
		OrgID:    task.OrgID,
		UserID:   a.UserID,
		ClientID: a.ClientID,
		Time:     time.Now(),
	})
}
