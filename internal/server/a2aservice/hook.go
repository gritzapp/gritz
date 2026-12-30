package a2aservice

import (
	"context"
	"fmt"

	"github.com/gritzapp/gritz/internal/model"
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
// enqueues the notices to other tasks: it never locks another task's row.
//
// When a run of the task just completed, it runs the stop check (see
// stopCheck). When the task just failed or was just archived, it fails the
// a2atasks the task is responsible for that are still open, working (waiting
// or not) or input-required: no run of the task will report on them again,
// and it returns no events. Every a2atask it fails is recorded on the task's
// timeline. When the task was just archived, it also cancels the open
// a2atasks the task started: nobody is left to answer them or to be told how
// they ended. Any other change returns without a query.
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
		if t.CallerTaskID == task.ID {
			// The cancel event is the responsible task's, which this
			// transaction mustn't lock.
			t.CancelByCaller()
			if err := s.save(ctx, tx, t); err != nil {
				return nil, fmt.Errorf("cancel a2a task %s: %w", t.ID, err)
			}
			if err := s.notify(ctx, tx, t, NoticeTask); err != nil {
				return nil, err
			}
			continue
		}
		t.SetState(model.A2ATaskStateFailed, message)
		if err := s.save(ctx, tx, t); err != nil {
			return nil, fmt.Errorf("fail a2a task %s: %w", t.ID, err)
		}
		if err := s.failed(ctx, tx, t); err != nil {
			return nil, fmt.Errorf("record a2a task %s: %w", t.ID, err)
		}
	}
	return nil, nil
}

// stopCheck checks the a2atasks of task, whose run at task.Version just
// completed, for those the run said nothing about (model.A2ATask.Unreported).
// One already checked maxStopChecks times fails, and is recorded on the
// task's timeline; every other one has its count incremented. If any was
// counted, it returns the events that restart the task: one for each counted
// a2atask, and one for each a2atask waiting as of the completed run, whose
// wait won't count for the next.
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
				Details: map[string]string{
					"a2a_task_id": t.ID.String(),
					"context_id":  t.ContextID,
				},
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
				Details: map[string]string{
					"a2a_task_id": t.ID.String(),
					"context_id":  t.ContextID,
				},
			})
		default:
			t.SetState(model.A2ATaskStateFailed, "agent stopped without finishing")
			if err := s.failed(ctx, tx, t); err != nil {
				return nil, fmt.Errorf("record a2a task %s: %w", t.ID, err)
			}
		}
		if err := s.save(ctx, tx, t); err != nil {
			return nil, fmt.Errorf("stop check a2a task %s: %w", t.ID, err)
		}
	}
	if !restart {
		return nil, nil
	}
	return events, nil
}
