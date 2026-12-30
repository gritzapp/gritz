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
	// NoticeTask tells the a2atask's responsible task that it was canceled
	// by its caller's archiving.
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

// save writes t and, when the change left its caller owed a notice, enqueues
// the notice in the same transaction. Every write of an a2atask's state goes
// through it, so no way of reaching a state can forget the caller.
func (s *Service) save(ctx context.Context, tx *taskservice.Tx, t *model.A2ATask) error {
	if err := s.store.UpdateA2ATask(ctx, tx.SQL(), t); err != nil {
		return err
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
// one transaction, so a notice is delivered once.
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

// noticeCaller tells the a2atask's caller task of its state, as an a2a status
// event that wakes it, if the caller is still owed that.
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
		ev, err := s.statusEvent(ctx, tx, t)
		if err != nil {
			return err
		}
		if _, err := tx.Attach(ctx, taskservice.Ref{ID: caller.ID, OrgID: orgID}, ev, true); err != nil {
			return fmt.Errorf("notify task %d: %w", caller.ID, err)
		}
	}
	t.CallerNotified()
	return s.store.ClearA2ATaskNotifyCaller(ctx, tx.SQL(), t.ID)
}

// statusEvent is the event that tells t's caller of its state. Its
// description says what happened and, for a question, how to answer; its
// data is the agent's or the server's status message.
func (s *Service) statusEvent(ctx context.Context, tx *taskservice.Tx, t *model.A2ATask) (*model.ExternalPayload, error) {
	// The agent may be deleted since: a2atasks keep their agent's ID.
	name := fmt.Sprintf("agent %d", t.AgentID)
	agent, err := s.store.GetAgent(ctx, tx.SQL(), t.OrgID, t.AgentID)
	switch {
	case err == nil:
		name = fmt.Sprintf("agent %q", agent.Name)
	case !errors.Is(err, pgx.ErrNoRows):
		return nil, fmt.Errorf("agent %d: %w", t.AgentID, err)
	}
	var description string
	switch t.State {
	case model.A2ATaskStateInputRequired:
		description = fmt.Sprintf("The A2A task you sent %s needs your input: answer with send_a2a_message and this a2a_task_id", name)
	case model.A2ATaskStateCompleted:
		description = fmt.Sprintf("The A2A task you sent %s completed", name)
	case model.A2ATaskStateFailed:
		description = fmt.Sprintf("The A2A task you sent %s failed", name)
	case model.A2ATaskStateRejected:
		description = fmt.Sprintf("The A2A task you sent %s was rejected", name)
	case model.A2ATaskStateCanceled:
		description = fmt.Sprintf("The A2A task you sent %s was canceled by someone else", name)
	default:
		panic("a2aservice: a notice of a " + string(t.State) + " a2atask")
	}
	return &model.ExternalPayload{
		Source:      Source,
		EventType:   EventTypeStatus,
		Description: description,
		Data:        t.StatusMessage,
		Details: map[string]string{
			"a2a_task_id": t.ID.String(),
			"context_id":  t.ContextID,
			"agent_id":    strconv.FormatInt(t.AgentID, 10),
			"state":       string(t.State),
		},
	}, nil
}

// noticeTask adds the cancel event to the responsible task of an a2atask
// that its caller's archiving canceled, as Cancel does in its own
// transaction. It doesn't wake the task.
func (s *Service) noticeTask(ctx context.Context, tx *taskservice.Tx, orgID int64, id uuid.UUID) error {
	t, err := s.store.GetA2ATask(ctx, tx.SQL(), id, orgID)
	if errors.Is(err, pgx.ErrNoRows) {
		// Gone with its org.
		return nil
	}
	if err != nil {
		return err
	}
	if t.State != model.A2ATaskStateCanceled {
		panic("a2aservice: cancel notice of a " + string(t.State) + " a2atask")
	}
	if _, err := tx.Attach(ctx, taskservice.Ref{ID: t.TaskID, OrgID: orgID}, cancelEvent(t), false); err != nil {
		return fmt.Errorf("add cancel to task %d: %w", t.TaskID, err)
	}
	return nil
}
