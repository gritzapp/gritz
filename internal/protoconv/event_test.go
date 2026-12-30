package protoconv_test

import (
	"testing"

	"github.com/gritzapp/gritz/internal/model"
	"github.com/gritzapp/gritz/internal/protoconv"
	"gotest.tools/v3/assert"
)

func TestEventPayload_ProtoRoundTrip(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		payload model.EventPayload
	}{
		{
			name: "lifecycle",
			payload: &model.LifecyclePayload{
				Kind:       model.LifecycleKindSandboxFailed,
				Actor:      model.RunnerActor,
				FromStatus: "Running",
				ToStatus:   "Failed",
				Message:    "container failed",
			},
		},
		{
			name:    "message from a user",
			payload: &model.MessagePayload{Text: "keep going", Actor: model.UserActor("alice")},
		},
		{
			name:    "message from the router",
			payload: &model.MessagePayload{Text: "review the PR", Actor: model.RouterActor},
		},
		{
			name:    "message from the runner",
			payload: &model.MessagePayload{Text: "unused", Actor: model.RunnerActor},
		},
		{
			name:    "message from the task",
			payload: &model.MessagePayload{Text: "opened the PR", Actor: model.TaskActor},
		},
		{
			name: "message from the task with details",
			payload: &model.MessagePayload{
				Text:    "Fixed in PR #42.",
				Actor:   model.TaskActor,
				Details: map[string]string{"a2a_task_id": "a-1", "context_id": "c-1", "state": "completed"},
			},
		},
		{
			name: "message from an A2A client",
			payload: &model.MessagePayload{
				Text:    "Fix the bug.",
				Actor:   model.A2AActor,
				Details: map[string]string{"a2a_task_id": "a-1", "context_id": "c-1"},
			},
		},
		{
			name: "message from the task to an A2A client",
			payload: &model.MessagePayload{
				Text:    "Fixed in PR #42.",
				Actor:   model.TaskActor,
				To:      model.A2AActor,
				Details: map[string]string{"a2a_task_id": "a-1", "context_id": "c-1", "state": "completed"},
			},
		},
		{
			name: "message from another agent's task",
			payload: &model.MessagePayload{
				Text:    "Fix the bug.",
				Actor:   model.A2ATaskActor("orchestrator", 5),
				Details: map[string]string{"a2a_task_id": "a-1", "context_id": "c-1"},
			},
		},
		{
			name: "message from the task to another agent's task",
			payload: &model.MessagePayload{
				Text:    "Fixed in PR #42.",
				Actor:   model.TaskActor,
				To:      model.A2ATaskActor("orchestrator", 5),
				Details: map[string]string{"a2a_task_id": "a-1", "context_id": "c-1", "state": "completed"},
			},
		},
		{
			name:    "message from an unspecified actor",
			payload: &model.MessagePayload{Text: "written before actors"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			ev := &model.Event{TaskID: 7, OrgID: 3, Payload: tt.payload}

			// model -> proto -> model preserves the arm and its fields.
			got := protoconv.EventFromProto(protoconv.EventToProto(ev))
			assert.DeepEqual(t, got.Payload, tt.payload)
		})
	}
}
