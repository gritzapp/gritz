package agentmcp

import (
	"context"
	"fmt"
	"slices"

	"github.com/google/jsonschema-go/jsonschema"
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

// NewServer returns the task's gritz MCP server. capabilities are its
// workspace's.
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
		Name:        "reply",
		Description: "Post a reply on the task.",
	}, s.reply)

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

	// Every task has it, whatever its agent's settings: the server checks
	// that the task is responsible for the a2atask it names.
	mcp.AddTool(server, &mcp.Tool{
		Name:        "update_a2a_task",
		Description: updateA2ATaskDescription,
		InputSchema: updateA2ATaskSchema(),
	}, s.updateA2ATask)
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

type replyInput struct {
	Text string `json:"text" jsonschema:"The reply"`
}

func (s *Server) reply(ctx context.Context, req *mcp.CallToolRequest, input replyInput) (*mcp.CallToolResult, any, error) {
	if _, err := s.client.Reply(ctx, &gritzv1.ReplyRequest{
		TaskId: s.task.ID,
		Text:   input.Text,
	}); err != nil {
		return mcpx.ErrorResult("failed to reply: %v", err), nil, nil
	}

	return textResult("Reply sent"), nil, nil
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

const updateA2ATaskDescription = `Report the state of an A2A task (a2atask) you are serving. Use it only for work that arrived as an A2A message: a message from an A2A client or from another agent's task whose details carry an a2a_task_id. If you have no such message you are serving no a2atask, and you never need this tool. The ID is that a2a_task_id. message is shown to the client, whoever sent the work, and is required. Before you stop, report one of these for every a2atask you are serving:

- completed: the work is done. The message is the result.
- failed: you tried and could not finish. This is a normal, honest outcome, and far better than claiming success or stopping silently. Say what you tried and what stopped you.
- rejected: you won't do this work. Say why.
- input-required: you need something from the client. The message is your question; the client's answer arrives as a new message from the client.
- waiting: you are not done, and you are stopping until something else happens, such as a PR merging. Say what you are waiting for. This counts for the current run only: every time you run, declare it again before you stop.`

// a2aTaskStates maps update_a2a_task's states to the RPC's.
var a2aTaskStates = map[string]gritzv1.A2ATaskState{
	"completed":      gritzv1.A2ATaskState_A2A_TASK_STATE_COMPLETED,
	"failed":         gritzv1.A2ATaskState_A2A_TASK_STATE_FAILED,
	"rejected":       gritzv1.A2ATaskState_A2A_TASK_STATE_REJECTED,
	"input-required": gritzv1.A2ATaskState_A2A_TASK_STATE_INPUT_REQUIRED,
	"waiting":        gritzv1.A2ATaskState_A2A_TASK_STATE_WAITING,
}

type updateA2ATaskInput struct {
	A2ATaskID string `json:"a2a_task_id" jsonschema:"The a2a_task_id from the details of the client's message"`
	State     string `json:"state" jsonschema:"completed, failed, rejected, input-required or waiting"`
	Message   string `json:"message" jsonschema:"Shown to the client: the result, what you tried and what stopped you, why you won't do it, your question, or what you are waiting for"`
}

// updateA2ATaskSchema is updateA2ATaskInput's schema, with state's values
// listed.
func updateA2ATaskSchema() *jsonschema.Schema {
	schema, err := jsonschema.For[updateA2ATaskInput](nil)
	if err != nil {
		panic("agentmcp: update_a2a_task schema: " + err.Error())
	}
	schema.Properties["state"].Enum = []any{"completed", "failed", "rejected", "input-required", "waiting"}
	return schema
}

func (s *Server) updateA2ATask(ctx context.Context, _ *mcp.CallToolRequest, input updateA2ATaskInput) (*mcp.CallToolResult, any, error) {
	state, ok := a2aTaskStates[input.State]
	if !ok {
		return mcpx.ErrorResult("invalid state %q: use completed, failed, rejected, input-required or waiting", input.State), nil, nil
	}
	if _, err := s.client.UpdateA2ATask(ctx, &gritzv1.UpdateA2ATaskRequest{
		TaskId:    s.task.ID,
		A2ATaskId: input.A2ATaskID,
		State:     state,
		Message:   input.Message,
	}); err != nil {
		return mcpx.ErrorResult("failed to update a2a task: %v", err), nil, nil
	}

	return textResult("A2A task %s: %s", input.A2ATaskID, input.State), nil, nil
}

func textResult(format string, args ...any) *mcp.CallToolResult {
	return &mcp.CallToolResult{
		Content: []mcp.Content{
			&mcp.TextContent{Text: fmt.Sprintf(format, args...)},
		},
	}
}
