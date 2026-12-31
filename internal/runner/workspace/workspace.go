package workspace

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/docker/docker/api/types/network"
	"github.com/gritzapp/gritz/internal/auth/agentauth"
	"github.com/gritzapp/gritz/internal/configfile"
	"github.com/gritzapp/gritz/internal/model"
	"github.com/gritzapp/gritz/internal/runner/agent"
	"github.com/gritzapp/gritz/internal/runner/agent/puppet"
	"github.com/gritzapp/gritz/internal/taskvar"
	"github.com/gritzapp/gritz/internal/x/expandvar"
	"gopkg.in/yaml.v3"
)

var defaultYAML = `workspaces:
  pets-workshop:
    description: Example Node.js pets workshop
    secrets:
      CLAUDE_CODE_OAUTH_TOKEN: ${env:CLAUDE_CODE_OAUTH_TOKEN}
    container:
      image: ghcr.io/gritzapp/workspace-debian:latest
      working_dir: /root
    commands:
      - git clone https://github.com/github-samples/pets-workshop
    agent:
      type: claude
      cwd: /root/pets-workshop
      mcp_servers: {}
      prompt: |
        This is an example github repository.
        Don't try opening PRs or issues.
`

// DefaultPath returns the default workspaces.yaml path inside the config directory.
func DefaultPath() (string, error) {
	dir, err := configfile.Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "workspaces.yaml"), nil
}

// CreateDefault creates a workspaces.yaml with example config if one doesn't exist.
// Returns the path to the file and whether it was created.
func CreateDefault() (string, bool, error) {
	path, err := DefaultPath()
	if err != nil {
		return "", false, err
	}
	if _, err := os.Stat(path); err == nil {
		return path, false, nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return "", false, err
	}
	if err := os.WriteFile(path, []byte(defaultYAML), 0644); err != nil {
		return "", false, err
	}
	return path, true, nil
}

type Config struct {
	Workspaces map[string]Workspace `yaml:"workspaces"`
}

func (c *Config) Validate() error {
	if len(c.Workspaces) == 0 {
		return fmt.Errorf("no workspaces defined")
	}
	for name, ws := range c.Workspaces {
		if err := ws.Validate(); err != nil {
			return fmt.Errorf("workspace %q: %w", name, err)
		}
	}
	return nil
}

type Workspace struct {
	Description string `yaml:"description"`
	// Container holds the Docker backend's runtime config. LambdaMicroVM holds
	// the Lambda MicroVMs backend's. A workspace may set both so one
	// workspaces.yaml serves runners with different backends; each backend
	// validates and consumes only its own section (see Backend.ValidateWorkspace).
	Container     Container      `yaml:"container"`
	LambdaMicroVM *LambdaMicroVM `yaml:"lambda_microvm,omitempty"`
	Agent         Agent          `yaml:"agent"`
	Commands      []Command      `yaml:"commands"`
	// Capabilities grant agents in this workspace additional capabilities, such
	// as "github_token" to issue GitHub App installation tokens. None are
	// granted unless explicitly listed.
	Capabilities []string `yaml:"capabilities"`
	// Secrets declares credentials for the sandbox, backend-agnostic. Each entry
	// becomes an environment variable exactly like an environment: entry — values
	// go through the same ${env:}/${sh:} expansion — but declaring one here is
	// also what makes it a secret: the runner passes them to the driver as the
	// run's secrets, whose values it masks in the log it ships to the server.
	// Reference them from commands: by variable (${GH_TOKEN}) so the command
	// string itself carries the name, not the value.
	Secrets map[string]string `yaml:"secrets,omitempty"`
	// Variables declares the per-task values a task may set, injected as
	// GRITZ_VAR_<NAME>.
	Variables map[string]VariableConfig `yaml:"variables,omitempty"`
	// AutoReset makes a run whose sandbox is gone at boot start in a fresh
	// sandbox instead of failing; without it, the run fails and the next start
	// creates a fresh sandbox.
	AutoReset bool `yaml:"auto_reset"`
	// Features are what an agent's tasks can get on top of the workspace, by
	// name.
	Features Features `yaml:"features,omitempty"`
}

