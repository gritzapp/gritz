package jobqueue

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"

	"github.com/gritzapp/gritz/internal/model"
	"github.com/gritzapp/gritz/internal/server/taskservice"
)

// DeliverArgs is one message or external event, to be written to one task.
// Exactly one of Message and Event is set. The payload is decided by the
// change that enqueues the job and travels in it whole: the worker reads
// nothing but the task.
type DeliverArgs struct {
	OrgID  int64 `json:"org_id"`
	TaskID int64 `json:"task_id"`
	// Message is the message to write, from its Actor, which isn't the
	// task's own.
	Message *model.MessagePayload `json:"message,omitempty"`
	// Event is the external event to write.
	Event *model.ExternalPayload `json:"event,omitempty"`
	// Wake starts the task with the entry, unless it is archived.
	Wake bool `json:"wake"`
}

// Kind names the job kind.
func (DeliverArgs) Kind() string { return "deliver" }

// InsertOpts puts deliveries on the deliveries queue. They keep River's
// default retry budget, far above a route job's: nobody can make a delivery
// again, since the change it reports is already committed.
func (DeliverArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: QueueDeliveries}
}

// DeliverTx inserts the delivery in tx, the transaction of the change it
// reports: the delivery rolls back with the change, and a committed change
// always has its delivery. A transaction that holds a task's row for that
// task's own change owes another task a delivery instead of locking its row.
func (c *Client) DeliverTx(ctx context.Context, tx pgx.Tx, args DeliverArgs) error {
	if (args.Message == nil) == (args.Event == nil) {
		panic("jobqueue: a delivery carries exactly one of a message and an event")
	}
	if args.Message != nil && !args.Message.Inbound() {
		panic("jobqueue: a delivered message is not from the task's own actor")
	}
	if err := c.InsertTx(ctx, tx, args, nil); err != nil {
		return fmt.Errorf("insert delivery job: %w", err)
	}
	return nil
}

// DeliverWorker works DeliverArgs jobs.
type DeliverWorker struct {
	river.WorkerDefaults[DeliverArgs]
	tasks *taskservice.Service
	jobs  *Client
}

// NewDeliverWorker returns a DeliverWorker writing with tasks and completing
// its jobs with c.
func NewDeliverWorker(tasks *taskservice.Service, c *Client) *DeliverWorker {
	return &DeliverWorker{tasks: tasks, jobs: c}
}

// Work writes the entry to its task and completes the job, in one
// transaction, which locks no row but the task's. The entry is written,
// notified and woken like one written directly: a message by Tx.Update, an
// event by Tx.Attach. An archived task gets the entry without the wake, and
// a task that no longer exists (it only goes with its org) completes the job
// with nothing written. Any error rolls everything back and leaves the job
// to River's retries. A run that stalls past River's rescue still commits
// (see Client.CompleteTx), so an entry can be written twice.
func (w *DeliverWorker) Work(ctx context.Context, job *river.Job[DeliverArgs]) error {
	args := job.Args
	return w.tasks.InTx(ctx, func(tx *taskservice.Tx) error {
		task, err := w.jobs.store.GetTaskForUpdate(ctx, tx.SQL(), args.TaskID, args.OrgID)
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			return w.jobs.CompleteTx(ctx, tx.SQL(), job)
		case err != nil:
			return fmt.Errorf("lock task %d: %w", args.TaskID, err)
		}
		ref := taskservice.Ref{ID: task.ID, OrgID: task.OrgID}
		wake := args.Wake && !task.Archived
		if m := args.Message; m != nil {
			_, err = tx.Update(ctx, taskservice.Actor{Actor: m.Actor}, ref, taskservice.UpdateParams{
				AddMessages: []taskservice.Message{{Text: m.Text, Details: m.Details}},
				Start:       wake,
			})
		} else {
			_, err = tx.Attach(ctx, ref, args.Event, wake)
		}
		if err != nil {
			return fmt.Errorf("deliver to task %d: %w", args.TaskID, err)
		}
		return w.jobs.CompleteTx(ctx, tx.SQL(), job)
	})
}

// Timeout caps each attempt. A delivery is a handful of queries.
func (w *DeliverWorker) Timeout(*river.Job[DeliverArgs]) time.Duration { return timeout }
