package model

import (
	"testing"

	"gotest.tools/v3/assert"
)

func TestFilterPayloads(t *testing.T) {
	t.Parallel()
	events := []*Event{
		{Payload: &MessagePayload{Text: "first"}},
		{Payload: &LinkPayload{URL: "https://example.com"}},
		{Payload: &MessagePayload{Text: "second"}},
		{Payload: &ExternalPayload{Description: "webhook"}},
	}

	// Payloads whose type is in the filter come back in stream order; the
	// LinkPayload, whose type isn't requested, is dropped.
	assert.DeepEqual(t,
		FilterPayloads(events, EventTypeMessage, EventTypeExternal),
		[]EventPayload{
			&MessagePayload{Text: "first"},
			&MessagePayload{Text: "second"},
			&ExternalPayload{Description: "webhook"},
		},
	)
}

func TestToAgent(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		payload EventPayload
		want    bool
	}{
		{name: "external", payload: &ExternalPayload{Description: "webhook"}, want: true},
		{name: "message from a user", payload: &MessagePayload{Actor: UserActor("alice")}, want: true},
		{name: "message from the router", payload: &MessagePayload{Actor: RouterActor}, want: true},
		{name: "message from the runner", payload: &MessagePayload{Actor: RunnerActor}, want: true},
		{name: "message from an unspecified actor", payload: &MessagePayload{}, want: true},
		{name: "message from the task", payload: &MessagePayload{Actor: TaskActor}, want: false},
		{name: "lifecycle", payload: &LifecyclePayload{Kind: LifecycleKindCreated}, want: false},
		{name: "link", payload: &LinkPayload{URL: "https://example.com"}, want: false},
		{name: "command", payload: &CommandPayload{}, want: false},
		{name: "a2a task report", payload: &A2ATaskPayload{State: A2ATaskStateCompleted, Actor: TaskActor}, want: false},
		{name: "a2a task failed by the server", payload: &A2ATaskPayload{State: A2ATaskStateFailed, Actor: ServerActor}, want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, ToAgent(tt.payload), tt.want)
		})
	}
}

func TestLifecyclePayload_Summary(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		payload LifecyclePayload
		want    string
	}{
		{
			name:    "created by user",
			payload: LifecyclePayload{Kind: LifecycleKindCreated, Actor: UserActor("icholy")},
			want:    "Created by icholy",
		},
		{
			name:    "created by trigger",
			payload: LifecyclePayload{Kind: LifecycleKindCreated, Actor: RouterActor},
			want:    "Created by trigger",
		},
		{
			name:    "updated by task",
			payload: LifecyclePayload{Kind: LifecycleKindUpdated, Actor: TaskActor, Fields: []string{"name"}},
			want:    "Updated name by task",
		},
		{
			name:    "cancelled no actor name",
			payload: LifecyclePayload{Kind: LifecycleKindCancelled, Actor: RunnerActor},
			want:    "Cancelled",
		},
		{
			name: "sandbox exited with statuses",
			payload: LifecyclePayload{
				Kind:       LifecycleKindSandboxExited,
				Actor:      RunnerActor,
				FromStatus: "Running",
				ToStatus:   "Completed",
			},
			want: "Sandbox exited (Running -> Completed)",
		},
		{
			name: "sandbox failed with message",
			payload: LifecyclePayload{
				Kind:    LifecycleKindSandboxFailed,
				Actor:   RunnerActor,
				Message: "boom",
			},
			want: "Sandbox failed: boom",
		},
		{
			name:    "reset requested by user",
			payload: LifecyclePayload{Kind: LifecycleKindResetRequested, Actor: UserActor("icholy")},
			want:    "Sandbox reset requested by icholy",
		},
		{
			name:    "sandbox reset",
			payload: LifecyclePayload{Kind: LifecycleKindSandboxReset, Actor: RunnerActor},
			want:    "Sandbox reset",
		},
		{
			name: "sandbox reset with message",
			payload: LifecyclePayload{
				Kind:    LifecycleKindSandboxReset,
				Actor:   RunnerActor,
				Message: "previous sandbox gone: backend: sandbox is gone",
			},
			want: "Sandbox reset: previous sandbox gone: backend: sandbox is gone",
		},
		{
			name: "updated with fields by user",
			payload: LifecyclePayload{
				Kind:   LifecycleKindUpdated,
				Actor:  UserActor("icholy"),
				Fields: []string{"name", "status"},
			},
			want: "Updated name, status by icholy",
		},
		{
			name:    "updated without fields",
			payload: LifecyclePayload{Kind: LifecycleKindUpdated, Actor: RunnerActor},
			want:    "Updated",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.payload.Summary(), tt.want)
		})
	}
}