// Feature is a features: entry; the map key is the feature's name. It is
// what a task that selects it gets on top of the workspace.
type Feature struct {
	Description string                     `yaml:"description"`
	Environment map[string]string          `yaml:"environment"`
	Secrets     map[string]string          `yaml:"secrets"`
	McpServers  map[string]agent.McpServer `yaml:"mcp_servers"`
	Commands    []Command                  `yaml:"commands"`
	// Agent, when set, replaces the workspace's agent config as a whole.
	Agent *Agent `yaml:"agent,omitempty"`
}

// Features are a workspace's features by name.
type Features map[string]Feature

// Decls returns the features' declarations, sorted by name.
func (f Features) Decls() []model.FeatureDecl {
	var decls []model.FeatureDecl
	for _, name := range slices.Sorted(maps.Keys(f)) {
		decls = append(decls, model.FeatureDecl{Name: name, Description: f[name].Description})
	}
	return decls
}

// WithFeatures returns a copy of w with the named features applied in the
// order of names, later wins. The result is an ordinary workspace whose own
// fields hold the merged config:
//
//   - A feature's environment is set in the container's and the Lambda
//     MicroVM's environment, and its secrets in Secrets. A name set in one is
//     removed from the other, so the later feature decides both the value and
//     whether it is a secret.
//   - The agent: of the last feature that has one replaces Agent as a whole.
//     Each feature's mcp_servers are then merged into Agent.McpServers.
//   - Each feature's commands are appended to Commands.
//
// The copy is shallow: only the maps and slices it writes to are copied, and
// it shares the rest with w. It fails on a name w doesn't declare.
func (w *Workspace) WithFeatures(names []string) (*Workspace, error) {
	var features []Feature
	for _, name := range names {
		f, ok := w.Features[name]
		if !ok {
			return nil, fmt.Errorf("unknown feature %q", name)
		}
		features = append(features, f)
	}
	ws := *w
	for _, f := range features {
		if f.Agent != nil {
			ws.Agent = *f.Agent
		}
	}
	servers := ws.Agent.McpServers
	ws.Agent.McpServers = make(map[string]agent.McpServer, len(servers))
	maps.Copy(ws.Agent.McpServers, servers)
	ws.Secrets = make(map[string]string, len(w.Secrets))
	maps.Copy(ws.Secrets, w.Secrets)
	ws.Container.Environment = make(map[string]string, len(w.Container.Environment))
	maps.Copy(ws.Container.Environment, w.Container.Environment)
	if w.LambdaMicroVM != nil {
		l := *w.LambdaMicroVM
		l.Environment = make(map[string]string, len(w.LambdaMicroVM.Environment))
		maps.Copy(l.Environment, w.LambdaMicroVM.Environment)
		ws.LambdaMicroVM = &l
	}
	ws.Commands = slices.Clone(w.Commands)
	for _, f := range features {
		for name, value := range f.Environment {
			ws.Container.Environment[name] = value
			if ws.LambdaMicroVM != nil {
				ws.LambdaMicroVM.Environment[name] = value
			}
			delete(ws.Secrets, name)
		}
		for name, value := range f.Secrets {
			ws.Secrets[name] = value
			delete(ws.Container.Environment, name)
			if ws.LambdaMicroVM != nil {
				delete(ws.LambdaMicroVM.Environment, name)
			}
		}
		maps.Copy(ws.Agent.McpServers, f.McpServers)
		ws.Commands = append(ws.Commands, f.Commands...)
	}
	return &ws, nil
}

// Command limits and defaults; see Command.
const (
	defaultCommandAttempts = 1
	maxCommandAttempts     = 10
	defaultCommandDelay    = 5 * time.Second
	maxCommandDelay        = 5 * time.Minute
)

// Command is a commands: entry: a string, or a mapping with retries.
type Command struct {
	// Run is the command, run with sh -c.
	Run string `yaml:"run"`
	// Attempts is how many times to try Run; 0 means 1.
	Attempts int `yaml:"attempts"`
	// Delay is the wait between attempts; 0 means 5s.
	Delay time.Duration `yaml:"delay"`
}

// UnmarshalYAML decodes a Command from a string or a mapping.
func (c *Command) UnmarshalYAML(node *yaml.Node) error {
	switch node.Kind {
	case yaml.ScalarNode:
		*c = Command{}
		return node.Decode(&c.Run)
	case yaml.MappingNode:
		// The alias has no UnmarshalYAML, so this doesn't recurse.
		type command Command
		var v command
		if err := node.Decode(&v); err != nil {
			return err
		}
		*c = Command(v)
		return nil
	default:
		return fmt.Errorf("line %d: a command must be a string or a mapping", node.Line)
	}
}

