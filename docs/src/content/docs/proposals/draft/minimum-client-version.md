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
  (`gritz tool agent-mcp`, `git-credential`, `github-mcp`),
- a web UI tab loaded before the deploy.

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

### Compare an API level, not the release version

Each binary is compiled with an **API level**: a small integer that names the
revision of the gritz.v1 API it speaks. The server is compiled with the
minimum level it accepts. Both live in one file and are bumped by hand, in the
PR that makes an incompatible change:

```go
package compat // github.com/gritzapp/gritz/internal/compat

// APILevel is the gritz.v1 API revision this build speaks.
const APILevel = 1

// MinAPILevel is the oldest APILevel the server accepts.
const MinAPILevel = 1
```

A breaking PR bumps `APILevel` and sets `MinAPILevel` to the same value; a PR
that only adds to the API bumps nothing. `MinAPILevel` may lag `APILevel` when
a change is additive in practice but someone wants to record it; nothing
requires that, and it should be rare.

Why a level rather than the semver release version (see Trade-offs for the
long form):

- **Dev builds need no special case.** A dev build has no release version,
  only a commit hash, so a semver comparison would have to either exempt it
  (and miss the stale `prebuilt/` binary #1927 was filed for) or reject it
  (and break `mise run dev`). A level is compiled in from the source tree, so a
  dev build carries exactly the level of the code it was built from and is
  checked like any release.
- **No release coordination.** A semver minimum must name the release the
  breaking change ships in, which release-please only decides when the release
  PR merges. Setting it in a follow-up after the release leaves the window the
  check exists to cover; setting it in the breaking PR means guessing the
  number. The level is decided in the PR that makes the change and reviewed
  with it.

The release version still travels with every request, for logs and for the
error message (below).

### Headers

Every gritz client sends two headers on every request to the server:

- `Gritz-API-Level: 3` — the decimal `compat.APILevel`. The only value the
  server compares.
- `User-Agent: gritz/v5.6.0 (runner)` — `version.String()` and the component:
  `cli`, `mcp`, `notify`, `runner`, `driver`, `tool`, `webui`. A dev build
  reads `gritz/9d1009ac-dirty (cli)`. The server logs it with a rejection and
  records it as a span attribute; it is never compared, so its format is free
  to change.

`gritzclient.Options` and `NotificationClientOptions` gain a `Component`
field; `AuthTransport` (renamed `Transport`, since it now also runs without a
token) sets both headers. Every `gritzclient.New` call site passes its
component. The in-sandbox tools pass `tool`; they share the driver's binary,
so they share its level.

The web UI sends `Gritz-API-Level` from its fetch wrapper in
`webui/src/lib/transport.ts`. Its level is generated from the Go constant by
`mise run generate` into `webui/src/gen/compat.ts`, so the two can't drift.
`EventSource` can't set headers, so the web UI's `/events` stream goes
unchecked (see below); its Connect calls are checked, and a stale tab makes
one within seconds of loading or acting.

### Which requests are checked

The check applies to the routes gritz binaries call:

- **Connect API**: a Connect interceptor, `compat.ServerInterceptor()`,
  installed in `server.Handler` next to `RequestContextInterceptor`. Being an
  interceptor rather than HTTP middleware, it answers in the Connect protocol,
  so every Connect client decodes the error properly.
- **`/events`** and the **shell driver and attach legs**: HTTP middleware,
  `compat.Middleware()`, in their `alice` chains. They are plain HTTP (SSE,
  WebSocket), and rejecting before the upgrade is what lets a client read the
  response.

Not checked:

- **`/mcp`**: its callers are third-party MCP clients that know nothing of
  gritz versions. The tools they see are generated from the server's own API,
  so they can't be outdated in the way a gritz binary can.
- **Webhooks**: GitHub, Atlassian and custom senders can't carry the header,
  and their payloads are versioned by their senders.
- **Auth, OAuth, health, badges, the static web UI**: browser and protocol
  flows with no gritz client behind them. `gritz login` is covered by the
  Connect call it makes right after the browser flow.

### Requests without the header

A request without `Gritz-API-Level` is let through, with one exception.

The Connect API is public: the n8n node and scripts call it with API keys and
plain HTTP, and the web UI's `EventSource` can't send headers. Requiring the
header would break all of them for no gain: they track the API's published
proto, not a gritz build.

The exception is gritz binaries released before this change, which send no
header either. They are recognisable: every gritz Go client uses connect-go,
whose default `User-Agent` is `connect-go/…`, and no other known caller does.
So a Connect request without `Gritz-API-Level` whose `User-Agent` starts with
`connect-go/` is treated as level 0, which is below every `MinAPILevel`, and
rejected. This rule is only there to catch the binaries already out there;
once those are gone it can be deleted. On `/events` and the shell legs,
header-less requests pass: every old binary that uses them also makes Connect
calls, which reject it (see Open Questions).

A malformed header (not a positive integer) is rejected as `InvalidArgument`.

### The error

The server rejects with Connect code **`FailedPrecondition`** and a
`gritz.v1.ClientTooOld` error detail:

```proto
// ClientTooOld is the detail of the FailedPrecondition error the server
// returns to a client whose Gritz-API-Level is below the server's minimum.
message ClientTooOld {
  // The level the client sent; 0 when it sent none.
  int32 client_api_level = 1;
  // The oldest level the server accepts.
  int32 min_api_level = 2;
  // The server's version.String(), e.g. "v5.7.0".
  string server_version = 3;
}
```

The message reads, for example:

```
this gritz client (API level 2) is too old for the server at https://gritz.dev (v5.7.0, requires API level 3): upgrade gritz to v5.7.0 or later
```

The server's own version is always a safe upgrade target, so the server needs
no table mapping levels to releases. On the plain-HTTP routes the middleware
answers `400 Bad Request` with the same message as `text/plain` and a
`Gritz-Min-API-Level: 3` response header, which is what Go clients detect.

`FailedPrecondition` rather than `Unimplemented` or a custom code: the request
is well-formed but the system is not in a state to serve it, and the client
must change something (its binary) before retrying. `gritzclient`'s retry
interceptor already retries only `Unavailable`, so the rejection is never
retried.

### How each client surfaces it

`gritzclient` turns the rejection into a typed error in one place: a client
interceptor (and the `NotificationClient`, on a `400` carrying
`Gritz-Min-API-Level`) returns `*compat.TooOldError`, which wraps the detail
and whose `Error()` is the message above. Callers test for it with
`errors.AsType[*compat.TooOldError]`.

- **CLI** (`gritz task`, `logs`, `shell`, `login`, `workspaces`): the error
  propagates to `main`, which prints the message instead of the generic
  `ERROR: <err>` and adds how to upgrade, then exits 1:

  ```
  ERROR: this gritz client (API level 2) is too old for the server at https://gritz.dev (v5.7.0, requires API level 3): upgrade gritz to v5.7.0 or later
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
- **Driver**: a driver in a sandbox that outlived an upgrade is rejected when
  it ships logs or submits events. It can't upgrade itself and can't report
  the error to the server, so it ends the run with the error and reports it to
  the runner over the `Run` stream like any other run failure; the runner
  submits that to the server, which shows it on the task as a failed run. The
  message tells the user to reset the task's sandbox, which replaces the
  driver. See the `Run` stream section below for how the runner catches this
  before the run starts.
- **Web UI**: on a `FailedPrecondition` carrying `ClientTooOld`, the transport
  shows a persistent banner, "gritz has been updated. Reload to continue.",
  with a reload button. A stale tab is the only way the web UI can be too old,
  since the server embeds it.

### Relation to #1927: the `Run` stream

#1927 asks the same question of the runner-to-driver `Run` stream: a sandbox
can run a driver older than the runner talking to it. The two checks share
the mechanism but keep **separate counters**:

```go
package compat

// DriverLevel is the driver.v1 Run stream revision this build speaks.
const DriverLevel = 1

// MinDriverLevel is the oldest DriverLevel the runner and driver accept from
// each other.
const MinDriverLevel = 1
```

One counter for both would mean that every breaking change to the gritz.v1
API, even one only the CLI calls, also declares every existing sandbox
incompatible. Upgrading a CLI or a runner is cheap; replacing a sandbox's
driver means resetting the sandbox and losing its workspace. The counters
should move only when their own protocol breaks.

What is shared: the `compat` package, the `TooOldError` type and message
shape, and the rule that levels are bumped by hand in the breaking PR. #1927
then adds, as its own slice:

- `RunRequest`'s first message (the one carrying `spec`) gains
  `int32 driver_level`; the driver rejects a runner below `MinDriverLevel`
  with `FailedPrecondition`, as #1927 proposes.
- `Hello` gains `int32 driver_level` and `int32 api_level`. The runner checks
  both against its own `MinDriverLevel` and `MinAPILevel`: since runner and
  server ship together, the runner's `MinAPILevel` is the server's. A driver
  below either fails the run before it starts, with "this sandbox's driver
  (v5.4.0) is too old for this runner: reset the task's sandbox", instead of
  the run failing on its first log shipment. `Hello` also gains
  `string version` for that message.

The `Run` stream carries levels in its messages rather than in
`Gritz-API-Level`-style headers because the check runs in both directions, and
`Hello` is the only place the driver can tell the runner anything.

### API

```go
package compat // github.com/gritzapp/gritz/internal/compat (new)

// APILevel is the gritz.v1 API revision this build speaks.
const APILevel = 1

// MinAPILevel is the oldest APILevel the server accepts.
const MinAPILevel = 1

// DriverLevel and MinDriverLevel are added by the #1927 slice.

// Header is the request header carrying the client's APILevel.
const Header = "Gritz-API-Level"

// MinHeader is the response header a plain-HTTP rejection carries.
const MinHeader = "Gritz-Min-API-Level"

// TooOldError reports that the server rejected this client's API level.
type TooOldError struct{ Detail *gritzv1.ClientTooOld; Server string }

// Error returns the upgrade message.
func (e *TooOldError) Error() string

// UserAgent returns the User-Agent for component, e.g. "gritz/v5.6.0 (cli)".
func UserAgent(component string) string

// ServerInterceptor rejects Connect requests below MinAPILevel.
func ServerInterceptor() connect.Interceptor

// Middleware rejects plain-HTTP requests below MinAPILevel.
func Middleware() func(http.Handler) http.Handler
```

```go
package gritzclient // github.com/gritzapp/gritz/internal/gritzclient

// Options configures the gritz client.
type Options struct {
	// ...
	// Component names the client in the User-Agent. // new
	Component string
	// OnTooOld is called with every TooOldError the client returns. // new
	OnTooOld func(error)
}

// NotificationClientOptions configures the notification stream.
type NotificationClientOptions struct {
	// ...
	// Component names the client in the User-Agent. // new
	Component string
}

// Transport sets the auth, client-id and version headers on every request.
type Transport struct{ ... } // renamed from AuthTransport; Source may be nil
```

**How it fits:** `server.Handler` installs `compat.ServerInterceptor()` on the
Connect handler and `compat.Middleware()` on `/events` and the shell legs.
Every `gritzclient.New` and `NewNotificationClient` call site passes its
`Component`; `gritzclient` sets the headers and maps rejections to
`*compat.TooOldError`. `cmd/gritz/main.go` prints it with upgrade
instructions; `gritz runner` passes an `OnTooOld` that cancels its context.

### Raising the minimum

The PR that breaks the gritz.v1 API bumps `APILevel` and `MinAPILevel` in
`internal/compat`, and says so in its description. What counts as breaking:
removing or renaming an RPC or field, changing a field's meaning, or newly
requiring a field. Adding RPCs or optional fields does not.

The release does nothing extra. Once it is deployed, every older client is
rejected; the server, runners (redeployed with it) and new sandboxes are on
the new level.

There is no flag. An operator lowering the minimum would only trade the clear
error for the confusing one this proposal removes, and there is one
deployment. If a breaking change turns out to need a grace period, the answer
is to make it additive first, which is a code decision reviewed in a PR.

## Implementation Plan

1. **`compat` package and server check** — Delivers: `internal/compat` with
   `APILevel = 1`, `MinAPILevel = 1`, the header names, `ClientTooOld` in
   `gritz.proto`, `ServerInterceptor` and `Middleware`, installed in
   `server.Handler`. Header-less requests all pass (the `connect-go/` rule
   comes in slice 4), so nothing is rejected yet. Depends on: nothing.
   Verifiable by: unit tests of the interceptor and middleware for a low, an
   equal, a missing and a malformed header; existing e2e tests stay green.
2. **Go clients send the headers** — Delivers: `gritzclient.Transport` with
   `Component`, setting `Gritz-API-Level` and `User-Agent`; every call site
   (CLI, `gritz mcp`, `gritz notify`, runner, driver, in-sandbox tools) passes
   its component; the server logs the `User-Agent` on requests it rejects.
   Depends on: (1). Verifiable by: a `gritzclient` test asserting both
   headers; an e2e test with a server whose `MinAPILevel` is raised in the
   test seeing a `FailedPrecondition`.
3. **Clients surface the rejection** — Delivers: `TooOldError` mapping in
   `gritzclient` and `NotificationClient`; the CLI's upgrade message in
   `main`; `gritz notify` and `gritz mcp`'s stream stopping instead of
   retrying; the runner's `OnTooOld` exit. Depends on: (2). Verifiable by: e2e
   tests against a server with a raised minimum: the CLI prints the message
   and exits 1, the runner exits with the error logged, `NotificationClient.Run`
   returns without retrying.
4. **Reject header-less gritz binaries** — Delivers: the `connect-go/` (and
   plain-HTTP equivalent) rule treating header-less gritz binaries as level 0.
   Ships one release after (2), so the deployed runners and the CLI people
   use already send the header. Depends on: (2). Verifiable by: interceptor
   tests for a header-less request with and without a `connect-go/`
   `User-Agent`; a raw `curl` to the Connect API still succeeding.
5. **Web UI** — Delivers: `webui/src/gen/compat.ts` generated from the Go
   constant, the header from `transport.ts`, and the reload banner on
   `ClientTooOld`. Depends on: (1). Verifiable by: a transport unit test for
   the header and the banner; in the dev stack, raising `MinAPILevel` and
   restarting the server shows the banner in an open tab.
6. **`Run` stream levels (#1927)** — Delivers: `DriverLevel` and
   `MinDriverLevel`; `driver_level` in the first `RunRequest` and in `Hello`,
   plus `api_level` and `version` in `Hello`; the driver rejecting an old
   runner and the runner failing a run whose driver is too old with the reset
   message. Depends on: (1). Verifiable by: driverserver and taskrunner tests
   with mismatched levels; an e2e test with a fake driver reporting a low
   level.
7. **Docs** — Delivers: the upgrade error in `using/cli` and
   `operators/runner` (what a rejected runner logs and does), and the bump
   rule in `CLAUDE.md`. Depends on: (3), (6). Verifiable by: `pnpm build` in
   `docs/`.

## Trade-offs

**Release version instead of a level.** The original idea: clients send
`version.String()` and the server compares it with a minimum semver. It reads
naturally in an error ("v5.4.0 is older than v5.7.0"), and the level design
keeps that by putting both versions in the message. It loses on dev builds,
which carry a commit hash, not a version: they would need an exemption, and
an exempt dev build is exactly the stale-binary case #1927 came from. It also
loses on release-please: the breaking PR can't know which version it ships
in, so the minimum would be set either by guess or after the release, when
the window has already passed.

**A protocol-wide check per RPC.** The server could record the level each RPC
last broke at and reject only calls to those RPCs. This avoids rejecting a
driver for a break in an RPC only the CLI calls. The separate driver counter
already covers the case where over-rejection is costly (sandboxes), and the
remaining over-rejection (a CLI that would have worked) costs one upgrade.
Not worth a per-RPC table.

**Requiring the header everywhere.** Simpler rule, but it breaks the public
API for the n8n node and scripts, and the web UI's `EventSource`. Header-less
requests from non-gritz callers are not the problem being solved.

**A flag for the minimum.** Gives an operator a way to let old clients in
during an incident, at the cost of the confusing errors returning. One
deployment, server and runner ship together, and a lower minimum doesn't make
an incompatible client work: no flag.

**`Ping` handshake at client startup.** Clients could call `Ping` and compare
themselves. This misses long-running clients when the server is upgraded
under them (the runner, `gritz mcp`, `gritz notify`, drivers), and puts the
policy in every client instead of one server interceptor.

## Open Questions

- **Header-less plain-HTTP requests.** For `/events` the old runner and
  `gritz notify` send `Go-http-client/1.1`, which other Go programs also send;
  the shell legs' WebSocket client has its own agent. Rejecting those is
  riskier than the `connect-go/` rule. Either accept them (old binaries will
  fail on their next Connect call anyway, which they all make) or reject
  them. Leaning towards accepting.
- **`gritz mcp` on rejection.** Keep serving with every tool returning the
  error (proposed), or exit so the host shows the process as failed?
- **A dedicated `gritz upgrade` command** would make the CLI's message one
  command instead of two alternatives. Out of scope here, but it would change
  the message.
