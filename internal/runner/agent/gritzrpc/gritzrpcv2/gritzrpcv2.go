// Package gritzrpcv2 is the wire format of version 2 of gritzrpc's run/start.
//
// It is the wire format and nothing else: plain types whose json tags are the
// protocol, and ProtocolVersion. It imports only the standard library, so the
// gritz.v1 protos never reach the wire unless gritzrpcconv maps them. Agent
// authors can read the format straight off the struct tags.
package gritzrpcv2

import "time"

// ProtocolVersion is the version this package encodes.
const ProtocolVersion = 2

// Event types.
const (
	// EventTypeMessage is an event whose payload is a Message.
	EventTypeMessage = "message"
	// EventTypeExternal is an event whose payload is an External.
	EventTypeExternal = "external"
)

// StartParams are the params of run/start. Every field but Links is always
// on the wire, and Events, McpServers and Task.Variables are never null.
type StartParams struct {
	ProtocolVersion int    `json:"protocolVersion"`
	Resume          bool   `json:"resume"`
	Cwd             string `json:"cwd"`
	Task            Task   `json:"task"`
	// Events are the events this run is for, oldest first.
	Events []Event `json:"events"`
	// Links are the task's active links, oldest first: non-nil while Resume is
	// false, nil and so absent from the wire when it is true.
	Links      []Link               `json:"links,omitzero"`
	McpServers map[string]McpServer `json:"mcpServers"`
}

// Task is the task the run belongs to.
type Task struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	// URL is the task's page in the web UI.
	URL string `json:"url"`
	// Variables are the task's variables by name, the same ones its sandbox
	// has as GRITZ_VAR_<name>.
	Variables map[string]string `json:"variables"`
}

// Event is one event of the run; Type names its one set payload.
type Event struct {
	// ID is unique and increasing within the task; agents deduplicate by it.
	ID int64 `json:"id"`
	// CreatedAt is when gritz recorded the event.
	CreatedAt time.Time `json:"createdAt"`
	// Type is EventTypeMessage or EventTypeExternal. A later version may add
	// types; agents skip an event whose Type they don't know.
	Type     string    `json:"type"`
	Message  *Message  `json:"message,omitempty"`
	External *External `json:"external,omitempty"`
}

// Message is text written to the task.
type Message struct {
	Text string `json:"text"`
	// From is who wrote it; nil when gritz didn't record an author.
	From *From `json:"from,omitempty"`
	// Details is extra context from whoever wrote it. A message of an A2A
	// task carries a2a_task_id and context_id.
	Details map[string]string `json:"details,omitempty"`
}

// From is who wrote a message.
type From struct {
	// Kind is "user", "router" or "a2a". A later version may add kinds.
	Kind string `json:"kind"`
	// Name is the user's name; only for "user".
	Name string `json:"name,omitempty"`
	// TaskID and AgentID are the calling gritz task and its agent; only for an
	// "a2a" caller that is a gritz task.
	TaskID  int64 `json:"taskId,omitempty"`
	AgentID int64 `json:"agentId,omitempty"`
}

// External is an event from an integration or a custom source.
type External struct {
	// Source is where the event came from, such as "github" or "jira".
	Source string `json:"source"`
	// Type is the event's type within its source.
	Type        string `json:"type"`
	Description string `json:"description"`
	// URL is the resource the event is about.
	URL string `json:"url"`
	// Details is extra context defined by the source.
	Details map[string]string `json:"details,omitempty"`
	// Data is the event's content as the source sent it.
	Data string `json:"data,omitempty"`
}

// Link is one of the task's active links.
type Link struct {
	// ID is the link's ID, the one disable_link takes.
	ID int64 `json:"id"`
	// Kind is the link kind of the task's agent the link was created with.
	Kind string `json:"kind"`
	// URL is the resource's canonical URL.
	URL       string `json:"url"`
	Title     string `json:"title"`
	Relevance string `json:"relevance"`
}

// McpServer is an MCP server config.
type McpServer struct {
	Type    string            `json:"type"`
	URL     string            `json:"url,omitempty"`
	Headers map[string]string `json:"headers,omitempty"`
	Command string            `json:"command,omitempty"`
	Args    []string          `json:"args,omitempty"`
	Env     map[string]string `json:"env,omitempty"`
}
