package taskservice

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/gritzapp/gritz/internal/auth/authscope"
	"github.com/gritzapp/gritz/internal/model"
	"github.com/jackc/pgx/v5"
)

// record is what a change applied to a task records: its lifecycle event and
// its notification.
type record struct {
	// kind is the lifecycle event's kind; LifecycleKindUnspecified writes no
	// lifecycle event.
	kind model.LifecycleKind
	// fields lists the changed fields, for LifecycleKindUpdated.
	fields []string
	// action is the notification's task resource action.
	action string
	// message is the notification's channel message, if any.
	message string
}

// load loads the task FOR UPDATE and authorizes the actor to write it.
func (tx *Tx) load(ctx context.Context, a Actor, ref Ref) (*model.Task, error) {
	task, err := tx.s.store.GetTaskForUpdate(ctx, tx.sql, ref.ID, ref.OrgID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, fmt.Errorf("task %d %w", ref.ID, ErrNotFound)
		}
		return nil, err
	}
	if a.Scopes != nil && !a.Scopes.Allow(authscope.OpTaskWrite, task.ScopeAttr()...) {
		return nil, fmt.Errorf("cannot write task %d: %w", task.ID, ErrPermissionDenied)
	}
	return task, nil
}

// apply loads the task (see load) and applies f to it. It returns the task
// as it was before f and as it is after; the caller writes the change's
// lifecycle event, if any, and then saves it.
func (tx *Tx) apply(ctx context.Context, a Actor, ref Ref, f func(t *model.Task) error) (from, task *model.Task, err error) {
	task, err = tx.load(ctx, a, ref)
	if err != nil {
		return nil, nil, err
	}
	from = task.Clone()
	if err := f(task); err != nil {
		return nil, nil, err
	}
	return from, task, nil
}

// save tells the hooks that task changed from from and writes the row. It
// goes after the change's lifecycle event, so the events the hooks write
// follow it on the timeline.
func (tx *Tx) save(ctx context.Context, from, task *model.Task) error {
	if err := tx.changed(ctx, from, task); err != nil {
		return err
	}
	return tx.s.store.UpdateTask(ctx, tx.sql, task)
}

// writeCommandEvent writes the command event of the task's change from from,
// if the change issued a command.
func (tx *Tx) writeCommandEvent(ctx context.Context, from, task *model.Task) error {
	ev, ok := task.CommandEvent(from)
	if !ok {
		return nil
	}
	return tx.s.store.CreateEvent(ctx, tx.sql, ev)
}

// change runs the sequence every user transition shares: apply the change
// (see apply), write its lifecycle event (if the record has a kind), save it
// (see save), write its command event, and queue the notification.
func (tx *Tx) change(ctx context.Context, a Actor, ref Ref, f func(t *model.Task) (record, error)) (*model.Task, error) {
	var rec record
	from, task, err := tx.apply(ctx, a, ref, func(t *model.Task) error {
		var err error
		rec, err = f(t)
		return err
	})
	if err != nil {
		return nil, err
	}
	if rec.kind != model.LifecycleKindUnspecified {
		if err := tx.s.store.CreateEvent(ctx, tx.sql, &model.Event{
			TaskID: task.ID,
			OrgID:  task.OrgID,
			Payload: &model.LifecyclePayload{
				Kind:       rec.kind,
				Actor:      a.Actor,
				FromStatus: from.Status.Label(),
				ToStatus:   task.Status.Label(),
				Fields:     rec.fields,
			},
		}); err != nil {
			return nil, err
		}
	}
	if err := tx.save(ctx, from, task); err != nil {
		return nil, err
	}
	if err := tx.writeCommandEvent(ctx, from, task); err != nil {
		return nil, err
	}
	tx.Notify(model.Notification{
		Type: "change",
		Resources: []model.NotificationResource{
			{Action: rec.action, Type: "task", ID: task.ID},
			{Action: "appended", Type: "task_events", ID: task.ID},
		},
		OrgID:          task.OrgID,
		Runner:         task.PendingRunner(),
		UserID:         a.UserID,
		ClientID:       a.ClientID,
		Time:           time.Now(),
		ChannelMessage: rec.message,
	})
	return task, nil
}

