package a2aservice

import (
	"context"
	_ "embed"
	"fmt"
	"strings"
	"text/template"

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
	text, err := restartPrompt(listed)
	if err != nil {
		return nil, err
	}
	return []taskservice.Message{{Text: text}}, nil
}

//go:embed RESTART.md
var restartText string

// restartTemplate renders the restart prompt from restartData.
var restartTemplate = template.Must(template.New("restart").Parse(restartText))

// restartData is the input of restartTemplate.
type restartData struct {
	// Tasks are the a2atasks the restarted run has to report on.
	Tasks []*model.A2ATask
	// MaxStopChecks is maxStopChecks, the number of reminders an a2atask
	// gets.
	MaxStopChecks int
}

// restartPrompt is the message that restarts a task whose run stopped
// without reporting on the a2atasks listed.
func restartPrompt(listed []*model.A2ATask) (string, error) {
	var b strings.Builder
	if err := restartTemplate.Execute(&b, restartData{Tasks: listed, MaxStopChecks: maxStopChecks}); err != nil {
		return "", fmt.Errorf("render restart prompt: %w", err)
	}
	return b.String(), nil
}
