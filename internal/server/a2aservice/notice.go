package a2aservice

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	"github.com/google/uuid"
	"github.com/gritzapp/gritz/internal/model"
	"github.com/gritzapp/gritz/internal/server/jobqueue"
	"github.com/gritzapp/gritz/internal/server/taskservice"
	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"
)

// Who a notice is for.
const (
	// NoticeCaller tells the a2atask's caller task of its state.
	NoticeCaller = "caller"
	// NoticeTask tells the a2atask's responsible task that it was canceled.
	NoticeTask = "task"
)

// NoticeArgs is the job that tells one of an a2atask's two gritz tasks what
// became of it. The change to the a2atask enqueues it in its own
// transaction, and the job writes to the other task in another: the change
// may hold one task's row, and must not wait for the other's (see the
// package doc).
type NoticeArgs struct {
	OrgID     int64     `json:"org_id"`
	A2ATaskID uuid.UUID `json:"a2a_task_id"`
	// To is NoticeCaller or NoticeTask.
	To string `json:"to"`
}

// Kind names the job kind.
func (NoticeArgs) Kind() string { return "a2a_notice" }

// InsertOpts puts notices on the events queue: a notice is an event
// delivered to a task, like a routed one.
func (NoticeArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: jobqueue.QueueEvents}
}

// save writes t and, when the change left its caller owed a notice or its
// responsible task owed the cancel event, enqueues the notice in the same
// transaction. Every write of an a2atask's state goes through it, so no way
// of reaching a state can forget either task.
func (s *Service) save(ctx context.Context, tx *taskservice.Tx, t *model.A2ATask) error {
	if err := s.store.UpdateA2ATask(ctx, tx.SQL(), t); err != nil {
		return err
	}
	if t.NotifyTask {
		if err := s.notify(ctx, tx, t, NoticeTask); err != nil {
			return err
		}
	}
	if !t.NotifyCaller {
		return nil
	}
	return s.notify(ctx, tx, t, NoticeCaller)
}

func (s *Service) notify(ctx context.Context, tx *taskservice.Tx, t *model.A2ATask, to string) error {
	if err := s.jobs.InsertTx(ctx, tx.SQL(), NoticeArgs{OrgID: t.OrgID, A2ATaskID: t.ID, To: to}, nil); err != nil {
		return fmt.Errorf("enqueue %s notice of a2a task %s: %w", to, t.ID, err)
	}
	return nil
}

// Worker delivers the notices. It writes the notice and completes the job in
// one transaction, and each notice clears the flag that owed it under the
// a2atask's lock, so a notice is delivered once.
type Worker struct {
	river.WorkerDefaults[NoticeArgs]

	s *Service
}

// Worker returns the worker of the service's notice jobs.
func (s *Service) Worker() *Worker { return &Worker{s: s} }

// Work delivers the notice.
func (w *Worker) Work(ctx context.Context, job *river.Job[NoticeArgs]) error {
	s := w.s
	return s.tasks.InTx(ctx, func(tx *taskservice.Tx) error {
		var err error
		switch job.Args.To {
		case NoticeCaller:
			err = s.noticeCaller(ctx, tx, job.Args.OrgID, job.Args.A2ATaskID)
		case NoticeTask:
			err = s.noticeTask(ctx, tx, job.Args.OrgID, job.Args.A2ATaskID)
		default:
			panic("a2aservice: notice to " + strconv.Quote(job.Args.To))
		}
		if err != nil {
			return err
		}
		return s.jobs.CompleteTx(ctx, tx.SQL(), job)
	})
}

