package mcpserver

import (
	"context"
	"encoding/json"

	gritzv1 "github.com/gritzapp/gritz/internal/proto/gritz/v1"
	"github.com/gritzapp/gritz/internal/x/mcpx"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"google.golang.org/protobuf/encoding/protojson"
)

// addAgentTools registers the agent tools.
func (h *handlers) addAgentTools(server *mcp.Server) {
	mcp.AddTool(server, &mcp.Tool{
		Name:        "list_agents",
		Description: "List the org's agents. An agent is a task template (workspace, runner, prompt, auto-archive, variables, features) plus the triggers that create its tasks from events and the link kinds its tasks may subscribe to.",
		Annotations: &mcp.ToolAnnotations{
			ReadOnlyHint: true,
		},
	}, h.listAgents)

	mcp.AddTool(server, &mcp.Tool{
		Name:        "get_agent",
		Description: "Get an agent, including its triggers, link kinds and schedules",
		Annotations: &mcp.ToolAnnotations{
			ReadOnlyHint: true,
		},
	}, h.getAgent)

	mcp.AddTool(server, &mcp.Tool{
		Name: "put_agent",
		Description: "Create an agent, or replace the agent with the given id, in the shape get_agent returns. " +
			"Fields: name; description, optional free text saying what the agent does, which is what the tasks of agents that list it in a2a_agents choose it by and, with a2a on, the description on its agent card, which anyone with the card's URL can read without authentication; workspace and runner its tasks run in (see list_workspaces); prompt, the first message of the tasks its triggers create; " +
			"auto_archive, a duration in seconds such as \"86400s\" (0 never archives); variables, declared by the workspace; " +
			"features, names of features the workspace declares (see list_workspaces), merged onto the workspace in list order: where two set the same environment variable, secret or MCP server, or both have their own agent config, the later one wins. " +
			"triggers create a task when an event matches: source and type (see list_event_types), conditions [{attr, op, value, negate}] that must all hold (op is equals, prefix, contains or glob; negate inverts the condition, so it holds exactly when it would not without negate, including when the event lacks the attr), " +
			"public to also match events from non-members, yield_to claim names that stop it while a task holds one on the event's resource (a task holds a claim while the link is enabled and the task unarchived), " +
			"link, a link kind of this agent the created task subscribes to the event's resource with, and prompt, a second message the created task gets after the agent's prompt. The first matching trigger wins. " +
			"links are the kinds of subscribed link its tasks may create: type (a link type from list_event_types, such as github.pr), kind (defaults to type, unique in the agent), " +
			"claim stamped on its links, description (free text telling its tasks what the kind is for), events [{type, conditions, public, wake}] it delivers to the task (event types that declare the link type, each with conditions as a trigger's, public to also deliver its events from non-members, and wake to start the task on delivery, which without it only gets the event added; with none it delivers nothing), " +
			"and autolink, URLs of its link type every task of the agent is linked to with the kind when the task is created, whoever creates it (editing it doesn't touch existing tasks); for a gritz.schedule kind each must be one of this agent's saved schedules, gritz://schedule/<id>, or exactly gritz://reference/<ref> to name one of the call's schedules by its ref, such as one added in the same call, which the save replaces with that schedule's URL. " +
			"schedules [{id, name, cron_expr, timezone, enabled, ref}] each emit a gritz schedule.fired event, with attr name set to the schedule's name, on the schedule's URL gritz://schedule/<id> whenever the 5-field cron expression matches in the IANA timezone (default UTC); this agent's triggers on it create tasks (a condition on name picks one schedule), and links of kind gritz.schedule receive it. " +
			"Keep a schedule's id to keep its last run, leave it out to add one, and leave a schedule out to delete it; ref, which you make up, names the schedule for autolink references, unique within the call, and is never stored or returned; next_run_at, last_run_at and last_task_id are set by the server. " +
			"monogram_hue, a hue angle in degrees, colours the agent's monogram in the web UI, which leaving it out derives from the name; monogram_text replaces the monogram's initials, which an empty one keeps (the web UI sets an emoji). " +
			"a2a publishes the agent to A2A clients, with its card at /a2a/<org_id>/<id>/.well-known/agent-card.json: a client's message creates a task of the agent with its prompt, or wakes the task of the agent that the message's A2A task or context ID names (every task has a context ID of its own, context_id); leaving it out turns it off, which also puts the agent's existing tasks out of A2A clients' reach. " +
			"a2a_agents lists the ids of the agents of the org its tasks may start new tasks of over A2A, whether or not those agents have a2a on, and its own id is allowed (it doesn't limit sending to an existing task by its context ID, which any task of the org can); a save drops the ids of agents deleted since and refuses an id that was never an agent of the org or is listed twice; leaving it out lets its tasks call no agent. " +
			"Its tasks copy its variables and features when they are created, so replacing an agent doesn't change the tasks it already created. Returns the stored agent.",
	}, h.putAgent)

	mcp.AddTool(server, &mcp.Tool{
		Name:        "delete_agent",
		Description: "Delete an agent and its schedules. It fails while an unarchived task belongs to the agent: archive its tasks first.",
		Annotations: &mcp.ToolAnnotations{
			DestructiveHint: new(true),
		},
	}, h.deleteAgent)

	mcp.AddTool(server, &mcp.Tool{
		Name:        "fire_schedule",
		Description: "Fire a schedule now: emit one schedule.fired event of it, as an occurrence would, without moving its next or last run. Returns the tasks the event created or was delivered to.",
	}, h.fireSchedule)
}

