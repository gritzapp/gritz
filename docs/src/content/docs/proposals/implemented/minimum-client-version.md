---
title: Minimum client version
description: Outdated clients of the server fail with confusing errors deep in a request instead of being told to upgrade.
---

Issue: https://github.com/gritzapp/gritz/issues/2475

Related: https://github.com/gritzapp/gritz/issues/1927 (versioning the runner-to-driver `Run` stream)

Implemented in #2812 (`compat` package and server check), #2813 (clients send
the headers), #2815 (rejecting binaries released before `Gritz-Compat`), #2816
(`Run` stream) and #2819 (docs).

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

The release version still travels with every request in the `User-Agent`,
and the server's own version is in the error message (below).

### Headers

Every gritz client sends two headers on every request to the server:

- `Gritz-Compat: runner/3` — the client's component and its current compat
  number. The only value the server compares.
- `User-Agent: gritz/v5.6.0 (runner)` — `version.String()` and the same
  component: `cli`, `runner` or `driver`. A dev build reads
  `gritz/9d1009ac-dirty (cli)`. It identifies the client to whoever reads the
  request; the server never compares it, so its format is free to change.

`gritzclient.Options` and `NotificationClientOptions` gain a required
`Component` field; `AuthTransport` (renamed `Transport`, since it now also
runs without a token) sets both headers with `compat.SetHeaders`. Every
`gritzclient.New` call site passes its component. The in-sandbox tools pass
`driver`, since they share the driver's binary; `gritz mcp` and `gritz notify`
pass `cli`. The two shell legs dial a WebSocket rather than go through
`gritzclient`, and call `compat.SetHeaders` on their dial headers.

The web UI doesn't send `Gritz-Compat`. It is served by the server itself, so
a freshly loaded tab speaks the server's API, and its requests pass under the
rule for requests without the header (below). A tab left open across a deploy
still runs the old code; it goes unchecked, and reloading it fixes it.

### Which requests are checked

The whole server-side rule lives in one function, `compat.Check(h
http.Header) error`. It parses `Gritz-Compat` and compares the number with the
minimum of the component named in the header: a number below that minimum is
rejected, a malformed header (an unknown component, or a number that is not a
decimal integer) is rejected, and a missing header is let through unless the
request comes from a gritz binary released before the header (below). It is
applied to the routes gritz binaries call:

- **Connect API**: a Connect interceptor, `compat.ServerInterceptor()`,
  installed in `server.Handler` next to `RequestContextInterceptor`, calls
  `Check` and returns its error as a plain `FailedPrecondition`. Being an
  interceptor, it answers in the Connect protocol, so every Connect client
  reads the message.
- **`/events`** and the **shell driver and attach legs**: `compat.Middleware`,
  ahead of the auth middleware on each route, calls `Check` before the SSE
  stream or WebSocket upgrade starts and answers `400` (see The error). Rejecting before the upgrade is what lets a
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

A request without `Gritz-Compat` is let through, with one exception.

The Connect API is public: the n8n node and scripts call it with API keys and
plain HTTP, and the web UI doesn't send it. Requiring the header would break
all of them for no gain: the scripts track the API's published proto, not a
gritz build, and a reload brings the web UI up to date with the server.

The exception is gritz binaries released before this change. They send no
header, but every one of them sends connect-go's default `User-Agent`
(`connect-go/1.x (go1.x)`), since nothing set one (see What exists today).
`Check` rejects a request with no `Gritz-Compat` whose `User-Agent` starts
with `connect-go/`, with:

```
this gritz client is too old for the server (v5.7.0, requires a client that sends Gritz-Compat): upgrade gritz
```

This also rejects any third-party connect-go client that keeps the default
`User-Agent`, not only gritz. That is accepted for now: it is marked as a
TODO in `Check`, to be removed once binaries from before the header are gone.
Only connect-go clients are caught this way; an old `gritz notify`'s
`/events` stream sends `Go-http-client/1.1` and is let through. (The `Run`
stream is stricter; see below.)

### The error

A rejection is just an error message. It carries no error detail, response
header or anything else a client could detect, and no client reacts to it
specially. The message says what to do:

```
this gritz client (cli/2) is too old for the server (v5.7.0, requires cli/3): upgrade gritz
```

The Connect API returns it as a `FailedPrecondition`; `/events` and the shell
legs answer `400 Bad Request` with the same text as the body. A malformed
header gets the same treatment, with a message naming the bad value; only a
broken gritz client can send one.

