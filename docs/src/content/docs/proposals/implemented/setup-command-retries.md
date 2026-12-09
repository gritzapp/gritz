---
title: Retry setup commands
description: A workspace setup command that fails on a transient error, such as a corrupted download, fails the whole task, with no way to retry it short of hand-written shell.
---

Issue: https://github.com/gritzapp/gritz/issues/2501

## Problem

A workspace's setup commands often reach the network: tool installs, package
installs, bundle fetches. They can fail on a transient error that a second
attempt would get past, and today a failed setup command fails the run right
away.

One workspace runs `mise use -g ripgrep@14.1.1`. The GitHub release download
sometimes arrives corrupted, mise fails the checksum, and the task fails with
`setup command 8 failed: exit status 1` before the agent starts. On one day this
happened to 7 of 10 tasks on that workspace. The only workaround is retry logic
written by hand in each command (`cmd || cmd`, or a `for` loop with `sleep`),
which hides the failure in the log and gets copied into every workspace that
needs it.

### Today's code

- [`workspace.Workspace.Commands`](https://github.com/gritzapp/gritz/blob/master/internal/runner/workspace/workspace.go)
  and `Feature.Commands` are `[]string`. `WithFeatures` appends each feature's
  commands to the workspace's, and `AgentConfig` copies the result into
  `agent.Config.Commands` (`[]string`), which the driver reads from the agent
  config.
- [`Driver.setup`](https://github.com/gritzapp/gritz/blob/master/internal/runner/agent/driver.go)
  runs each command with `sh -c` in its own process group, tees its output into
  `/gritz/log`, and returns `setup command %d failed: %w` on the first error.
  After each success it saves `SetupCommandsCompleted`, so the task's next run
  starts at the command that failed.

## Design

A setup command can be written as a mapping that says how many times to try it.
The plain string form stays and still means one attempt.

```yaml
workspaces:
  gritz:
    commands:
      - git clone https://github.com/gritzapp/gritz /root/gritz
      - run: mise use -g ripgrep@14.1.1
        attempts: 3
        delay: 10s
      - run: cd /root/gritz && pnpm install --frozen-lockfile
        attempts: 2
```

| Field | |
| --- | --- |
| `run` | The command, run with `sh -c`. Required. |
| `attempts` | How many times to try the command before the run fails. Defaults to 1, at least 1, at most 10. |
| `delay` | How long to wait after a failed attempt before the next one, as a Go duration. Defaults to `5s`; at most `5m`. Only allowed with `attempts` above 1. |

Features' `commands:` take the same two forms.

Retrying is opt-in for each command because only the workspace author knows
whether a command is safe to run twice. A `git clone` into a fixed path fails on
its second attempt because the directory exists; a `mise use` or a
`pnpm install` doesn't. The author picks the commands to retry, and makes them
idempotent if they need to be.

### Driver behaviour

`Driver.setup` runs a command up to `attempts` times:

1. Run the command as today (same process group, cancellation, output tee).
2. On success, save `SetupCommandsCompleted` and go to the next command.
3. On failure, if attempts remain and the run's context is not done, log
   `Setup command failed, retrying` with the index, the attempt number, the
   limit and the error, wait `delay` (returning early with the context's error
   if the run is stopped meanwhile), and go back to 1.
4. On the last failed attempt, fail the run. With more than one attempt the
   reason says so: `setup command 8 failed after 3 attempts: exit status 1`.
   With one attempt it reads as today, `setup command 8 failed: exit status 1`.

A failure caused by the run being stopped (the context is done) is not retried.

Attempts are not persisted. The task's next run starts at the failed command
again, as today, and gets the full number of attempts.

Each attempt's output goes to `/gritz/log`, so the shipped log shows every
failed attempt next to the retry line that follows it.

### Config shape

`workspace.Command` holds one setup command. It decodes from either a YAML
string or a mapping, through `UnmarshalYAML`. `Workspace.Commands` and
`Feature.Commands` become `[]workspace.Command`; `WithFeatures` appends them as
today. `Workspace.Validate` checks `run`, `attempts` and `delay` for both the
workspace's and every feature's commands.

`agent.Config.Commands` becomes `[]agent.Command`, a JSON struct the driver
reads. The runner, the driver and the server ship together, so the JSON shape
changes outright; a driver reading a config written by an older runner is not a
case we support.

`DummyConfig.Commands` (the dummy agent's in-prompt commands) are unrelated and
stay `[]string`.

### API

```go
package workspace // github.com/gritzapp/gritz/internal/runner/workspace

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
func (c *Command) UnmarshalYAML(node *yaml.Node) error

// Validate checks Run, Attempts and Delay.
func (c *Command) Validate() error

type Workspace struct {
	Commands []Command `yaml:"commands"` // changed: was []string
	// ...
}

type Feature struct {
	Commands []Command `yaml:"commands"` // changed: was []string
	// ...
}
```

```go
package agent // github.com/gritzapp/gritz/internal/runner/agent

// Command is a setup command the driver runs before the agent.
type Command struct {
	// Run is the command, run with sh -c.
	Run string `json:"run"`
	// Attempts is how many times to try Run, at least 1.
	Attempts int `json:"attempts"`
	// Delay is the wait between attempts.
	Delay time.Duration `json:"delay,omitempty"`
}

type Config struct {
	Commands []Command `json:"commands,omitempty"` // changed: was []string
	// ...
}
```

**How it fits:** the runner loads `workspaces.yaml` into `workspace.Command`s,
fills in the defaults in `Workspace.AgentConfig` when converting them to
`agent.Command`s, and the driver's `setup` loops over `Attempts` for each. The
driver never sees a zero `Attempts`.

## Implementation Plan

1. **Command type in workspace config** — Delivers: `workspace.Command` with
   string-or-mapping decoding and validation, `Workspace.Commands` and
   `Feature.Commands` switched to it, and `agent.Config.Commands` switched to
   `[]agent.Command`. The driver runs each command once, ignoring `Attempts`
   and `Delay`. Depends on: nothing. Verifiable by: workspace decoding and
   validation tests (string form, mapping form, bad values, features), and the
   existing driver and e2e setup tests passing unchanged.
2. **Retries in the driver** — Delivers: the attempt loop in `Driver.setup`, the
   retry log line, the `after N attempts` reason and cancellation during the
   delay. Depends on: (1). Verifiable by: driver tests with a command that
   fails until a marker file exists (succeeds on attempt 2), one that always
   fails (reason names the attempts, output of every attempt in the log), and
   a stop during the delay (no further attempt).
3. **Docs** — Delivers: the mapping form in the `commands` section of
   `operators/workspaces-yaml`, and the features table. Depends on: (2).
   Verifiable by: `cd docs && pnpm build`.

## Trade-offs

- **Per-command vs. workspace-wide.** A workspace-level `command_attempts: 3`
  is one line, but it retries every command, including the ones that aren't
  idempotent, like a `git clone` into a fixed path, whose second attempt fails
  with a different error that hides the real one. Per-command keeps the
  decision with the command it is about.
- **Retrying in the shell.** `cmd || (sleep 5 && cmd)` works today, but each
  workspace rewrites it, the log doesn't say a retry happened, and the
  command line in the log gets harder to read. A field is shorter and the
  driver logs each attempt.
- **Retrying the whole run.** Failing the run and letting the runner start it
  again would also get past a transient error, and the run would resume at the
  failed command. But a run start is far more expensive than one command, it
  would show in the timeline as a failed run, and it needs a retry budget on
  the server. A retry inside `setup` is local to the driver.
- **Fixed delay vs. exponential backoff.** The failures in the issue are
  independent bad downloads, not an overloaded server, so a fixed delay is
  enough, and it is simpler to reason about. Backoff can be a later field.

## Open Questions

- Should `delay` default to `5s`, or to no wait at all? A short wait helps
  against a flaky mirror; it costs little since it only applies after a
  failure.
- Is a cap of 10 attempts and 5 minutes of delay right, or should the limits be
  left out?
- Should a command also take a `timeout`, so a hung download counts as a
  failed attempt? It is a separate problem, and it would fit the same mapping
  form.