// UpdateParams is a partial update; zero fields are left alone.
type UpdateParams struct {
	Name        string
	AutoArchive *time.Duration
	// AddMessages are written with the Actor's actor, which must not be the
	// task's own: a task writes messages with Reply.
	AddMessages []Message
	// Start starts the task after the messages are added.
	Start bool
}

// Update changes a task's attributes and optionally starts it. A Start the
// task's state doesn't allow leaves its status alone.
//
// Its UPDATED lifecycle event lists the changed fields, and is not written
// when none remain. Added messages are never listed: each is its own event.
// Nor is a status the update's messages changed: their wake shows the start.
func (tx *Tx) Update(ctx context.Context, a Actor, ref Ref, p UpdateParams) (*model.Task, error) {
	if len(p.AddMessages) > 0 && a.Actor.Kind == model.ActorKindTask {
		panic("taskservice: Update cannot add messages as the task's own actor; it replies with Reply")
	}
	task, err := tx.change(ctx, a, ref, func(task *model.Task) (record, error) {
		rec := record{action: "updated"}
		if p.Name != "" {
			task.Name = p.Name
			rec.fields = append(rec.fields, "name")
		}
		for _, m := range p.AddMessages {
			if m.Actor != (model.Actor{}) {
				panic("taskservice: Update writes messages as the Actor; a Message's Actor is for Create")
			}
			if m.To != (model.Actor{}) {
				panic("taskservice: Update writes messages to the task; a Message's To is for Reply")
			}
			if err := tx.s.store.CreateEvent(ctx, tx.sql, &model.Event{
				TaskID: task.ID,
				OrgID:  task.OrgID,
				// Only a wake if this update actually starts the task.
				Wake:    p.Start && task.CanStart(),
				Payload: &model.MessagePayload{Text: m.Text, Actor: a.Actor, Details: m.Details},
			}); err != nil {
				return record{}, err
			}
		}
		status := task.Status
		if p.Start && task.Start() {
			rec.message = fmt.Sprintf("Task %d queued.", task.ID)
		}
		if task.Status != status && len(p.AddMessages) == 0 {
			rec.fields = append(rec.fields, "status")
		}
		if p.AutoArchive != nil {
			task.AutoArchive = *p.AutoArchive
			rec.fields = append(rec.fields, "auto_archive")
		}
		if len(rec.fields) > 0 {
			rec.kind = model.LifecycleKindUpdated
		}
		return rec, nil
	})
	if err != nil {
		return nil, err
	}
	tx.s.log.InfoContext(ctx, "task updated", "id", task.ID, "name", p.Name, "start", p.Start, "messages_added", len(p.AddMessages))
	return task, nil
}

// Cancel cancels a task.
func (tx *Tx) Cancel(ctx context.Context, a Actor, ref Ref) (*model.Task, error) {
	task, err := tx.change(ctx, a, ref, func(task *model.Task) (record, error) {
		if !task.Cancel() {
			return record{}, fmt.Errorf("cannot cancel task with status %s: %w", task.Status, ErrInvalidTransition)
		}
		rec := record{kind: model.LifecycleKindCancelled, action: "cancelled"}
		// Only the Pending->Cancelled branch is terminal here; the Running->
		// Cancelling branch produces its terminal "cancelled" message from the
		// runner's stopped event once the runner stops the container.
		if task.Status == model.TaskStatusCancelled {
			rec.message = fmt.Sprintf("Task %d cancelled.", task.ID)
		}
		return rec, nil
	})
	if err != nil {
		return nil, err
	}
	tx.s.log.InfoContext(ctx, "task cancelled", "id", task.ID)
	return task, nil
}

// Restart restarts a task.
func (tx *Tx) Restart(ctx context.Context, a Actor, ref Ref) (*model.Task, error) {
	task, err := tx.change(ctx, a, ref, func(task *model.Task) (record, error) {
		if !task.Restart() {
			return record{}, fmt.Errorf("cannot restart task with status %s: %w", task.Status, ErrInvalidTransition)
		}
		return record{
			kind:    model.LifecycleKindRestarted,
			action:  "restarted",
			message: fmt.Sprintf("Task %d restart requested.", task.ID),
		}, nil
	})
	if err != nil {
		return nil, err
	}
	tx.s.log.InfoContext(ctx, "task restarted", "id", task.ID)
	return task, nil
}