`FailedPrecondition` rather than `Unimplemented` or a custom code: the request
is well-formed but the system is not in a state to serve it, and the client
must change something (its binary) before retrying. The server's own version
is always a safe upgrade target, so it needs no table mapping compat numbers
to releases.

### How clients surface it

Clients surface the rejection the way they surface any other server error.
The CLI prints it and exits 1, `gritz mcp` returns it from the tool call, and
the runner and `gritz notify` log it and keep retrying, so a runner left
behind a deploy logs the message until it is redeployed. The driver treats a
rejected call like any other failed call; a too-old driver is caught on the
`Run` stream before its run starts (below). The one client change is that
`NotificationClient` includes the response body in its error, where today it
reports only `unexpected status: 400`, so the `/events` rejection's message
reaches the log.

### Relation to #1927: the `Run` stream

#1927 asks the same question of the runner-to-driver `Run` stream: a sandbox
can run a driver older than the runner talking to it. It uses the same
compat strings, parsed by the same code as the header:

- `Hello` gains `string compat` (e.g. `driver/3`). The runner parses it and
  checks the number against its own `driver` minimum. A driver below it, or
  one whose `compat` doesn't parse, is lost at once (a `LostError`, which
  fails the run before any event is forwarded) with: "this sandbox's driver
  is too old for this runner (requires driver/3): reset the task's sandbox",
  instead of the run failing on its first log shipment. A reset gives the task
  the runner's own driver. The message names no driver version: `Hello`
  carries none.

The check runs in one direction only. The driver doesn't check the runner,
so `RunRequest` carries no compat value: the runner is redeployed with the
server, and a sandbox's driver is never newer than the runner that created
it, only older. That is also why a break in the `Run` stream bumps only
`driver` (see Raising the minimum).

Since the driver's number covers both the gritz.v1 RPCs it calls and the
`Run` stream, the runner's check on `Hello` catches a driver the server would
reject too: runner and server ship together, so they share their minimums.

Unlike the header, an **empty `compat` on the `Run` stream counts as too
old**. Every driver built before this change sends a `Hello` without it, so
when this ships, every existing sandbox fails its next run with the reset
message, and its task needs a sandbox reset to continue. That is accepted: it
happens once, and the message says what to do.

The `Run` stream carries the compat string in `Hello` rather than in a
header because `Hello` is the only place the driver can tell the runner
anything.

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

// Check returns an error when c is below its component's minimum.
func (c Compat) Check() error

// Header is the request header carrying the client's Compat.
const Header = "Gritz-Compat"

// UserAgent returns the User-Agent for c, e.g. "gritz/v5.6.0 (cli)".
func UserAgent(c Component) string

// SetHeaders sets Gritz-Compat and User-Agent on h for a client of
// component c.
func SetHeaders(h http.Header, c Component)

// Check applies the server's rule to a request's headers: it returns an
// error for a Gritz-Compat below its component's minimum, a malformed
// header, or a gritz binary released before clients sent the header, and
// nil otherwise, including for any other request without the header.
func Check(h http.Header) error

// Middleware answers 400 with Check's message to a request that fails Check.
func Middleware(next http.Handler) http.Handler

// ServerInterceptor rejects Connect requests that fail Check with a
// FailedPrecondition carrying Check's message.
func ServerInterceptor() connect.Interceptor
```

```go
package gritzclient // github.com/gritzapp/gritz/internal/gritzclient

// Options configures the gritz client.
type Options struct {
	// ...
	// Component names the client in Gritz-Compat and the User-Agent. // new
	// Required.
	Component compat.Component
}

// NotificationClientOptions configures the notification stream.
type NotificationClientOptions struct {
	// ...
	// Component names the client in Gritz-Compat and the User-Agent. // new
	// Required.
	Component compat.Component
}

// Transport sets the auth, client-id and compat headers on every request.
type Transport struct{ ... } // renamed from AuthTransport; Source may be nil

