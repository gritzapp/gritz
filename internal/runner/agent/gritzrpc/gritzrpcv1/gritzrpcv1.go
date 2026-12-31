// Package gritzrpcv1 is the wire format of version 1 of gritzrpc's run/start
// and its log notification, frozen as gritz v5.10.0 sent it.
//
// v5.10.0 encoded the gritz.v1 Task, Event and TaskLink messages with
// protojson. These types reproduce that JSON without the protos: 64-bit ids
// are JSON strings, timestamps RFC 3339 strings, durations strings such as
// "3600s", enums their value's name, fields with their zero value are left
// out, and fields are in the order of their proto field numbers.
package gritzrpcv1

// ProtocolVersion is the version this package encodes.
const ProtocolVersion = 1

// MethodLog carries one log line from the agent.
const MethodLog = "log"

// StartParams are the params of run/start.
type StartParams struct {
	ProtocolVersion int                  `json:"protocolVersion"`
	Resume          bool                 `json:"resume"`
	Cwd             string               `json:"cwd,omitempty"`
	Task            Task                 `json:"task"`
	Events          []Event              `json:"events"`
	Links           []Link               `json:"links,omitempty"`
	McpServers      map[string]McpServer `json:"mcpServers,omitempty"`
}

// Task is the task the run belongs to.
type Task struct {
	ID           int64             `json:"id,string,omitempty"`
	Name         string            `json:"name,omitempty"`
	Workspace    string            `json:"workspace,omitempty"`
	Runner       string            `json:"runner,omitempty"`
	Status       string            `json:"status,omitempty"`
	CreatedAt    string            `json:"createdAt,omitempty"`
	UpdatedAt    string            `json:"updatedAt,omitempty"`
	Command      string            `json:"command,omitempty"`
	Version      int64             `json:"version,string,omitempty"`
	Actions      *Actions          `json:"actions,omitempty"`
	Archived     bool              `json:"archived,omitempty"`
	URL          string            `json:"url,omitempty"`
	AutoArchive  string            `json:"autoArchive,omitempty"`
	ShellSession string            `json:"shellSession,omitempty"`
	BadgeURL     string            `json:"badgeUrl,omitempty"`
	Variables    map[string]string `json:"variables,omitempty"`
	AgentID      int64             `json:"agentId,string,omitempty"`
	Features     []string          `json:"features,omitempty"`
}

// Actions are the actions the task allows.
type Actions struct {
	Archive   bool `json:"archive,omitempty"`
	Cancel    bool `json:"cancel,omitempty"`
	Restart   bool `json:"restart,omitempty"`
	Start     bool `json:"start,omitempty"`
	Unarchive bool `json:"unarchive,omitempty"`
	Reset     bool `json:"reset,omitempty"`
}

// Event is one event of the run. Exactly one of Instruction and External is
// set, and its key is the event's kind.
type Event struct {
	ID          int64        `json:"id,string,omitempty"`
	TaskID      int64        `json:"taskId,string,omitempty"`
	Wake        bool         `json:"wake,omitempty"`
	CreatedAt   string       `json:"createdAt,omitempty"`
	Instruction *Instruction `json:"instruction,omitempty"`
	External    *External    `json:"external,omitempty"`
}

// Instruction is text written to the task. v5.10.0 also sent a url, which
// gritz no longer records.
type Instruction struct {
	Text string `json:"text,omitempty"`
}

// External is an event from an integration or a custom source.
type External struct {
	Description string            `json:"description,omitempty"`
	URL         string            `json:"url,omitempty"`
	Data        string            `json:"data,omitempty"`
	Details     map[string]string `json:"details,omitempty"`
	Source      string            `json:"source,omitempty"`
	Type        string            `json:"type,omitempty"`
}

// Link is one of the task's links.
type Link struct {
	ID        int64  `json:"id,string,omitempty"`
	TaskID    int64  `json:"taskId,string,omitempty"`
	Relevance string `json:"relevance,omitempty"`
	URL       string `json:"url,omitempty"`
	Title     string `json:"title,omitempty"`
	CreatedAt string `json:"createdAt,omitempty"`
	Kind      string `json:"kind,omitempty"`
	Claim     string `json:"claim,omitempty"`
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

// LogParams are the params of log.
type LogParams struct {
	Level string         `json:"level,omitempty"`
	Msg   string         `json:"msg"`
	Attrs map[string]any `json:"attrs,omitempty"`
}
