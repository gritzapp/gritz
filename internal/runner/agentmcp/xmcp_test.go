package agentmcp

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/gritzapp/gritz/internal/auth/agentauth"
	"github.com/gritzapp/gritz/internal/gritzclient"
	"github.com/gritzapp/gritz/internal/model"
	gritzv1 "github.com/gritzapp/gritz/internal/proto/gritz/v1"
	"github.com/gritzapp/gritz/internal/x/mcptest"
	"github.com/gritzapp/gritz/internal/x/testx"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/testing/protocmp"
	"google.golang.org/protobuf/types/known/timestamppb"
	"gotest.tools/v3/assert"
	"gotest.tools/v3/assert/cmp"
)

func setupTestSession(t *testing.T, srv *Server) *mcp.ClientSession {
	t.Helper()

	ctx := t.Context()

	// Create MCP server and add tools
	mcpServer := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "v1.0.0"}, nil)
	srv.AddTools(mcpServer)

	// Create in-memory transports for server and client
	clientTransport, serverTransport := mcp.NewInMemoryTransports()

	// Connect server
	_, err := mcpServer.Connect(ctx, serverTransport, nil)
	assert.NilError(t, err)

	// Create and connect client
	mcpClient := mcp.NewClient(&mcp.Implementation{Name: "test-client", Version: "v1.0.0"}, nil)
	clientSession, err := mcpClient.Connect(t.Context(), clientTransport, nil)
	assert.NilError(t, err)
	t.Cleanup(func() { clientSession.Close() })

	return clientSession
}

func TestCreateLink(t *testing.T) {
	tests := []struct {
		name string
		args map[string]any
		want *gritzv1.CreateLinkRequest
		text string
	}{
		{
			name: "with a kind",
			args: map[string]any{"relevance": "the PR I opened", "url": "https://github.com/acme/repo/pull/1", "kind": "owned-pr"},
			want: &gritzv1.CreateLinkRequest{TaskId: 123, Relevance: "the PR I opened", Url: "https://github.com/acme/repo/pull/1", Kind: "owned-pr"},
			text: "Link created: https://github.com/acme/repo/pull/1 (id 7)",
		},
		{
			name: "with a title",
			args: map[string]any{"relevance": "the issue I opened", "url": "https://github.com/acme/repo/issues/2", "title": "Bug", "kind": "github.issue"},
			want: &gritzv1.CreateLinkRequest{TaskId: 123, Relevance: "the issue I opened", Url: "https://github.com/acme/repo/issues/2", Title: "Bug", Kind: "github.issue"},
			text: "Link created: https://github.com/acme/repo/issues/2 (id 7)",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			client := &gritzclient.ClientMock{
				CreateLinkFunc: func(ctx context.Context, req *gritzv1.CreateLinkRequest) (*gritzv1.CreateLinkResponse, error) {
					return &gritzv1.CreateLinkResponse{Link: &gritzv1.TaskLink{Id: 7, TaskId: req.TaskId, Url: req.Url}}, nil
				},
			}
			srv := NewServer(client, &model.Task{ID: 123}, nil)
			session := setupTestSession(t, srv)

			// Act
			result, err := session.CallTool(t.Context(), &mcp.CallToolParams{
				Name:      "create_link",
				Arguments: tt.args,
			})
			assert.NilError(t, err)

			// Assert
			assert.Assert(t, !result.IsError, mcptest.CallToolResultText(t, result))
			assert.Equal(t, mcptest.CallToolResultText(t, result), tt.text)
			calls := client.CreateLinkCalls()
			assert.Assert(t, cmp.Len(calls, 1))
			assert.DeepEqual(t, calls[0].CreateLinkRequest, tt.want, protocmp.Transform())
		})
	}
}