// Validate checks Run, Attempts and Delay.
func (c *Command) Validate() error {
	if strings.TrimSpace(c.Run) == "" {
		return errors.New("run is required")
	}
	if c.Attempts < 0 || c.Attempts > maxCommandAttempts {
		return fmt.Errorf("attempts must be between 1 and %d, got %d", maxCommandAttempts, c.Attempts)
	}
	if c.Delay < 0 || c.Delay > maxCommandDelay {
		return fmt.Errorf("delay must be between 0s and %s, got %s", maxCommandDelay, c.Delay)
	}
	if c.Delay != 0 && c.Attempts <= 1 {
		return errors.New("delay requires attempts above 1")
	}
	return nil
}

// agentCommand returns c as the driver runs it, with the defaults filled in.
func (c *Command) agentCommand() agent.Command {
	return agent.Command{
		Run:      c.Run,
		Attempts: cmp.Or(c.Attempts, defaultCommandAttempts),
		Delay:    cmp.Or(c.Delay, defaultCommandDelay),
	}
}

func validateCommands(commands []Command) error {
	for i, c := range commands {
		if err := c.Validate(); err != nil {
			return fmt.Errorf("commands[%d]: %w", i, err)
		}
	}
	return nil
}

// VariableConfig is a variables: entry; the map key is the variable's name.
type VariableConfig struct {
	Description string `yaml:"description"`
	Required    bool   `yaml:"required"`
	Default     string `yaml:"default"`
}

// VariableDecls returns the workspace's declarations, sorted by name.
func (w *Workspace) VariableDecls() []taskvar.Decl {
	var decls []taskvar.Decl
	for _, name := range slices.Sorted(maps.Keys(w.Variables)) {
		v := w.Variables[name]
		decls = append(decls, taskvar.Decl{
			Name:        name,
			Description: v.Description,
			Required:    v.Required,
			Default:     v.Default,
		})
	}
	return decls
}

type Agent struct {
	Type       string                     `yaml:"type"`
	Cwd        string                     `yaml:"cwd"`
	Prompt     string                     `yaml:"prompt"`
	Verbose    bool                       `yaml:"verbose"`
	McpServers map[string]agent.McpServer `yaml:"mcp_servers"`
	Claude     *ClaudeConfig              `yaml:"claude,omitempty"`
	Codex      *CodexConfig               `yaml:"codex,omitempty"`
	Copilot    *CopilotConfig             `yaml:"copilot,omitempty"`
	Cursor     *CursorConfig              `yaml:"cursor,omitempty"`
	OpenCode   *OpenCodeConfig            `yaml:"opencode,omitempty"`
	Sloppy     *SloppyConfig              `yaml:"sloppy,omitempty"`
	Process    *ProcessConfig             `yaml:"process,omitempty"`
	GritzRPC   *GritzRPCConfig            `yaml:"gritzrpc,omitempty"`
	Dummy      *DummyConfig               `yaml:"dummy,omitempty"`
	Puppet     *PuppetConfig              `yaml:"puppet,omitempty"`
}

// ClaudeConfig contains Claude-specific agent configuration.
type ClaudeConfig struct {
	Model string `yaml:"model"`
	Bin   string `yaml:"bin"`
}

// CodexConfig contains Codex-specific agent configuration.
type CodexConfig struct {
	Model string `yaml:"model"`
	Bin   string `yaml:"bin"`
}

// CopilotConfig contains Copilot-specific agent configuration.
type CopilotConfig struct {
	Model string `yaml:"model"`
	Bin   string `yaml:"bin"`
}

// CursorConfig contains Cursor-specific agent configuration.
type CursorConfig struct {
	Model string `yaml:"model"`
	Bin   string `yaml:"bin"`
}

// OpenCodeConfig contains OpenCode-specific agent configuration.
type OpenCodeConfig struct {
	// Model is the provider/model passed as --model.
	Model string `yaml:"model"`
	Bin   string `yaml:"bin"`
	// Config is passed through to OpenCode as inline config, merged with its
	// opencode.json files. gritz sets mcp, permission and autoupdate in it.
	Config map[string]any `yaml:"config"`
}

