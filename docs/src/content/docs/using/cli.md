---
title: CLI
description: Use the gritz CLI to create, list and update tasks, read a task's log, open a shell in its sandbox and get desktop notifications, and log in to one or more organisations.
sidebar:
  order: 2
---

The `gritz` binary is the CLI as well as the runner and server.

## Install

`gritz` runs on Linux and macOS, on amd64 and arm64. Install it in one of three
ways.

### Install script

```bash
curl -fsSL https://docs.gritz.dev/install.sh | sh
```

The script downloads the archive for your platform from the latest
[GitHub release](https://github.com/gritzapp/gritz/releases), checks it against
the release's `checksums.txt`, and installs `gritz` into `~/.local/bin`. Two
environment variables change that:

| Variable | Default | |
| --- | --- | --- |
| `GRITZ_VERSION` | the latest release | The release to install, such as `v4.7.0`. |
| `GRITZ_INSTALL_DIR` | `~/.local/bin` | The directory to install into. |

```bash
curl -fsSL https://docs.gritz.dev/install.sh | GRITZ_VERSION=v4.7.0 GRITZ_INSTALL_DIR=/usr/local/bin sh
```

`~/.local/bin` isn't on your `PATH` by default on macOS, and on some Linux
distributions. If it isn't on yours, the script says so; add it in your shell
profile:

```bash
export PATH="$HOME/.local/bin:$PATH"
```

To update, run the script again.

### mise

With [mise](https://mise.jdx.dev/):

```bash
mise use -g github:gritzapp/gritz
```

To update, run `mise upgrade github:gritzapp/gritz`.

### Manual download

Each [GitHub release](https://github.com/gritzapp/gritz/releases) has an
archive per platform, `gritz_<os>_<arch>.tar.gz` (`os` is `linux` or `darwin`,
`arch` is `amd64` or `arm64`), holding the `gritz` binary, and a
`checksums.txt` with their SHA-256 sums. Download the archive for your
platform, extract `gritz`, and put it in a directory on your `PATH`:

```bash
curl -fsSLO https://github.com/gritzapp/gritz/releases/latest/download/gritz_linux_amd64.tar.gz
tar -xzf gritz_linux_amd64.tar.gz gritz
mv gritz ~/.local/bin/
```

To update, download the new release's archive and replace the binary.

### Too old for the server

The server turns away a `gritz` that is too old to talk to it, with an error
that names the server's version:

```
this gritz client (cli/1) is too old for the server (v5.7.0, requires cli/2): upgrade gritz
```

Commands fail with it, `gritz mcp` returns it from its tools, and `gritz notify`
logs it and keeps retrying. Update `gritz` the way you installed it, and
restart a `gritz notify` or `gritz mcp` that is still running the old binary.

## Configuration

Log in with your browser:

```bash
gritz login
```

```
Opening https://gritz.dev/ui/oauth/authorize?... in your browser.
Logged in to Acme Labs (org 12) as "acme-labs"
```

`gritz login` opens the gritz Web UI in your browser, signed in as you, and
waits for you to approve. It logs in to the organisation selected in the Web UI
at that moment; to log in to another, switch to it in the Web UI before you
approve. If the browser doesn't open, open the printed URL yourself, on the same
machine: the browser hands the login back to `gritz login` there. It gives up
after 10 minutes. The CLI then acts as you, with what a member can do in that
organisation.

`gritz login` saves the login under a name in `.gritz.yml` in the gritz config
directory. The name is the organisation's name in lowercase with dashes, unless
`--name` gives another, and the first organisation you log in to becomes the
selected `org`. Log in once for each organisation you work in:

```yaml
org: acme-labs
orgs:
  acme-labs:
    id: 12
    refresh_token: eyJhbGciOiJFZERTQSIs...
    server: https://gritz.dev
  personal:
    id: 3
    refresh_token: eyJhbGciOiJFZERTQSIs...
    server: https://gritz.dev
```

A login lasts as long as you keep using it: it expires after 30 days in which
the CLI didn't use it, and stops working once you are removed from the
organisation or it is deleted. The CLI renews the saved `refresh_token` in the file it came from
about once a day while you use it. When a login has expired, commands fail with:

```
login expired or revoked: run `gritz login`
```

Run `gritz login` again to replace it. A login isn't tied to the machine, so an
entry copied into another machine's `.gritz.yml` works there too.

### Logging in with an API key

Where no browser can reach `gritz login`, such as a remote machine over SSH, or
for a program rather than a person, log in with an
[API key](/concepts/orgs-members-keys/#api-keys) instead. Create one on the
**Keys** page and pass it with `--key` (`-k`):

```bash
gritz login --key xat_...
```

`gritz login` asks the server which organisation the key belongs to and saves
the key in place of a `refresh_token`:

```yaml
orgs:
  acme-ci:
    id: 12
    key: xat_...
    server: https://gritz.dev
```

A key doesn't expire. Logging in again to the same organisation and server
replaces the entry's credential, key or browser login.

The config directory is `GRITZ_CONFIG_DIR` if set, otherwise `gritz` under your
user config directory: `~/.config/gritz` on Linux,
`~/Library/Application Support/gritz` on macOS.

### Choosing an organisation

Every command acts in one organisation: the one `--org` (or `GRITZ_ORG`) names,
otherwise the `org` of the `.gritz.yml` files.

```bash
gritz task list --org personal
```

A `.gritz.yml` file can also live in any directory, such as a repository or a
folder of checkouts. A command reads every `.gritz.yml` from the directory it runs
in up to `/`, on top of the one in the config directory, and the nearest file
wins. Organisations of the same name replace each other whole. A repository can
pick its organisation without holding a login:

```yaml
org: acme-labs
allowed: [acme-labs]
```

`allowed` lists the organisations that can be used below the file; a command run
there with any other `--org` fails, and so does every command if the `org`
isn't allowed. Every field is optional, and an unknown field is an error.

A `.gritz.local.yml` beside a `.gritz.yml` holds local overrides, such as a
different `org` or `allowed`, or organisations with their keys. It has the same
format and wins over the `.gritz.yml` in its directory. Add it to `.gitignore`
to keep it out of the repository:

```bash
echo .gritz.local.yml >> .gitignore
```

`gritz login --list` shows the organisations you can pick from the current
directory, with `*` marking the one selected by default:

```
   NAME      ID  SERVER             LOGIN
   acme-ci   12  https://gritz.dev  key
*  personal  3   https://gritz.dev  oauth
```

### Server

Every command talks to the organisation's `server`, or to `https://gritz.dev` if
it has none. `gritz login` saves the server you give it with `--server` (`-s`)
or the `GRITZ_SERVER` environment variable:

```bash
gritz login --server https://gritz.example.com
```

Without `--server`, it uses the top-level `server` of the nearest `.gritz.yml`
that sets one, otherwise `https://gritz.dev`, so a repository can name the
server its organisation lives on:

```yaml
server: https://gritz.example.com
```

The top-level `server` is read only by `gritz login`.

### Key without a config file

`--key` (`-k`) or the `GRITZ_API_KEY` environment variable gives a command its key
directly, for CI and other places with no config file. The command then reads no
`.gritz.yml` files, fails if `--org` is also given, and talks to `--server`, `GRITZ_SERVER` or
`https://gritz.dev`. Other than in `gritz login`, `--server` and `GRITZ_SERVER`
need a key this way, since an organisation in a `.gritz.yml` carries its own
server:

```bash
GRITZ_API_KEY=xat_... gritz task list
```

### A single config file

`--config` or the `GRITZ_CONFIG` environment variable names the one `.gritz.yml`
file a command reads, with the same format. No other `.gritz.yml` or
`.gritz.local.yml` is read, from the config directory or the working directory.
`--org` or the file's `org` picks the organisation, and `--key` can't be given
with it:

```bash
gritz login --config ./ci.gritz.yml --key xat_...
GRITZ_CONFIG=./ci.gritz.yml gritz task list
```

`gritz login --config` saves the organisation in that file, creating it if
needed, takes its default server from the file's top-level `server`, and
`--list` shows only that file's organisations.

## Tasks

### `gritz task create`

Creates a task and starts it straight away, then prints it as JSON.

```bash
gritz task create --agent 7 \
  -m "Add a --json flag to the list command and open a pull request."
```

| Flag | |
| --- | --- |
| `--agent`, `-a` | The ID of the [agent](/concepts/agents/) the task belongs to. The task runs with the agent's runner, workspace, auto-archive delay, variables and features. Required. |
| `--message`, `-m` | A message to the task's agent. Repeat it for several. |
| `--name`, `-n` | The task's name. The agent names it if you don't. |

An agent's ID is at the end of its page's URL in the Web UI, such as
`https://gritz.dev/ui/agents/7`. Agents are created and changed in the Web UI
and through the [MCP tools](/integrations/mcp/#agents).

### `gritz task list`

Prints the organisation's 50 newest unarchived tasks as JSON, with their status,
agent ID, runner, workspace and URL.

### `gritz task update`

Changes a task.

```bash
gritz task update 1234 --start -m "Also update the README."
```

| Flag | |
| --- | --- |
| `--message`, `-m` | Add a message to the task. Repeat it for several. |
| `--start`, `-r` | Start the task, as the Web UI does when you send a message. A running task isn't interrupted: it runs again when its current run ends. |
| `--name`, `-n` | Rename the task. |
| `--auto-archive` | Set the auto-archive delay. Left out, the task keeps the delay it has. |

A message added without `--start` waits on the task until something else
starts it, such as an event or a later `--start`.

### `gritz task wait`

Blocks until the first of the given tasks stops: completed, failed, cancelled
or archived. It prints that task's ID, status and name, and exits with status 0
only if it completed. A task that has already stopped returns straight away,
so to wait for a task's next run, start it first and then wait.

```bash
gritz task update 1234 --start -m "Also update the README."
gritz task wait 1234 1235 --timeout 1h
```

This is how a script, or a Claude Code session without
[channels](/integrations/mcp/#channels), finds out that a task it started has
finished. With `--timeout`, it gives up after that long and exits non-zero.

Cancelling, restarting and archiving tasks, and resetting their sandboxes, are
done in the
[Web UI](/using/web-ui/#the-task-page).

## `gritz logs`

Prints a task's log: the setup commands, the agent's output and gritz's own
lines, as the Web UI's **Logs** view shows them. It works for any task in the
organisation, including tasks whose sandbox is gone.

```bash
gritz logs 1234     # print the log so far
gritz logs -f 1234  # and keep following it
```

`--interval` sets how often `-f` checks for new output, `2s` by default.

## `gritz shell`

Opens an interactive shell in a finished task's sandbox, to look at what the
agent left behind:

```bash
gritz shell 1234
```

The runner starts the sandbox again with a shell in place of the agent. It works
whatever the runner's backend and wherever it runs: the server relays the
session, so you need no access to the runner. See
[A shell in the sandbox](/operators/debugging/#a-shell-in-the-sandbox).

## `gritz notify`

Stays running and shows a desktop notification each time one of the
organisation's tasks completes, fails or is cancelled.

```bash
gritz notify
```

Run one `gritz notify --org <name>` for each organisation to watch several.

`--title` sets the notifications' title, `gritz` by default. It uses
`notify-send` on Linux and the system notifications on macOS and Windows.

## Other commands

- `gritz mcp` runs a local MCP server that lets Claude Code, Cursor and other
  MCP clients create and manage tasks; see [MCP](/integrations/mcp/).
- `gritz runner`, `gritz download`, `gritz workspaces` and `gritz containers`
  are for running a runner; see [Runner](/operators/runner/) and
  [Debugging](/operators/debugging/).
- `gritz version` prints the CLI's version.

[CLI reference](/reference/cli/) lists every command and flag.
