package model

import (
	"time"

	"github.com/google/uuid"
)

// A2ATaskState is an A2A task's state, named after A2A's TaskState.
type A2ATaskState string

const (
	A2ATaskStateWorking       A2ATaskState = "working"
	A2ATaskStateInputRequired A2ATaskState = "input-required"
	A2ATaskStateCompleted     A2ATaskState = "completed"
	A2ATaskStateFailed        A2ATaskState = "failed"
	A2ATaskStateCanceled      A2ATaskState = "canceled"
	A2ATaskStateRejected      A2ATaskState = "rejected"
)

// IsTerminal reports whether no further change can move the state.
func (s A2ATaskState) IsTerminal() bool {
	switch s {
	case A2ATaskStateCompleted, A2ATaskStateFailed, A2ATaskStateCanceled, A2ATaskStateRejected:
		return true
	}
	return false
}

// A2ATask is a unit of work an A2A client, or a gritz task (its caller),
// handed to an agent in a context.
// Once its state is terminal, nothing moves it again: every method that
// changes it panics on a terminal a2atask.
type A2ATask struct {
	ID        uuid.UUID
	OrgID     int64
	AgentID   int64
	ContextID string
	// TaskID is the responsible gritz task, the one its first message
	// reached. It never changes.
	TaskID int64
	// CallerTaskID is the gritz task that started the a2atask with
	// send_a2a_message, which is told when it needs input or ends; 0 for an
	// outside A2A client's. It never changes.
	CallerTaskID int64
	// NotifyCaller is whether the caller task is owed a notice of the
	// a2atask's state: set when it becomes input-required or terminal by
	// anyone but the caller, and cleared once the notice is delivered or a
	// message from the caller makes it moot. Always false without a caller.
	NotifyCaller bool
	// NotifyTask is whether the responsible task is owed the a2atask's
	// cancel event: set when it is canceled, by anyone, and cleared once
	// the event is written.
	NotifyTask bool
	// FirstMessage is the text of the client's first message, as sent. It
	// never changes.
	FirstMessage  string
	State         A2ATaskState
	StatusMessage string
	// Reported is whether State and StatusMessage are the agent's own report
	// (Report), rather than the server's doing (SetState): the agent's task
	// failed or was archived, it stopped without reporting, or someone
	// canceled the a2atask. A caller task reads the first as a message from
	// the agent, and the second as an event.
	Reported bool
	// StatusMessageID is the A2A messageId of StatusMessage, new with each
	// message; uuid.Nil while StatusMessage is empty.
	StatusMessageID uuid.UUID
	// WaitingRun is the version of the responsible task whose run declared a
	// wait; 0 for none.
	WaitingRun int64
	// StopChecks counts the runs in a row that completed with the a2atask
	// unreported.
	StopChecks int
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

// Report moves the a2atask to state with the agent's status message, as
// SetState does, and marks them as the agent's own.
func (t *A2ATask) Report(state A2ATaskState, message string) {
	t.SetState(state, message)
	t.Reported = true
}

// SetState moves the a2atask to state with a status message, as the server
// recording an outcome nobody reported. It clears the wait and resets the
// stop-check count: a report is what the stop check waits for. An a2atask
// with a caller then owes it a notice of the state, and a canceled one owes
// its responsible task the cancel event. It panics on a terminal
// a2atask, and for working, which only Wait and Resume enter.
func (t *A2ATask) SetState(state A2ATaskState, message string) {
	t.mustBeOpen("SetState")
	if state == A2ATaskStateWorking {
		panic("model: A2ATask.SetState to working: use Wait or Resume")
	}
	t.State = state
	t.setStatusMessage(message)
	t.WaitingRun = 0
	t.StopChecks = 0
	t.Reported = false
	t.NotifyCaller = t.CallerTaskID != 0
	t.NotifyTask = state == A2ATaskStateCanceled
}

// CancelByCaller cancels the a2atask for its caller task, which is owed no
// notice of what it did itself, or of what its archiving did. It panics on a
// terminal a2atask, and on one without a caller.
func (t *A2ATask) CancelByCaller() {
	if t.CallerTaskID == 0 {
		panic("model: A2ATask.CancelByCaller on an a2atask without a caller")
	}
	t.SetState(A2ATaskStateCanceled, "")
	t.NotifyCaller = false
}

// CallerNotified records that the caller's notice was delivered or dropped.
// It panics when none is owed.
func (t *A2ATask) CallerNotified() {
	if !t.NotifyCaller {
		panic("model: A2ATask.CallerNotified with no notice owed")
	}
	t.NotifyCaller = false
}

// Wait marks the a2atask as waiting for run, with reason as its status
// message, and moves it to working. Like SetState, it resets the stop-check
// count. It panics on a terminal a2atask, and for run 0, which means no wait.
func (t *A2ATask) Wait(run int64, reason string) {
	t.mustBeOpen("Wait")
	if run == 0 {
		panic("model: A2ATask.Wait for run 0")
	}
	t.State = A2ATaskStateWorking
	t.setStatusMessage(reason)
	t.WaitingRun = run
	t.StopChecks = 0
	t.Reported = false
	t.NotifyCaller = false
}

// Resume applies a client's message: it moves the a2atask to working and
// clears its status message, wait and stop-check count, and the notice its
// caller was owed of the state the message just left. It panics on a terminal
// a2atask.
func (t *A2ATask) Resume() {
	t.mustBeOpen("Resume")
	t.State = A2ATaskStateWorking
	t.setStatusMessage("")
	t.WaitingRun = 0
	t.StopChecks = 0
	t.Reported = false
	t.NotifyCaller = false
}

// Unreported reports whether a run at version run completed without the
// agent saying anything about the a2atask: it is working, with no wait
// declared in that run.
func (t *A2ATask) Unreported(run int64) bool {
	return t.State == A2ATaskStateWorking && t.WaitingRun != run
}

// Waiting reports whether the a2atask is waiting while its responsible task
// is at version run: it is working, with a wait declared in that run.
func (t *A2ATask) Waiting(run int64) bool {
	return t.State == A2ATaskStateWorking && t.WaitingRun != 0 && t.WaitingRun == run
}

func (t *A2ATask) mustBeOpen(method string) {
	if t.State.IsTerminal() {
		panic("model: A2ATask." + method + " on a terminal a2atask (" + string(t.State) + ")")
	}
}

// setStatusMessage replaces the status message, giving a non-empty one a new
// message ID.
func (t *A2ATask) setStatusMessage(message string) {
	t.StatusMessage = message
	t.StatusMessageID = uuid.Nil
	if message != "" {
		t.StatusMessageID = uuid.New()
	}
}