// SloppyConfig contains Sloppy-specific agent configuration.
type SloppyConfig struct {
	Bin string `yaml:"bin"`
}

// ProcessConfig contains Process-specific agent configuration.
type ProcessConfig struct {
	// Command is the argv to run: the executable followed by its arguments.
	Command []string `yaml:"command"`
}

// GritzRPCConfig contains gritzrpc-specific agent configuration.
type GritzRPCConfig struct {
	// Command is the executable to run.
	Command string `yaml:"command"`
	// Args are the arguments passed to Command.
	Args []string `yaml:"args"`
	// Protocol is the gritzrpc version the agent speaks, 1 or 2. Unset means 2.
	Protocol int `yaml:"protocol"`
}

// DummyConfig contains Dummy-specific agent configuration.
type DummyConfig struct {
	// Sleep duration in seconds. If -1, sleeps forever.
	Sleep int `yaml:"sleep"`
	// ToolCalls specifies MCP tool calls to make.
	ToolCalls []agent.DummyToolCall `yaml:"tool_calls"`
	// Commands to run
	Commands []string
	// Error, when set, is returned as an error from the agent.
	Error string `yaml:"error"`
}

// PuppetConfig contains Puppet-specific agent configuration.
type PuppetConfig struct {
	// URL is the endpoint each Prompt call is forwarded to.
	URL string `yaml:"url"`
}

func (w *Workspace) Validate() error {
	// The runtime-specific section (container: / lambda_microvm:) is validated
	// by the selected backend's ValidateWorkspace, not here, so a single
	// workspaces.yaml can describe workspaces for backends this runner doesn't
	// use. Only backend-agnostic config is checked at load time.
	if err := w.Agent.Validate(); err != nil {
		return fmt.Errorf("agent: %w", err)
	}
	if err := validateCommands(w.Commands); err != nil {
		return err
	}
	for _, capability := range w.Capabilities {
		if !agentauth.ValidCapability(capability) {
			return fmt.Errorf("unknown capability %q", capability)
		}
	}
	for _, d := range w.VariableDecls() {
		if err := d.Validate(); err != nil {
			return fmt.Errorf("variables: %w", err)
		}
	}
	for _, name := range slices.Sorted(maps.Keys(w.Features)) {
		f := w.Features[name]
		if err := f.validate(); err != nil {
			return fmt.Errorf("features.%s: %w", name, err)
		}
	}
	return nil
}

func (f *Feature) validate() error {
	if err := validateCommands(f.Commands); err != nil {
		return err
	}
	for name, srv := range f.McpServers {
		if err := srv.Validate(); err != nil {
			return fmt.Errorf("mcp_servers.%s: %w", name, err)
		}
	}
	if f.Agent != nil {
		if err := f.Agent.Validate(); err != nil {
			return fmt.Errorf("agent: %w", err)
		}
	}
	return nil
}

func (a *Agent) Validate() error {
	if a.Type == agent.TypeGritzRPC {
		if a.GritzRPC == nil || a.GritzRPC.Command == "" {
			return errors.New("gritzrpc.command is required")
		}
		if p := a.GritzRPC.Protocol; p != 0 && p != 1 && p != 2 {
			return fmt.Errorf("gritzrpc.protocol must be 1 or 2, got %d", p)
		}
		if a.Prompt != "" {
			return errors.New("prompt is not supported by the gritzrpc agent")
		}
		if a.Verbose {
			return errors.New("verbose is not supported by the gritzrpc agent")
		}
	}
	if a.OpenCode != nil {
		if a.Type != agent.TypeOpenCode {
			return fmt.Errorf("opencode options are not supported by the %q agent", a.Type)
		}
		if a.OpenCode.Model != "" && !strings.Contains(a.OpenCode.Model, "/") {
			return fmt.Errorf("opencode.model must be provider/model, got %q", a.OpenCode.Model)
		}
		for _, key := range []string{"mcp", "permission"} {
			if _, ok := a.OpenCode.Config[key]; ok {
				return fmt.Errorf("opencode.config.%s is set by gritz; use mcp_servers for MCP servers", key)
			}
		}
		if _, err := json.Marshal(a.OpenCode.Config); err != nil {
			return fmt.Errorf("opencode.config: %w", err)
		}
	}
	for name, srv := range a.McpServers {
		if err := srv.Validate(); err != nil {
			return fmt.Errorf("mcp_servers.%s: %w", name, err)
		}
	}
	return nil
}