// Reset asks the task's runner to delete its sandbox. Only a finished task
// with no command in flight can be reset; its status and version are
// unchanged.
func (tx *Tx) Reset(ctx context.Context, a Actor, ref Ref) (*model.Task, error) {
	task, err := tx.change(ctx, a, ref, func(task *model.Task) (record, error) {
		if !task.Reset() {
			return record{}, fmt.Errorf("cannot reset sandbox of task with status %s, command %s, archived %t: task must be finished with no command in flight: %w",
				task.Status, task.Command, task.Archived, ErrInvalidTransition)
		}
		return record{kind: model.LifecycleKindResetRequested, action: "reset"}, nil
	})
	if err != nil {
		return nil, err
	}
	tx.s.log.InfoContext(ctx, "task sandbox reset requested", "id", task.ID)
	return task, nil
}

// Archive archives a task.
func (tx *Tx) Archive(ctx context.Context, a Actor, ref Ref) (*model.Task, error) {
	task, err := tx.change(ctx, a, ref, func(task *model.Task) (record, error) {
		if !task.Archive() {
			return record{}, fmt.Errorf("cannot archive task with status %s: %w", task.Status, ErrInvalidTransition)
		}
		return record{
			kind:    model.LifecycleKindArchived,
			action:  "archived",
			message: fmt.Sprintf("Task %d archived.", task.ID),
		}, nil
	})
	if err != nil {
		return nil, err
	}
	tx.s.log.InfoContext(ctx, "task archived", "id", task.ID)
	return task, nil
}

// Unarchive unarchives a task of a live agent.
func (tx *Tx) Unarchive(ctx context.Context, a Actor, ref Ref) (*model.Task, error) {
	task, err := tx.change(ctx, a, ref, func(task *model.Task) (record, error) {
		if !task.Unarchive() {
			return record{}, fmt.Errorf("cannot unarchive task: not archived: %w", ErrInvalidTransition)
		}
		// An unarchived task's agent is live: hold it so a concurrent
		// DeleteAgent sees this task, and refuse a task of a deleted agent.
		if err := tx.s.store.LockLiveAgent(ctx, tx.sql, task.OrgID, task.AgentID); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return record{}, fmt.Errorf("task %d's agent %d: %w", task.ID, task.AgentID, ErrAgentDeleted)
			}
			return record{}, err
		}
		return record{kind: model.LifecycleKindUnarchived, action: "unarchived"}, nil
	})
	if err != nil {
		return nil, err
	}
	tx.s.log.InfoContext(ctx, "task unarchived", "id", task.ID)
	return task, nil
}

// AutoArchive archives a task past its auto-archive deadline, if it is still
// at version (the version its deadline was read at) and can be archived. It
// reports whether it archived the task. The archive is the server's own, so
// its lifecycle event's actor is the runner and it writes no command event:
// archiving issues no command. Only an archive tells the
// hooks.
func (tx *Tx) AutoArchive(ctx context.Context, ref Ref, version int64) (bool, error) {
	task, err := tx.load(ctx, ArchiverActor, ref)
	if err != nil {
		return false, err
	}
	if task.Archived || task.Version != version {
		return false, nil
	}
	from := task.Clone()
	if !task.Archive() {
		return false, nil
	}
	if err := tx.s.store.CreateEvent(ctx, tx.sql, &model.Event{
		TaskID: task.ID,
		OrgID:  task.OrgID,
		Payload: &model.LifecyclePayload{
			Kind:       model.LifecycleKindAutoArchived,
			Actor:      ArchiverActor.Actor,
			FromStatus: from.Status.Label(),
			ToStatus:   task.Status.Label(),
		},
	}); err != nil {
		return false, err
	}
	if err := tx.save(ctx, from, task); err != nil {
		return false, err
	}
	tx.Notify(model.Notification{
		Type: "change",
		Resources: []model.NotificationResource{
			{Action: "archived", Type: "task", ID: task.ID},
			{Action: "appended", Type: "task_events", ID: task.ID},
		},
		OrgID: task.OrgID,
		Time:  time.Now(),
	})
	return true, nil
}
