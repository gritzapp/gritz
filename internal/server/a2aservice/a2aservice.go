// Package a2aservice makes every change to an a2atask, and owns the
// a2a_tasks table. An A2A client's messages go to its agent's gritz tasks
// without the event router: a message to an a2atask goes to the a2atask's
// gritz task, a new a2atask goes to the gritz task already handling its
// context, and anything else creates a gritz task of the agent. Transports
// call the service instead of writing a2atasks to the store themselves.
package a2aservice

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"time"

	"github.com/gritzapp/gritz/internal/model"
	"github.com/gritzapp/gritz/internal/server/jobqueue"
	"github.com/gritzapp/gritz/internal/server/taskservice"
	"github.com/gritzapp/gritz/internal/store"
	"go.uber.org/fx"
)

// Source is the source of the external events the service writes to a
// gritz task about its a2atasks.
const Source = "a2a"

// The types of those events. Each is written to the a2atask's gritz task
// without the event router, so no trigger or link kind can match them, and
// none is registered.
const (
	// EventTypeCancel records the a2atask's cancel.
	EventTypeCancel = "cancel"
	// EventTypeUnreported is a stop check's reminder, which restarts the
	// task.
	EventTypeUnreported = "unreported"
	// EventTypeFailed records the server failing the a2atask.
	EventTypeFailed = "failed"
)

// contextIDPattern is the form of a context ID, generated or client-supplied.
var contextIDPattern = regexp.MustCompile(`^[A-Za-z0-9._-]{1,128}$`)

// actor is who creates, messages and wakes gritz tasks for A2A clients.
var actor = taskservice.Actor{Actor: model.A2AActor}

var (
	// ErrNotFound reports that the agent, or the gritz task, has no such
	// a2atask.
	ErrNotFound = errors.New("a2a task not found")
	// ErrTerminal reports that the a2atask is in a terminal state, and takes
	// no more messages or cancels.
	ErrTerminal = errors.New("a2a task is in a terminal state")
	// ErrInvalidContextID reports a context ID that isn't of the form
	// contextIDPattern.
	ErrInvalidContextID = fmt.Errorf("context ID must match %s", contextIDPattern)
	// ErrContextMismatch reports a message whose context isn't its a2atask's.
	ErrContextMismatch = errors.New("context is not the a2a task's context")
)

// Params are the dependencies of a Service.
type Params struct {
	fx.In

	Store *store.Store
	Tasks *taskservice.Service
	// Jobs enqueues what the service owes other tasks.
	Jobs *jobqueue.Client
}

// Service makes every change to an a2atask.
type Service struct {
	store *store.Store
	tasks *taskservice.Service
	jobs  *jobqueue.Client
}

// New returns a new Service. Module registers it as a hook on the task
// service, which keeps a task's a2atasks in step with it.
func New(params Params) *Service {
	return &Service{
		store: params.Store,
		tasks: params.Tasks,
		jobs:  params.Jobs,
	}
}

var _ taskservice.Hook = (*Service)(nil)

// failed writes the server's failing of t to its responsible task, as an
// a2a failed event, in the transaction that fails it. The event doesn't wake
// the task: the agent reads it if the task runs again.
func (s *Service) failed(ctx context.Context, tx *taskservice.Tx, t *model.A2ATask) error {
	return s.store.CreateEvent(ctx, tx.SQL(), &model.Event{
		TaskID: t.TaskID,
		OrgID:  t.OrgID,
		Payload: &model.ExternalPayload{
			Source:      Source,
			EventType:   EventTypeFailed,
			Description: "A2A task failed",
			Data:        t.StatusMessage,
			Details: map[string]string{
				"a2a_task_id": t.ID.String(),
				"context_id":  t.ContextID,
				"state":       string(t.State),
			},
		},
	})
}

// say records a message of t from the task taskID, addressed to the other
// side of t, on the task's own timeline. The caller of say holds the task's
// row. Like a reply, the message doesn't wake the task and isn't in its
// agent's brief. state is the state the message reports.
func (s *Service) say(ctx context.Context, tx *taskservice.Tx, taskID int64, t *model.A2ATask, to model.Actor, text, state string) error {
	if err := s.store.CreateEvent(ctx, tx.SQL(), &model.Event{
		TaskID: taskID,
		OrgID:  t.OrgID,
		Payload: &model.MessagePayload{
			Text:  text,
			Actor: model.TaskActor,
			To:    to,
			Details: map[string]string{
				"a2a_task_id": t.ID.String(),
				"context_id":  t.ContextID,
				"state":       state,
			},
		},
	}); err != nil {
		return fmt.Errorf("record message of a2a task %s on task %d: %w", t.ID, taskID, err)
	}
	tx.Notify(model.Notification{
		Type:      "change",
		Resources: []model.NotificationResource{{Action: "appended", Type: "task_events", ID: taskID}},
		OrgID:     t.OrgID,
		Time:      time.Now(),
	})
	return nil
}
