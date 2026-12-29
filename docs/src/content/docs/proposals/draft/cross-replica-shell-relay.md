---
title: "Cross-replica shell relay"
description: "The gritz shell rendezvous registry is in-memory, so both legs of a session must reach the one server replica that opened it."
---

Issue: https://github.com/gritzapp/gritz/issues/2724

## Problem

`gritz shell` is a rendezvous on the server
([driver reverse shell](/proposals/implemented/driver-reverse-shell/)):

1. `OpenShell` (`internal/server/apiserver/shell.go`) mints a session id, seeds
   it in `shellserver.Registry`, and in the same transaction sets the task's
   `shell_session` and starts it.
2. The re-spawned driver reads `shell_session` and dials
   `GET /shell/driver?session=<id>`.
3. The operator's terminal (the CLI or the web UI) dials
   `GET /shell/attach?session=<id>`.
4. The registry's `shellrelay.Session` pumps frames between the two legs until
   one drops. Its `OnClose` hook then clears `shell_session`, so the task's next
   start runs the agent.

The registry is a map in the server process. The package comment in
[`shellserver.go`](https://github.com/gritzapp/gritz/blob/master/internal/server/shellserver/shellserver.go)
says it "assumes a single server instance". Both legs must land on the
replica that served `OpenShell`. A leg that lands anywhere else gets
`404 unknown session`, and the shell never establishes.

[LISTEN/NOTIFY pubsub](/proposals/draft/listen-notify-pubsub/) removes the
other in-process piece and leaves this one explicitly out of scope. Once both
are done, nothing else stops the server from running as several replicas.

It also matters today. Production is one dokku container behind dokku's nginx.
Zero-downtime deploys start the new container, switch nginx's upstream to it
once its checks pass, and stop the old container after the retire wait
(`DOKKU_WAIT_TO_RETIRE`). In that window:

- A session opened on the old container just before the switch can't be joined
  by a leg that dials after it. The driver takes seconds to boot, so its leg
  usually dials after the switch, and nginx sends it to the new container.
- When the old container stops, its sessions die without cleanup.
  `Registry.Close` exists but nothing calls it on shutdown, and
  `http.Server.Shutdown` doesn't track hijacked WebSocket connections. The
  process exits, `OnClose` never runs, and the task keeps its `shell_session`.
  Its next start serves a shell instead of running the agent, and that driver
  then fails to dial a session that no longer exists.

## Design

### Options

| | Sticky routing at the proxy | Forward to the owner recorded in Postgres | Relay bytes through Postgres | External broker |
| --- | --- | --- | --- | --- |
| How | nginx hashes `$arg_session`, so both legs reach the same replica, which creates the session when the first leg arrives | `OpenShell` records the replica that holds the session; a leg that lands elsewhere is reverse-proxied to that replica | Each replica relays its local leg's frames to the other over `NOTIFY` or a table | Same as Postgres, over Redis or NATS |
| New infrastructure | None, but every deployment has to set up its proxy for it | None | None | A broker |
| Deploy overlap | Breaks: the upstream set changes between the two legs, so they hash to different containers | Works: the new container forwards to the old one until it is retired | Works | Works |
| Fit | Correctness depends on proxy config gritz doesn't own | Builds on Postgres and `httputil.ReverseProxy`; `shellrelay` is unchanged | `NOTIFY` caps payloads at 8000 bytes and frames go up to `shellwire.ReadLimit` (1 MiB), so every frame would need chunking. Interactive keystrokes and bursty PTY output would go through Postgres's single notification queue, or into the WAL for a table | Adds infrastructure for a debug feature |

**Choice: forward to the owner.** One replica relays each session as it does
today. A small Postgres table records which one. A leg that reaches another
replica is proxied there in a single hop, with its original headers, so the
owner authenticates and authorizes it exactly as it does now. The relay, the
wire protocol, the driver and the clients don't change.

### Ownership in Postgres

```sql
-- migrate:up

-- Live gritz shell rendezvous sessions and the server replica relaying each.
-- owner is the replica's peer URL. The owner refreshes heartbeat_at while it
-- holds the session; a row whose heartbeat stops is reaped.
CREATE TABLE shell_sessions (
    id text PRIMARY KEY,
    org_id bigint NOT NULL,
    owner text NOT NULL,
    heartbeat_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX shell_sessions_heartbeat_at ON shell_sessions (heartbeat_at);

-- migrate:down

DROP TABLE shell_sessions;
```

The row is separate from the task's `shell_session` column on purpose. The
owner is a server-internal address, and `model.Task` and the proto `Task` are
returned by `GetTask`. Both writes still happen in one transaction:

- `taskservice.Tx.OpenShell` takes the owner and inserts the row alongside
  setting `shell_session`. If the transaction rolls back, neither exists. The
  in-memory session hits its establishment timeout as it does today.
- `taskservice.Tx.ClearShellSession` (called from `OnClose`, and by the reaper
  below) clears `shell_session` and deletes the row.

### Peer URL

Each replica needs an address the other replicas can reach. A new server flag
`--peer-url` / `GRITZ_PEER_URL` sets it. When it's empty, the server uses
`http://<ip>:<port>`, where `<ip>` is the first non-loopback IPv4 address of
its interfaces and `<port>` comes from `--addr`. Under dokku, each container
has its own address on the Docker bridge, and nginx already proxies to those
addresses, so the default works. A single-replica deployment never forwards and
doesn't need to set anything.

The hop is plain HTTP on the private network, the same trust boundary as the
nginx-to-container hop today. It carries the leg's original `Authorization` or
`Cookie` header.

### Leg handlers

`DriverHandler` and `AttachHandler` keep their current body for a session in
the local registry. They gain one branch, before the `404`, for a session
that isn't local:

1. If the request carries `Gritz-Shell-Forwarded`, answer `404 unknown session`.
   A forwarded leg is never forwarded again, so a stale row can't cause a loop.
2. Look up the row with `Directory.Owner`. If there's no row, or the owner is
   this replica's own peer URL (a row left by an earlier process at the same
   address), answer `404 unknown session`.
