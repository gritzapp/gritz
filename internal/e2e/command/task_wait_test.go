package command_test

import (
	"bytes"
	"fmt"
	"strconv"
	"testing"

	"github.com/gritzapp/gritz/internal/command"
	"github.com/gritzapp/gritz/internal/e2e/harness"
	"github.com/gritzapp/gritz/internal/model"
	gritzv1 "github.com/gritzapp/gritz/internal/proto/gritz/v1"
	"gotest.tools/v3/assert"
)

// Not parallel: these tests run the shared TaskWaitCommand and set its Writer.

func TestTaskWait(t *testing.T) {
	// Arrange - two running tasks
	h := harness.New(t, nil)
	key := h.Org.CreateKey(&gritzv1.CreateKeyRequest{Name: "cli"})
	a := h.Org.CreateTask(&gritzv1.CreateTaskRequest{Name: "A", Draft: true})
	b := h.Org.CreateTask(&gritzv1.CreateTaskRequest{Name: "B", Draft: true})
	for _, task := range []*harness.Task{a, b} {
		h.Org.UpdateTask(&gritzv1.UpdateTaskRequest{Id: task.ID, Start: true})
		h.Org.SubmitRunnerEvents(&gritzv1.SubmitRunnerEventsRequest{
			Events: []*gritzv1.RunnerEvent{
				{TaskId: task.ID, Event: string(model.RunnerEventStarted), Version: 1},
			},
		})
	}
	var out bytes.Buffer
	command.TaskWaitCommand.Writer = &out
	t.Cleanup(func() { command.TaskWaitCommand.Writer = nil })

	// Act - wait on both, then B's run exits
	errc := make(chan error, 1)
	go func() {
		errc <- command.TaskWaitCommand.Run(t.Context(), []string{
			"wait", "--key", key.Resp.RawToken, "--server", h.Server.URL,
			strconv.FormatInt(a.ID, 10), strconv.FormatInt(b.ID, 10),
		})
	}()
	h.Org.SubmitRunnerEvents(&gritzv1.SubmitRunnerEventsRequest{
		Events: []*gritzv1.RunnerEvent{
			{TaskId: b.ID, Event: string(model.RunnerEventStopped), Version: 1},
		},
	})

	// Assert
	assert.NilError(t, <-errc)
	assert.Equal(t, out.String(), fmt.Sprintf("%d\tcompleted\tB\n", b.ID))
}

func TestTaskWait_AlreadyFailed(t *testing.T) {
	// Arrange - a task whose run already failed
	h := harness.New(t, nil)
	key := h.Org.CreateKey(&gritzv1.CreateKeyRequest{Name: "cli"})
	task := h.Org.CreateTask(&gritzv1.CreateTaskRequest{Name: "A", Draft: true})
	h.Org.UpdateTask(&gritzv1.UpdateTaskRequest{Id: task.ID, Start: true})
	h.Org.SubmitRunnerEvents(&gritzv1.SubmitRunnerEventsRequest{
		Events: []*gritzv1.RunnerEvent{
			{TaskId: task.ID, Event: string(model.RunnerEventStarted), Version: 1},
			{TaskId: task.ID, Event: string(model.RunnerEventFailed), Version: 1},
		},
	})
	var out bytes.Buffer
	command.TaskWaitCommand.Writer = &out
	t.Cleanup(func() { command.TaskWaitCommand.Writer = nil })

	// Act
	err := command.TaskWaitCommand.Run(t.Context(), []string{
		"wait", "--key", key.Resp.RawToken, "--server", h.Server.URL,
		strconv.FormatInt(task.ID, 10),
	})

	// Assert
	assert.Error(t, err, fmt.Sprintf("task %d did not complete: failed", task.ID))
	assert.Equal(t, out.String(), fmt.Sprintf("%d\tfailed\tA\n", task.ID))
}

func TestTaskWait_Archived(t *testing.T) {
	// Arrange - a draft and a pending task
	h := harness.New(t, nil)
	key := h.Org.CreateKey(&gritzv1.CreateKeyRequest{Name: "cli"})
	draft := h.Org.CreateTask(&gritzv1.CreateTaskRequest{Name: "Draft", Draft: true})
	pending := h.Org.CreateTask(&gritzv1.CreateTaskRequest{Name: "Pending", Draft: true})
	h.Org.UpdateTask(&gritzv1.UpdateTaskRequest{Id: pending.ID, Start: true})
	var out bytes.Buffer
	command.TaskWaitCommand.Writer = &out
	t.Cleanup(func() { command.TaskWaitCommand.Writer = nil })

	// Act - wait on both, then the draft is archived
	errc := make(chan error, 1)
	go func() {
		errc <- command.TaskWaitCommand.Run(t.Context(), []string{
			"wait", "--key", key.Resp.RawToken, "--server", h.Server.URL,
			strconv.FormatInt(draft.ID, 10), strconv.FormatInt(pending.ID, 10),
		})
	}()
	h.Org.ArchiveTask(&gritzv1.ArchiveTaskRequest{Id: draft.ID})

	// Assert
	assert.Error(t, <-errc, fmt.Sprintf("task %d did not complete: draft, archived", draft.ID))
	assert.Equal(t, out.String(), fmt.Sprintf("%d\tdraft, archived\tDraft\n", draft.ID))
}

func TestTaskWait_Timeout(t *testing.T) {
	// Arrange - a pending task that never runs
	h := harness.New(t, nil)
	key := h.Org.CreateKey(&gritzv1.CreateKeyRequest{Name: "cli"})
	task := h.Org.CreateTask(&gritzv1.CreateTaskRequest{Name: "A", Draft: true})
	h.Org.UpdateTask(&gritzv1.UpdateTaskRequest{Id: task.ID, Start: true})
	var out bytes.Buffer
	command.TaskWaitCommand.Writer = &out
	t.Cleanup(func() { command.TaskWaitCommand.Writer = nil })

	// Act
	err := command.TaskWaitCommand.Run(t.Context(), []string{
		"wait", "--key", key.Resp.RawToken, "--server", h.Server.URL, "--timeout", "500ms",
		strconv.FormatInt(task.ID, 10),
	})

	// Assert
	assert.Error(t, err, "no task stopped within 500ms")
	assert.Equal(t, out.String(), "")
}
