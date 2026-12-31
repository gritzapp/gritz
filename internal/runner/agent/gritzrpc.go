package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"maps"
	"slices"

	"github.com/gritzapp/gritz/internal/runner/agent/gritzrpc"
)

// GritzRPCAgent implements Agent by speaking gritzrpc to a spawned process,
// one per run, through gritzrpc.Run. Stderr is teed raw into the driver log,
// and log notifications are written to it.
type GritzRPCAgent struct {
	log        *DriverLog
	cwd        string
	env        []string
	mcpServers map[string]McpServer
	options    *GritzRPCOptions
}

// Prompt spawns the agent, sends run/start and waits for its response. It
// returns once the process has exited.
func (a *GritzRPCAgent) Prompt(ctx context.Context, turn Turn) error {
	servers := make(map[string]gritzrpc.McpServer, len(a.mcpServers))
	for name, s := range a.mcpServers {
		servers[name] = gritzrpc.McpServer(s)
	}
	params, err := json.Marshal(gritzrpc.StartParams{
		ProtocolVersion: gritzrpc.ProtocolVersion,
		Resume:          turn.Resume,
		Cwd:             a.cwd,
		Task:            turn.Task,
		Events:          turn.Events,
		Links:           turn.Links,
		McpServers:      servers,
	})
	if err != nil {
		return fmt.Errorf("failed to encode run/start: %w", err)
	}

	a.log.Info("starting gritzrpc agent", "command", a.options.Command, "args", a.options.Args,
		"resume", turn.Resume, "events", len(turn.Events))

	return gritzrpc.Run(ctx, gritzrpc.Options{
		Command: a.options.Command,
		Args:    a.options.Args,
		Dir:     a.cwd,
		Env:     a.env,
		Params:  params,
		Log:     &a.log.Logger,
		Stderr:  a.log.Stderr(),
		Notify:  a.notify,
	})
}

// Close releases any resources held by the agent.
func (a *GritzRPCAgent) Close() error {
	return nil
}

// notify handles the agent's log notifications.
func (a *GritzRPCAgent) notify(ctx context.Context, method string, params json.RawMessage) bool {
	if method != gritzrpc.MethodLog {
		return false
	}
	a.handleLog(ctx, params)
	return true
}

// handleLog writes a log notification to the driver log.
func (a *GritzRPCAgent) handleLog(ctx context.Context, params json.RawMessage) {
	var p gritzrpc.LogParams
	if err := json.Unmarshal(params, &p); err != nil {
		a.log.Warn("gritzrpc agent: invalid log params", "params", string(params), "err", err)
		return
	}
	var level slog.Level
	switch p.Level {
	case "debug":
		level = slog.LevelDebug
	case "warn":
		level = slog.LevelWarn
	case "error":
		level = slog.LevelError
	default:
		level = slog.LevelInfo
	}
	attrs := []slog.Attr{slog.String("agent", "gritzrpc")}
	for _, k := range slices.Sorted(maps.Keys(p.Attrs)) {
		if s, ok := p.Attrs[k].(string); ok {
			attrs = append(attrs, slog.String(k, s))
			continue
		}
		// Re-encoding a decoded JSON value cannot fail.
		data, _ := json.Marshal(p.Attrs[k])
		attrs = append(attrs, slog.String(k, string(data)))
	}
	a.log.LogAttrs(ctx, level, p.Msg, attrs...)
}
