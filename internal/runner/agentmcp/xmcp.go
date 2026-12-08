package agentmcp

import (
	"context"
	"fmt"
	"slices"

	"github.com/gritzapp/gritz/internal/auth/agentauth"
	"github.com/gritzapp/gritz/internal/gritzclient"
	"github.com/gritzapp/gritz/internal/model"
	gritzv1 "github.com/gritzapp/gritz/internal/proto/gritz/v1"
	"github.com/gritzapp/gritz/internal/x/mcpx"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type Server struct {
	client       gritzclient.Client
	task         *model.Task
	capabilities []string
}

func NewServer(client gritzclient.Client, task *model.Task, capabilities []string) *Server {
	return &Server{
		client:       client,
		task:         task,
		capabilities: capabilities,
	}
}

func (s *Server) hasCapability(capability string) bool {
	return slices.Contains(s.capabilities, capability)
}

func (s *Server) AddTools(server *mcp.Server) {
	mcp.AddTool(server, &mcp.Tool{
		Name:        "create_link",
		Description: "Associate an external resource (PR, Jira ticket, etc.) with the current task. kind is required and must be one of your agent's link kinds; an invalid kind fails with the list of valid ones.",
	}, s.createLink)

	mcp.AddTool(server, &mcp.Tool{
		Name:        "disable_link",
		Description: "Stop receiving events on one of the current task's links, and give up its claim. Pass the link id shown when you created it. Disabling can't be undone; create_link again to receive the events again.",
	}, s.disableLink)

	mcp.AddTool(server, &mcp.Tool{
		Name:        "report",
		Description: "Report a problem or log message for the current task",
	}, s.report)

	mcp.AddTool(server, &mcp.Tool{
		Name:        "update_my_task",
		Description: "Update the current task's name",
	}, s.updateMyTask)

	if s.hasCapability(agentauth.CapabilityGitHubToken) {
		mcp.AddTool(server, &mcp.Tool{
			Name:        "get_github_token",
			Description: "Get a short-lived GitHub App installation token for the current org. Fallback for shell-outs (e.g. a one-off `gh` invocation) that need a raw GITHUB_TOKEN — primary GitHub access goes through git (credential helper) and the github MCP server.",
		}, s.getGitHubToken)
	}
}

type createLinkInput struct {
	Relevance string `json:"relevance" jsonschema:"Describe how this link is relevant to the task"`
	URL       string `json:"url" jsonschema:"URL of the external resource"`
	Title     string `json:"title,omitempty" jsonschema:"Optional display title for the link"`
	Kind      string `json:"kind" jsonschema:"Required. A link kind of your agent: the link receives the events the kind lists"`
}

func (s *Server) createLink(ctx context.Context, req *mcp.CallToolRequest, input createLinkInput) (*mcp.CallToolResult, any, error) {
	resp, err := s.client.CreateLink(ctx, &gritzv1.CreateLinkRequest{
		TaskId:    s.task.ID,
		Relevance: input.Relevance,
		Url:       input.URL,
		Title:     input.Title,
		Kind:      input.Kind,
	})
	if err != nil {
		return mcpx.ErrorResult("failed to create link: %v", err), nil, nil
	}

	return textResult("Link created: %s (id %d)", resp.GetLink().GetUrl(), resp.GetLink().GetId()), nil, nil
}

type disableLinkInput struct {
	LinkID int64 `json:"link_id" jsonschema:"id of one of the task's links, as create_link and the prompt show it"`
}

func (s *Server) disableLink(ctx context.Context, req *mcp.CallToolRequest, input disableLinkInput) (*mcp.CallToolResult, any, error) {
	resp, err := s.client.DisableLink(ctx, &gritzv1.DisableLinkRequest{
		TaskId: s.task.ID,
		LinkId: input.LinkID,
	})
	if err != nil {
		return mcpx.ErrorResult("failed to disable link: %v", err), nil, nil
	}

	return textResult("Link disabled: %s", resp.GetLink().GetUrl()), nil, nil
}

type reportInput struct {
	Message string `json:"message" jsonschema:"The message to report"`
}

func (s *Server) report(ctx context.Context, req *mcp.CallToolRequest, input reportInput) (*mcp.CallToolResult, any, error) {
	// The wire is unchanged (UploadLogs) until the agent surface lands, but the
	// server now re-points the `llm` channel onto the event stream: this upload
	// appends a from-agent `report` event rather than a logs row.
	_, err := s.client.UploadLogs(ctx, &gritzv1.UploadLogsRequest{
		TaskId: s.task.ID,
		Entries: []*gritzv1.LogEntry{
			{Type: "llm", Content: input.Message},
		},
	})
	if err != nil {
		return mcpx.ErrorResult("failed to upload log: %v", err), nil, nil
	}

	return textResult("Report submitted"), nil, nil
}

type updateMyTaskInput struct {
	Name string `json:"name,omitempty" jsonschema:"The new name for the task"`
}

func (s *Server) updateMyTask(ctx context.Context, _ *mcp.CallToolRequest, input updateMyTaskInput) (*mcp.CallToolResult, any, error) {
	// Note: a task is intentionally not allowed to change its own auto_archive.
	// The value set by its agent (or a human) is authoritative for the
	// task's lifetime — see gritzapp/gritz#1094.
	if _, err := s.client.UpdateTask(ctx, &gritzv1.UpdateTaskRequest{
		Id:   s.task.ID,
		Name: input.Name,
	}); err != nil {
		return mcpx.ErrorResult("failed to update task: %v", err), nil, nil
	}

	return textResult("Task updated"), nil, nil
}

type getGitHubTokenInput struct{}

func (s *Server) getGitHubToken(ctx context.Context, req *mcp.CallToolRequest, input getGitHubTokenInput) (*mcp.CallToolResult, any, error) {
	resp, err := s.client.CreateGitHubToken(ctx, &gritzv1.CreateGitHubTokenRequest{})
	if err != nil {
		return mcpx.ErrorResult("failed to create github token: %v", err), nil, nil
	}

	return mcpx.ProtoJSONResult(resp), nil, nil
}

func textResult(format string, args ...any) *mcp.CallToolResult {
	return &mcp.CallToolResult{
		Content: []mcp.Content{
			&mcp.TextContent{Text: fmt.Sprintf(format, args...)},
		},
	}
}
