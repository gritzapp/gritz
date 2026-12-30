package taskservice

import (
	"context"
	"time"

	"github.com/gritzapp/gritz/internal/model"
)

// Message is a message to add; its actor is the Actor making the change.
type Message struct {
	Text string
	// Details are the message's details (see model.MessagePayload).
	Details map[string]string
}

// Reply appends a message from the task to its own stream. a must be the
// task's own actor (see Caller). A reply never wakes the task and writes no
// lifecycle event: the message is the record.
func (tx *Tx) Reply(ctx context.Context, a Actor, ref Ref, m Message) error {
	if a.Actor.Kind != model.ActorKindTask {
		panic("taskservice: Reply requires the task's own actor")
	}
	if _, err := tx.load(ctx, a, ref); err != nil {
		return err
	}
	if err := tx.s.store.CreateEvent(ctx, tx.sql, &model.Event{
		TaskID:  ref.ID,
		OrgID:   ref.OrgID,
		Payload: &model.MessagePayload{Text: m.Text, Actor: a.Actor, Details: m.Details},
	}); err != nil {
		return err
	}
	tx.Notify(model.Notification{
		Type: "change",
		Resources: []model.NotificationResource{
			{Action: "appended", Type: "task_events", ID: ref.ID},
		},
		OrgID:    ref.OrgID,
		UserID:   a.UserID,
		ClientID: a.ClientID,
		Time:     time.Now(),
	})
	return nil
}
