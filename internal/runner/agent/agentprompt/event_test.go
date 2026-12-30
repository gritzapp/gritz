package agentprompt

import (
	"testing"
	"time"

	"github.com/gritzapp/gritz/internal/model"
	gritzv1 "github.com/gritzapp/gritz/internal/proto/gritz/v1"
	"google.golang.org/protobuf/types/known/timestamppb"
	"gotest.tools/v3/golden"
)

// TestRenderEvent snapshots renderEvent across the payload arms, one golden
// per arm. The external arm is exercised both with data/details (the worked
// example in the proposal) and without; both carry source and type, as every
// external event does in practice.
// Regenerate the goldens with: go test ./internal/runner/agent/agentprompt/ -run TestRenderEvent -update
func TestRenderEvent(t *testing.T) {
	t.Parallel()
	// Fixed timestamps: 1_700_000_000 == 2023-11-14 22:13:20 UTC. The formatter
	// drops seconds, so each renders to the minute.
	at := func(offset int64) *timestamppb.Timestamp {
		return timestamppb.New(time.Unix(1_700_000_000+offset, 0).UTC())
	}
	tests := []struct {
		name   string
		event  *gritzv1.Event
		golden string
	}{
		{
			name: "external without data or details",
			event: &gritzv1.Event{
				Id:        42,
				CreatedAt: at(0),
				Payload: &gritzv1.Event_External{External: &gritzv1.ExternalPayload{
					Source:      "github",
					Type:        "review_requested",
					Description: "PR review requested",
					Url:         "https://github.com/icholy/gritz/pull/1394",
				}},
			},
			golden: "event-external-plain.golden",
		},
		{
			name: "external with source, type, content, and details",
			event: &gritzv1.Event{
				Id:        51,
				CreatedAt: at(400),
				Payload: &gritzv1.Event_External{External: &gritzv1.ExternalPayload{
					Description: "icholy commented on driver.go",
					Source:      "github",
					Type:        "pull_request_review_comment",
					Url:         "https://github.com/icholy/gritz/pull/1394#discussion_r512",
					Data:        "This nil check needs a test before we merge — can you add one that covers the wake path?",
					Details: map[string]string{
						"path":      "internal/agent/driver.go",
						"line":      "218",
						"side":      "RIGHT",
						"diff_hunk": "@@ -215,7 +215,7 @@ func Render(opts Options) {\n-\tTaskDetails: brief,\n+\tTaskDetails: details, // nil on wake",
					},
				}},
			},
			golden: "event-external.golden",
		},
		{
			name: "lifecycle",
			event: &gritzv1.Event{
				Id:        60,
				CreatedAt: at(0),
				Payload: &gritzv1.Event_Lifecycle{Lifecycle: &gritzv1.LifecyclePayload{
					Kind:       gritzv1.LifecycleKind_LIFECYCLE_KIND_SANDBOX_EXITED,
					FromStatus: "Running",
					ToStatus:   "Completed",
				}},
			},
			golden: "event-lifecycle.golden",
		},
		{
			name: "link",
			event: &gritzv1.Event{
				Id:        7,
				CreatedAt: at(50),
				Payload: &gritzv1.Event_Link{Link: &gritzv1.LinkPayload{
					LinkId:    7,
					Title:     "feat(agent): first-run brief",
					Relevance: "the PR this task opened",
					Url:       "https://github.com/icholy/gritz/pull/1394",
					Kind:      "owned-pr",
				}},
			},
			golden: "event-link.golden",
		},
		{
			name: "link disabled",
			event: &gritzv1.Event{
				Id:        8,
				CreatedAt: at(80),
				Payload: &gritzv1.Event_Link{Link: &gritzv1.LinkPayload{
					LinkId:    7,
					Title:     "feat(agent): first-run brief",
					Relevance: "the PR this task opened",
					Url:       "https://github.com/icholy/gritz/pull/1394",
					Kind:      "owned-pr",
					Disabled:  true,
				}},
			},
			golden: "event-link-disabled.golden",
		},
		{
			name: "message from a user",
			event: &gritzv1.Event{
				Id:        71,
				CreatedAt: at(100),
				Payload: &gritzv1.Event_Message{Message: &gritzv1.MessagePayload{
					Text:  "Can you also cover the wake path?",
					Actor: &gritzv1.Actor{Kind: model.ActorKindUser, Name: "alice"},
				}},
			},
			golden: "event-message-user.golden",
		},
		{
			name: "message from the router",
			event: &gritzv1.Event{
				Id:        72,
				CreatedAt: at(100),
				Payload: &gritzv1.Event_Message{Message: &gritzv1.MessagePayload{
					Text:  "Review this PR.",
					Actor: &gritzv1.Actor{Kind: model.ActorKindRouter},
				}},
			},
			golden: "event-message-router.golden",
		},
		{
			name: "message from an A2A client",
			event: &gritzv1.Event{
				Id:        76,
				CreatedAt: at(100),
				Payload: &gritzv1.Event_Message{Message: &gritzv1.MessagePayload{
					Text:    "Fix the bug in main.go.",
					Actor:   &gritzv1.Actor{Kind: model.ActorKindA2A},
					Details: map[string]string{"a2a_task_id": "6f1c0a52-0000-4000-8000-000000000000", "context_id": "c-1"},
				}},
			},
			golden: "event-message-a2a.golden",
		},
		{
			name: "message from another agent's task",
			event: &gritzv1.Event{
				Id:        77,
				CreatedAt: at(100),
				Payload: &gritzv1.Event_Message{Message: &gritzv1.MessagePayload{
					Text:    "Fix the bug in main.go.",
					Actor:   &gritzv1.Actor{Kind: model.ActorKindA2A, Name: "orchestrator", TaskId: 41},
					Details: map[string]string{"a2a_task_id": "6f1c0a52-0000-4000-8000-000000000000", "context_id": "c-1"},
				}},
			},
			golden: "event-message-a2a-task.golden",
		},
		{
			name: "report from an agent the task called",
			event: &gritzv1.Event{
				Id:        78,
				CreatedAt: at(100),
				Payload: &gritzv1.Event_Message{Message: &gritzv1.MessagePayload{
					Text:    "Which file?",
					Actor:   &gritzv1.Actor{Kind: model.ActorKindA2A, Name: "fixer", TaskId: 42},
					Details: map[string]string{"a2a_task_id": "6f1c0a52-0000-4000-8000-000000000000", "context_id": "c-1", "state": "input-required"},
				}},
			},
			golden: "event-message-a2a-report.golden",
		},
		{
			name: "message from the runner",
			event: &gritzv1.Event{
				Id:        73,
				CreatedAt: at(100),
				Payload: &gritzv1.Event_Message{Message: &gritzv1.MessagePayload{
					Text:  "The runner is not named.",
					Actor: &gritzv1.Actor{Kind: model.ActorKindRunner},
				}},
			},
			golden: "event-message-runner.golden",
		},
		{
			name: "message from an unspecified actor",
			event: &gritzv1.Event{
				Id:        74,
				CreatedAt: at(100),
				Payload: &gritzv1.Event_Message{Message: &gritzv1.MessagePayload{
					Text: "keep going",
				}},
			},
			golden: "event-message-unspecified.golden",
		},
		{
			name: "message from the task",
			event: &gritzv1.Event{
				Id:        75,
				CreatedAt: at(100),
				Payload: &gritzv1.Event_Message{Message: &gritzv1.MessagePayload{
					Text:  "Opened the PR.",
					Actor: &gritzv1.Actor{Kind: model.ActorKindTask},
				}},
			},
			golden: "event-message-task.golden",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			golden.Assert(t, renderEvent(tt.event), tt.golden)
		})
	}
}
