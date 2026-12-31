---
title: "LISTEN/NOTIFY pubsub"
description: "The notification pubsub is in-process, so a notification published on one server replica never reaches subscribers connected to another."
---

Issue: https://github.com/gritzapp/gritz/issues/1512

## Problem

Change notifications go through `pubsub.LocalPubSub`
([`internal/server/pubsub/local.go`](https://github.com/gritzapp/gritz/blob/master/internal/server/pubsub/local.go)),
an in-memory fan-out of Go channels keyed by org ID. `pubsub.Module` provides
it as both the `Publisher` and the `Subscriber`:

- **Publishers** are `taskservice.Service`, which publishes the notifications
  queued in a transaction once it commits (`InTx`), and `apiserver.Server`
  (agents, keys, workspaces, events, orgs). Both skip a notification with
  `Ignore` set before calling `Publish`. The event router, the scheduler and the
  archiver publish through `taskservice`.
- **Subscribers** are the `/events` SSE handler (`notifyserver`), and through it
  the runner (waking on `for_runner` work), the web UI (`useOrgSSE`),
  `gritz notify` and the MCP channel bridge.

Everything else the server does already works across replicas: webhook routing,
the scheduler and the archiver run as River jobs in Postgres, and web UI
sessions are stored in Postgres "so they … work on every replica"
(`operators/server`). The pubsub is the piece that doesn't. With two replicas
behind a load balancer, a mutation served by replica A never reaches a runner
or browser whose SSE stream is held by replica B: the runner falls back to its
poll interval and the web UI goes stale until something else refetches. That
rules out running more than one replica, and it bites today: dokku's
zero-downtime deploys run the old and the new container side by side until the
old one is retired, and during that window a notification published on one is
lost to the SSE streams held by the other.

The server already depends on Postgres, and Postgres `LISTEN`/`NOTIFY` is a
cross-session pub/sub bus: any session can `NOTIFY` a channel and every session
`LISTEN`ing on it receives the payload. That removes the constraint without new
infrastructure.

The shell relay registry (`shellserver.Registry`) is also in-memory and
documented as single-instance: the driver leg and the attach leg of a
`gritz shell` must reach the same server. Cross-replica `gritz shell` stays
unsupported and is out of scope for this proposal, so the server still runs as
one replica in steady state. This change still pays off now, because it makes
the deploy overlap above deliver notifications across both containers.

## Design

### Interfaces stay

`pubsub.Publisher` and `pubsub.Subscriber` are unchanged, and so are every
publisher, `notifyserver`, and every client. Only the implementation
`pubsub.Module` provides changes.

### `PostgresPubSub`

A new `pubsub.PostgresPubSub` layers Postgres transport over the existing
in-process fan-out:

- **Local delivery** stays `LocalPubSub`: its per-org buffered channels, the
  slow-subscriber drop and the context cleanup are reused as they are.
  `PostgresPubSub.Subscribe` delegates to it.
- **Transport** is one global channel, `gritz_notify`, whose payload is the
  JSON-encoded `model.Notification`. The type already has `json` tags, carries
  `OrgID`, and leaves out `Ignore` (`json:"-"`), which publishers have already
  acted on.

#### Publish

`Publish` marshals the notification and runs
`SELECT pg_notify('gritz_notify', $1)` on the server's `*pgxpool.Pool`. It does
not deliver locally: the publishing replica receives the notification through
its own `LISTEN` like every other replica, so there is one delivery path.

Both publishers call `Publish` after their transaction has committed, so the
`NOTIFY` runs outside any transaction and is sent immediately.

Postgres rejects a payload over 8000 bytes. Every field of `model.Notification`
is small except `ChannelMessage`, which embeds an event's description in the
event router's "Task N created by agent …" line. `Publish` truncates
`ChannelMessage` so the encoded payload fits; it is a human-readable line for
the channel bridge, and nothing parses it.

#### Listen

`LISTEN` needs a connection that stays the same and isn't handed to other
queries, so `PostgresPubSub` opens a dedicated `*pgx.Conn` with
`pgx.ConnectConfig` on a copy of the pool's `ConnConfig` (same DSN, same
OpenTelemetry tracer, not counted against the pool), runs `LISTEN gritz_notify`,
and loops on `WaitForNotification`. Each payload is decoded and handed to
`LocalPubSub.Publish`, which fans it out to this replica's subscribers of the
org exactly as today. A payload that fails to decode is logged and dropped.

Start opens the connection and issues `LISTEN` before returning, so a replica
that can't listen fails to start rather than serving SSE streams that never
receive anything.

#### A listen gap ends every subscription

When `WaitForNotification` fails, the connection is gone and notifications sent
until a new `LISTEN` is in place are lost. Rather than hide the gap,
`PostgresPubSub` ends every local subscription (`LocalPubSub.CloseAll`) and then
reconnects with capped exponential backoff.

Closing the channels turns the gap into an SSE reconnect, which every client
already handles as a resync:

- the web UI invalidates its queries on reconnect (`handleReconnect`);
- the runner's notification client calls its handler on the `ready` event the
  new stream starts with, which wakes the task manager to reconcile;
- `gritz notify` and the channel bridge resubscribe.

A client that reconnects while the listener is still down gets a stream on a
replica that isn't listening yet. To avoid that, `Subscribe` returns an error
while the listener is down, and the SSE handler already answers that with
`500 subscribe failed`, so the client retries with its own backoff.

The SSE handler reads `case n := <-ch` without checking for a closed channel;
it changes to `case n, ok := <-ch` and returns when `!ok`, ending the response.

`/healthz` is unchanged and doesn't look at the listener. A replica whose
listener is down refuses subscriptions until it is back, and clients retry, so
there is nothing for a health check to add.

#### Metrics

`PostgresPubSub` registers two counters on the global meter
(`otel.Meter("github.com/gritzapp/gritz/internal/server/pubsub")`, the pattern
`shellserver` uses), so delivery gaps are visible:

- `gritz.pubsub.listener_reconnects` (`{reconnect}`): incremented each time the
  listener re-establishes `LISTEN` after its connection failed.
- `gritz.pubsub.truncated_payloads` (`{notification}`): incremented each time
  `Publish` truncates a `ChannelMessage` to fit the payload limit.

As in `shellserver`, failing to register a counter is logged, not fatal.

### API

```go
package pubsub // github.com/gritzapp/gritz/internal/server/pubsub

// Channel is the Postgres channel notifications are sent on.
const Channel = "gritz_notify" // new

// Params are NewPostgresPubSub's dependencies.
type Params struct { // new
	fx.In

	// Lifecycle starts and stops the listener.
	Lifecycle fx.Lifecycle
	Pool      *pgxpool.Pool
	Log       *slog.Logger `optional:"true"`
}

// PostgresPubSub delivers notifications to subscribers on every server replica
// over Postgres LISTEN/NOTIFY.
type PostgresPubSub struct{ ... } // new

// NewPostgresPubSub returns a PostgresPubSub on the pool, and appends starting
// and stopping its listener to the Lifecycle.
func NewPostgresPubSub(params Params) *PostgresPubSub // new

// Publish sends n to the subscribers of its org on every replica.
func (ps *PostgresPubSub) Publish(ctx context.Context, n model.Notification) error // new

// Subscribe subscribes to this replica's notifications for the org; it fails
// while the listener is reconnecting.
func (ps *PostgresPubSub) Subscribe(ctx context.Context, orgID int64) (<-chan model.Notification, func(), error) // new

// CloseAll ends every current subscription, closing its channel.
func (ps *LocalPubSub) CloseAll() // new
```

**How it fits:** `pubsub.Module` provides `NewPostgresPubSub` as the
`Publisher` and the `Subscriber` instead of `NewLocalPubSub`, taking the pool
from `store.Module`. `taskservice`, `apiserver` and `notifyserver` take the same
interfaces they take today. `LocalPubSub` stays: it is `PostgresPubSub`'s local
fan-out, and the pubsub unit tests keep using it.

The e2e harness (`internal/e2e/harness`) includes `pubsub.Module` and runs
against the test Postgres, so it exercises the Postgres path. Test processes
share that database; each `PostgresPubSub` receives every test's notifications,
but `LocalPubSub` only delivers them to subscribers of the same org, and orgs
are unique per test. If that turns out noisy, the channel name gets the same
per-process suffix the River queues use (`jobqueue`'s queue names).

## Implementation Plan

1. **`LocalPubSub.CloseAll` and the SSE closed-channel exit** — Delivers:
   `CloseAll`, and `notifyserver`'s SSE handler returning when its channel is
   closed. Depends on: nothing. Verifiable by: a `LocalPubSub` unit test that
   `CloseAll` closes every subscriber's channel and leaves later subscriptions
   working, and an SSE handler test that the response ends when the
   subscription closes.

2. **`PostgresPubSub`** — Delivers: `NewPostgresPubSub`, `Publish` with the
   payload truncation, the dedicated listen connection feeding `LocalPubSub`,
   reconnect with backoff, `CloseAll` on a gap, `Subscribe` failing while
   down, and the `gritz.pubsub.listener_reconnects` and
   `gritz.pubsub.truncated_payloads` counters. Not wired in. Depends on: (1). Verifiable by: tests against the test
   Postgres: a notification published through one `PostgresPubSub` reaches a
   subscriber of a second instance on the same database; terminating the
   listener's backend (`pg_terminate_backend`) closes subscriptions, and
   delivery resumes after reconnect and the reconnect counter is incremented;
   an oversized `ChannelMessage` is truncated and delivered, and the
   truncation counter is incremented.

3. **Wire it in** — Delivers: `pubsub.Module` provides `PostgresPubSub`.
   Depends on: (2). Verifiable by: the e2e suite, which subscribes to `/events`
   and asserts on notifications, passes unchanged; locally, a mutation still
   wakes the dev runner and updates the web UI.

4. **Operator docs** — Delivers: `operators/server` notes, beside `--db`,
   that the server holds one long-lived connection that `LISTEN`s, so the
   connection string must reach Postgres directly or through a pooler in
   session mode (not PgBouncer's transaction mode). It keeps describing one
   server: the shell relay still needs a single replica. No operator page
   covers metrics, so the counters get no page. Depends on: (3). Verifiable by:
   `cd docs && pnpm build`. Dropped as not needed (#2722).

## Trade-offs

- **Latency.** Every notification now takes a `NOTIFY` and a `LISTEN` delivery
  instead of a channel send: milliseconds, for human-facing invalidation
  signals.
- **Ordering.** Publishes go through whichever pool connection is free, so two
  notifications published back to back from different connections may arrive in
  either order. Consumers treat a notification as "refetch this", so order
  doesn't matter to them; today's in-process bus gives no stronger promise
  across goroutines either.
- **A new failure mode.** The listen connection can drop, which the in-memory
  bus couldn't. Ending subscriptions on a gap turns it into the reconnect every
  client already handles, instead of silently missed notifications.
- **Self-delivery through Postgres.** Publishing locally as well as notifying
  would save the round trip on the publishing replica but deliver twice, or need
  an origin ID to drop the echo. One path is simpler.

Alternatives considered:

- **An external broker (Redis, NATS).** Solves the same problem with another
  piece of infrastructure to run and secure. Postgres is already required.
- **Per-org channels (`LISTEN gritz_notify_<org>`).** Saves decoding
  notifications for orgs with no local subscriber, at the cost of dynamic
  `LISTEN`/`UNLISTEN` as subscribers come and go on a single connection. At
  current volume one channel is simpler.
- **Store and forward.** Writing notifications to a table and notifying only the
  row ID lifts the 8000-byte limit and allows replay after a gap. Nothing needs
  replay (clients resync on reconnect), and truncating `ChannelMessage` keeps
  every payload under the limit.
- **River's own LISTEN connection.** River already listens on Postgres for job
  wake-ups, but its notifier isn't a public API for arbitrary channels.