3. Otherwise, reverse-proxy the request to the owner with
   `httputil.ReverseProxy`, which handles the WebSocket upgrade. The proxy:
   - sets `Gritz-Shell-Forwarded: 1`;
   - keeps the incoming `Host`, so `websocket.Accept`'s origin check on the
     owner compares the browser's `Origin` to the public host rather than to
     the peer address;
   - answers `404 unknown session` if it can't reach the owner (`ErrorHandler`).
     An unreachable owner means a dead session, and the reaper clears it.

The owner then runs the unchanged checks: the task-scope check on the driver
leg, and org membership on the attach leg (including the cookie `OrgResolver`
path, since auth sessions live in Postgres). It answers a caller in the wrong
org with the same `404 unknown session`, and the proxy passes that through. So
a non-owner replica leaks session existence no more than the owner does. The
route middleware (`RequireAuth`, `CheckAuth`) runs on both hops, and both
replicas share the auth config, so it gives the same answer on each.

After the upgrade, the proxy copies bytes until either side closes. Idle and
establishment timeouts stay on the owner's `shellrelay.Session`. When the
owner tears the session down, it closes its end, and the proxy closes the
client's end.

### Heartbeat and reaper

A replica that dies without running `OnClose` (SIGKILL after the stop timeout,
OOM, a crash) leaves a `shell_sessions` row and a task `shell_session` behind.
To clean these up:

- The `Registry` runs a loop every `DefaultHeartbeatInterval` (30s) that calls
  `Directory.Touch` with the ids of its live sessions. That is one `UPDATE …
  WHERE owner = $1 AND id = ANY($2)`, and nothing at all when it holds no
  sessions.
- A new `shellreaper` package runs as a River periodic job every minute, like
  `sessionsweeper`. It lists rows whose `heartbeat_at` is older than
  `StaleAfter` (2 minutes) and calls `taskservice.Tx.ClearShellSession` for
  each.