func TestCreateLink_Error(t *testing.T) {
	// Arrange - the server rejects a kind the task's agent doesn't have.
	client := &gritzclient.ClientMock{
		CreateLinkFunc: func(ctx context.Context, req *gritzv1.CreateLinkRequest) (*gritzv1.CreateLinkResponse, error) {
			return nil, errors.New(`unknown link kind "pr": agent "implementer" has link kinds "owned-pr"`)
		},
	}
	srv := NewServer(client, &model.Task{ID: 123}, nil)
	session := setupTestSession(t, srv)

	// Act
	result, err := session.CallTool(t.Context(), &mcp.CallToolParams{
		Name:      "create_link",
		Arguments: map[string]any{"relevance": "the PR I opened", "url": "https://github.com/acme/repo/pull/1", "kind": "pr"},
	})
	assert.NilError(t, err)

	// Assert - the agent sees the kinds it may pass.
	assert.Assert(t, result.IsError, "expected error result")
	assert.Assert(t, cmp.Contains(mcptest.CallToolResultText(t, result), `has link kinds "owned-pr"`))
}

func TestDisableLink(t *testing.T) {
	// Arrange
	client := &gritzclient.ClientMock{
		DisableLinkFunc: func(ctx context.Context, req *gritzv1.DisableLinkRequest) (*gritzv1.DisableLinkResponse, error) {
			return &gritzv1.DisableLinkResponse{Link: &gritzv1.TaskLink{Id: req.LinkId, TaskId: req.TaskId, Url: "gritz://schedule/42"}}, nil
		},
	}
	srv := NewServer(client, &model.Task{ID: 123}, nil)
	session := setupTestSession(t, srv)

	// Act
	result, err := session.CallTool(t.Context(), &mcp.CallToolParams{
		Name:      "disable_link",
		Arguments: map[string]any{"link_id": 7},
	})
	assert.NilError(t, err)

	// Assert
	assert.Assert(t, !result.IsError, mcptest.CallToolResultText(t, result))
	assert.Equal(t, mcptest.CallToolResultText(t, result), "Link disabled: gritz://schedule/42")
	calls := client.DisableLinkCalls()
	assert.Assert(t, cmp.Len(calls, 1))
	assert.DeepEqual(t, calls[0].DisableLinkRequest, &gritzv1.DisableLinkRequest{TaskId: 123, LinkId: 7}, protocmp.Transform())
}

func TestDisableLink_Error(t *testing.T) {
	// Arrange - the task has no enabled link with that id.
	client := &gritzclient.ClientMock{
		DisableLinkFunc: func(ctx context.Context, req *gritzv1.DisableLinkRequest) (*gritzv1.DisableLinkResponse, error) {
			return nil, errors.New("not_found: task 123 has no enabled link 7")
		},
	}
	srv := NewServer(client, &model.Task{ID: 123}, nil)
	session := setupTestSession(t, srv)

	// Act
	result, err := session.CallTool(t.Context(), &mcp.CallToolParams{
		Name:      "disable_link",
		Arguments: map[string]any{"link_id": 7},
	})
	assert.NilError(t, err)

	// Assert
	assert.Assert(t, result.IsError, "expected error result")
	assert.Assert(t, cmp.Contains(mcptest.CallToolResultText(t, result), "has no enabled link 7"))
}

func TestGetGitHubToken(t *testing.T) {
	// Arrange
	expiresAt := time.Date(2026, 5, 23, 1, 0, 0, 0, time.UTC)
	client := &gritzclient.ClientMock{
		CreateGitHubTokenFunc: func(ctx context.Context, req *gritzv1.CreateGitHubTokenRequest) (*gritzv1.CreateGitHubTokenResponse, error) {
			return &gritzv1.CreateGitHubTokenResponse{
				Token:     "ghs_test_token",
				ExpiresAt: timestamppb.New(expiresAt),
			}, nil
		},
	}
	srv := NewServer(client, &model.Task{
		ID:        123,
		Runner:    "test-runner",
		Workspace: "test-workspace",
	}, []string{agentauth.CapabilityGitHubToken})
	session := setupTestSession(t, srv)

	// Act
	result, err := session.CallTool(t.Context(), &mcp.CallToolParams{
		Name:      "get_github_token",
		Arguments: map[string]any{},
	})
	assert.NilError(t, err)

	// Assert
	var got map[string]any
	mcptest.UnmarshalCallToolResult(t, result, &got)
	assert.DeepEqual(t, got, map[string]any{
		"token":     "ghs_test_token",
		"expiresAt": "2026-05-23T01:00:00Z",
	})
	assert.Assert(t, cmp.Len(client.CreateGitHubTokenCalls(), 1))
}

