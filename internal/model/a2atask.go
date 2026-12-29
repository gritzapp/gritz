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

// A2AContextURNPrefix prefixes an A2A context's ID in its URN.
const A2AContextURNPrefix = "urn:gritz:a2a:context:"

// A2ATask is a unit of work an A2A client handed to an agent in a context.
// Once its state is terminal, nothing moves it again: every method that
// changes it panics on a terminal a2atask.
type A2ATask struct {
	ID        uuid.UUID
	OrgID     int64
	AgentID   int64
	ContextID string
	// TaskID is the responsible gritz task; 0 when the message reached none.
	TaskID        int64
	State         A2ATaskState
	StatusMessage string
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

// ContextURL returns the context's URN, the URL of its events and links.
func (t *A2ATask) ContextURL() string {
	return A2AContextURNPrefix + t.ContextID
}

// SetState moves the a2atask to state with a status message, as the agent or
// the server reporting an outcome. It clears the wait and resets the
// stop-check count: a report is what the stop check waits for. It panics on a
// terminal a2atask, and for working, which only Wait and Resume enter.
func (t *A2ATask) SetState(state A2ATaskState, message string) {
	t.mustBeOpen("SetState")
	if state == A2ATaskStateWorking {
		panic("model: A2ATask.SetState to working: use Wait or Resume")
	}
	t.State = state
	t.setStatusMessage(message)
	t.WaitingRun = 0
	t.StopChecks = 0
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
}

// Resume applies a client's message: it moves the a2atask to working and
// clears its status message, wait and stop-check count. It panics on a
// terminal a2atask.
func (t *A2ATask) Resume() {
	t.mustBeOpen("Resume")
	t.State = A2ATaskStateWorking
	t.setStatusMessage("")
	t.WaitingRun = 0
	t.StopChecks = 0
}

// SetTask makes taskID the responsible task, clearing the wait when it
// changes: a wait counts only for the task that declared it. It panics on a
// terminal a2atask, and for taskID 0: only an a2atask created failed has no
// responsible task.
func (t *A2ATask) SetTask(taskID int64) {
	t.mustBeOpen("SetTask")
	if taskID == 0 {
		panic("model: A2ATask.SetTask to no task")
	}
	if t.TaskID != taskID {
		t.WaitingRun = 0
	}
	t.TaskID = taskID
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
