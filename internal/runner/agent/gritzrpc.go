package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"maps"
	"slices"

	"github.com/gritzapp/gritz/internal/runner/agent/gritzrpc"
	"github.com/gritzapp/gritz/internal/runner/agent/gritzrpc/gritzrpcconv"
	"github.com/gritzapp/gritz/internal/runner/agent/gritzrpc/gritzrpcv1"
	"github.com/gritzapp/gritz/internal/runner/agent/gritzrpc/gritzrpcv2"
)

// GritzRPCAgent implements Agent by speaking gritzrpc to a spawned process,
// one per run, through gritzrpc.Run. It sends version 2 of run/start
// (gritzrpcv2), or version 1 (gritzrpcv1) when the workspace sets protocol: 1.
// Stderr is teed raw into the driver log; only v1 handles log notifications,
// which it writes to the driver log.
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
	var (
		version int
		start   any
		notify  gritzrpc.NotificationHandler
	)
	switch a.options.Protocol {
	case 1:
		servers := make(map[string]gritzrpcv1.McpServer, len(a.mcpServers))
		for name, s := range a.mcpServers {
			servers[name] = gritzrpcv1.McpServer(s)
		}
		version = gritzrpcv1.ProtocolVersion
		start = gritzrpcconv.StartParamsV1(turn.Resume, a.cwd, turn.Task, turn.Events, turn.Links, servers)
		notify = a.notifyV1
	case 0, 2:
		servers := make(map[string]gritzrpcv2.McpServer, len(a.mcpServers))
		for name, s := range a.mcpServers {
			servers[name] = gritzrpcv2.McpServer(s)
		}
		version = gritzrpcv2.ProtocolVersion
		start = gritzrpcconv.StartParams(turn.Resume, a.cwd, turn.Task, turn.Events, turn.Links, servers)
	default:
		panic(fmt.Sprintf("gritzrpc agent: workspace validation guarantees protocol 1 or 2, got %d", a.options.Protocol))
	}
	params, err := json.Marshal(start)
	if err != nil {
		return fmt.Errorf("failed to encode run/start: %w", err)
	}

	a.log.Info("starting gritzrpc agent", "command", a.options.Command, "args", a.options.Args,
		"protocol", version, "resume", turn.Resume, "events", len(turn.Events))

	return gritzrpc.Run(ctx, gritzrpc.Options{
		Command: a.options.Command,
		Args:    a.options.Args,
		Dir:     a.cwd,
		Env:     a.env,
		Params:  params,
		Log:     &a.log.Logger,
		Stderr:  a.log.Stderr(),
		Notify:  notify,
	})
}

// Close releases any resources held by the agent.
func (a *GritzRPCAgent) Close() error {
	return nil
}

// notifyV1 handles a v1 agent's log notifications.
func (a *GritzRPCAgent) notifyV1(ctx context.Context, method string, params json.RawMessage) bool {
	if method != gritzrpcv1.MethodLog {
		return false
	}
	a.handleLog(ctx, params)
	return true
}

// handleLog writes a log notification to the driver log.
func (a *GritzRPCAgent) handleLog(ctx context.Context, params json.RawMessage) {
	var p gritzrpcv1.LogParams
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