func TestGetGitHubToken_Error(t *testing.T) {
	// Arrange
	client := &gritzclient.ClientMock{
		CreateGitHubTokenFunc: func(ctx context.Context, req *gritzv1.CreateGitHubTokenRequest) (*gritzv1.CreateGitHubTokenResponse, error) {
			return nil, errors.New("no installation linked")
		},
	}
	srv := NewServer(client, &model.Task{
		ID:        123,
		Runner:    "test-runner",
		Workspace: "test-workspace",
	}, []string{agentauth.CapabilityGitHubToken})
	session := setupTestSession(t, srv)

	// Act
	result, err := session.CallTool(t.Context(), &mcp.CallToolParams{
		Name:      "get_github_token",
		Arguments: map[string]any{},
	})
	assert.NilError(t, err)

	// Assert
	assert.Assert(t, result.IsError, "expected error result")
	text := mcptest.CallToolResultText(t, result)
	assert.Assert(t, strings.Contains(text, "no installation linked"), "expected error message, got: %s", text)
}

func TestGetGitHubToken_NotRegisteredWithoutCapability(t *testing.T) {
	// Arrange
	client := &gritzclient.ClientMock{
		CreateGitHubTokenFunc: func(ctx context.Context, req *gritzv1.CreateGitHubTokenRequest) (*gritzv1.CreateGitHubTokenResponse, error) {
			t.Fatal("tool must not be callable when the capability is absent")
			return nil, nil
		},
	}
	srv := NewServer(client, &model.Task{
		ID:        123,
		Runner:    "test-runner",
		Workspace: "test-workspace",
	}, nil)
	session := setupTestSession(t, srv)

	// Act
	tools, err := session.ListTools(t.Context(), nil)
	assert.NilError(t, err)

	// Assert
	for _, tool := range tools.Tools {
		assert.Assert(t, tool.Name != "get_github_token", "get_github_token should not be registered without the capability")
	}
}

func TestUpdateA2ATask(t *testing.T) {
	tests := []struct {
		state string
		want  gritzv1.A2ATaskState
	}{
		{"completed", gritzv1.A2ATaskState_A2A_TASK_STATE_COMPLETED},
		{"failed", gritzv1.A2ATaskState_A2A_TASK_STATE_FAILED},
		{"rejected", gritzv1.A2ATaskState_A2A_TASK_STATE_REJECTED},
		{"input-required", gritzv1.A2ATaskState_A2A_TASK_STATE_INPUT_REQUIRED},
		{"waiting", gritzv1.A2ATaskState_A2A_TASK_STATE_WAITING},
	}
	for _, tt := range tests {
		t.Run(tt.state, func(t *testing.T) {
			// Arrange
			client := &gritzclient.ClientMock{
				UpdateA2ATaskFunc: func(ctx context.Context, req *gritzv1.UpdateA2ATaskRequest) (*gritzv1.UpdateA2ATaskResponse, error) {
					return &gritzv1.UpdateA2ATaskResponse{}, nil
				},
			}
			srv := NewServer(client, &model.Task{ID: 123}, nil)
			session := setupTestSession(t, srv)

			// Act
			result, err := session.CallTool(t.Context(), &mcp.CallToolParams{
				Name:      "update_a2a_task",
				Arguments: map[string]any{"a2a_task_id": "6f1c0a52-0000-4000-8000-000000000000", "state": tt.state, "message": "Done."},
			})

			// Assert
			assert.NilError(t, err)
			assert.Assert(t, !result.IsError, mcptest.CallToolResultText(t, result))
			assert.Equal(t, mcptest.CallToolResultText(t, result), "A2A task 6f1c0a52-0000-4000-8000-000000000000: "+tt.state)
			assert.Assert(t, cmp.Len(client.UpdateA2ATaskCalls(), 1))
			assert.DeepEqual(t,
				client.UpdateA2ATaskCalls()[0].UpdateA2ATaskRequest,
				&gritzv1.UpdateA2ATaskRequest{TaskId: 123, A2ATaskId: "6f1c0a52-0000-4000-8000-000000000000", State: tt.want, Message: "Done."},
				protocmp.Transform(),
			)
		})
	}
}