type Container struct {
	Image      string   `yaml:"image"`
	Runtime    string   `yaml:"runtime"`
	Privileged bool     `yaml:"privileged"`
	WorkingDir string   `yaml:"working_dir"`
	User       string   `yaml:"user"`
	Volumes    []string `yaml:"volumes"`
	Networks   []string `yaml:"networks"`
	// NetworkMode sets the container's Docker network mode (e.g. "host"). Empty
	// uses the default bridge. Now that agents connect to the server directly over
	// the network instead of a bind-mounted socket, a workspace can use this to
	// control how the container reaches the server.
	NetworkMode string            `yaml:"network_mode"`
	GroupAdd    []string          `yaml:"group_add"`
	Environment map[string]string `yaml:"environment"`
}

// Environ returns the environment variables as a slice of "key=value" strings.
func (c *Container) Environ() []string {
	var env []string
	for k, v := range c.Environment {
		env = append(env, k+"="+v)
	}
	return env
}

func (c *Container) Validate() error {
	if c.Image == "" {
		return fmt.Errorf("image is required")
	}
	return nil
}

// LambdaMicroVM holds the Lambda MicroVMs backend's runtime config for a
// workspace. AWS credentials are not configured here; they resolve through the
// standard AWS credential chain on the runner.
type LambdaMicroVM struct {
	// ImageIdentifier is the pre-built MicroVM image ARN to launch from.
	ImageIdentifier string `yaml:"image_identifier"`
	// Region is the AWS region. Empty defers to the runner's region.
	Region string `yaml:"region"`
	// ExecutionRole is the IAM role ARN the MicroVM assumes at runtime. It needs
	// whatever the workload requires, but no MicroVM control-plane permissions:
	// suspend/resume/terminate are the runner's, never the guest's.
	ExecutionRole string `yaml:"execution_role"`
	// EgressConnector is the network connector ARN granting outbound access so
	// the driver can reach the server (INTERNET_EGRESS or a VPC connector).
	EgressConnector string `yaml:"egress_connector"`
	// IngressConnector is the network connector ARN granting inbound access so
	// the runner can reach the in-VM driver server over AWS's managed proxy.
	// Empty defaults to the managed ALL_INGRESS connector. An operator may
	// instead supply a connector scoped to the driver port for tighter,
	// defense-in-depth security (the proxy auth token is already port-scoped).
	IngressConnector string `yaml:"ingress_connector"`
	// MaxDurationSeconds caps the MicroVM's lifetime (run-microvm
	// --maximum-duration-in-seconds). 0 uses the backend default.
	MaxDurationSeconds int64             `yaml:"max_duration_seconds"`
	Environment        map[string]string `yaml:"environment"`
}

// NetworkingConfig returns the Docker networking configuration for this container.
func (c *Container) NetworkingConfig() *network.NetworkingConfig {
	if len(c.Networks) == 0 {
		return nil
	}
	endpoints := make(map[string]*network.EndpointSettings, len(c.Networks))
	for _, net := range c.Networks {
		endpoints[net] = &network.EndpointSettings{}
	}
	return &network.NetworkingConfig{
		EndpointsConfig: endpoints,
	}
}

// ExpandFunc is called for each ${namespace:value} found in the config.
type ExpandFunc func(namespace, value string) (string, error)

// ExpandVar is the default ExpandFunc that supports:
//   - ${env:VAR} - environment variables
//   - ${sh:command} - shell command output
func ExpandVar(namespace, value string) (string, error) {
	switch namespace {
	case "env":
		return os.Getenv(value), nil
	case "sh":
		out, err := exec.Command("sh", "-c", value).Output()
		if err != nil {
			return "", err
		}
		return strings.TrimSpace(string(out)), nil
	default:
		return "", fmt.Errorf("unknown namespace: %s", namespace)
	}
}

