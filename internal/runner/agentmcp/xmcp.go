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

	// The A2A tools are every task's: the server decides, for each call,
	// what the task may do.
	mcp.AddTool(server, &mcp.Tool{
		Name:        "update_a2a_task",
		Description: updateA2ATaskDescription,
		InputSchema: updateA2ATaskSchema(),
	}, s.updateA2ATask)

	mcp.AddTool(server, &mcp.Tool{
		Name:        "list_a2a_agents",
		Description: "List the agents you can hand work to with send_a2a_message, with their ids and descriptions. An agent's description says what it does: use it to choose the agent that fits the work, and go by the name when an agent has none. An empty list means there is no agent you can send to.",
	}, s.listA2AAgents)

	mcp.AddTool(server, &mcp.Tool{
		Name:        "send_a2a_message",
		Description: sendA2AMessageDescription,
	}, s.sendA2AMessage)

	mcp.AddTool(server, &mcp.Tool{
		Name:        "get_a2a_address",
		Description: "Get your own A2A address: the context_id of the task you are running in, which never changes. Give it to whoever should send work to this task rather than to a new one. Another task in your org passes it to send_a2a_message as context_id. The result also says whether clients outside gritz can reach you, and the endpoint URL and agent card they need. Work sent to your address arrives as an A2A message with an a2a_task_id, which you report on with update_a2a_task.",
	}, s.getA2AAddress)

	mcp.AddTool(server, &mcp.Tool{
		Name:        "cancel_a2a_task",
		Description: "Cancel an A2A task you started with send_a2a_message, when you no longer need its result. The agent working on it is told to stop, and you are not notified about it again. It works only for an A2A task you started that is still open.",
	}, s.cancelA2ATask)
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

const sendA2AMessageDescription = `Hand work to another agent's task, as an A2A message. The agent works on it in its own task, and you do not wait for it: carry on, or stop. You are woken with a message from the agent, marked with the A2A task's state and carrying its a2a_task_id, when the agent completes, fails or rejects the work, or needs your input (input-required). If the work ends without a word from the agent, because its task failed or someone canceled it, you are woken with an a2a status event instead.

Pass message and exactly one of agent_id, context_id and a2a_task_id:

- agent_id starts work in a new task of that agent. You can start tasks only of the agents list_a2a_agents returns. The result names the new A2A task and the context_id of the task that has it: keep both.
- context_id sends new work to the existing task that has that context_id: one you were given (a task shares its own, from get_a2a_address), or one from an earlier result, to follow up with the task that did earlier work and still has its context. It can be any task in your org that is not archived, of any agent, whether or not list_a2a_agents lists the agent. You cannot send to your own context_id.
- a2a_task_id answers the agent's question, or adds to work that is still open. It must be an A2A task you started: you cannot send to one you are serving, which you answer with update_a2a_task.

The agent only knows what your messages say. If you are yourself serving an A2A task (update_a2a_task), report waiting on it before you stop to wait for the agent.`

type listA2AAgentsInput struct{}

func (s *Server) listA2AAgents(ctx context.Context, _ *mcp.CallToolRequest, _ listA2AAgentsInput) (*mcp.CallToolResult, any, error) {
	resp, err := s.client.ListA2AAgents(ctx, &gritzv1.ListA2AAgentsRequest{TaskId: s.task.ID})
	if err != nil {
		return mcpx.ErrorResult("failed to list a2a agents: %v", err), nil, nil
	}
	if len(resp.GetAgents()) == 0 {
		return textResult("There are no agents you can send A2A messages to: your agent's list of agents it can call is empty."), nil, nil
	}
	return mcpx.ProtoJSONResult(resp), nil, nil
}

type sendA2AMessageInput struct {
	AgentID   int64  `json:"agent_id,omitempty" jsonschema:"The id of an agent from list_a2a_agents, to start a new task of it. Leave out with context_id or a2a_task_id"`
	Message   string `json:"message" jsonschema:"The message: the work to do with everything the agent needs to know, your answer to its question, or a follow-up"`
	A2ATaskID string `json:"a2a_task_id,omitempty" jsonschema:"An open A2A task you started, to answer its question or add to it. Leave out to start a new A2A task"`
	ContextID string `json:"context_id,omitempty" jsonschema:"The context_id of the task to send new work to: any other unarchived task in your org. Leave out with agent_id"`
}

func (s *Server) sendA2AMessage(ctx context.Context, _ *mcp.CallToolRequest, input sendA2AMessageInput) (*mcp.CallToolResult, any, error) {
	resp, err := s.client.SendA2AMessage(ctx, &gritzv1.SendA2AMessageRequest{
		TaskId:    s.task.ID,
		AgentId:   input.AgentID,
		A2ATaskId: input.A2ATaskID,
		ContextId: input.ContextID,
		Text:      input.Message,
	})
	if err != nil {
		return mcpx.ErrorResult("failed to send a2a message: %v", err), nil, nil
	}
	t := resp.GetA2ATask()
	return textResult("Message sent. a2a_task_id: %s, context_id: %s. You will be woken with the agent's message when it needs your input or finishes, or with an a2a status event if the A2A task ends without one.", t.GetId(), t.GetContextId()), nil, nil
}

type getA2AAddressInput struct{}

func (s *Server) getA2AAddress(ctx context.Context, _ *mcp.CallToolRequest, _ getA2AAddressInput) (*mcp.CallToolResult, any, error) {
	resp, err := s.client.GetA2AAddress(ctx, &gritzv1.GetA2AAddressRequest{TaskId: s.task.ID})
	if err != nil {
		return mcpx.ErrorResult("failed to get a2a address: %v", err), nil, nil
	}
	text := fmt.Sprintf("Your context_id is %s. It names this task for as long as the task exists, and stops taking work when the task is archived.\n\n"+
		"A task in your org sends you work with send_a2a_message and this context_id; it needs nothing else.\n\n", resp.GetContextId())
	if resp.GetA2A() {
		text += fmt.Sprintf("A client outside gritz sends an A2A SendMessage to %s with this context_id as the message's contextId. It authenticates as the agent card says: %s. A message without a contextId goes to a new task instead of this one.", resp.GetUrl(), resp.GetCardUrl())
	} else {
		text += "Clients outside gritz cannot reach you: your agent is not published over A2A."
	}
	return textResult("%s", text), nil, nil
}

type cancelA2ATaskInput struct {
	A2ATaskID string `json:"a2a_task_id" jsonschema:"The a2a_task_id of an A2A task you started with send_a2a_message"`
}

func (s *Server) cancelA2ATask(ctx context.Context, _ *mcp.CallToolRequest, input cancelA2ATaskInput) (*mcp.CallToolResult, any, error) {
	if _, err := s.client.CancelA2ACall(ctx, &gritzv1.CancelA2ACallRequest{
		TaskId:    s.task.ID,
		A2ATaskId: input.A2ATaskID,
	}); err != nil {
		return mcpx.ErrorResult("failed to cancel a2a task: %v", err), nil, nil
	}
	return textResult("A2A task %s canceled", input.A2ATaskID), nil, nil
}

func textResult(format string, args ...any) *mcp.CallToolResult {
	return &mcp.CallToolResult{
		Content: []mcp.Content{
			&mcp.TextContent{Text: fmt.Sprintf(format, args...)},
		},
	}
}
