// Package a2aservice makes every change to an a2atask. A2A messages and
// cancels arrive as external events of source a2a, about the context they
// belong to, and reach tasks through the agents' triggers and link kinds:
// the service routes them inline, in the transaction that writes the
// a2atask, and owns the a2a_tasks table. Transports call it instead of
// writing a2atasks to the store themselves.
package a2aservice

import (
	"context"
	"errors"
	"fmt"

	"github.com/gritzapp/gritz/internal/model"
	"github.com/gritzapp/gritz/internal/server/jobqueue"
	"github.com/gritzapp/gritz/internal/server/taskservice"
	"github.com/gritzapp/gritz/internal/store"
	"go.uber.org/fx"
)

// Source is the event source of A2A messages and cancels.
const Source = "a2a"

// LinkTypeContext is the link type of an A2A context's URN.
const LinkTypeContext = "a2a.context"

// Event types set on model.InputEvent.Type.
const (
	EventTypeMessage = "message"
	EventTypeCancel  = "cancel"
)

// EventTypeUnreported is the type of the events the stop check writes to a
// task it restarts. They are written to the task directly, so no trigger or
// link kind can match the type, and it isn't registered.
const EventTypeUnreported = "unreported"

// EventTypeFailed is the type of the events that record the server failing
// an a2atask on its responsible task. Like unreported events, they are
// written to the task directly and the type isn't registered.
const EventTypeFailed = "failed"

// noTaskMessage is the status message of an a2atask whose first message no
// task accepted, and the text of ErrNoTask.
const noTaskMessage = "no gritz task accepted the message"

var (
	// ErrNotFound reports that the agent has no such a2atask.
	ErrNotFound = errors.New("a2a task not found")
	// ErrTerminal reports that the a2atask is in a terminal state, and takes
	// no more messages or cancels.
	ErrTerminal = errors.New("a2a task is in a terminal state")
	// ErrInvalidContextID reports a context ID that isn't of the form
	// contextIDPattern.
	ErrInvalidContextID = fmt.Errorf("context ID must match %s", contextIDPattern)
	// ErrContextMismatch reports a message whose context isn't its a2atask's.
	ErrContextMismatch = errors.New("context is not the a2a task's context")
	// ErrNoTask reports a message to an a2atask that no task accepted.
	// Nothing is written.
	ErrNoTask = errors.New(noTaskMessage)
	// ErrCallerInactive reports an update from a task that can't be
	// responsible for an a2atask: one that has never run, so has no run a
	// wait could count for, or one that is archived or failed, which no
	// run will report from again.
	ErrCallerInactive = errors.New("task has never run, or is archived or failed")
)

// Params are the dependencies of a Service.
type Params struct {
	fx.In

	Store   *store.Store
	Tasks   *taskservice.Service
	Routing *jobqueue.Routing
}

// Service makes every change to an a2atask.
type Service struct {
	store   *store.Store
	tasks   *taskservice.Service
	routing *jobqueue.Routing
}

// New returns a new Service. Module registers it as a hook on the task
// service, which keeps a task's a2atasks in step with it.
func New(params Params) *Service {
	return &Service{
		store:   params.Store,
		tasks:   params.Tasks,
		routing: params.Routing,
	}
}

var _ taskservice.Hook = (*Service)(nil)

// recordFailed writes the server's failing of t to its responsible task, as
// an a2a failed event, in the transaction that fails it. The event is
// written straight to the task, like the stop check's unreported events, and
// doesn't wake it: the agent reads it if the task runs again.
func (s *Service) recordFailed(ctx context.Context, tx *taskservice.Tx, t *model.A2ATask) error {
	return s.store.CreateEvent(ctx, tx.SQL(), &model.Event{
		TaskID: t.TaskID,
		OrgID:  t.OrgID,
		Payload: &model.ExternalPayload{
			Source:      Source,
			EventType:   EventTypeFailed,
			Description: "A2A task failed",
			URL:         t.ContextURL(),
			Data:        t.StatusMessage,
			Details: map[string]string{
				"a2a_task_id": t.ID.String(),
				"context_id":  t.ContextID,
				"state":       string(t.State),
			},
		},
	})
}