Only crashed owners have stale rows. A live owner's rows are refreshed, and a
graceful stop deletes them through `OnClose`. If an owner can't write to
Postgres for two minutes, its live session loses its row. That session is
already established, so the only effect is that `shell_session` is cleared
early, and the task's next start runs the agent, which is what it would do
after the session ended anyway.

### Retiring a replica

A session's legs live on its owner's TCP connections, and the PTY lives in a
driver whose only link is the driver leg. A session can't move between
replicas. When its owner goes away, the session ends, and this design makes it
end cleanly.

`HTTPModule`'s `OnStop` calls `Registry.Close` after `httpServer.Shutdown`.
`HTTPModule` is listed last, so it stops first, while the database pool is
still open. `Close` tears down every session and returns once each one's
`OnClose` has run, so `shell_session` is cleared and the row deleted before
the process exits. For each torn-down session:

- the driver's `shell.Serve` sees its WebSocket close, the shell is killed, the
  run ends, and the task goes back to a terminal status with the preserved disk;
- the CLI's `Attach` returns `shell session ended`, and the web UI's
  `ShellSessions` leaves the connected phase;
- the operator runs `gritz shell` again, and the new session is opened, owned
  and relayed by a live replica.

A dokku deploy with one replica goes like this:

| Phase | What happens to shells |
| --- | --- |
| New container starts, checks run | nginx still routes everything to the old container. It owns every session. |
| nginx switches to the new container | nginx's old workers keep established legs on the old container. New `OpenShell` calls are owned by the new container. A leg for a session the old container owns, such as a driver still booting, reaches the new container, which forwards it to the old one. The session establishes. |
| Retire wait elapses, old container gets SIGTERM | The old container closes its sessions cleanly, as above. The old container never proxies a leg: before the switch it owns every session, and after it nginx sends it no new legs. |
| Old container is killed before `Close` finishes | Its heartbeats stop, and the reaper clears its sessions within about three minutes. |

With several replicas, retiring any one ends only the sessions it owns. A leg
it was proxying to another owner drops when its process exits, and that owner
tears the session down as for any dropped leg.

### API

```go
package shellserver // github.com/gritzapp/gritz/internal/server/shellserver

// ForwardedHeader marks a leg that a replica forwarded to the session's owner.
const ForwardedHeader = "Gritz-Shell-Forwarded" // new

// DefaultHeartbeatInterval is how often the registry refreshes its sessions'
// ownership.
const DefaultHeartbeatInterval = 30 * time.Second // new

// Directory records which replica relays each session.
type Directory interface { // new
	// Owner returns the peer URL of the replica relaying session id, and false
	// if none does.
	Owner(ctx context.Context, id string) (string, bool, error)
	// Touch refreshes owner's heartbeat on the given sessions.
	Touch(ctx context.Context, owner string, ids []string) error
}

type Options struct {
	// ... existing fields ...

	// PeerURL is the URL other replicas reach this one at. Required.
	PeerURL string // new
	// Directory resolves sessions this replica doesn't hold. Required.
	Directory Directory // new
	// HeartbeatInterval <= 0 falls back to DefaultHeartbeatInterval.
	HeartbeatInterval time.Duration // new
}

// PeerURL returns the URL other replicas reach this one at.
func (r *Registry) PeerURL() string // new

// Close tears down every live session and returns once each one's OnClose has
// run.
func (r *Registry) Close() // changed: waits for OnClose, stops the heartbeat
```

```go
package model // github.com/gritzapp/gritz/internal/model

// ShellSession is a live shell rendezvous and the replica relaying it.
type ShellSession struct { // new
	ID          string
	OrgID       int64
	Owner       string
	HeartbeatAt time.Time
}
```

