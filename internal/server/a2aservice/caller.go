package a2aservice

import (
	"context"
	"fmt"
	"strconv"

	"github.com/gritzapp/gritz/internal/model"
	"github.com/gritzapp/gritz/internal/server/jobqueue"
	"github.com/gritzapp/gritz/internal/server/taskservice"
	"github.com/jackc/pgx/v5"
)

// taskActor returns the actor of the org's gritz task taskID as one side of
// an a2atask: its agent's name and the task. The task's row is read without
// a lock: only its agent's name is needed, and neither a task's agent nor an
// a2atask's two tasks ever change.
func (s *Service) taskActor(ctx context.Context, tx pgx.Tx, orgID, taskID int64) (model.Actor, error) {
	name, err := s.store.GetTaskAgentName(ctx, tx, orgID, taskID)
	if err != nil {
		return model.Actor{}, fmt.Errorf("agent of task %d: %w", taskID, err)
	}
	return model.A2ATaskActor(name, taskID), nil
}

// client returns the actor of t's client: its caller task, or the outside
// A2A client.
func (s *Service) client(ctx context.Context, tx pgx.Tx, t *model.A2ATask) (model.Actor, error) {
	if t.CallerTaskID == 0 {
		return model.A2AActor, nil
	}
	return s.taskActor(ctx, tx, t.OrgID, t.CallerTaskID)
}

// tellCaller enqueues, in tx, the entry that tells t's caller task of the
// state t was just written in by someone other than the caller, and wakes
// it. It does nothing for an outside client's a2atask. Every write that
// makes an a2atask input-required or terminal calls it next to the write,
// unless the caller made the change itself.
//
// reported says whose doing the state is. The agent's own report becomes a
// message from the agent's task: the status message, with the state in its
// details. Anything else, the server failing t or someone canceling it,
// becomes an a2a status event (see statusEvent).
//
// The entry is delivered by a job and not written here: the transaction may
// hold the responsible task's row, and the caller's row comes before it in
// the lock order (see the package doc). The job carries the whole entry, so
// nothing about it is kept on t.
func (s *Service) tellCaller(ctx context.Context, tx *taskservice.Tx, t *model.A2ATask, reported bool) error {
	if t.State != model.A2ATaskStateInputRequired && !t.State.IsTerminal() {
		panic("a2aservice: telling the caller of a " + string(t.State) + " a2atask")
	}
	if t.CallerTaskID == 0 {
		return nil
	}
	from, err := s.taskActor(ctx, tx.SQL(), t.OrgID, t.TaskID)
	if err != nil {
		return err
	}
	args := jobqueue.DeliverArgs{OrgID: t.OrgID, TaskID: t.CallerTaskID, Wake: true}
	if reported {
		details := t.Details()
		details["state"] = string(t.State)
		args.Message = &model.MessagePayload{Actor: from, Text: t.StatusMessage, Details: details}
	} else {
		args.Event = statusEvent(t, from)
	}
	if err := s.jobs.DeliverTx(ctx, tx.SQL(), args); err != nil {
		return fmt.Errorf("deliver the state of a2a task %s to task %d: %w", t.ID, t.CallerTaskID, err)
	}
	return nil
}

// statusEvent is the event that tells t's caller that t ended without a
// report from its agent, whose task is from: the server failed it, or
// someone other than the caller canceled it. Its description says what
// happened, its data is the server's reason, and its details name the side
// that had the work.
func statusEvent(t *model.A2ATask, from model.Actor) *model.ExternalPayload {
	var description string
	switch t.State {
	case model.A2ATaskStateFailed:
		description = fmt.Sprintf("The A2A task you sent %s failed", from.Label())
	case model.A2ATaskStateCanceled:
		description = fmt.Sprintf("The A2A task you sent %s was canceled by someone else", from.Label())
	default:
		panic("a2aservice: a status event of a " + string(t.State) + " a2atask")
	}
	details := t.Details()
	details["state"] = string(t.State)
	details["agent_id"] = strconv.FormatInt(t.AgentID, 10)
	details["agent_name"] = from.Name
	details["task_id"] = strconv.FormatInt(t.TaskID, 10)
	return &model.ExternalPayload{
		Source:      Source,
		EventType:   EventTypeStatus,
		Description: description,
		Data:        t.StatusMessage,
		Details:     details,
	}
}