type listAgentsInput struct{}

func (h *handlers) listAgents(ctx context.Context, req *mcp.CallToolRequest, input listAgentsInput) (*mcp.CallToolResult, any, error) {
	service := h.service()
	resp, err := service.ListAgents(ctx, &gritzv1.ListAgentsRequest{})
	if err != nil {
		return mcpx.ErrorResult("failed to list agents: %v", err), nil, nil
	}
	return mcpx.ProtoJSONResult(resp), nil, nil
}

type agentIDInput struct {
	ID int64 `json:"id" jsonschema:"The agent ID"`
}

func (h *handlers) getAgent(ctx context.Context, req *mcp.CallToolRequest, input agentIDInput) (*mcp.CallToolResult, any, error) {
	service := h.service()
	resp, err := service.GetAgent(ctx, &gritzv1.GetAgentRequest{Id: input.ID})
	if err != nil {
		return mcpx.ErrorResult("failed to get agent: %v", err), nil, nil
	}
	return mcpx.ProtoJSONResult(resp.Agent), nil, nil
}

type putAgentInput struct {
	Agent map[string]any `json:"agent" jsonschema:"The agent, as get_agent returns it. With an id, it replaces that agent; without one, it creates a new agent."`
}

func (h *handlers) putAgent(ctx context.Context, req *mcp.CallToolRequest, input putAgentInput) (*mcp.CallToolResult, any, error) {
	service := h.service()
	b, err := json.Marshal(input.Agent)
	if err != nil {
		return mcpx.ErrorResult("invalid agent: %v", err), nil, nil
	}
	agent := &gritzv1.Agent{}
	if err := protojson.Unmarshal(b, agent); err != nil {
		return mcpx.ErrorResult("invalid agent: %v", err), nil, nil
	}
	if agent.Id == 0 {
		resp, err := service.CreateAgent(ctx, &gritzv1.CreateAgentRequest{Agent: agent})
		if err != nil {
			return mcpx.ErrorResult("failed to create agent: %v", err), nil, nil
		}
		return mcpx.ProtoJSONResult(resp.Agent), nil, nil
	}
	resp, err := service.UpdateAgent(ctx, &gritzv1.UpdateAgentRequest{Agent: agent})
	if err != nil {
		return mcpx.ErrorResult("failed to update agent: %v", err), nil, nil
	}
	return mcpx.ProtoJSONResult(resp.Agent), nil, nil
}

func (h *handlers) deleteAgent(ctx context.Context, req *mcp.CallToolRequest, input agentIDInput) (*mcp.CallToolResult, any, error) {
	service := h.service()
	if _, err := service.DeleteAgent(ctx, &gritzv1.DeleteAgentRequest{Id: input.ID}); err != nil {
		return mcpx.ErrorResult("failed to delete agent: %v", err), nil, nil
	}
	type deleted struct {
		Deleted int64 `json:"deleted"`
	}
	return mcpx.JSONResult(deleted{Deleted: input.ID}), nil, nil
}

type fireScheduleInput struct {
	ScheduleID int64 `json:"schedule_id" jsonschema:"The schedule ID, from the agent's schedules"`
}

func (h *handlers) fireSchedule(ctx context.Context, req *mcp.CallToolRequest, input fireScheduleInput) (*mcp.CallToolResult, any, error) {
	service := h.service()
	resp, err := service.FireSchedule(ctx, &gritzv1.FireScheduleRequest{ScheduleId: input.ScheduleID})
	if err != nil {
		return mcpx.ErrorResult("failed to fire schedule: %v", err), nil, nil
	}
	return mcpx.ProtoJSONResult(resp), nil, nil
}