```go
package store // github.com/gritzapp/gritz/internal/store

// CreateShellSession inserts a shell session row.
func (s *Store) CreateShellSession(ctx context.Context, tx pgx.Tx, ss *model.ShellSession) error // new

// GetShellSession returns the shell session with id, or ErrNotFound.
func (s *Store) GetShellSession(ctx context.Context, tx pgx.Tx, id string) (*model.ShellSession, error) // new

// TouchShellSessions sets heartbeat_at to now on owner's sessions among ids.
func (s *Store) TouchShellSessions(ctx context.Context, tx pgx.Tx, owner string, ids []string) error // new

// DeleteShellSession deletes the shell session with id in orgID, if any.
func (s *Store) DeleteShellSession(ctx context.Context, tx pgx.Tx, id string, orgID int64) error // new

// ListStaleShellSessions returns up to limit sessions last refreshed before
// before.
func (s *Store) ListStaleShellSessions(ctx context.Context, tx pgx.Tx, before time.Time, limit int) ([]*model.ShellSession, error) // new
```

```go
package taskservice // github.com/gritzapp/gritz/internal/server/taskservice

// OpenShell starts a finished task with the given debug-shell session, relayed
// by owner.
func (tx *Tx) OpenShell(ctx context.Context, a Actor, ref Ref, session, owner string) error // changed: owner

// ClearShellSession clears a closed debug-shell session from the task in orgID
// that holds it and deletes its ownership record.
func (tx *Tx) ClearShellSession(ctx context.Context, session string, orgID int64) error // changed: deletes the row
```

```go
package shellreaper // github.com/gritzapp/gritz/internal/server/shellreaper

// Interval is how often a tick job is inserted.
const Interval = time.Minute

// StaleAfter is how long a session can go without a heartbeat before it is
// reaped.
const StaleAfter = 2 * time.Minute

// TickArgs is the periodic tick job's args: a job reaps every stale session.
type TickArgs struct{}

// Reaper clears shell sessions whose owner stopped heartbeating.
type Reaper struct{ ... }

// New returns a Reaper.
func New(params Params) *Reaper

// Work reaps stale shell sessions.
func (r *Reaper) Work(ctx context.Context, job *river.Job[TickArgs]) error

// PeriodicJob returns the tick job, inserted every Interval.
func (r *Reaper) PeriodicJob() *river.PeriodicJob

// Module registers the Reaper's worker and periodic job.
var Module fx.Option
```

```go
package server // github.com/gritzapp/gritz/internal/server

type Config struct {
	// ... existing fields ...

	// PeerURL is the URL other replicas reach this one at.
	PeerURL string // new
}

// DefaultPeerURL returns http://<first non-loopback IPv4>:<port of addr>.
func DefaultPeerURL(addr string) (string, error) // new
```

**How it fits:** `servercli` reads `--peer-url`, or fills it in with
`DefaultPeerURL`. `server.New` builds the `Registry` with that peer URL and a
`Directory` backed by `store.Store` (an unexported adapter beside
`storeauth.go`). `apiserver.OpenShell` passes `s.shells.PeerURL()` to
`tx.OpenShell`. `HTTPModule`'s `OnStop` calls `Registry.Close`. `shellreaper.Module`
joins the server's fx app next to `sessionsweeper.Module`.

## Implementation Plan

1. **Clean shutdown of shell sessions** — Delivers: `Registry.Close` waits for
   every session's `OnClose`, and `HTTPModule`'s `OnStop` calls it after
   `httpServer.Shutdown`. Depends on: nothing. Verifiable by: a registry test
   that `Close` returns only after `OnClose` has run for each live session.
   It also fixes today's deploys: the retired container clears its sessions'
   `shell_session`.

