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
	"github.com/modelcontextprotocol/go-sdk/mcp"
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
