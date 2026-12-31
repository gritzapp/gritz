---
title: Minimum client version
description: Outdated clients of the server fail with confusing errors deep in a request instead of being told to upgrade.
---

Issue: https://github.com/gritzapp/gritz/issues/2475

Related: https://github.com/gritzapp/gritz/issues/1927 (versioning the runner-to-driver `Run` stream)

## Problem

Server, runner and driver ship together, but the server's clients don't upgrade
with it. After a release that changes the gritz.v1 API incompatibly, these keep
calling the server:

- an old CLI (`gritz task`, `gritz logs`, `gritz shell`, `gritz login`),
- `gritz mcp` and `gritz notify`, which users leave running for days,
- a runner that hasn't been redeployed yet,
- the driver inside a sandbox created before the upgrade, reporting with its
  per-task token, together with the in-sandbox tools that share its binary
  (`gritz tool agent-mcp`, `git-credential`, `github-mcp`).

None of them says which version it is, so a mismatch shows up as whatever the
changed RPC happens to do with an old request: an unknown field silently
dropped, `Unimplemented`, a validation error naming a field the user never set.
The server should instead reject a client that is too old, up front, with an
error that says "upgrade gritz".

## What exists today

- `internal/version` ([version.go](https://github.com/gritzapp/gritz/blob/master/internal/version/version.go))
  has `var Version string`, set by `-ldflags -X` in release builds: goreleaser
  (`{{ .Tag }}`, e.g. `v5.6.0`) and the release `Dockerfile`
  (`VERSION=${{ needs.release-please.outputs.tag_name }}`), which also builds
  the `prebuilt/` driver binaries the runner copies into sandboxes. Without it,
  `version.String()` falls back to the short VCS revision (`9d1009ac`,
  `9d1009ac-dirty`) or `(unknown)`. It never returns Go's `(devel)`: the module
  version from the build info is deliberately ignored. So a dev build
  (`go build`, `mise run build`, `mise run dev`) carries no comparable version
  at all, only a commit hash.
- The version is used by `gritz --version`, `gritz version`, and the server's
  `Ping` RPC, which returns it. No client calls `Ping` to compare versions.
- **Nothing sends a client version.** Every Go client goes through
  `gritzclient.New` (Connect, `AuthTransport` sets `Authorization` and
  `X-Client-ID`) or `gritzclient.NewNotificationClient` (the `/events` SSE
  stream). Their `User-Agent` is connect-go's default
  (`connect-go/1.x (go1.x)`) or `Go-http-client/1.1`. The web UI sends
  `Authorization` and `X-Client-ID` from `webui/src/lib/transport.ts`; its
  `/events` stream is a browser `EventSource`, which can't set headers at all.
- The driver binary is copied into a sandbox once, when the sandbox is created
  (`internal/runner/backend/docker`, `backend.BinaryPath`). A sandbox that
  outlives an upgrade keeps its old driver, and with it old in-sandbox tools.

The server's routes ([server.go](https://github.com/gritzapp/gritz/blob/master/internal/server/server.go))
split into three groups by who calls them:

| Route | Callers |
| --- | --- |
| `/gritz.v1.GritzService/*` (Connect) | gritz binaries, the web UI, and third parties with API keys (the n8n node, scripts) |
| `/events` (SSE) | `gritz notify`, `gritz mcp --channel`, the runner, the web UI (`EventSource`) |
| shell driver and attach legs | the driver (reverse shell) and `gritz shell` |
| `/mcp` | third-party MCP clients (Claude Code, Claude Desktop) via OAuth. `gritz mcp` does not use it: it calls the Connect API |
| `/webhook/github`, `/webhook/atlassian`, `/webhook/custom` | GitHub, Atlassian, custom senders |
| `/auth/*`, `/oauth/*`, `/.well-known/*`, `/healthz`, badges, `/ui/` | browsers and OAuth clients |

## Design

### Compare a compat number per component, not the release version

gritz has three kinds of client, called **components**:

- `cli`: the CLI commands (`gritz task`, `logs`, `shell`, `login`,
  `workspaces`), `gritz mcp` and `gritz notify`,
- `runner`: `gritz runner`,
- `driver`: `gritz driver` and the in-sandbox tools (`gritz tool agent-mcp`,
  `git-credential`, `github-mcp`), which share its binary.

Each component has a **compat number**: a small integer that names the
revision of the protocols that component speaks. The `compat` package holds,
for every component, the current number this build speaks and the minimum the
server accepts. They live in one file and are bumped by hand, in the PR that
makes an incompatible change:

```go
package compat // github.com/gritzapp/gritz/internal/compat

// Levels holds every component's current compat number and the oldest one
// accepted.
var Levels = map[Component]Level{
	CLI:    {Current: 1, Min: 1},
	Runner: {Current: 1, Min: 1},
	Driver: {Current: 1, Min: 1},
}
```

A component and its number are written together as one string,
`<component>/<number>`, e.g. `driver/3`. The same string, parsed by the same
code, is used in the HTTP header and on the `Run` stream (below).

A breaking PR bumps only the components that use what it breaks (see Raising
the minimum), so a break in an RPC only the CLI calls doesn't invalidate
existing sandboxes. The driver's number covers both the gritz.v1 RPCs it calls
and the `Run` stream.

Why a compat number rather than the semver release version (see Trade-offs
for the long form):

- **Dev builds need no special case.** A dev build has no release version,
  only a commit hash, so a semver comparison would have to either exempt it
  (and miss the stale `prebuilt/` binary #1927 was filed for) or reject it
  (and break `mise run dev`). A compat number is compiled in from the source
  tree, so a dev build carries exactly the numbers of the code it was built
  from and is checked like any release.
- **No release coordination.** A semver minimum must name the release the
  breaking change ships in, which release-please only decides when the release
  PR merges. Setting it in a follow-up after the release leaves the window the
  check exists to cover; setting it in the breaking PR means guessing the
  number. The compat number is decided in the PR that makes the change and
  reviewed with it.

The release version still travels with every request, for logs and for the
error message (below).

### Headers

Every gritz client sends two headers on every request to the server:

- `Gritz-Compat: runner/3` — the client's component and its current compat
  number. The only value the server compares.
- `User-Agent: gritz/v5.6.0 (runner)` — `version.String()` and the same
  component: `cli`, `runner` or `driver`. A dev build reads
  `gritz/9d1009ac-dirty (cli)`. The server logs it with a rejection and
  records it as a span attribute; it is never compared, so its format is free
  to change.

`gritzclient.Options` and `NotificationClientOptions` gain a `Component`
field; `AuthTransport` (renamed `Transport`, since it now also runs without a
token) sets both headers. Every `gritzclient.New` call site passes its
component. The in-sandbox tools pass `driver`, since they share the driver's
binary; `gritz mcp` and `gritz notify` pass `cli`.

The web UI doesn't send `Gritz-Compat`. It is served by the server itself, so
a freshly loaded tab speaks the server's API, and its requests pass under the
rule for requests without the header (below). A tab left open across a deploy
still runs the old code; it goes unchecked, and reloading it fixes it.

### Which requests are checked

The whole server-side rule lives in one function, `compat.Check(h
http.Header) error`. It parses `Gritz-Compat` and compares the number with the
minimum of the component named in the header: a number below that minimum is
rejected, a malformed header (an unknown component, or a number that is not a
decimal integer) is rejected, and a missing header is let through (below). It
is applied to the routes gritz binaries call:

- **Connect API**: a Connect interceptor, `compat.ServerInterceptor()`,
  installed in `server.Handler` next to `RequestContextInterceptor`, calls
  `Check` and maps its error to `FailedPrecondition` with the `ClientTooOld`
  detail (or `InvalidArgument` for a malformed header). Being an interceptor,
  it answers in the Connect protocol, so every Connect client decodes the
  error properly.
- **`/events`** and the **shell driver and attach legs**: their handlers call
  `Check` directly, before the SSE stream or WebSocket upgrade starts, and
  answer `400` (see The error). Rejecting before the upgrade is what lets a
  client read the response. `/events` has to be checked on its own:
  `gritz notify` makes no Connect calls.

Not checked:

- **`/mcp`**: its callers are third-party MCP clients that know nothing of
  gritz versions. The tools they see are generated from the server's own API,
  so they can't be outdated in the way a gritz binary can.
- **The web UI**: it sends no `Gritz-Compat`, so its Connect calls and its
  `/events` stream pass as requests without the header. A stale tab is not
  caught; a reload fixes it.
- **Webhooks**: GitHub, Atlassian and custom senders can't carry the header,
  and their payloads are versioned by their senders.
- **Auth, OAuth, health, badges, the static web UI**: browser and protocol
  flows with no gritz client behind them. `gritz login` is covered by the
  Connect call it makes right after the browser flow.

### Requests without the header

A request without `Gritz-Compat` is let through, with no exceptions.

The Connect API is public: the n8n node and scripts call it with API keys and
plain HTTP, and the web UI doesn't send it. Requiring the header would break
all of them for no gain: the scripts track the API's published proto, not a
gritz build, and a reload brings the web UI up to date with the server.

This includes gritz binaries released before this change: they send no
header, so the server never rejects them. The server makes no attempt to
recognise them. The check covers clients from this change onwards. (The `Run`
stream is stricter; see below.)

### The error

The server rejects with Connect code **`FailedPrecondition`** and a
`gritz.v1.ClientTooOld` error detail:

```proto
// ClientTooOld is the detail of the FailedPrecondition error the server
// returns to a client whose Gritz-Compat number is below the minimum for its
// component.
message ClientTooOld {
  // The Gritz-Compat value the client sent, e.g. "cli/2".
  string client_compat = 1;
  // The oldest value the server accepts for that component, e.g. "cli/3".
  string min_compat = 2;
  // The server's version.String(), e.g. "v5.7.0".
  string server_version = 3;
}
```

The message reads, for example:

```
this gritz client (cli/2) is too old for the server at https://gritz.dev (v5.7.0, requires cli/3): upgrade gritz to v5.7.0 or later
```

The server's own version is always a safe upgrade target, so the server needs
no table mapping compat numbers to releases. On the plain-HTTP routes the
handler answers `400 Bad Request` with the same message as `text/plain` and a
`Gritz-Min-Compat: cli/3` response header, which is what Go clients detect.

`FailedPrecondition` rather than `Unimplemented` or a custom code: the request
is well-formed but the system is not in a state to serve it, and the client
must change something (its binary) before retrying. `gritzclient`'s retry
interceptor already retries only `Unavailable`, so the rejection is never
retried.

### How each client surfaces it

`gritzclient` turns the rejection into a typed error in one place: a client
interceptor (and the `NotificationClient`, on a `400` carrying
`Gritz-Min-Compat`) returns `*compat.TooOldError`, which wraps the detail
and whose `Error()` is the message above. Callers test for it with
`errors.AsType[*compat.TooOldError]`.

- **CLI** (`gritz task`, `logs`, `shell`, `login`, `workspaces`): the error
  propagates to `main`, which prints the message instead of the generic
  `ERROR: <err>` and adds how to upgrade, then exits 1:

  ```
  ERROR: this gritz client (cli/2) is too old for the server at https://gritz.dev (v5.7.0, requires cli/3): upgrade gritz to v5.7.0 or later
  To upgrade: curl -fsSL https://docs.gritz.dev/install.sh | sh   (or: mise upgrade github:gritzapp/gritz)
  ```

- **`gritz mcp`**: every tool call that hits the rejection returns it as a
  tool error, so the agent using it reads "upgrade gritz" and can tell the
  user. Its notification stream (`--channel`) stops reconnecting on
  `TooOldError` and sends one channel message with the text before going
  quiet, rather than retrying forever. The process keeps serving: exiting
  would only make the MCP host report an opaque disconnect.
- **`gritz notify`**: `NotificationClient.Run` returns `TooOldError` instead
  of backing off and retrying; `gritz notify` emits one system notification
  with the message and exits 1.
- **Runner**: a too-old runner can't do anything useful, so it stops. The
  runner passes `gritzclient` an `OnTooOld func(error)` that cancels its root
  context with the error as the cause; `gritz runner` logs it at error level
  and exits 1. This covers both a rejection at startup (`RegisterWorkspaces`)
  and one mid-flight, when the server is deployed under a running runner. The
  container's restart policy restarts it into the same rejection, with the
  message in each attempt's log, until it is redeployed. It does not tear down
  sandboxes on the way out: a newer runner adopts them as today.
- **Driver**: the runner normally catches a too-old driver on the `Run` stream
  before the run starts (below). If the server rejects a driver anyway, when
  it ships logs or submits events, the driver can't upgrade itself and can't
  report the error to the server, so it ends the run with the error and
  reports it to the runner over the `Run` stream like any other run failure;
  the runner submits that to the server, which shows it on the task as a
  failed run. The message tells the user to reset the task's sandbox, which
  replaces the driver.

### Relation to #1927: the `Run` stream

#1927 asks the same question of the runner-to-driver `Run` stream: a sandbox
can run a driver older than the runner talking to it. It uses the same
compat strings, parsed by the same code as the header:

- `Hello` gains `string compat` (e.g. `driver/3`) and `string version` (the
  driver's `version.String()`, for the error message). The runner checks the
  number against its own `driver` minimum. A driver below it fails the run
  before it starts, with "this sandbox's driver (v5.4.0, driver/2) is too old
  for this runner (requires driver/3): reset the task's sandbox", instead of
  the run failing on its first log shipment.
- `RunRequest`'s first message (the one carrying `spec`) gains
  `string compat` (e.g. `runner/3`). The driver checks it against its own
  `runner` minimum and rejects a runner below it with `FailedPrecondition`,
  as #1927 proposes.

Since the driver's number covers both the gritz.v1 RPCs it calls and the
`Run` stream, the runner's check on `Hello` catches a driver the server would
reject too: runner and server ship together, so they share their minimums.

Unlike the header, an **empty `compat` on the `Run` stream counts as too
old**. Every driver built before this change sends a `Hello` without it, so
when this ships, every existing sandbox fails its next run with the reset
message, and its task needs a sandbox reset to continue. That is accepted: it
happens once, and the message says what to do.

The `Run` stream carries the compat string in its messages rather than in a
header because the check runs in both directions, and `Hello` is the only
place the driver can tell the runner anything.

### API

```go
package compat // github.com/gritzapp/gritz/internal/compat (new)

// Component names a kind of gritz client.
type Component string

const (
	CLI    Component = "cli"    // the CLI commands, gritz mcp, gritz notify
	Runner Component = "runner" // gritz runner
	Driver Component = "driver" // gritz driver and the in-sandbox tools
)

// Level is a component's compat numbers.
type Level struct {
	// Current is the number this build speaks.
	Current int
	// Min is the oldest number accepted from that component.
	Min int
}

// Levels holds every component's numbers. Bumped by hand in the breaking PR.
var Levels = map[Component]Level{ ... }

// Compat is a component and its compat number, written "driver/3".
type Compat struct {
	Component Component
	Number    int
}

// Current returns c's current compat value, e.g. driver/3.
func Current(c Component) Compat

// Parse parses "<component>/<number>"; an unknown component or a number that
// is not a decimal integer is an error.
func Parse(s string) (Compat, error)

// String returns "<component>/<number>".
func (c Compat) String() string

// Check returns a *TooOldError when c is below its component's minimum.
func (c Compat) Check() error

// Header is the request header carrying the client's Compat.
const Header = "Gritz-Compat"

// MinHeader is the response header a plain-HTTP rejection carries, holding
// the minimum Compat for the client's component.
const MinHeader = "Gritz-Min-Compat"

// TooOldError reports that the server rejected this client's compat number.
type TooOldError struct{ Detail *gritzv1.ClientTooOld; Server string }

// Error returns the upgrade message.
func (e *TooOldError) Error() string

// UserAgent returns the User-Agent for c, e.g. "gritz/v5.6.0 (cli)".
func UserAgent(c Component) string

// Check applies the server's rule to a request's headers: it returns a
// *TooOldError for a Gritz-Compat below its component's minimum, an error for
// a malformed header, and nil otherwise, including for a request without the
// header.
func Check(h http.Header) error

// ServerInterceptor rejects Connect requests that fail Check, with
// FailedPrecondition and the ClientTooOld detail, or InvalidArgument.
func ServerInterceptor() connect.Interceptor
```

```go
package gritzclient // github.com/gritzapp/gritz/internal/gritzclient

// Options configures the gritz client.
type Options struct {
	// ...
	// Component names the client in Gritz-Compat and the User-Agent. // new
	Component compat.Component
	// OnTooOld is called with every TooOldError the client returns. // new
	OnTooOld func(error)
}

// NotificationClientOptions configures the notification stream.
type NotificationClientOptions struct {
	// ...
	// Component names the client in Gritz-Compat and the User-Agent. // new
	Component compat.Component
}

// Transport sets the auth, client-id and compat headers on every request.
type Transport struct{ ... } // renamed from AuthTransport; Source may be nil
```

```proto
// driver.v1
message Hello {
  // ...
  // The driver's compat value, e.g. "driver/3". Empty counts as too old. // new
  string compat = N;
  // The driver's version.String(), for the error message. // new
  string version = N;
}

message RunRequest {
  // ...
  // On the first message: the runner's compat value, e.g. "runner/3". // new
  string compat = N;
}
```

**How it fits:** `server.Handler` installs `compat.ServerInterceptor()` on the
Connect handler; the `/events` and shell leg handlers call `compat.Check` and
answer `400` when it fails. Every `gritzclient.New` and
`NewNotificationClient` call site passes its `Component`; `gritzclient` sets
the headers and maps rejections to `*compat.TooOldError`. `cmd/gritz/main.go`
prints it with upgrade instructions; `gritz runner` passes an `OnTooOld` that
cancels its context. On the `Run` stream, the runner parses `Hello.compat`
and the driver parses the first `RunRequest.compat` with `compat.Parse`, and
both call `Compat.Check`.

### Raising the minimum

The PR that makes an incompatible change bumps, in `internal/compat`, the
`Current` and `Min` of every component that uses what it breaks, and says so
in its description:

- a gritz.v1 RPC or field: each component that calls the RPC (`cli`,
  `runner`, `driver`; one RPC can be called by several),
- the driver.v1 `Run` stream: `runner` and `driver`, since each checks the
  other on it.

What counts as breaking: removing or renaming an RPC or field, changing a
field's meaning, or newly requiring a field. Adding RPCs or optional fields
does not. A break in an RPC only the CLI calls bumps only `cli`, so existing
sandboxes keep working.

The release does nothing extra. Once it is deployed, every client below its
component's new minimum is rejected; the server, runners (redeployed with it)
and new sandboxes are on the new numbers.

There is no flag. An operator lowering the minimum would only trade the clear
error for the confusing one this proposal removes, and there is one
deployment. If a breaking change turns out to need a grace period, the answer
is to make it additive first, which is a code decision reviewed in a PR.

## Implementation Plan

1. **`compat` package and server check** — Delivers: `internal/compat` with
   `Component`, `Levels` (every component at `{Current: 1, Min: 1}`),
   `Compat`, `Parse`, the header names, `ClientTooOld` in `gritz.proto`,
   `Check`, and `ServerInterceptor` installed in `server.Handler`, with the
   `/events` and shell leg handlers calling `Check`. No client sends the
   header yet, so nothing is rejected yet. Depends on: nothing.
   Verifiable by: two tests against a test server, each sending an outdated
   `Gritz-Compat` (`cli/0`, below the `cli` minimum of 1): a request to
   `/events` is rejected with `400`, and a `Ping` call is rejected with
   `FailedPrecondition`. These are the proposal's only new tests.
2. **Go clients send the headers** — Delivers: `gritzclient.Transport` with
   `Component`, setting `Gritz-Compat` and `User-Agent`; every call site
   passes its component (`cli` for the CLI, `gritz mcp` and `gritz notify`;
   `runner`; `driver` for the driver and the in-sandbox tools); the server
   logs the `User-Agent` on requests it rejects. Depends on: (1). Verifiable
   by: the existing suite and a manual check.
3. **Clients surface the rejection** — Delivers: `TooOldError` mapping in
   `gritzclient` and `NotificationClient`; the CLI's upgrade message in
   `main`; `gritz notify` and `gritz mcp`'s stream stopping instead of
   retrying; the runner's `OnTooOld` exit. Depends on: (2). Verifiable by: the
   existing suite and a manual check against the dev stack with a raised
   minimum.
4. **`Run` stream compat (#1927)** — Delivers: `compat` and `version` in
   `Hello`, `compat` in the first `RunRequest`; the driver rejecting a runner
   below its `runner` minimum, and the runner failing a run whose driver is
   below its `driver` minimum, or sends no `compat`, with the reset message.
   When this ships, every existing sandbox fails its next run and needs a
   reset. Depends on: (1). Verifiable by: the existing suite and a manual
   check.
5. **Docs** — Delivers: the upgrade error in `using/cli`,
   `operators/runner` (what a rejected runner logs and does) and the reset
   message for a too-old sandbox driver, and the bump rule in `CLAUDE.md`.
   Depends on: (3), (4). Verifiable by: `pnpm build` in `docs/`.

## Trade-offs

**Release version instead of a compat number.** The original idea: clients
send `version.String()` and the server compares it with a minimum semver. It
reads naturally in an error ("v5.4.0 is older than v5.7.0"), and this design
keeps that by putting both versions in the message. It loses on dev builds,
which carry a commit hash, not a version: they would need an exemption, and
an exempt dev build is exactly the stale-binary case #1927 came from. It also
loses on release-please: the breaking PR can't know which version it ships
in, so the minimum would be set either by guess or after the release, when
the window has already passed.

**One number for every client.** Simpler to bump, but every breaking change to
the gritz.v1 API, even one only the CLI calls, would declare every existing
sandbox incompatible. Upgrading a CLI or a runner is cheap; replacing a
sandbox's driver means resetting the sandbox and losing its workspace. A
number per component lets each move only when something it uses breaks.

**Separate numbers for the driver's API and its `Run` stream.** The driver
could carry one number for the gritz.v1 RPCs it calls and another for the
`Run` stream. Either break needs the same remedy (a sandbox reset), so a
second number would only add a second string to send and check. One `driver`
number covers both.

**A check per RPC.** The server could record the number each RPC last broke
at and reject only calls to those RPCs. This avoids rejecting a client for a
break in an RPC it never calls. Per-component numbers already cover the case
where over-rejection is costly (sandboxes), and the remaining over-rejection
(a CLI command that would have worked) costs one upgrade. Not worth a per-RPC
table.

**Requiring the header everywhere.** Simpler rule, but it breaks the public
API for the n8n node and scripts, and the web UI. Header-less requests from
non-gritz callers are not the problem being solved. The `Run` stream has no
such callers, which is why it does require `compat`.

**A flag for the minimum.** Gives an operator a way to let old clients in
during an incident, at the cost of the confusing errors returning. One
deployment, server and runner ship together, and a lower minimum doesn't make
an incompatible client work: no flag.

**`Ping` handshake at client startup.** Clients could call `Ping` and compare
themselves. This misses long-running clients when the server is upgraded
under them (the runner, `gritz mcp`, `gritz notify`, drivers), and puts the
policy in every client instead of one server interceptor.

## Open Questions

- **`gritz mcp` on rejection.** Keep serving with every tool returning the
  error (proposed), or exit so the host shows the process as failed?
- **A dedicated `gritz upgrade` command** would make the CLI's message one
  command instead of two alternatives. Out of scope here, but it would change
  the message.
