package a2aservice

import (
	"context"
	"fmt"
	"strconv"

	"github.com/gritzapp/gritz/internal/model"
	"github.com/gritzapp/gritz/internal/server/jobqueue"
	"github.com/gritzapp/gritz/internal/server/taskservice"
)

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
	args := jobqueue.DeliverArgs{OrgID: t.OrgID, TaskID: t.CallerTaskID, Wake: true}
	if reported {
		args.Message = &model.MessagePayload{Actor: t.Responsible(), Text: t.StatusMessage, Details: t.ReportDetails()}
	} else {
		args.Event = statusEvent(t)
	}
	if err := s.jobs.DeliverTx(ctx, tx.SQL(), args); err != nil {
		return fmt.Errorf("deliver the state of a2a task %s to task %d: %w", t.ID, t.CallerTaskID, err)
	}
	return nil
}

// statusEvent is the event that tells t's caller that t ended without a
// report from its agent: the server failed it, or someone other than the
// caller canceled it. Its description says what happened, its data is the
// server's reason, and its details name the side that had the work.
func statusEvent(t *model.A2ATask) *model.ExternalPayload {
	from := t.Responsible()
	var description string
	switch t.State {
	case model.A2ATaskStateFailed:
		description = fmt.Sprintf("The A2A task you sent %s failed", from.Label())
	case model.A2ATaskStateCanceled:
		description = fmt.Sprintf("The A2A task you sent %s was canceled by someone else", from.Label())
	default:
		panic("a2aservice: a status event of a " + string(t.State) + " a2atask")
	}
	details := t.ReportDetails()
	details["agent_id"] = strconv.FormatInt(t.AgentID, 10)
	details["task_id"] = strconv.FormatInt(t.TaskID, 10)
	return &model.ExternalPayload{
		Source:      Source,
		EventType:   EventTypeStatus,
		Description: description,
		Data:        t.StatusMessage,
		Details:     details,
	}
}