// noticeCaller tells the a2atask's caller task of its state, and wakes it, if
// the caller is still owed that. What the agent reported (model.A2ATask.Reported)
// is a message from the agent's task, with the state in its details. An end
// nobody wrote a message for is an a2a status event.
//
// The notice is of the state the a2atask is in now, read under its lock, not
// the one that enqueued the job: of two jobs for one a2atask, whichever runs
// first delivers the latest state and the other finds nothing owed, so a
// caller is never told of a question after the failure that followed it. An
// archived caller is owed nothing.
func (s *Service) noticeCaller(ctx context.Context, tx *taskservice.Tx, orgID int64, id uuid.UUID) error {
	// Read without a lock for the caller, which never changes: its row is
	// locked before the a2atask's.
	t, err := s.store.GetA2ATask(ctx, tx.SQL(), id, orgID)
	if errors.Is(err, pgx.ErrNoRows) {
		// Gone with its org.
		return nil
	}
	if err != nil {
		return err
	}
	if !t.NotifyCaller {
		return nil
	}
	caller, err := s.store.GetTaskForUpdate(ctx, tx.SQL(), t.CallerTaskID, orgID)
	if err != nil {
		return fmt.Errorf("lock task %d: %w", t.CallerTaskID, err)
	}
	t, err = s.store.GetA2ATaskForUpdate(ctx, tx.SQL(), id, orgID)
	if err != nil {
		return err
	}
	if !t.NotifyCaller {
		return nil
	}
	if !caller.Archived {
		from, err := s.responsible(ctx, tx.SQL(), t)
		if err != nil {
			return err
		}
		ref := taskservice.Ref{ID: caller.ID, OrgID: orgID}
		if t.Reported {
			d := details(t)
			d["state"] = string(t.State)
			_, err = tx.Update(ctx, taskservice.Actor{Actor: from}, ref, taskservice.UpdateParams{
				AddMessages: []taskservice.Message{{Text: t.StatusMessage, Details: d}},
				Start:       true,
			})
		} else {
			_, err = tx.Attach(ctx, ref, statusEvent(t, from), true)
		}
		if err != nil {
			return fmt.Errorf("notify task %d: %w", caller.ID, err)
		}
	}
	t.CallerNotified()
	return s.store.ClearA2ATaskNotifyCaller(ctx, tx.SQL(), t.ID)
}

// statusEvent is the event that tells t's caller that t ended without a
// report from its agent, whose task is from: the server failed it, or someone
// other than the caller canceled it. Its description says what happened, and
// its data is the server's status message.
func statusEvent(t *model.A2ATask, from model.Actor) *model.ExternalPayload {
	if t.Reported {
		panic("a2aservice: a status event of a reported a2atask")
	}
	var description string
	switch t.State {
	case model.A2ATaskStateFailed:
		description = fmt.Sprintf("The A2A task you sent %s failed", from.Label())
	case model.A2ATaskStateCanceled:
		description = fmt.Sprintf("The A2A task you sent %s was canceled by someone else", from.Label())
	default:
		panic("a2aservice: a status event of a " + string(t.State) + " a2atask")
	}
	d := details(t)
	d["agent_id"] = strconv.FormatInt(t.AgentID, 10)
	d["agent_name"] = from.Name
	d["task_id"] = strconv.FormatInt(t.TaskID, 10)
	d["state"] = string(t.State)
	return &model.ExternalPayload{
		Source:      Source,
		EventType:   EventTypeStatus,
		Description: description,
		Data:        t.StatusMessage,
		Details:     d,
	}
}

// cancelEvent is the cancel event of t, for its gritz task.
func cancelEvent(t *model.A2ATask) *model.ExternalPayload {
	return &model.ExternalPayload{
		Source:      Source,
		EventType:   EventTypeCancel,
		Description: "A2A cancel",
		Data:        cancelText,
		Details:     details(t),
	}
}

// noticeTask adds the cancel event to the responsible task of a canceled
// a2atask, whoever canceled it, if the task is still owed it: a job that
// River runs twice writes it once. It doesn't wake the task: the task
// carries on, and its agent reads the cancel when its next run starts.
func (s *Service) noticeTask(ctx context.Context, tx *taskservice.Tx, orgID int64, id uuid.UUID) error {
	// Read without a lock for the responsible task, which never changes:
	// its row is locked before the a2atask's.
	t, err := s.store.GetA2ATask(ctx, tx.SQL(), id, orgID)
	if errors.Is(err, pgx.ErrNoRows) {
		// Gone with its org.
		return nil
	}
	if err != nil {
		return err
	}
	if _, err := s.store.GetTaskForUpdate(ctx, tx.SQL(), t.TaskID, orgID); err != nil {
		return fmt.Errorf("lock task %d: %w", t.TaskID, err)
	}
	t, err = s.store.GetA2ATaskForUpdate(ctx, tx.SQL(), id, orgID)
	if err != nil {
		return err
	}
	if !t.NotifyTask {
		return nil
	}
	if _, err := tx.Attach(ctx, taskservice.Ref{ID: t.TaskID, OrgID: orgID}, cancelEvent(t), false); err != nil {
		return fmt.Errorf("add cancel to task %d: %w", t.TaskID, err)
	}
	return s.store.ClearA2ATaskNotifyTask(ctx, tx.SQL(), t.ID)
}