func TestUpdateA2ATask_Error(t *testing.T) {
	// Arrange
	client := &gritzclient.ClientMock{
		UpdateA2ATaskFunc: func(ctx context.Context, req *gritzv1.UpdateA2ATaskRequest) (*gritzv1.UpdateA2ATaskResponse, error) {
			return nil, errors.New("a2a task is canceled")
		},
	}
	srv := NewServer(client, &model.Task{ID: 123}, nil)
	session := setupTestSession(t, srv)

	// Act
	result, err := session.CallTool(t.Context(), &mcp.CallToolParams{
		Name:      "update_a2a_task",
		Arguments: map[string]any{"a2a_task_id": "6f1c0a52-0000-4000-8000-000000000000", "state": "completed", "message": "Done."},
	})

	// Assert
	assert.NilError(t, err)
	assert.Assert(t, result.IsError, "expected error result")
	assert.Assert(t, cmp.Contains(mcptest.CallToolResultText(t, result), "a2a task is canceled"))
}

// TestUpdateA2ATask_Registration asserts every task has update_a2a_task,
// with no capability.
func TestUpdateA2ATask_Registration(t *testing.T) {
	// Arrange
	session := setupTestSession(t, NewServer(&gritzclient.ClientMock{}, &model.Task{ID: 123}, nil))

	// Act
	tools, err := session.ListTools(t.Context(), nil)

	// Assert
	assert.NilError(t, err)
	var names []string
	for _, tool := range tools.Tools {
		names = append(names, tool.Name)
	}
	assert.Assert(t, cmp.Contains(names, "update_a2a_task"))
}

func TestListA2AAgents(t *testing.T) {
	// Arrange
	client := &gritzclient.ClientMock{
		ListA2AAgentsFunc: func(ctx context.Context, req *gritzv1.ListA2AAgentsRequest) (*gritzv1.ListA2AAgentsResponse, error) {
			return &gritzv1.ListA2AAgentsResponse{Agents: []*gritzv1.A2AAgent{{Id: 7, Name: "fixer", Description: "Fixes failing CI."}}}, nil
		},
	}
	session := setupTestSession(t, NewServer(client, &model.Task{ID: 123}, nil))

	// Act
	result, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: "list_a2a_agents"})

	// Assert - the result carries each agent's id, name and description.
	assert.NilError(t, err)
	assert.Assert(t, !result.IsError, mcptest.CallToolResultText(t, result))
	var got gritzv1.ListA2AAgentsResponse
	assert.NilError(t, protojson.Unmarshal([]byte(mcptest.CallToolResultText(t, result)), &got))
	assert.DeepEqual(t,
		&got,
		&gritzv1.ListA2AAgentsResponse{Agents: []*gritzv1.A2AAgent{{Id: 7, Name: "fixer", Description: "Fixes failing CI."}}},
		protocmp.Transform(),
	)
	assert.DeepEqual(t,
		testx.At(t, client.ListA2AAgentsCalls(), 0).ListA2AAgentsRequest,
		&gritzv1.ListA2AAgentsRequest{TaskId: 123},
		protocmp.Transform(),
	)
}