2. **`shell_sessions` table and store** — Delivers: the migration,
   `model.ShellSession`, and the store methods. Depends on: nothing.
   Verifiable by: store tests against the test Postgres covering create, get,
   touch (only the owner's rows), delete, and listing stale rows.

3. **Record ownership** — Delivers: `--peer-url` with `DefaultPeerURL`,
   `Options.PeerURL` and `Options.Directory`, `OpenShell` inserting the row in
   its transaction, `ClearShellSession` deleting it, and the heartbeat loop.
   Routing is unchanged. Depends on: (1), (2). Verifiable by: an apiserver test
   that `OpenShell` writes a row owned by the registry's peer URL and session
   teardown deletes it, and a registry test with a fake `Directory` that the
   heartbeat touches exactly the live sessions.

4. **Reaper** — Delivers: `shellreaper` and its module in the server app.
   Depends on: (3). Verifiable by: a test that a stale row is deleted and its
   task's `shell_session` cleared, while a fresh row is left alone.

5. **Forward legs to the owner** — Delivers: the non-local branch in
   `DriverHandler` and `AttachHandler` (the forwarded-header guard, the
   `Directory` lookup, `ReverseProxy` keeping `Host`, and `404` when the owner
   is unreachable), a `gritz.shell.forwarded_legs` counter, and an updated
   `shellserver` package comment. Depends on: (3). Verifiable by: an e2e test
   with two server instances on the test database: `OpenShell` on A, the
   driver leg on B and the attach leg on A, then both legs swapped, and the
   shell runs end to end. Plus tests that a forwarded request for an unknown
   session gets `404` without another hop, that a wrong-org attach through B
   gets the same `404` as one sent to A directly, and that a dead owner gets
   `404`.

6. **Operator docs** — Delivers: `operators/server` lists `--peer-url` and
   explains that replicas must reach each other on it. The proxy note under
   "Endpoints" no longer implies a single replica, and says that stopping a
   replica ends the `gritz shell` sessions it relays.
   `operators/debugging` says a shell ends when the server is redeployed and
   can be reopened. Depends on: (5). Verifiable by: `cd docs && pnpm build`.

## Trade-offs

- **Sessions don't survive their owner.** Every deploy ends the live shells on
  the retired replica. Keeping them alive would take a resumable protocol: the
  driver keeps the PTY and redials a new session, and the client redials too,
  with buffered output replayed. That changes the wire contract and the driver,
  for a debug shell that is reopened in seconds against the same preserved
  disk. The design leaves room for it later: the driver already owns the PTY,
  and the server only relays.
- **The owner is the replica that served `OpenShell`, not the one the first leg
  reaches.** If the first leg claimed ownership, a session opened on a
  container about to retire could move to the new one, but only if both legs
  dialed after the switch. It would also take the establishment timeout and the
  never-joined cleanup out of the in-memory `Session` and put them in Postgres
  and the reaper. Seeding where the RPC lands keeps the transaction atomic and
  `shellrelay` unchanged, and the cost is one dropped session in a rare race.
- **An extra hop.** A forwarded leg passes through two replicas. Shell traffic
  is interactive and low-volume, and the hop is on the private network.
- **An address per replica.** `--peer-url` is new configuration. The default
  covers container and pod networks, and only setups where replicas can't
  reach each other's interface addresses need to set it.
- **A heartbeat and a sweeper for crash cleanup.** Checking whether the owner
  is reachable only when a leg arrives would miss the case that matters: a
  task whose stale `shell_session` breaks its next start, with no leg ever
  coming. A per-session heartbeat costs one small `UPDATE` per replica every
  30s, and only while that replica holds sessions.

Rejected:

- **Sticky routing on `$arg_session`.** With lazy session creation, a consistent
  hash at nginx gets both legs to the same replica in steady state. But during
  a dokku deploy the upstream set changes between the two legs, and with N
  replicas, adding or removing one remaps sessions. It also makes correctness
  depend on proxy config in every deployment, which gritz doesn't own.
- **Relaying through Postgres.** See the table above: the 8000-byte `NOTIFY`
  limit against 1 MiB frames, and interactive traffic through Postgres's
  single notification queue or the WAL.
- **An external broker.** It works, but it's new infrastructure to run and
  secure, for a debug feature.
- **Redirecting the client to the owner.** Clients reach the server only
  through the public proxy, which can't address an individual replica.
- **Finding the owner over LISTEN/NOTIFY** ("who holds S?"). Possible once the
  pubsub listener exists, but it's a request/reply protocol with timeouts,
  where a row written in `OpenShell`'s transaction is one indexed read.

## Open Questions

- Should `--peer-url` default to the detected interface address, or be required
  when more than one replica runs? The detection is wrong on hosts with several
  interfaces where the first one isn't routable between replicas.
- Are 30s heartbeats and 2-minute staleness the right numbers? They trade
  write traffic against how long a crashed replica's tasks keep a stale
  `shell_session`.
