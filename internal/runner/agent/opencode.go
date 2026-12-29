package agent

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"slices"
	"syscall"
	"time"

	"github.com/gritzapp/gritz/internal/runner/agent/toollog"
	"github.com/gritzapp/gritz/internal/x/lines"
)

// OpenCodeAgent implements Agent using the OpenCode CLI.
type OpenCodeAgent struct {
	log        *DriverLog
	cwd        string
	env        []string
	verbose    bool
	mcpServers map[string]McpServer
	options    *OpenCodeOptions
}

// Prompt runs one `opencode run` turn and logs its JSON events.
func (a *OpenCodeAgent) Prompt(ctx context.Context, turn Turn) error {
	a.log.Info("sending prompt", "text", turn.Prompt)

	config, err := a.configContent()
	if err != nil {
		return fmt.Errorf("failed to encode opencode config: %w", err)
	}

	args := []string{"run", "--format", "json"}
	if a.options.Model != "" {
		args = append(args, "--model", a.options.Model)
	}
	if turn.Resume {
		args = append(args, "--continue")
	}
	args = append(args, turn.Prompt)

	cmd := exec.CommandContext(ctx, cmp.Or(a.options.Bin, "opencode"), args...)
	cmd.Dir = a.cwd
	// gritz owns OPENCODE_CONFIG_CONTENT: appended last, it wins over a
	// workspace variable of the same name.
	cmd.Env = append(slices.Clip(a.env), "OPENCODE_CONFIG_CONTENT="+string(config))
	cmd.Stderr = os.Stderr

	// Create a new process group so we can kill all child processes
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		// Send SIGTERM to the entire process group (negative PID)
		return syscall.Kill(-cmd.Process.Pid, syscall.SIGTERM)
	}
	cmd.WaitDelay = 5 * time.Second

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}

	if err := cmd.Start(); err != nil {
		return err
	}

	for line, err := range lines.Read(stdout) {
		if err != nil {
			// Drain the rest so the CLI can never block on a full pipe.
			a.log.Error("failed to read agent output", "err", err)
			_, _ = io.Copy(io.Discard, stdout)
			break
		}
		if a.verbose || !a.handleStreamEvent(line) {
			a.log.Info("output", "line", string(line))
		}
	}

	return cmd.Wait()
}

// Close releases any resources held by the agent.
func (a *OpenCodeAgent) Close() error {
	return nil
}

// configContent returns the inline OpenCode config passed in
// OPENCODE_CONFIG_CONTENT: the options' Config with the agent's MCP servers,
// permissions and autoupdate set on top. OpenCode merges it with the global
// and project opencode.json, which keep the provider config.
func (a *OpenCodeAgent) configContent() ([]byte, error) {
	type mcpEntry struct {
		Type        string            `json:"type"`
		Command     []string          `json:"command,omitempty"`
		Environment map[string]string `json:"environment,omitempty"`
		URL         string            `json:"url,omitempty"`
		Headers     map[string]string `json:"headers,omitempty"`
	}
	mcp := map[string]mcpEntry{}
	for name, srv := range a.mcpServers {
		switch srv.Type {
		case "stdio":
			mcp[name] = mcpEntry{
				Type:        "local",
				Command:     append([]string{srv.Command}, srv.Args...),
				Environment: srv.Env,
			}
		case "http", "sse":
			mcp[name] = mcpEntry{
				Type:    "remote",
				URL:     srv.URL,
				Headers: srv.Headers,
			}
		default:
			panic(fmt.Sprintf("opencode agent: McpServer.Validate guarantees a known type, got %q", srv.Type))
		}
	}
	config := maps.Clone(a.options.Config)
	if config == nil {
		config = map[string]any{}
	}
	config["mcp"] = mcp
	config["permission"] = "allow"
	config["autoupdate"] = false
	return json.Marshal(config)
}

func (a *OpenCodeAgent) handleStreamEvent(data []byte) bool {
	var event struct {
		Type string `json:"type"`
		Part struct {
			Text   string `json:"text"`
			Tool   string `json:"tool"`
			Reason string `json:"reason"`
			State  struct {
				Status string         `json:"status"`
				Input  map[string]any `json:"input"`
			} `json:"state"`
			Tokens json.RawMessage `json:"tokens"`
		} `json:"part"`
		Error struct {
			Name string `json:"name"`
			Data struct {
				Message string `json:"message"`
			} `json:"data"`
		} `json:"error"`
	}
	if err := json.Unmarshal(data, &event); err != nil {
		return false
	}
	switch event.Type {
	case "text":
		a.log.Info("text", "content", event.Part.Text)
	case "tool_use":
		// content is write's input; oldString and newString are edit's.
		input := toollog.Redact(event.Part.State.Input, "content", "oldString", "newString")
		a.log.Info("tool", "name", event.Part.Tool, "status", event.Part.State.Status, "summary", toollog.Summarize(input))
	case "error":
		a.log.Error("opencode error", "name", event.Error.Name, "message", event.Error.Data.Message)
	case "step_finish":
		a.log.Debug("step", "reason", event.Part.Reason, "tokens", event.Part.Tokens)
	}
	return true
}