func TestListA2AAgents_None(t *testing.T) {
	// Arrange
	client := &gritzclient.ClientMock{
		ListA2AAgentsFunc: func(ctx context.Context, req *gritzv1.ListA2AAgentsRequest) (*gritzv1.ListA2AAgentsResponse, error) {
			return &gritzv1.ListA2AAgentsResponse{}, nil
		},
	}
	session := setupTestSession(t, NewServer(client, &model.Task{ID: 123}, nil))

	// Act
	result, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: "list_a2a_agents"})

	// Assert - the tool says so, instead of returning an empty list.
	assert.NilError(t, err)
	assert.Assert(t, !result.IsError, mcptest.CallToolResultText(t, result))
	assert.Assert(t, cmp.Contains(mcptest.CallToolResultText(t, result), "There are no agents you can send A2A messages to"))
}

func TestSendA2AMessage(t *testing.T) {
	// Arrange - the server starts the work on a new task of the agent.
	client := &gritzclient.ClientMock{
		SendA2AMessageFunc: func(ctx context.Context, req *gritzv1.SendA2AMessageRequest) (*gritzv1.SendA2AMessageResponse, error) {
			return &gritzv1.SendA2AMessageResponse{A2ATask: &gritzv1.A2ATask{
				Id:        "6f1c0a52-0000-4000-8000-000000000000",
				ContextId: "0b9d4c1e-0000-4000-8000-000000000000",
			}}, nil
		},
	}
	session := setupTestSession(t, NewServer(client, &model.Task{ID: 123}, nil))

	// Act
	result, err := session.CallTool(t.Context(), &mcp.CallToolParams{
		Name:      "send_a2a_message",
		Arguments: map[string]any{"agent_id": 7, "message": "Review PR 7."},
	})

	// Assert - the result names the a2atask and the context of the task
	// that has it.
	assert.NilError(t, err)
	assert.Assert(t, !result.IsError, mcptest.CallToolResultText(t, result))
	text := mcptest.CallToolResultText(t, result)
	assert.Assert(t, cmp.Contains(text, "a2a_task_id: 6f1c0a52-0000-4000-8000-000000000000"))
	assert.Assert(t, cmp.Contains(text, "context_id: 0b9d4c1e-0000-4000-8000-000000000000"))
	assert.DeepEqual(t,
		testx.At(t, client.SendA2AMessageCalls(), 0).SendA2AMessageRequest,
		&gritzv1.SendA2AMessageRequest{TaskId: 123, AgentId: 7, Text: "Review PR 7."},
		protocmp.Transform(),
	)
}

func TestSendA2AMessage_ContextID(t *testing.T) {
	// Arrange
	client := &gritzclient.ClientMock{
		SendA2AMessageFunc: func(ctx context.Context, req *gritzv1.SendA2AMessageRequest) (*gritzv1.SendA2AMessageResponse, error) {
			return &gritzv1.SendA2AMessageResponse{A2ATask: &gritzv1.A2ATask{
				Id:        "6f1c0a52-0000-4000-8000-000000000000",
				ContextId: "0b9d4c1e-0000-4000-8000-000000000000",
			}}, nil
		},
	}
	session := setupTestSession(t, NewServer(client, &model.Task{ID: 123}, nil))

	// Act - a message to a task, by its context ID alone.
	result, err := session.CallTool(t.Context(), &mcp.CallToolParams{
		Name:      "send_a2a_message",
		Arguments: map[string]any{"context_id": "0b9d4c1e-0000-4000-8000-000000000000", "message": "Review PR 7."},
	})

	// Assert - the request carries the context ID and no agent.
	assert.NilError(t, err)
	assert.Assert(t, !result.IsError, mcptest.CallToolResultText(t, result))
	assert.DeepEqual(t,
		testx.At(t, client.SendA2AMessageCalls(), 0).SendA2AMessageRequest,
		&gritzv1.SendA2AMessageRequest{TaskId: 123, ContextId: "0b9d4c1e-0000-4000-8000-000000000000", Text: "Review PR 7."},
		protocmp.Transform(),
	)
}

