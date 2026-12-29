package a2aservice

import (
	"context"
	"fmt"
	"strings"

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
// and it returns no messages. Any other change returns without a query.
func (s *Service) TaskChanged(ctx context.Context, tx *taskservice.Tx, prev, task *model.Task) ([]taskservice.Message, error) {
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
// count incremented, and if there are any, the restart prompt is returned
// to start the task again.
func (s *Service) stopCheck(ctx context.Context, tx *taskservice.Tx, task *model.Task) ([]taskservice.Message, error) {
	open, err := s.store.ListOpenA2ATasksForUpdate(ctx, tx.SQL(), task.ID)
	if err != nil {
		return nil, fmt.Errorf("list open a2a tasks of task %d: %w", task.ID, err)
	}
	// listed are the a2atasks the restarted run has to report on: those
	// counted now, and those waiting as of the completed run, whose wait
	// won't count for the next.
	var listed []*model.A2ATask
	counted := false
	for _, t := range open {
		if !t.Unreported(task.Version) {
			if t.State == model.A2ATaskStateWorking {
				listed = append(listed, t)
			}
			continue
		}
		if t.StopChecks >= maxStopChecks {
			t.SetState(model.A2ATaskStateFailed, stoppedMessage)
		} else {
			t.StopChecks++
			counted = true
			listed = append(listed, t)
		}
		if err := s.store.UpdateA2ATask(ctx, tx.SQL(), t); err != nil {
			return nil, fmt.Errorf("stop check a2a task %s: %w", t.ID, err)
		}
	}
	if !counted {
		return nil, nil
	}
	return []taskservice.Message{{Text: restartPrompt(listed)}}, nil
}

// restartPrompt is the message that restarts a task whose run stopped
// without reporting on the a2atasks listed.
func restartPrompt(listed []*model.A2ATask) string {
	var b strings.Builder
	b.WriteString("Your run ended, but these A2A tasks are still open and the client is still\nwaiting on them:\n\n")
	reminder := 0
	for _, t := range listed {
		reminder = max(reminder, t.StopChecks)
		fmt.Fprintf(&b, "- %s (context %s, opened %s", t.ID, t.ContextID, t.CreatedAt.UTC().Format("2006-01-02 15:04 UTC"))
		if t.WaitingRun != 0 {
			fmt.Fprintf(&b, ", was waiting: %q", t.StatusMessage)
		}
		b.WriteString(")\n")
	}
	fmt.Fprintf(&b, `
Before you stop again, call update_a2a_task for each one:

- completed, failed or rejected, if it is finished. failed is the honest
  answer when you tried and could not finish: say what you tried and what
  stopped you.
- input-required, if you need something from the client.
- waiting, if you are stopping until something else happens. Say what.

This is reminder %d of %d. After the second, an a2atask you leave unreported
is marked failed.
`, reminder, maxStopChecks)
	return b.String()
}
