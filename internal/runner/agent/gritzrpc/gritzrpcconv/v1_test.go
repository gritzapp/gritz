package gritzrpcconv

import (
	"encoding/json"
	"testing"
	"time"

	gritzv1 "github.com/gritzapp/gritz/internal/proto/gritz/v1"
	"github.com/gritzapp/gritz/internal/runner/agent/gritzrpc/gritzrpcv1"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/durationpb"
	"google.golang.org/protobuf/types/known/timestamppb"
	"gotest.tools/v3/assert"
)

// assertProtojson checks that v encodes to the same JSON as protojson encodes
// m, which is what v5.10.0 sent.
func assertProtojson(t *testing.T, v any, m proto.Message) {
	t.Helper()
	data, err := json.Marshal(v)
	assert.NilError(t, err)
	want, err := protojson.Marshal(m)
	assert.NilError(t, err)
	var gotJSON, wantJSON any
	assert.NilError(t, json.Unmarshal(data, &gotJSON))
	assert.NilError(t, json.Unmarshal(want, &wantJSON))
	assert.DeepEqual(t, gotJSON, wantJSON)
}

func TestTaskV1_MatchesProtojson(t *testing.T) {
	t.Parallel()
	// Arrange
	task := &gritzv1.Task{
		Id: 2283, Name: "Ship the release", Workspace: "mastra", Runner: "r1",
		Status:    gritzv1.TaskStatus_RUNNING,
		CreatedAt: timestamppb.New(time.Date(2026, 11, 2, 19, 50, 0, 0, time.UTC)),
		UpdatedAt: timestamppb.New(time.Date(2026, 11, 2, 19, 51, 0, 120_000_000, time.UTC)),
		Command:   gritzv1.TaskCommand_RESTART, Version: 7,
		Actions:  &gritzv1.TaskActions{Archive: true, Cancel: true, Restart: true, Start: true, Unarchive: true, Reset_: true},
		Archived: true, Url: "https://gritz.dev/ui/tasks/2283?org=12",
		AutoArchive:  durationpb.New(90*time.Minute + 1500*time.Microsecond),
		ShellSession: "s1", BadgeUrl: "https://gritz.dev/badge/2283.json",
		Variables: map[string]string{"repo": "acme/app"}, AgentId: 7, Features: []string{"go", "node"},
	}

	// Act
	got := TaskV1(task)

	// Assert
	assertProtojson(t, got, task)
}

func TestTaskV1_ZeroValuesLeftOut(t *testing.T) {
	t.Parallel()
	// Arrange
	task := &gritzv1.Task{Id: 2283, Actions: &gritzv1.TaskActions{}, AutoArchive: durationpb.New(-time.Second)}

	// Act
	got := TaskV1(task)

	// Assert
	assertProtojson(t, got, task)
	data, err := json.Marshal(got)
	assert.NilError(t, err)
	assert.Equal(t, string(data), `{"id":"2283","actions":{},"autoArchive":"-1s"}`)
}

func TestTaskV1_StatusAndCommandNames(t *testing.T) {
	t.Parallel()
	for v, name := range gritzv1.TaskStatus_name {
		if v == 0 {
			continue
		}
		assert.Equal(t, taskStatusV1(gritzv1.TaskStatus(v)), name)
	}
	for v, name := range gritzv1.TaskCommand_name {
		if v == 0 {
			continue
		}
		assert.Equal(t, taskCommandV1(gritzv1.TaskCommand(v)), name)
	}
}

func TestEventV1_MessageIsInstruction(t *testing.T) {
	t.Parallel()
	// Arrange
	e := messageEvent(&gritzv1.MessagePayload{
		Text:    "Open a PR",
		Actor:   &gritzv1.Actor{Kind: "a2a", TaskId: 2290, AgentId: 7},
		Details: map[string]string{"a2a_task_id": "f3a"},
	})

	// Act
	got := EventV1(e)

	// Assert
	data, err := json.Marshal(got)
	assert.NilError(t, err)
	assert.Equal(t, string(data),
		`{"id":"9101","taskId":"2283","wake":true,"createdAt":"2026-11-02T19:50:00Z","instruction":{"text":"Open a PR"}}`)
}

func TestEventV1_External(t *testing.T) {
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
	got := EventV1(e)

	// Assert
	assertProtojson(t, got, e)
	data, err := json.Marshal(got)
	assert.NilError(t, err)
	assert.Equal(t, string(data),
		`{"id":"9120","taskId":"2283","wake":true,"createdAt":"2026-11-02T19:50:00Z","external":{"description":"review comment","url":"https://github.com/acme/app/pull/14#discussion_r1","data":"{}","details":{"line":"12","path":"main.go"},"source":"github","type":"pull_request_review_comment"}}`)
}

func TestLinksV1_DropsDisabled(t *testing.T) {
	t.Parallel()
	// Arrange
	link := &gritzv1.TaskLink{
		Id: 881, TaskId: 2283, Kind: "github.pr", Claim: "owner", Url: "https://github.com/acme/app/pull/14",
		Title: "Bump version", Relevance: "The release PR", CreatedAt: timestamppb.New(createdAt),
	}
	disabled := &gritzv1.TaskLink{
		Id: 882, TaskId: 2283, Kind: "github.issue", Url: "https://github.com/acme/app/issues/3",
		Relevance: "Old issue", DisabledAt: timestamppb.New(createdAt),
	}

	// Act
	got := LinksV1([]*gritzv1.TaskLink{link, disabled})

	// Assert
	assert.Equal(t, len(got), 1)
	assertProtojson(t, got[0], link)
}

func TestStartParamsV1_Empty(t *testing.T) {
	t.Parallel()
	// Arrange
	task := &gritzv1.Task{Id: 2283}

	// Act
	data, err := json.Marshal(StartParamsV1(false, "/workspace", task, nil, nil, nil))

	// Assert
	assert.NilError(t, err)
	assert.Equal(t, string(data), `{"protocolVersion":1,"resume":false,"cwd":"/workspace","task":{"id":"2283"},"events":[]}`)
}

func TestStartParamsV1_Resume(t *testing.T) {
	t.Parallel()
	// Arrange
	task := &gritzv1.Task{Id: 2283}
	links := []*gritzv1.TaskLink{{Id: 881, Kind: "github.pr", Url: "https://github.com/acme/app/pull/14"}}
	servers := map[string]gritzrpcv1.McpServer{
		"gritz": {Type: "stdio", Command: "/gritz/gritz", Args: []string{"tool", "agent-mcp"}},
	}

	// Act
	data, err := json.Marshal(StartParamsV1(true, "/workspace", task, nil, links, servers))

	// Assert
	assert.NilError(t, err)
	assert.Equal(t, string(data),
		`{"protocolVersion":1,"resume":true,"cwd":"/workspace","task":{"id":"2283"},"events":[],"mcpServers":{"gritz":{"type":"stdio","command":"/gritz/gritz","args":["tool","agent-mcp"]}}}`)
}
