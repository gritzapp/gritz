package agent

import (
	"cmp"
	"context"
	"errors"
	"fmt"

	gritzv1 "github.com/gritzapp/gritz/internal/proto/gritz/v1"
	"github.com/gritzapp/gritz/internal/runner/agent/puppet"
)

// ErrStop is a sentinel error used to signal graceful agent cancellation.
// Callers can cancel the context with ErrStop as the cause:
//
//	ctx, cancel := context.WithCancelCause(parentCtx)
//	cancel(agent.ErrStop)
//
// After Prompt returns, callers can check context.Cause(ctx) == ErrStop
// to distinguish a graceful stop from other errors.
var ErrStop = errors.New("stop")

// Agent type constants.
const (
	TypeClaude  = "claude"
	TypeCodex   = "codex"
	TypeCopilot = "copilot"
	TypeCursor  = "cursor"
	// TypeOpenCode runs the OpenCode CLI.
	TypeOpenCode = "opencode"
	TypeSloppy   = "sloppy"
	TypeProcess  = "process"
	// TypeGritzRPC runs a user-supplied process that speaks gritzrpc.
	TypeGritzRPC = "gritzrpc"
	TypeDummy    = "dummy"
	TypePuppet   = "puppet"
)

// Turn is the input of one run.
type Turn struct {
	// Prompt is the rendered prompt.
	Prompt string
	// Resume is true when the agent should continue from the previous session.
	Resume bool
	// Task is the task the run belongs to.
	Task *gritzv1.Task
	// Events are the events the prompt was rendered with.
	Events []*gritzv1.Event
	// Links are the task's links; nil unless this is the task's first run.
	Links []*gritzv1.TaskLink
}

// Agent abstracts the underlying agent implementation (e.g., Claude Code, Cursor).
type Agent interface {
	// Prompt runs one turn and waits for completion.
	//
	// If the provided context is cancelled, the returned error must have
	// context.Canceled in its error chain (i.e., errors.Is(err, context.Canceled)
	// must return true).
	Prompt(ctx context.Context, turn Turn) error

	// Close releases any resources held by the agent.
	Close() error
}

// Options contains configuration for creating an Agent.
type Options struct {
	Type string
	Cwd  string
	Env  []string
	// Log carries both the structured logger the agent writes to and the raw
	// sink the Claude CLI's stderr is teed into. It defaults to
	// DiscardDriverLog when unset.
	Log        *DriverLog
	Verbose    bool
	McpServers map[string]McpServer
	Claude     *ClaudeOptions
	Codex      *CodexOptions
	Copilot    *CopilotOptions
	Cursor     *CursorOptions
	OpenCode   *OpenCodeOptions
	Sloppy     *SloppyOptions
	Process    *ProcessOptions
	GritzRPC   *GritzRPCOptions
	Dummy      *DummyOptions
	Puppet     *puppet.Options
}

// ClaudeOptions contains Claude-specific agent options.
type ClaudeOptions struct {
	Model string
	Bin   string
}

// CodexOptions contains Codex-specific agent options.
type CodexOptions struct {
	Model string
	Bin   string
}

// CopilotOptions contains Copilot-specific agent options.
type CopilotOptions struct {
	Model string
	Bin   string
}

// CursorOptions contains Cursor-specific agent options.
type CursorOptions struct {
	Model string
	Bin   string
}

// OpenCodeOptions contains OpenCode-specific agent options.
type OpenCodeOptions struct {
	// Model is the provider/model passed as --model; empty uses OpenCode's configured model.
	Model string `json:"model,omitempty"`
	// Bin is the CLI to run; empty means "opencode".
	Bin string `json:"bin,omitempty"`
	// Config is merged into the inline OpenCode config the agent passes in OPENCODE_CONFIG_CONTENT.
	Config map[string]any `json:"config,omitempty"`
}

// SloppyOptions contains Sloppy-specific agent options.
type SloppyOptions struct {
	Bin string
}

// ProcessOptions contains Process-specific agent options.
type ProcessOptions struct {
	// Command is the argv to run: the executable followed by its arguments.
	Command []string
}

