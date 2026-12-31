// Package a2aservice makes every change to an a2atask, and owns the
// a2a_tasks table. An A2A client's messages go to gritz tasks without the
// event router: a message to an a2atask goes to the a2atask's gritz task, a
// new a2atask with a context ID goes to the gritz task that has that
// context ID, and a new a2atask without one creates a gritz task of the
// agent. Transports call the service instead of writing a2atasks to the
// store themselves.
//
// # Contexts
//
// A context is a gritz task. Every task has a context ID
// (model.Task.ContextID), a UUID the database generates when the task is
// inserted, which never changes and never names another task. It is the
// task's address: whoever knows it can start an a2atask on the task while
// the task is unarchived. An outside client can through the endpoint of the
// task's agent, while the agent has A2A on; a gritz task of the org can
// whatever the agents' settings are. No client chooses a context ID, and one
// the sender can't deliver to is an error that says why, never a new task.
//
// A task's agent reads its own context ID in the header of its first
// prompt. The messages and events an a2atask puts on its responsible task
// don't repeat it (model.A2ATask.Details); those on the caller task carry
// it, as the address the caller sends more work to (CallerDetails).
//
// Knowing a context ID gives nothing but that. An a2atask still belongs to
// who started it: the agent's outside clients (Get, and Send and Cancel
// through it) or the caller task (getForCaller), and every a2atask of a
// context but one's own is not found.
//
// The client is an outside A2A client (Send, Get, Cancel) or a gritz task,
// the a2atask's caller (Call, CancelCall). The agent's side is the same for
// both.
//
// # Timelines
//
// A caller's message is a message event on both tasks: on its own, from the
// task (model.TaskActor) and addressed to the responsible task
// (MessagePayload.To); on the responsible task, from an a2a actor that names
// the caller's agent and task (model.A2ATaskActor). An outside client is the
// a2a actor with no task (model.A2AActor), and has no timeline.
//
// The responsible task's report is the same the other way round: its own
// message on its timeline, addressed to the client, and on a caller's, a
// message from the responsible task's agent and task that wakes it. A
// waiting report isn't sent to the caller. An end nobody wrote a message
// for (the server failed the a2atask, or a user canceled it) reaches the
// caller as an a2a status event that wakes it. A caller is told nothing of
// what it did itself: its own cancel, and the cancel of its open a2atasks
// when it is archived.
//
// # Telling the caller
//
// What a caller is told is never written by the transaction that changed the
// a2atask. That transaction enqueues a delivery job with the whole entry,
// and the job writes it under the caller's row alone. Every write that makes
// a caller's a2atask input-required or terminal enqueues one next to the
// write, unless the caller made the change itself.
//
// # Locks
//
// Every transaction takes its locks in this order, and stops where it needs
// no more:
//
//  1. tasks rows, in ascending ID;
//  2. agents rows;
//  3. a2a_tasks rows, in ascending ID.
//
// Any transaction that locks more than one tasks row locks them in ascending
// ID, here and in the event router, which delivers one event to several
// tasks. That rule is what keeps calls between tasks from deadlocking,
// whatever else is running. Call locks two, to hand the caller's message to
// the responsible task and record it on the caller's own timeline. Either
// may be the older task, since a context ID reaches any task, so Call first
// finds the responsible task's ID without a lock (a context's task and an
// a2atask's task never change) and then locks the lower ID first. A task it
// creates is the newest, and locked last. Two tasks that message each other
// at once therefore queue on the same first row. What can change between
// the unlocked read and the lock is checked again under the lock: whether
// the task is archived, and the a2atask's state.
//
// Nothing else orders a context's messages: a message never chooses between
// an existing task and a new one, so there is no advisory lock. Every other
// transaction of this package locks at most one tasks row: an outside
// client's message and a report hold the responsible task's, the task hook
// the row of the task that changed, and a cancel none. Waking the caller from a report
// or a failing would lock the caller's row second, whatever its ID, which is
// why they owe it a delivery instead. An archived caller's hook
// holds the caller's row and cancels the a2atasks it started, whose
// responsible tasks get their cancel events by delivery too, as from every
// cancel.
package a2aservice

import (
	"errors"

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

// EventTypeStatus tells a caller task that an a2atask it started ended
// without a report from its agent. It is written to the caller, where the
// types above are written to the responsible task.
const EventTypeStatus = "status"

var (
	// ErrNotFound reports that the agent, or the gritz task, has no such
	// a2atask.
	ErrNotFound = errors.New("a2a task not found")
	// ErrTerminal reports that the a2atask is in a terminal state, and takes
	// no more messages or cancels.
	ErrTerminal = errors.New("a2a task is in a terminal state")
	// ErrContextNotFound reports a context ID that names no task of the
	// sender's org: the ID isn't one, no task has it, or its task is another
	// org's. It is one error for all three, so that it doesn't confirm that
	// another org's context exists.
	ErrContextNotFound = errors.New("no task has this context ID")
	// ErrContextArchived reports the context ID of an archived task, which
	// takes no work.
	ErrContextArchived = errors.New("the task with this context ID is archived")
	// ErrContextAgent reports an outside client's context ID that is a task
	// of another agent of the org than the one whose endpoint it called.
	ErrContextAgent = errors.New("the task with this context ID belongs to another agent")
	// ErrSelf reports a task sending to its own context ID.
	ErrSelf = errors.New("a task cannot send an A2A message to itself")
	// ErrContextMismatch reports a message whose context isn't its a2atask's.
	ErrContextMismatch = errors.New("context is not the a2a task's context")
	// ErrNotCallable reports an agent the calling task's agent doesn't list
	// in its A2AAgents, or that doesn't exist, for a new task of it, and a
	// calling task that is archived.
	ErrNotCallable = errors.New("the task may not call the agent")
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