// Run's error on a non-200 response now includes the response body. // changed
func (c *NotificationClient) Run(ctx context.Context) error
```

```proto
// driver.v1
message Hello {
  // Id of the last event the driver has stored; 0 for none.
  int64 last_event_id = 1;
  // The driver's compat value, e.g. "driver/3". The runner fails the run of // new
  // a driver below its driver minimum, or one that sends none.
  string compat = 2;
}
```

**How it fits:** `server.Handler` installs `compat.ServerInterceptor()` on the
Connect handler, after `RequestContextInterceptor`, and puts
`compat.Middleware` first on the `/events` and shell leg routes. Every
`gritzclient.New` and `NewNotificationClient` call site passes its
`Component`, and `gritzclient.Transport` sets the headers; the shell legs set
them on their WebSocket dial. On the `Run` stream, the driver sends
`compat.Current(compat.Driver)` in `Hello`, and the runner parses it with
`compat.Parse` and calls `Compat.Check`.

### Raising the minimum

The PR that makes an incompatible change bumps, in `internal/compat`, the
`Current` and `Min` of every component that uses what it breaks, and says so
in its description:

- a gritz.v1 RPC or field: each component that calls the RPC (`cli`,
  `runner`, `driver`; one RPC can be called by several),
- the driver.v1 `Run` stream: `driver`, the only side checked on it.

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
   `Compat`, `Parse`, the header name, `Check`, and `ServerInterceptor` installed in `server.Handler`, with the
   `/events` and shell leg routes behind `compat.Middleware`. No client sends
   the header yet, so nothing is rejected yet. Depends on: nothing.
   Verifiable by: two tests against a test server, each sending an outdated
   `Gritz-Compat` (`cli/0`, below the `cli` minimum of 1): a request to
   `/events` is rejected with `400`, and a `Ping` call is rejected with
   `FailedPrecondition`. These are the proposal's only new tests.
2. **Go clients send the headers** — Delivers: `gritzclient.Transport` with
   `Component`, setting `Gritz-Compat` and `User-Agent`; every call site
   passes its component (`cli` for the CLI, `gritz mcp` and `gritz notify`;
   `runner`; `driver` for the driver and the in-sandbox tools), and the shell
   legs set the headers on their dial; `NotificationClient` includes the
   response body in its error. Depends on: (1). Verifiable by: the existing
   suite and a manual check.
3. **Reject binaries from before the header** — Delivers: `Check` rejecting
   a request with no `Gritz-Compat` and a connect-go default `User-Agent`.
   Depends on: (2), since gritz's own clients must stop sending that
   `User-Agent` first. Verifiable by: an old release's CLI getting the
   upgrade error.
4. **`Run` stream compat (#1927)** — Delivers: `compat` in `Hello`, and the
   runner failing a run whose driver is below its `driver` minimum, or sends
   no `compat`, with the reset message.
   When this ships, every existing sandbox fails its next run and needs a
   reset. Depends on: (1). Verifiable by: the existing suite and a manual
   check.
5. **Docs** — Delivers: the too-old error and what to do about it in
   `using/cli`, in `operators/runner` (a rejected runner logs it and keeps
   retrying until redeployed), and the reset message for a too-old sandbox
   driver; the bump rule in `CLAUDE.md`. Depends on: (2), (4). Verifiable by: `pnpm build` in `docs/`.

## Trade-offs

**Release version instead of a compat number.** The original idea: clients
send `version.String()` and the server compares it with a minimum semver. It
reads naturally in an error ("v5.4.0 is older than v5.7.0"), and this design
keeps part of that by putting the server's version in the message. It loses on dev builds,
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

**Letting binaries from before the header through.** Simpler, and exact: no
third-party client is ever caught. But every CLI, `gritz mcp` and runner
released before the header would keep failing with the confusing errors this
proposal removes, for as long as they are in use. Their connect-go default
`User-Agent` identifies them well enough; the cost, rejecting a third-party
connect-go client that keeps that default, is temporary and goes away with
the TODO.

**Checking the runner on the `Run` stream.** The driver could check a
`compat` value in the first `RunRequest` and reject a runner below its
`runner` minimum, as #1927 first proposed. A sandbox's driver comes from the
runner that created it, and runners are redeployed with the server, so the
driver is the side that lags; the check would add a field and a code path
for a case that doesn't arise.

**A flag for the minimum.** Gives an operator a way to let old clients in
during an incident, at the cost of the confusing errors returning. One
deployment, server and runner ship together, and a lower minimum doesn't make
an incompatible client work: no flag.

**`Ping` handshake at client startup.** Clients could call `Ping` and compare
themselves. This misses long-running clients when the server is upgraded
under them (the runner, `gritz mcp`, `gritz notify`, drivers), and puts the
policy in every client instead of one server interceptor.

## Open Questions

None.
