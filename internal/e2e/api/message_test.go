package api_test

import (
	"testing"

	"connectrpc.com/connect"
	"github.com/gritzapp/gritz/internal/e2e/harness"
	"github.com/gritzapp/gritz/internal/model"
	gritzv1 "github.com/gritzapp/gritz/internal/proto/gritz/v1"
	"github.com/gritzapp/gritz/internal/x/slicex"
	"google.golang.org/protobuf/testing/protocmp"
	"gotest.tools/v3/assert"
)

// A reply from the task's own token is a message from the task. It doesn't
// wake the task and writes no lifecycle event: the message is the whole
// record.
func TestReply_TaskMessage(t *testing.T) {
	t.Parallel()
	// Arrange
	h := harness.New(t, nil)
	task := h.Org.CreateTask(&gritzv1.CreateTaskRequest{Name: "Task", Draft: true})
	token := h.Org.CreateTaskToken(&gritzv1.CreateTaskTokenRequest{TaskId: task.ID})
	before := task.Events()

	// Act
	_, err := token.Client.Reply(t.Context(), &gritzv1.ReplyRequest{TaskId: task.ID, Text: "Opened PR #952"})

	// Assert
	assert.NilError(t, err)
	events := task.Events()
	assert.Equal(t, len(events), len(before)+1)
	assert.DeepEqual(t,
		slicex.At(events, -1),
		&gritzv1.Event{
			TaskId: task.ID,
			Payload: &gritzv1.Event_Message{Message: &gritzv1.MessagePayload{
				Text:  "Opened PR #952",
				Actor: &gritzv1.Actor{Kind: model.ActorKindTask},
			}},
		},
		protocmp.Transform(),
		protocmp.IgnoreFields(&gritzv1.Event{}, "id", "created_at"),
	)
	assert.Equal(t, task.Get().Status, gritzv1.TaskStatus_DRAFT)
}

// Only the task's own token may reply: a member writes to a task with
// UpdateTask, not as the task.
func TestReply_MemberDenied(t *testing.T) {
	t.Parallel()
	// Arrange
	h := harness.New(t, nil)
	task := h.Org.CreateTask(&gritzv1.CreateTaskRequest{Name: "Task", Draft: true})

	// Act
	_, err := h.Org.Client.Reply(t.Context(), &gritzv1.ReplyRequest{TaskId: task.ID, Text: "x"})

	// Assert
	assert.Equal(t, connect.CodeOf(err), connect.CodePermissionDenied)
}
