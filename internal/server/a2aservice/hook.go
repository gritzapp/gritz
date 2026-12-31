package a2aservice

import (
	"context"
	"fmt"

	"github.com/gritzapp/gritz/internal/model"
	"github.com/gritzapp/gritz/internal/server/jobqueue"
	"github.com/gritzapp/gritz/internal/server/taskservice"
)

// The status messages of the open a2atasks of a task that just failed or was
// just archived.
const (
	taskFailedMessage   = "the gritz task working on this failed"
	taskArchivedMessage = "the gritz task working on this was archived"
)

// maxStopChecks is the number of restarts an unreported a2atask causes: the
// next completed run that leaves it unreported fails it.
const maxStopChecks = 2

// TaskChanged is the Service's taskservice.Hook. It reads and writes only
// a2a_tasks and the task's own events, after the task's row lock, and
// enqueues what it owes other tasks: it never locks another task's row.
//
// When a run of the task just completed, it runs the stop check (see
// stopCheck). When the task just failed or was just archived, it fails the
// a2atasks the task is responsible for that are still open, working (waiting
// or not) or input-required: no run of the task will report on them again,
// and it returns no events. Every a2atask it fails is recorded on the task's
// timeline, and its caller task, if it has one, is told.
//
// When the task was just archived, it also cancels the open a2atasks the
// task started: nobody is left to answer their questions or to be told how
// they ended. Each one's responsible task gets its cancel event, and the
// archived task no entry. A task that failed keeps the a2atasks it started:
// it can be restarted and carry on with their answers. Both kinds are locked
// by one query, in ID order.
//
// Any other change returns without a query.
func (s *Service) TaskChanged(ctx context.Context, tx *taskservice.Tx, prev, task *model.Task) ([]*model.ExternalPayload, error) {
	var open []*model.A2ATask
	var message string
	var err error
	switch {
	case task.JustCompleted(prev):
		return s.stopCheck(ctx, tx, task)
	case task.JustFailed(prev):
		message = taskFailedMessage
		open, err = s.store.ListOpenA2ATasksForUpdate(ctx, tx.SQL(), task.ID)
	case task.JustArchived(prev):
		message = taskArchivedMessage
		open, err = s.store.ListOpenA2ATasksAndCallsForUpdate(ctx, tx.SQL(), task.ID)
	default:
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("list open a2a tasks of task %d: %w", task.ID, err)
	}
	for _, t := range open {
		// A task is never responsible for an a2atask it started: a call
		// goes to another task, even of the same agent.
		if t.CallerTaskID == task.ID {
			if err := s.cancel(ctx, tx, t); err != nil {
				return nil, err
			}
			continue
		}
		if err := s.fail(ctx, tx, t, message); err != nil {
			return nil, err
		}
	}
	return nil, nil
}

// fail fails the open a2atask t of the task whose change tx is, with message
// as the server's reason: it writes t, records the failure on the task's
// timeline, and tells t's caller task, if it has one.
func (s *Service) fail(ctx context.Context, tx *taskservice.Tx, t *model.A2ATask, message string) error {
	t.SetState(model.A2ATaskStateFailed, message)
	if err := s.store.UpdateA2ATask(ctx, tx.SQL(), t); err != nil {
		return fmt.Errorf("fail a2a task %s: %w", t.ID, err)
	}
	// The event doesn't wake the task: the agent reads it if the task runs
	// again.
	if err := s.store.CreateEvent(ctx, tx.SQL(), &model.Event{
		TaskID: t.TaskID,
		OrgID:  t.OrgID,
		Payload: &model.ExternalPayload{
			Source:      Source,
			EventType:   EventTypeFailed,
			Description: "A2A task failed",
			Data:        t.StatusMessage,
			Details:     t.ReportDetails(),
		},
	}); err != nil {
		return fmt.Errorf("record a2a task %s: %w", t.ID, err)
	}
	if t.CallerTaskID != 0 {
		if err := s.jobs.DeliverTx(ctx, tx.SQL(), jobqueue.DeliverArgs{
			OrgID:  t.OrgID,
			TaskID: t.CallerTaskID,
			Event:  statusEvent(t),
			Wake:   true,
		}); err != nil {
			return fmt.Errorf("deliver failure of a2a task %s to task %d: %w", t.ID, t.CallerTaskID, err)
		}
	}
	return nil
}

// stopCheck checks the a2atasks of task, whose run at task.Version just
// completed, for those the run said nothing about (model.A2ATask.Unreported).
// One already checked maxStopChecks times fails (see fail); every other one
// has its count incremented. If any was counted, it returns the events that
// restart the task: one for each counted a2atask, and one for each a2atask
// waiting as of the completed run, whose wait won't count for the next.
func (s *Service) stopCheck(ctx context.Context, tx *taskservice.Tx, task *model.Task) ([]*model.ExternalPayload, error) {
	open, err := s.store.ListOpenA2ATasksForUpdate(ctx, tx.SQL(), task.ID)
	if err != nil {
		return nil, fmt.Errorf("list open a2a tasks of task %d: %w", task.ID, err)
	}
	var events []*model.ExternalPayload
	restart := false
	for _, t := range open {
		switch {
		case t.State != model.A2ATaskStateWorking:
			continue
		case !t.Unreported(task.Version):
			// waiting as of the completed run
			events = append(events, &model.ExternalPayload{
				Source:      Source,
				EventType:   EventTypeUnreported,
				Description: "Your wait on this A2A task lapsed because the task was restarted",
				Data:        fmt.Sprintf("Report on this A2A task with update_a2a_task again before you stop. You were waiting: %q", t.StatusMessage),
				Details:     t.Details(),
			})
			continue
		case t.StopChecks < maxStopChecks:
			t.StopChecks++
			restart = true
			events = append(events, &model.ExternalPayload{
				Source:      Source,
				EventType:   EventTypeUnreported,
				Description: fmt.Sprintf("Your run ended without reporting on this A2A task (reminder %d of %d)", t.StopChecks, maxStopChecks),
				Data:        "Call update_a2a_task for this A2A task before you stop again. If you leave it unreported after the last reminder, it is marked failed.",
				Details:     t.Details(),
			})
		default:
			if err := s.fail(ctx, tx, t, "agent stopped without finishing"); err != nil {
				return nil, err
			}
			continue
		}
		if err := s.store.UpdateA2ATask(ctx, tx.SQL(), t); err != nil {
			return nil, fmt.Errorf("stop check a2a task %s: %w", t.ID, err)
		}
	}
	if !restart {
		return nil, nil
	}
	return events, nil
}
