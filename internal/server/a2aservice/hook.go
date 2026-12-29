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
// next completed run that leaves it unreported fails it with
// stoppedMessage.
const maxStopChecks = 2

// stoppedMessage is the status message of an a2atask the stop check fails.
const stoppedMessage = "agent stopped without finishing"

// TaskChanged is the Service's taskservice.Hook. It reads and writes only
// a2a_tasks, after the task's row lock.
//
// When a run of the task just completed, it runs the stop check (see
// stopCheck). When the task just failed or was just archived, it fails the
// a2atasks the task is responsible for that are still open, working (waiting
// or not) or input-required: no run of the task will report on them again,
// and it returns no events. Any other change returns without a query.
func (s *Service) TaskChanged(ctx context.Context, tx *taskservice.Tx, prev, task *model.Task) ([]*model.ExternalPayload, error) {
	var message string
	switch {
	case task.JustCompleted(prev):
		return s.stopCheck(ctx, tx, task)
	case task.JustFailed(prev):
		message = taskFailedMessage
	case task.JustArchived(prev):
		message = taskArchivedMessage
	default:
		return nil, nil
	}
	open, err := s.store.ListOpenA2ATasksForUpdate(ctx, tx.SQL(), task.ID)
	if err != nil {
		return nil, fmt.Errorf("list open a2a tasks of task %d: %w", task.ID, err)
	}
	for _, t := range open {
		t.SetState(model.A2ATaskStateFailed, message)
		if err := s.store.UpdateA2ATask(ctx, tx.SQL(), t); err != nil {
			return nil, fmt.Errorf("fail a2a task %s: %w", t.ID, err)
		}
	}
	return nil, nil
}

// stopCheck checks the a2atasks of task, whose run at task.Version just
// completed, for those the run said nothing about (model.A2ATask.Unreported).
// One already checked maxStopChecks times fails; every other one has its
// count incremented. If any was counted, it returns the events that restart
// the task: one for each counted a2atask, and one for each a2atask waiting as
// of the completed run, whose wait won't count for the next.
func (s *Service) stopCheck(ctx context.Context, tx *taskservice.Tx, task *model.Task) ([]*model.ExternalPayload, error) {
	open, err := s.store.ListOpenA2ATasksForUpdate(ctx, tx.SQL(), task.ID)
	if err != nil {
		return nil, fmt.Errorf("list open a2a tasks of task %d: %w", task.ID, err)
	}
	var events []*model.ExternalPayload
	counted := false
	for _, t := range open {
		if !t.Unreported(task.Version) {
			if t.State == model.A2ATaskStateWorking {
				events = append(events, lapsedEvent(t))
			}
			continue
		}
		if t.StopChecks >= maxStopChecks {
			t.SetState(model.A2ATaskStateFailed, stoppedMessage)
		} else {
			t.StopChecks++
			counted = true
			events = append(events, unreportedEvent(t))
		}
		if err := s.store.UpdateA2ATask(ctx, tx.SQL(), t); err != nil {
			return nil, fmt.Errorf("stop check a2a task %s: %w", t.ID, err)
		}
	}
	if !counted {
		return nil, nil
	}
	return events, nil
}

// unreportedEvent is the event of an a2atask the stop check counted.
func unreportedEvent(t *model.A2ATask) *model.ExternalPayload {
	return stopCheckEvent(t,
		fmt.Sprintf("Your run ended without reporting on this A2A task (reminder %d of %d)", t.StopChecks, maxStopChecks),
		"Call update_a2a_task for this A2A task before you stop again. If you leave it unreported after the last reminder, it is marked failed.",
	)
}

// lapsedEvent is the event of an a2atask that was waiting as of the
// completed run, when the stop check restarts the task.
func lapsedEvent(t *model.A2ATask) *model.ExternalPayload {
	return stopCheckEvent(t,
		"Your wait on this A2A task lapsed because the task was restarted",
		fmt.Sprintf("Report on this A2A task with update_a2a_task again before you stop. You were waiting: %q", t.StatusMessage),
	)
}

// stopCheckEvent is an a2a:unreported event about t. It is written to the
// task directly, not routed, so the type isn't registered.
func stopCheckEvent(t *model.A2ATask, description, data string) *model.ExternalPayload {
	return &model.ExternalPayload{
		Source:      Source,
		EventType:   EventTypeUnreported,
		Description: description,
		URL:         t.ContextURL(),
		Data:        data,
		Details: map[string]string{
			"a2a_task_id": t.ID.String(),
			"context_id":  t.ContextID,
		},
	}
}
