package scenario_test

import (
	"strings"
	"testing"

	"github.com/gritzapp/gritz/internal/e2e/harness"
	"github.com/gritzapp/gritz/internal/model"
	gritzv1 "github.com/gritzapp/gritz/internal/proto/gritz/v1"
	"github.com/gritzapp/gritz/internal/x/cmpx"
	"google.golang.org/protobuf/testing/protocmp"
	"gotest.tools/v3/assert"
	"gotest.tools/v3/assert/cmp"
)

func TestWake_MidRun(t *testing.T) {
	t.Parallel()
	h := harness.New(t, &harness.Options{Runner: &harness.RunnerOptions{}})
	task := h.Org.CreateTask(&gritzv1.CreateTaskRequest{
		Messages: []*gritzv1.MessageInput{{Text: "do the thing"}},
	})
	run1 := h.Agent.WaitRun(task.ID)

	task.Update(&gritzv1.UpdateTaskRequest{
		Start:       true,
		AddMessages: []*gritzv1.MessageInput{{Text: "more"}},
	})

	// The wake landed on the open run: v1 is still running, with the start of
	// v2 pending.
	assert.DeepEqual(t,
		task.Get(),
		&gritzv1.Task{
			Id:      task.ID,
			Status:  gritzv1.TaskStatus_RUNNING,
			Command: gritzv1.TaskCommand_START,
			Version: 1,
		},
		protocmp.Transform(),
		cmpx.OnlyProtoFields(&gritzv1.Task{}, "id", "status", "command", "version"),
	)

	run1.Complete()
	run2 := h.Agent.WaitRun(task.ID)
	assert.Assert(t, cmp.Contains(run2.Prompt, "more"))
	run2.Complete()
	got := task.WaitStatus(gritzv1.TaskStatus_COMPLETED)
	assert.Equal(t, got.Version, int64(2))
	assert.Assert(t, cmp.Len(h.Agent.Runs(task.ID), 2))
}

func TestWake_CancelledAtBoundary(t *testing.T) {
	t.Parallel()
	h := harness.New(t, &harness.Options{Runner: &harness.RunnerOptions{}})
	task := h.Org.CreateTask(&gritzv1.CreateTaskRequest{
		Messages: []*gritzv1.MessageInput{{Text: "do the thing"}},
	})
	run1 := h.Agent.WaitRun(task.ID)
	task.Update(&gritzv1.UpdateTaskRequest{
		Start:       true,
		AddMessages: []*gritzv1.MessageInput{{Text: "more"}},
	})
	assert.DeepEqual(t,
		task.Get(),
		&gritzv1.Task{
			Id:      task.ID,
			Status:  gritzv1.TaskStatus_RUNNING,
			Command: gritzv1.TaskCommand_START,
			Version: 1,
		},
		protocmp.Transform(),
		cmpx.OnlyProtoFields(&gritzv1.Task{}, "id", "status", "command", "version"),
	)

	task.Cancel()

	// The cancel superseded the pending start of v2, which never ran.
	run1.WaitCancelled()
	task.WaitStatus(gritzv1.TaskStatus_CANCELLED)
	assert.Assert(t, cmp.Len(h.Agent.Runs(task.ID), 1))
}

// The agent's reply, sent with the task's token as its reply tool does, is a
// message from the task: it doesn't wake the task, and it never reaches the
// agent's next brief.
func TestWake_ReplyDoesNotWake(t *testing.T) {
	t.Parallel()
	h := harness.New(t, &harness.Options{Runner: &harness.RunnerOptions{}})
	task := h.Org.CreateTask(&gritzv1.CreateTaskRequest{
		Messages: []*gritzv1.MessageInput{{Text: "do the thing"}},
	})
	token := h.Org.CreateTaskToken(&gritzv1.CreateTaskTokenRequest{TaskId: task.ID})
	run1 := h.Agent.WaitRun(task.ID)

	_, err := token.Client.Reply(t.Context(), &gritzv1.ReplyRequest{TaskId: task.ID, Text: "did the thing"})
	assert.NilError(t, err)

	// The reply is recorded as the task's message, with no wake, after the
	// user's message that started the task.
	assert.DeepEqual(t,
		task.FilterEvents(harness.EventFilter{Types: []string{model.EventTypeMessage}}),
		[]*gritzv1.Event{
			{
				TaskId: task.ID,
				Wake:   true,
				Payload: &gritzv1.Event_Message{Message: &gritzv1.MessagePayload{
					Text:  "do the thing",
					Actor: &gritzv1.Actor{Kind: model.ActorKindUser, Name: h.Org.Owner.UserID},
				}},
			},
			{
				TaskId: task.ID,
				Payload: &gritzv1.Event_Message{Message: &gritzv1.MessagePayload{
					Text:  "did the thing",
					Actor: &gritzv1.Actor{Kind: model.ActorKindTask},
				}},
			},
		},
		protocmp.Transform(),
		protocmp.IgnoreFields(&gritzv1.Event{}, "id", "created_at"),
	)

	// The run ends without another one pending.
	run1.Complete()
	got := task.WaitStatus(gritzv1.TaskStatus_COMPLETED)
	assert.Equal(t, got.Version, int64(1))
	assert.Equal(t, got.Command, gritzv1.TaskCommand_NONE)

	// The next run's brief has the new message but not the reply.
	task.Update(&gritzv1.UpdateTaskRequest{
		Start:       true,
		AddMessages: []*gritzv1.MessageInput{{Text: "more"}},
	})
	run2 := h.Agent.WaitRun(task.ID)
	assert.Assert(t, cmp.Contains(run2.Prompt, "more"))
	assert.Assert(t, !strings.Contains(run2.Prompt, "did the thing"), "prompt has the reply: %s", run2.Prompt)
	run2.Complete()
	task.WaitStatus(gritzv1.TaskStatus_COMPLETED)
	assert.Assert(t, cmp.Len(h.Agent.Runs(task.ID), 2))
}
