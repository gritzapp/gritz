---
title: OpenCode Agent
description: gritz can't run OpenCode, the CLI that reaches OpenAI-compatible model endpoints such as Amazon Ergo on Bedrock most directly, so those models need a Codex wrapper or a translating proxy.
---

Issue: https://github.com/gritzapp/gritz/issues/2521

## Problem

The coding agents gritz runs (`claude`, `codex`, `cursor`, `copilot`) each come
tied to one vendor's API. The models that ship as OpenAI-compatible endpoints,
such as Amazon Ergo-1.0 on Bedrock, open-weights models served by vLLM or
SGLang, and the many providers OpenCode supports, can only be reached
indirectly:

- **Codex** works, but `Codegritz.writeConfig` overwrites `~/.codex/config.toml`
  on every turn. A workspace therefore has to set its model provider through a
  `codex.bin` wrapper that passes `-c` overrides (see #2521).
- **Claude Code** needs a LiteLLM proxy to translate the Anthropic Messages API.

[OpenCode](https://opencode.ai) is an open-source coding agent CLI that talks to
any OpenAI-compatible endpoint, and to most hosted providers, through
provider entries in its config. AWS documents it as a direct way to use Ergo.
This proposal adds `opencode` as a fifth CLI agent type, built the same way as
the other four.

## Design

### The CLI contract

Everything below was checked against `opencode-ai` 1.19.6, running against a
mock OpenAI-compatible server and a stub stdio MCP server:

- `opencode run [--model provider/model] [--continue] --format json <prompt>`
  runs one turn headless. It prints one JSON event per line to stdout and exits
  0, or exits 1 after printing a `{"type":"error",...}` event.
- `--continue` resumes the most recent session in the working directory. Two
  consecutive runs share a `sessionID`, and the second run sends the first
  run's messages to the model.
- `OPENCODE_CONFIG_CONTENT` holds inline JSON config that is **merged** with
  the global config (`~/.config/opencode/opencode.json`) and the project's
  `opencode.json`. Its keys take precedence. A provider set in the global file
  and MCP servers set inline were both in effect on the same run.
- `"permission": "allow"` lets every tool run without a prompt in headless
  mode.
- MCP tools are exposed to the model as `<server>_<tool>`, so the injected
  server's `report` tool becomes `gritz_report`.
- When stdin is not a TTY, `opencode run` reads it as extra input. It hung when
  stdin was an open pipe. `exec.Cmd` with a nil `Stdin` connects `/dev/null`,
  which is what the other agents already get.

Event lines, abridged:

```json
{"type":"step_start","sessionID":"ses_…","part":{"type":"step-start",…}}
{"type":"tool_use","sessionID":"ses_…","part":{"type":"tool","tool":"bash","callID":"call_1","state":{"status":"completed","input":{"command":"echo hi","description":"say hi"},"output":"hi\n",…}}}
{"type":"text","sessionID":"ses_…","part":{"type":"text","text":"done",…}}
{"type":"step_finish","sessionID":"ses_…","part":{"reason":"stop","tokens":{…},"cost":0,…}}
{"type":"error","sessionID":"ses_…","error":{"name":"UnknownError","data":{"message":"…"}}}
```

### Configuration through the environment, not a file

The Codex and Cursor agents write their MCP servers to a config file in `$HOME`,
which overwrites whatever the image or a setup command put there. The OpenCode
agent writes no file. On every turn it sets `OPENCODE_CONFIG_CONTENT` on the
CLI's environment to:

```json
{
  "mcp": {
    "gritz": {"type": "local", "command": ["gritz", "tool", "agent-mcp", "…"], "environment": {"…": "…"}},
    "linear": {"type": "remote", "url": "https://…", "headers": {"Authorization": "…"}}
  },
  "permission": "allow",
  "autoupdate": false
}
```

`McpServer` maps onto OpenCode's MCP schema as follows:

| gritz `type` | OpenCode entry |
| --- | --- |
| `stdio` | `type: local`, `command: [Command, Args...]`, `environment: Env` |
| `http`, `sse` | `type: remote`, `url: URL`, `headers: Headers` |

The workspace's provider config, such as an Ergo provider pointing at Bedrock,
lives in `opencode.json` and is left alone. The config can sit in the image, in
a file a setup command writes, in the repository, or in the workspace's
`opencode.config` (below). gritz owns `OPENCODE_CONFIG_CONTENT`: the agent's
value is appended after the workspace environment, so it wins over a variable
of the same name.

### Workspace config

```yaml
agent:
  type: opencode
  opencode:
    model: bedrock/global.amazon.ergo-1.0   # optional; passed as --model
    bin: opencode                           # optional; default "opencode"
    config:                                 # optional; merged into OPENCODE_CONFIG_CONTENT
      provider:
        bedrock:
          npm: "@ai-sdk/openai-compatible"
          name: Amazon Bedrock
          options:
            baseURL: https://bedrock-runtime.us-west-2.amazonaws.com/openai/v1
            apiKey: "{env:AWS_BEARER_TOKEN_BEDROCK}"
          models:
            global.amazon.ergo-1.0:
              limit: { context: 1048568, output: 32768 }
              options: { reasoningEffort: medium }
```

with `AWS_BEARER_TOKEN_BEDROCK` under the workspace's `secrets:`.

`config` is an arbitrary map that gritz passes through to OpenCode as the
`OPENCODE_CONFIG_CONTENT` object, after setting `mcp.<name>` for each of the
agent's MCP servers and setting `permission` and `autoupdate`. That lets a
workspace configure a model provider without touching the image.
`{env:VAR}` is OpenCode's own substitution, done in the sandbox. gritz's
`${env:}` and `${sh:}` expansion only matches the `$`-prefixed form, so it
leaves `{env:VAR}` alone. Credentials are therefore referenced by name and
never appear in the config value that the shipped log could carry.

Validation in `workspace.Agent.Validate`:

- `opencode.model`, when set, must contain a `/`. OpenCode requires
  `provider/model`.
- `opencode.config` must not set `mcp` or `permission`, because gritz owns
  them. Use `agent.mcp_servers` for MCP servers.
- `opencode` options are only allowed with `type: opencode`. This follows the
  existing rule for `gritzrpc`; the other agents' option blocks aren't checked
  today, so this check is scoped to the new block only.

`verbose` is supported, like `claude`, `codex` and `cursor`.

### Log rendering

`handleStreamEvent` parses each line and logs:

| Event | Log |
| --- | --- |
| `text` | `Info("text", "content", part.text)` |
| `tool_use` | `Info("tool", "name", part.tool, "status", part.state.status, "summary", toollog.Summarize(toollog.Redact(input, "content", "oldString", "newString")))` |
| `error` | `Error("opencode error", "name", error.name, "message", error.data.message)` |
| `step_finish` | `Debug("step", "reason", part.reason, "tokens", part.tokens)` |
| others | nothing, but the line counts as handled |

Unparseable lines fall back to `Info("output", "line", …)`, as in the other
agents. The redacted keys are the bulky inputs of OpenCode's `write` and `edit`
tools. Slice 1 confirms them against a captured real session.

### API

```go
package agent // github.com/gritzapp/gritz/internal/runner/agent

// TypeOpenCode runs the OpenCode CLI. // new
const TypeOpenCode = "opencode"

// OpenCodeOptions contains OpenCode-specific agent options. // new
type OpenCodeOptions struct {
	// Model is the provider/model passed as --model; empty uses OpenCode's configured model.
	Model string `json:"model,omitempty"`
	// Bin is the CLI to run; empty means "opencode".
	Bin string `json:"bin,omitempty"`
	// Config is merged into the inline OpenCode config the agent passes in OPENCODE_CONFIG_CONTENT.
	Config map[string]any `json:"config,omitempty"`
}

// OpenCodeAgent implements Agent using the OpenCode CLI. // new
type OpenCodeAgent struct{ ... }

// Prompt runs one `opencode run` turn and logs its JSON events.
func (a *OpenCodeAgent) Prompt(ctx context.Context, turn Turn) error

// Close releases any resources held by the agent.
func (a *OpenCodeAgent) Close() error

type Options struct {
	// ...
	OpenCode *OpenCodeOptions // new
}

type Config struct {
	// ...
	OpenCode *OpenCodeOptions `json:"opencode,omitempty"` // new
}
```

```go
package workspace // github.com/gritzapp/gritz/internal/runner/workspace

type Agent struct {
	// ...
	OpenCode *OpenCodeConfig `yaml:"opencode,omitempty"` // new
}

// OpenCodeConfig contains OpenCode-specific agent configuration. // new
type OpenCodeConfig struct {
	Model  string         `yaml:"model"`
	Bin    string         `yaml:"bin"`
	Config map[string]any `yaml:"config"`
}
```

**How it fits:** `Workspace.AgentConfig` copies `OpenCodeConfig` into
`agent.Config.OpenCode`. The runner ships that config into the sandbox, and
the driver passes it to `NewAgent` through `Options.OpenCode`, as it already
does for `Codex` and `Cursor`. `NewAgent` builds an `OpenCodeAgent` with the
driver's environment and MCP servers. Each run calls `Prompt` once, with
`turn.Resume` mapped to `--continue`. Cancellation is the same as for the other
CLI agents: the agent starts in its own process group, `cmd.Cancel` sends
SIGTERM to the group, and `WaitDelay` is 5s.

Features need no changes. A feature's `agent:` block is a `workspace.Agent`,
so `type: opencode` with an `opencode:` block works there too.

No proto, schema, server, or web UI changes.

## Implementation Plan

1. **OpenCode agent** — Delivers: `opencode.go` with `OpenCodeAgent`,
   `TypeOpenCode`, `OpenCodeOptions`, the `NewAgent` case, and the
   `Options`/`Config` fields with driver pass-through. Also a golden test
   (`testdata/opencode-session.jsonl` captured from a real `opencode run
   --format json` session with a tool call, an MCP call, an edit and an error)
   like `TestClaudeGolden`, and a table test for the `McpServer` → OpenCode
   `mcp` mapping and the `OPENCODE_CONFIG_CONTENT` value. Depends on: nothing.
   Verifiable by: `go test ./internal/runner/agent/`; a task config JSON with
   `"type": "opencode"` runs under the driver.
2. **Workspace wiring and docs** — Delivers: `workspace.OpenCodeConfig`,
   `AgentConfig` mapping, validation, and docs updates for
   `operators/workspaces-yaml` (agent table, a Bedrock/Ergo example with the key
   under `secrets:`), `concepts/workspaces`, `operators/overview` and `index`,
   which list the supported agents. Depends on: (1). Verifiable by: workspace
   tests; a task on the dev stack (`mise run dev`) with an image that has
   `opencode-ai` installed and a provider config, which creates a link through
   `gritz_create_link` and resumes on a second event.

`opencode.config` lands in (2) rather than as its own slice, because it is one
map field and makes the documented example config-only.

## Trade-offs

- **`opencode run` per turn vs. a long-lived `opencode serve` (HTTP API) or
  `opencode acp`.** A server would avoid a cold start per turn and expose a
  structured session API. But every other CLI agent is one process per turn,
  and the driver already owns restarts and cancellation per run. A persistent
  server means another process the driver has to supervise. `gritzrpc` exists
  for agents that want a protocol; this proposal keeps OpenCode a CLI agent.
- **`OPENCODE_CONFIG_CONTENT` vs. writing `~/.config/opencode/opencode.json`.**
  Writing the file, as Codex does, would clobber the provider config the
  workspace depends on, the same problem #2521 had to work around for Codex.
  Inline config merges with it, and leaves nothing on disk between runs.
- **`--continue` vs. `--session <id>`.** Storing the `sessionID` from the first
  run's events in the agent config would pin the exact session. Nothing else
  starts OpenCode sessions in the task's working directory, so `--continue`
  matches what Claude, Codex, Cursor and Copilot do and needs no new agent
  state.
- **`"permission": "allow"` vs. `--auto`.** Both are documented ways to skip
  prompts. Only the config form was exercised in testing, and it sits in the
  same JSON as the MCP servers.
- **`opencode.config` vs. image-only provider config.** Without it, every
  workspace needs a custom image or a setup command that writes
  `opencode.json`. The field is a pass-through map, so gritz takes on no
  knowledge of OpenCode's provider schema.
- **Doing nothing (Codex wrapper from #2521).** That needs no code, but the
  provider config lives in a shell script, and the Codex workaround depends on
  `writeConfig`'s current behaviour. OpenCode also unlocks providers that have
  no Responses API.

## Open Questions

- Should gritz pin or check a minimum OpenCode version? The JSON event format
  is not documented as stable. Slice 1's golden test records what we parse
  against, but a format change would only show up as `output` lines.
- Should `opencode` options expose `--variant` (reasoning effort) and `--agent`
  directly, or should these stay in `opencode.config`?
- Should gritz reject `OPENCODE_CONFIG_CONTENT` in a workspace's `environment`
  or `secrets` at validation, instead of silently overriding it?
- OpenCode's `remote` MCP type was only exercised with `stdio` servers in
  testing. Does it handle both of gritz's `http` and `sse` types with one
  mapping?