// LoadConfig loads the workspace config from a file.
// Variables in the format ${namespace:value} are expanded using the provided function.
// If expand is nil, ExpandVar is used.
func LoadConfig(path string, expand ExpandFunc) (*Config, error) {
	if expand == nil {
		expand = ExpandVar
	}

	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("failed to read config file: %w", err)
	}

	var node yaml.Node
	if err := yaml.Unmarshal(data, &node); err != nil {
		return nil, fmt.Errorf("failed to parse config file: %w", err)
	}

	if err := expandNode(&node, expand); err != nil {
		return nil, fmt.Errorf("failed to expand variables: %w", err)
	}

	var cfg Config
	if err := node.Decode(&cfg); err != nil {
		return nil, fmt.Errorf("failed to decode config: %w", err)
	}

	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("invalid config: %w", err)
	}

	return &cfg, nil
}

func expandNode(node *yaml.Node, expand ExpandFunc) error {
	switch node.Kind {
	case yaml.ScalarNode:
		if node.Tag == "!!str" || node.Tag == "" {
			expanded, err := expandvar.Expand(node.Value, expand)
			if err != nil {
				return err
			}
			node.Value = expanded
		}
	case yaml.SequenceNode, yaml.MappingNode:
		for _, child := range node.Content {
			if err := expandNode(child, expand); err != nil {
				return err
			}
		}
	case yaml.DocumentNode:
		for _, child := range node.Content {
			if err := expandNode(child, expand); err != nil {
				return err
			}
		}
	}
	return nil
}

func (c *Config) Get(name string) (*Workspace, error) {
	ws, ok := c.Workspaces[name]
	if !ok {
		return nil, fmt.Errorf("workspace %q not found", name)
	}
	return &ws, nil
}

// AgentConfig converts the workspace agent configuration into an agent.Config.
func (w *Workspace) AgentConfig() agent.Config {
	cfg := agent.Config{
		Type:         w.Agent.Type,
		Cwd:          w.Agent.Cwd,
		Prompt:       w.Agent.Prompt,
		Verbose:      w.Agent.Verbose,
		McpServers:   make(map[string]agent.McpServer),
		Capabilities: w.Capabilities,
	}
	if w.Agent.Claude != nil {
		cfg.Claude = &agent.ClaudeOptions{
			Model: w.Agent.Claude.Model,
			Bin:   w.Agent.Claude.Bin,
		}
	}
	if w.Agent.Codex != nil {
		cfg.Codex = &agent.CodexOptions{
			Model: w.Agent.Codex.Model,
			Bin:   w.Agent.Codex.Bin,
		}
	}
	if w.Agent.Copilot != nil {
		cfg.Copilot = &agent.CopilotOptions{
			Model: w.Agent.Copilot.Model,
			Bin:   w.Agent.Copilot.Bin,
		}
	}
	if w.Agent.Cursor != nil {
		cfg.Cursor = &agent.CursorOptions{
			Model: w.Agent.Cursor.Model,
			Bin:   w.Agent.Cursor.Bin,
		}
	}
	if w.Agent.OpenCode != nil {
		cfg.OpenCode = &agent.OpenCodeOptions{
			Model:  w.Agent.OpenCode.Model,
			Bin:    w.Agent.OpenCode.Bin,
			Config: w.Agent.OpenCode.Config,
		}
	}
	if w.Agent.Sloppy != nil {
		cfg.Sloppy = &agent.SloppyOptions{
			Bin: w.Agent.Sloppy.Bin,
		}
	}
	if w.Agent.Process != nil {
		cfg.Process = &agent.ProcessOptions{
			Command: w.Agent.Process.Command,
		}
	}
	if w.Agent.GritzRPC != nil {
		cfg.GritzRPC = &agent.GritzRPCOptions{
			Command:  w.Agent.GritzRPC.Command,
			Args:     w.Agent.GritzRPC.Args,
			Protocol: w.Agent.GritzRPC.Protocol,
		}
	}
	if w.Agent.Dummy != nil {
		cfg.Dummy = &agent.DummyOptions{
			Sleep:     w.Agent.Dummy.Sleep,
			ToolCalls: w.Agent.Dummy.ToolCalls,
			Commands:  w.Agent.Dummy.Commands,
			Error:     w.Agent.Dummy.Error,
		}
	}
	if w.Agent.Puppet != nil {
		cfg.Puppet = &puppet.Options{
			URL: w.Agent.Puppet.URL,
		}
	}
	for _, c := range w.Commands {
		cfg.Commands = append(cfg.Commands, c.agentCommand())
	}
	maps.Copy(cfg.McpServers, w.Agent.McpServers)
	return cfg
}
