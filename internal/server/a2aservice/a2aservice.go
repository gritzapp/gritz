// Package a2aservice makes every change to an a2atask, and owns the
// a2a_tasks table. An A2A client's messages go to its agent's gritz tasks
// without the event router: a message to an a2atask goes to the a2atask's
// gritz task, a new a2atask goes to the gritz task already handling its
// context, and anything else creates a gritz task of the agent. Transports
// call the service instead of writing a2atasks to the store themselves.
//
// The client is an outside A2A client (Send, Get, Cancel) or a gritz task,
// the a2atask's caller (Call, CancelCall). The agent's side is the same for
// both. A caller is told when its a2atask needs input or ends by a job (see
// Worker), never in the transaction that changes the a2atask.
//
// # Timelines
//
// An a2atask between two gritz tasks reads as one conversation on both
// timelines. Each side's messages are message events on both: on its own
// task, from the task (model.TaskActor) and addressed to the other
// (MessagePayload.To); on the other task, from an a2a actor that names its
// agent and task (model.A2ATaskActor). The caller's are what it sends, and
// the responsible task's are its reports. An outside client is the a2a actor
// with no task (model.A2AActor), and has no timeline. What the server does
// to an a2atask, with nobody's words, is an external event of Source.
//
// # Locks
//
// Every transaction takes its locks in this order, and stops where it needs
// no more:
//
//  1. the agent and context's advisory lock, for an outside client's new
//     a2atask;
//  2. tasks rows, and of two, the caller's before the responsible task's;
//  3. agents rows;
//  4. a2a_tasks rows, in ascending ID.
//
// Only Call locks two tasks rows, to hand the caller's message to the
// responsible task and record it on the caller's own timeline. Their order
// is the order of their IDs: a responsible task was created for its
// a2atask's context, by the first message of a caller that existed already.
// Everything that crosses from a task to another the other way, or from
// inside a task's own change (the hook), is a job: a notice to the caller,
// and the cancel event of a canceled a2atask, which no cancel writes itself.
// A cancel locks the a2atask's row alone. So no cycle of calls between
// agents, or between tasks, can deadlock.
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
	"github.com/jackc/pgx/v5"
	"go.uber.org/fx"
)

// Source is the source of the external events the service writes to a
// gritz task about its a2atasks.
const Source = "a2a"

// The types of those events. Each is written to the a2atask's gritz task
// directly, so no trigger or link kind can match them, and none is
// registered.
const (
	// EventTypeCancel records the a2atask's cancel.
	EventTypeCancel = "cancel"
	// EventTypeUnreported is a stop check's reminder, which restarts the
	// task.
	EventTypeUnreported = "unreported"
	// EventTypeFailed records the server failing the a2atask.
	EventTypeFailed = "failed"
	// EventTypeStatus tells a caller task that an a2atask it started ended
	// without a report from its agent, and wakes it.
	EventTypeStatus = "status"
)

// contextIDPattern is the form of a context ID, generated or client-supplied.
var contextIDPattern = regexp.MustCompile(`^[A-Za-z0-9._-]{1,128}$`)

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
	// ErrNotCallable reports an agent the calling task's agent doesn't list
	// in its A2AAgents, or that doesn't exist.
	ErrNotCallable = errors.New("the task may not call the agent")
)

// Params are the dependencies of a Service.
type Params struct {
	fx.In

	Store *store.Store
	Tasks *taskservice.Service
	// Jobs enqueues the notices (see Worker). A Service without it can't
	// change an a2atask that has a caller.
	Jobs *jobqueue.Client `optional:"true"`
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

// details are the details of a message or event about t: what the tools that
// act on it take.
func details(t *model.A2ATask) map[string]string {
	return map[string]string{
		"a2a_task_id": t.ID.String(),
		"context_id":  t.ContextID,
	}
}

// agentName returns the name of the agent id for a timeline or a prompt. The
// agent may be deleted since: a2atasks and tasks keep their agent's ID.
func (s *Service) agentName(ctx context.Context, tx pgx.Tx, orgID, id int64) (string, error) {
	agent, err := s.store.GetAgent(ctx, tx, orgID, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return fmt.Sprintf("agent %d", id), nil
	}
	if err != nil {
		return "", fmt.Errorf("agent %d: %w", id, err)
	}
	return agent.Name, nil
}

// client returns the actor of t's client: its caller task, or the outside
// A2A client. The caller is read without a lock: only its agent's name is
// needed.
func (s *Service) client(ctx context.Context, tx pgx.Tx, t *model.A2ATask) (model.Actor, error) {
	if t.CallerTaskID == 0 {
		return model.A2AActor, nil
	}
	caller, err := s.store.GetTask(ctx, tx, t.CallerTaskID, t.OrgID)
	if err != nil {
		return model.Actor{}, fmt.Errorf("task %d: %w", t.CallerTaskID, err)
	}
	name, err := s.agentName(ctx, tx, t.OrgID, caller.AgentID)
	if err != nil {
		return model.Actor{}, err
	}
	return model.A2ATaskActor(name, caller.ID), nil
}

// responsible returns the actor of t's responsible task.
func (s *Service) responsible(ctx context.Context, tx pgx.Tx, t *model.A2ATask) (model.Actor, error) {
	name, err := s.agentName(ctx, tx, t.OrgID, t.AgentID)
	if err != nil {
		return model.Actor{}, err
	}
	return model.A2ATaskActor(name, t.TaskID), nil
}

// say records a message of t from the task taskID, addressed to the other
// side of t, on the task's own timeline. The caller of say holds the task's
// row. Like a reply, the message doesn't wake the task and isn't in its
// agent's brief. state is the state the message reports, or empty.
func (s *Service) say(ctx context.Context, tx *taskservice.Tx, taskID int64, t *model.A2ATask, to model.Actor, text, state string) error {
	d := details(t)
	if state != "" {
		d["state"] = state
	}
	if err := s.store.CreateEvent(ctx, tx.SQL(), &model.Event{
		TaskID:  taskID,
		OrgID:   t.OrgID,
		Payload: &model.MessagePayload{Text: text, Actor: model.TaskActor, To: to, Details: d},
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