func TestGetA2AAddress(t *testing.T) {
	tests := []struct {
		name string
		resp *gritzv1.GetA2AAddressResponse
		want []string
	}{
		{
			name: "published",
			resp: &gritzv1.GetA2AAddressResponse{
				ContextId: "0b9d4c1e-0000-4000-8000-000000000000",
				A2A:       true,
				Url:       "https://gritz.example/a2a/1/7",
				CardUrl:   "https://gritz.example/a2a/1/7/.well-known/agent-card.json",
			},
			want: []string{
				"Your context_id is 0b9d4c1e-0000-4000-8000-000000000000.",
				"SendMessage to https://gritz.example/a2a/1/7 with this context_id",
				"https://gritz.example/a2a/1/7/.well-known/agent-card.json",
			},
		},
		{
			name: "not published",
			resp: &gritzv1.GetA2AAddressResponse{ContextId: "0b9d4c1e-0000-4000-8000-000000000000"},
			want: []string{
				"Your context_id is 0b9d4c1e-0000-4000-8000-000000000000.",
				"Clients outside gritz cannot reach you: your agent is not published over A2A.",
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			client := &gritzclient.ClientMock{
				GetA2AAddressFunc: func(ctx context.Context, req *gritzv1.GetA2AAddressRequest) (*gritzv1.GetA2AAddressResponse, error) {
					return tt.resp, nil
				},
			}
			session := setupTestSession(t, NewServer(client, &model.Task{ID: 123}, nil))

			// Act
			result, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: "get_a2a_address"})

			// Assert - the reply says how each kind of sender reaches the
			// task, asked for the calling task.
			assert.NilError(t, err)
			assert.Assert(t, !result.IsError, mcptest.CallToolResultText(t, result))
			text := mcptest.CallToolResultText(t, result)
			for _, want := range tt.want {
				assert.Assert(t, cmp.Contains(text, want))
			}
			assert.DeepEqual(t,
				testx.At(t, client.GetA2AAddressCalls(), 0).GetA2AAddressRequest,
				&gritzv1.GetA2AAddressRequest{TaskId: 123},
				protocmp.Transform(),
			)
		})
	}
}

func TestGetA2AAddress_Error(t *testing.T) {
	// Arrange
	client := &gritzclient.ClientMock{
		GetA2AAddressFunc: func(ctx context.Context, req *gritzv1.GetA2AAddressRequest) (*gritzv1.GetA2AAddressResponse, error) {
			return nil, errors.New("cannot call a2a agents")
		},
	}
	session := setupTestSession(t, NewServer(client, &model.Task{ID: 123}, nil))

	// Act
	result, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: "get_a2a_address"})

	// Assert
	assert.NilError(t, err)
	assert.Assert(t, result.IsError)
	assert.Assert(t, cmp.Contains(mcptest.CallToolResultText(t, result), "cannot call a2a agents"))
}

func TestCancelA2ATask(t *testing.T) {
	// Arrange
	client := &gritzclient.ClientMock{
		CancelA2ACallFunc: func(ctx context.Context, req *gritzv1.CancelA2ACallRequest) (*gritzv1.CancelA2ACallResponse, error) {
			return &gritzv1.CancelA2ACallResponse{}, nil
		},
	}
	session := setupTestSession(t, NewServer(client, &model.Task{ID: 123}, nil))

	// Act
	result, err := session.CallTool(t.Context(), &mcp.CallToolParams{
		Name:      "cancel_a2a_task",
		Arguments: map[string]any{"a2a_task_id": "6f1c0a52-0000-4000-8000-000000000000"},
	})

	// Assert
	assert.NilError(t, err)
	assert.Assert(t, !result.IsError, mcptest.CallToolResultText(t, result))
	assert.DeepEqual(t,
		testx.At(t, client.CancelA2ACallCalls(), 0).CancelA2ACallRequest,
		&gritzv1.CancelA2ACallRequest{TaskId: 123, A2ATaskId: "6f1c0a52-0000-4000-8000-000000000000"},
		protocmp.Transform(),
	)
}