// GritzRPCOptions contains gritzrpc-specific agent options.
type GritzRPCOptions struct {
	// Command is the executable to run.
	Command string `json:"command"`
	// Args are the arguments passed to Command.
	Args []string `json:"args,omitempty"`
	// Protocol is the gritzrpc version sent: 1, or 2 when zero.
	Protocol int `json:"protocol,omitempty"`
}

// DummyOptions contains Dummy-specific agent options.
type DummyOptions struct {
	// Sleep duration in seconds. If -1, sleeps forever.
	Sleep int
	// ToolCalls specifies MCP tool calls to make.
	ToolCalls []DummyToolCall
	// Commands to run
	Commands []string
	// Error, when set, is returned as an error from Prompt.
	Error string
}

// DummyToolCall specifies an MCP tool call to make.
type DummyToolCall struct {
	Server    string         `json:"server" yaml:"server"`
	Name      string         `json:"name" yaml:"name"`
	Arguments map[string]any `json:"arguments,omitempty" yaml:"arguments"`
}

// NewAgent creates an Agent based on the type specified in options.
// If Type is empty, it defaults to TypeClaude.
func NewAgent(opts Options) (Agent, error) {
	log := cmp.Or(opts.Log, DiscardDriverLog)

	switch cmp.Or(opts.Type, TypeClaude) {
	case TypeClaude:
		return &ClaudeAgent{
			log:        log,
			cwd:        cmp.Or(opts.Cwd, "."),
			env:        opts.Env,
			verbose:    opts.Verbose,
			mcpServers: opts.McpServers,
			options:    opts.Claude,
		}, nil
	case TypeCodex:
		return &Codegritz{
			log:        log,
			cwd:        cmp.Or(opts.Cwd, "."),
			env:        opts.Env,
			verbose:    opts.Verbose,
			mcpServers: opts.McpServers,
			options:    opts.Codex,
		}, nil
	case TypeCopilot:
		return &CopilotAgent{
			log:        log,
			cwd:        cmp.Or(opts.Cwd, "."),
			env:        opts.Env,
			mcpServers: opts.McpServers,
			options:    opts.Copilot,
		}, nil
	case TypeCursor:
		return &CursorAgent{
			log:        log,
			cwd:        cmp.Or(opts.Cwd, "."),
			env:        opts.Env,
			verbose:    opts.Verbose,
			mcpServers: opts.McpServers,
			options:    opts.Cursor,
		}, nil
	case TypeOpenCode:
		return &OpenCodeAgent{
			log:        log,
			cwd:        cmp.Or(opts.Cwd, "."),
			env:        opts.Env,
			verbose:    opts.Verbose,
			mcpServers: opts.McpServers,
			options:    cmp.Or(opts.OpenCode, &OpenCodeOptions{}),
		}, nil
	case TypeSloppy:
		return &SloppyAgent{
			log:        log,
			cwd:        cmp.Or(opts.Cwd, "."),
			env:        opts.Env,
			mcpServers: opts.McpServers,
			options:    opts.Sloppy,
		}, nil
	case TypeProcess:
		return &ProcessAgent{
			log:     log,
			cwd:     cmp.Or(opts.Cwd, "."),
			env:     opts.Env,
			options: opts.Process,
		}, nil
	case TypeGritzRPC:
		if opts.GritzRPC == nil || opts.GritzRPC.Command == "" {
			panic("gritzrpc agent: workspace validation guarantees gritzrpc.command")
		}
		return &GritzRPCAgent{
			log:        log,
			cwd:        cmp.Or(opts.Cwd, "."),
			env:        opts.Env,
			mcpServers: opts.McpServers,
			options:    opts.GritzRPC,
		}, nil
	case TypeDummy:
		return &DummyAgent{
			log:        log,
			cwd:        cmp.Or(opts.Cwd, "."),
			env:        opts.Env,
			mcpServers: opts.McpServers,
			options:    opts.Dummy,
		}, nil
	case TypePuppet:
		return newPuppetAgent(log, opts.Env, opts.Puppet)
	default:
		return nil, fmt.Errorf("unknown agent type: %s", opts.Type)
	}
}
