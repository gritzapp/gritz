package gritzrpcconv

import (
	"encoding/json"
	"testing"
	"time"

	gritzv1 "github.com/gritzapp/gritz/internal/proto/gritz/v1"
	"github.com/gritzapp/gritz/internal/runner/agent/gritzrpc/gritzrpcv2"
	"google.golang.org/protobuf/types/known/timestamppb"
	"gotest.tools/v3/assert"
)

var createdAt = time.Date(2026, 11, 2, 19, 50, 0, 0, time.UTC)

func messageEvent(m *gritzv1.MessagePayload) *gritzv1.Event {
	return &gritzv1.Event{
		Id: 9101, TaskId: 2283, Wake: true, CreatedAt: timestamppb.New(createdAt),
		Payload: &gritzv1.Event_Message{Message: m},
	}
}

func TestEvent_UserMessage(t *testing.T) {
	t.Parallel()
	// Arrange
	e := messageEvent(&gritzv1.MessagePayload{
		Text:  "Open a PR",
		Actor: &gritzv1.Actor{Kind: "user", Name: "Ada"},
	})

	// Act
	got := Event(e)

	// Assert
	assert.DeepEqual(t, got, gritzrpcv2.Event{
		ID: 9101, CreatedAt: createdAt, Type: gritzrpcv2.EventTypeMessage,
		Message: &gritzrpcv2.Message{Text: "Open a PR", From: &gritzrpcv2.From{Kind: "user", Name: "Ada"}},
	})
	data, err := json.Marshal(got)
	assert.NilError(t, err)
	assert.Equal(t, string(data),
		`{"id":9101,"createdAt":"2026-11-02T19:50:00Z","type":"message","message":{"text":"Open a PR","from":{"kind":"user","name":"Ada"}}}`)
}

func TestEvent_A2AMessage(t *testing.T) {
	t.Parallel()
	// Arrange
	e := messageEvent(&gritzv1.MessagePayload{
		Text:    "Summarise PR 14",
		Actor:   &gritzv1.Actor{Kind: "a2a", TaskId: 2290, AgentId: 7},
		Details: map[string]string{"a2a_task_id": "f3a", "context_id": "c1"},
	})

	// Act
	got := Event(e)

	// Assert
	data, err := json.Marshal(got)
	assert.NilError(t, err)
	assert.Equal(t, string(data),
		`{"id":9101,"createdAt":"2026-11-02T19:50:00Z","type":"message","message":{"text":"Summarise PR 14","from":{"kind":"a2a","taskId":2290,"agentId":7},"details":{"a2a_task_id":"f3a","context_id":"c1"}}}`)
}

func TestEvent_MessageWithoutAuthor(t *testing.T) {
	t.Parallel()
	// Arrange
	e := messageEvent(&gritzv1.MessagePayload{Text: "Fix the build", Actor: &gritzv1.Actor{}})

	// Act
	got := Event(e)

	// Assert
	assert.Assert(t, got.Message.From == nil)
	data, err := json.Marshal(got)
	assert.NilError(t, err)
	assert.Equal(t, string(data),
		`{"id":9101,"createdAt":"2026-11-02T19:50:00Z","type":"message","message":{"text":"Fix the build"}}`)
}

func TestEvent_External(t *testing.T) {
	t.Parallel()
	// Arrange
	e := &gritzv1.Event{
		Id: 9120, TaskId: 2283, Wake: true, CreatedAt: timestamppb.New(createdAt),
		Payload: &gritzv1.Event_External{External: &gritzv1.ExternalPayload{
			Source:      "github",
			Type:        "pull_request_review_comment",
			Description: "review comment",
			Url:         "https://github.com/acme/app/pull/14#discussion_r1",
			Details:     map[string]string{"path": "main.go", "line": "12"},
			Data:        "{}",
		}},
	}

	// Act
	got := Event(e)

	// Assert
	data, err := json.Marshal(got)
	assert.NilError(t, err)
	assert.Equal(t, string(data),
		`{"id":9120,"createdAt":"2026-11-02T19:50:00Z","type":"external","external":{"source":"github","type":"pull_request_review_comment","description":"review comment","url":"https://github.com/acme/app/pull/14#discussion_r1","details":{"line":"12","path":"main.go"},"data":"{}"}}`)
}

func TestTask(t *testing.T) {
	t.Parallel()
	// Arrange
	task := &gritzv1.Task{
		Id: 2283, Name: "Ship the release", Url: "https://gritz.dev/ui/tasks/2283?org=12",
		Version: 7, Runner: "r1", Variables: map[string]string{"repo": "acme/app"},
	}

	// Act
	data, err := json.Marshal(Task(task))

	// Assert
	assert.NilError(t, err)
	assert.Equal(t, string(data),
		`{"id":2283,"name":"Ship the release","url":"https://gritz.dev/ui/tasks/2283?org=12","variables":{"repo":"acme/app"}}`)
}

func TestLinks_DropsDisabled(t *testing.T) {
	t.Parallel()
	// Arrange
	links := []*gritzv1.TaskLink{
		{
			Id: 881, TaskId: 2283, Kind: "github.pr", Claim: "owner", Url: "https://github.com/acme/app/pull/14",
			Title: "Bump version", Relevance: "The release PR", CreatedAt: timestamppb.New(createdAt),
		},
		{
			Id: 882, TaskId: 2283, Kind: "github.issue", Url: "https://github.com/acme/app/issues/3",
			Relevance: "Old issue", DisabledAt: timestamppb.New(createdAt),
		},
	}

	// Act
	got := Links(links)

	// Assert
	assert.DeepEqual(t, got, []gritzrpcv2.Link{{
		ID: 881, Kind: "github.pr", URL: "https://github.com/acme/app/pull/14",
		Title: "Bump version", Relevance: "The release PR",
	}})
}

func TestStartParams_NeverNull(t *testing.T) {
	t.Parallel()
	// Arrange
	task := &gritzv1.Task{Id: 2283, Url: "https://gritz.dev/ui/tasks/2283?org=12"}

	// Act
	data, err := json.Marshal(StartParams(false, "/workspace", task, nil, nil, nil))

	// Assert
	assert.NilError(t, err)
	assert.Equal(t, string(data),
		`{"protocolVersion":2,"resume":false,"cwd":"/workspace","task":{"id":2283,"name":"","url":"https://gritz.dev/ui/tasks/2283?org=12","variables":{}},"events":[],"links":[],"mcpServers":{}}`)
}

func TestStartParams_Resume(t *testing.T) {
	t.Parallel()
	// Arrange
	task := &gritzv1.Task{Id: 2283}
	links := []*gritzv1.TaskLink{{Id: 881, Kind: "github.pr", Url: "https://github.com/acme/app/pull/14"}}
	servers := map[string]gritzrpcv2.McpServer{
		"gritz": {Type: "stdio", Command: "/gritz/gritz", Args: []string{"tool", "agent-mcp"}},
	}

	// Act
	data, err := json.Marshal(StartParams(true, "/workspace", task, nil, links, servers))

	// Assert
	assert.NilError(t, err)
	assert.Equal(t, string(data),
		`{"protocolVersion":2,"resume":true,"cwd":"/workspace","task":{"id":2283,"name":"","url":"","variables":{}},"events":[],"mcpServers":{"gritz":{"type":"stdio","command":"/gritz/gritz","args":["tool","agent-mcp"]}}}`)
}
