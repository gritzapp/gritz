---
title: Route events through a durable queue
description: Event routing writes inline in the request or tick that produced the event, so failures are handled with transactions and savepoints, a failed write is lost, and a producer that needs exactly-once has to route inside its own transaction.
---

Issue: https://github.com/gritzapp/gritz/issues/2601

Related:
[River as the server's job queue](https://github.com/gritzapp/gritz/pull/2214)
(issue [#2213](https://github.com/gritzapp/gritz/issues/2213), not merged),
[Schedules as an event source](/proposals/implemented/schedule-events/)
([#2534](https://github.com/gritzapp/gritz/issues/2534), parked on this), and
the `yield_to` race ([#2558](https://github.com/gritzapp/gritz/issues/2558)).

## Problem

An event is routed in the request or tick that produced it, and its failure
handling is done with transactions:

- **The webhook handlers route inline.** `githubserver`, `atlassianserver`,
  `pagerdutyserver` and `customserver` each call
  [`Router.Route`](https://github.com/gritzapp/gritz/blob/master/internal/server/eventrouter/eventrouter.go)
  inside the HTTP request. `Route` calls `Plan` (reads, no transaction) and
  then `Apply`, which gives each delivery and each task creation its own
  `taskservice.InTx` transaction. A step that fails is logged and skipped:
  the event is lost for that task, and nothing retries it.
- **Exactly-once needs one big transaction.** The scheduler fires inside its
  claim transaction, so a fire and its `next_run_at` advance commit together.
  To route a `schedule.fired` event there, the schedule-events proposal needed
  `Router.ApplyTx` and a savepoint per delivery and creation
  ([#2600](https://github.com/gritzapp/gritz/pull/2600)), so that one failing
  write doesn't abort the scheduler's transaction.
- **No dedupe.** A redelivered webhook (GitHub, Jira and PagerDuty all retry
  or redeliver) is routed again as a new event.
- **Outcome side effects are fire-and-forget.** `OnRouteOutcome` runs after
  `Apply` returns, and GitHub's reaction is a goroutine on a detached 10s
  context with no retry.
- **`yield_to` is check-then-write.** `Plan` reads claim holders outside any
  transaction and `create` writes the claim later, so two events on one
  resource can both create a task (#2558).

The decision already made: put events on a durable queue, River
(`github.com/riverqueue/river`). A producer enqueues its events, in its own
transaction when it needs exactly-once, and a worker routes them. Failures
are handled by the queue (retries, per-job isolation), not by larger
transactions or savepoints.

## Design

### What this needs from the River proposal

[PR #2214](https://github.com/gritzapp/gritz/pull/2214) evaluates River for
outbound webhooks and has the database-fit and operations findings. This
proposal relies on them and doesn't repeat them:

- **Edition and driver.** Open-source River on `riverpgxv5`, so `InsertTx`
  and `JobCompleteTx` take the store's own `pgx.Tx` (`taskservice.Tx.SQL()`,
  since the store moved to pgx in
  [#2604](https://github.com/gritzapp/gritz/pull/2604)).
- **Fetching.** With `riverpgxv5`, River uses `LISTEN`/`NOTIFY`: an insert
  notifies the queue (with `InsertTx`, when the transaction commits) and an
  idle client fetches at once, so pickup takes milliseconds. Polling remains
  only as a fallback. `LISTEN` needs a session-level connection, which the
  client's pool provides: production connects to Postgres directly, with no
  transaction pooler in between.
- **Migrations.** River's tables exported with `river migrate-get` into one
  dbmate migration.
- **Client setup.** The `internal/server/jobs` package (`jobs.Client`,
  `jobs.New`), its own untraced and capped pool, started and stopped by
  `gritz server` next to the archiver and the scheduler, and the
  `--jobs-workers` flag.
- **Operations.** Multiple replicas, leader election, shutdown, rescue,
  retention and River UI, as described there.

Those three pieces (migration, client wiring, operations) are the overlap.
They are slices 1 and 2 of the [Implementation Plan](#implementation-plan)
below and slices 2 and 3 of #2214's, and they are the same PRs: whichever
proposal is implemented first lands them, and the other starts from its
first slice of its own. Nothing in the outbound webhook design
(`webhook_endpoints`, `DeliveryWorker`, signing, the circuit breaker) is
needed here.

Two overlaps beyond the foundation:

- **GitHub reactions.** #2214 moves them onto a `GitHubReactionArgs` job,
  "inserted in the routing transaction". Today there is no single routing
  transaction; this proposal creates it. If #2214's reaction slice lands first,
  it inserts the job from `OnRouteOutcome` in a transaction of its own, and
  this proposal moves that insert into the routing job's transaction (see
  [Outcome hooks](#outcome-hooks)). If this one lands first, the reaction job
  is part of it and #2214 drops that slice.
- **Queues.** Events get their own `events` queue with its own `MaxWorkers`,
  beside #2214's `webhooks` queue, so a backlog of one never delays the other.

### What a job is

**One job is one producer call's events in one org.** A producer call is one
webhook request or one scheduler occurrence. The job routes them in order,
inside a single transaction that also completes the job:

```go
// RouteArgs routes a producer call's events in one org.
type RouteArgs struct {
	OrgID  int64              `json:"org_id" river:"unique"`
	Key    string             `json:"key" river:"unique"` // the sender's delivery ID, or ""
	Events []model.InputEvent `json:"events"`
}

func (RouteArgs) Kind() string { return "route_events" }
```

`Worker.Work` does, in one `taskservice.InTx`:

1. **Lock the resource.** `store.LockResource(tx, orgID, url)` takes
   `pg_advisory_xact_lock` on a hash of the org and the events' canonical URL
   (see [Ordering](#ordering-and-yield_to)).
2. **Route each event, in order.** `Router.Route` plans it (`Plan` now reads
   in the transaction, after the lock) and applies the plan: `Attach` for
   each delivery, `create` for each trigger match that doesn't yield.
3. **Run the outcome hooks** for the event's source (see
   [Outcome hooks](#outcome-hooks)), which insert follow-up jobs in the same
   transaction.
4. **Complete the job** with `river.JobCompleteTx` on the same transaction.

The transaction commits, and `InTx` publishes the queued notifications.

Steps 1 to 3 are one function, `Routing.RouteTx`, shared with the callers
that route inline (`TestEvent` fire and `FireSchedule`, see
[Inline routing](#inline-routing)). The worker adds only step 4.

**What a retry does.** Any error rolls the whole transaction back: no event
row, no task, no claim, no follow-up job, and the job is still `running`.
River records the error and schedules the next attempt. The retry re-plans
from scratch, against whatever has committed since, so it routes the event as
if it had arrived then. A job that keeps failing is discarded after
`MaxAttempts` and stays visible in River UI; it holds back nothing but its own
events in its own org.

- `MaxAttempts: 8` with River's default backoff (`attempt^4` seconds): the
  last attempt is about 80 minutes after the first. An event delivered later
  than that is worth less than a visible failure.
- `Timeout`: 30s. A route job is a handful of queries.

**Idempotency.** The writes and the job's completion commit together, so a job
is applied exactly once:

- A crash or error before commit leaves no writes and a job to retry.
- A commit leaves the writes and a completed job, which is never run again.
- If River rescues a job that is still running (a replica that stalled past
  `RescueStuckJobsAfter`), the two runs race to complete it.
  `JobCompleteTx` only completes a job that is still `running`, so the second
  run blocks on the first one's row lock and then fails to complete it, and
  its transaction rolls back. This has to be confirmed against
  `riverpgxv5` in slice 4.
- A redelivered webhook is deduplicated at insert: `RouteArgs` is unique by
  `(org_id, key)` when the producer has a delivery ID (see
  [Producers](#producers)). River's default unique states include
  `completed`, so a redelivery within the completed-job retention (24h) is
  dropped, and one after a discarded job is routed again. Producers without a
  delivery ID insert with no uniqueness.

**Deterministic skips don't fail the job.** Some writes fail for reasons a
retry won't change: the task was deleted between the plan and the write, the
agent was deleted, the task's state doesn't allow a wake. These have to be
detected before anything is written, because a failed statement aborts a
Postgres transaction:

- `Attach` loads and locks the task (`tx.load`, as the wake path already
  does) on the no-wake path too, so a deleted task is `ErrNotFound` instead of
  a foreign-key violation on `events`.
- `Create` already returns `ErrAgentDeleted` from `LockLiveAgent` before any
  write.
- `Router.Route` records `ErrNotFound`, `ErrAgentDeleted` and
  `ErrInvalidTransition` as a skipped step (zero `EventID` or `TaskID`, as
  `Apply` does for a failure today) and returns every other error.

### Why not one job per delivery or creation

The alternative is a routing job that plans and fans out one job per
delivery and per creation (River `InsertManyTx` plus `JobCompleteTx`), each
applying one write with its own `JobCompleteTx`. Each step is idempotent the
same way, and isolation is finer: a broken delivery to one task doesn't hold
back the others. It loses on everything else:

- **Ordering breaks.** Event B's routing job plans as soon as it runs, which
  can be before event A's creation job commits, so B isn't delivered to the
  task A creates. A Jira webhook that adds a label and assigns the issue
  (two events, one request) is routed in order today; fanned out, it isn't.
  Fixing that needs per-resource sequencing across job kinds, which open
  source River doesn't have (River Pro sequences do).
- **`yield_to` needs a re-check** in the creation job, under a lock, of what
  the routing job planned. That's the part of #2558's fix (#2592) that read as
  too complex.
- **Outcomes are scattered.** A GitHub reaction depends on whether any
  delivery woke or any creation created, which is now spread over several
  jobs.

With one transaction per producer call and org, the plan and its writes can't
disagree, and the cost is that one failing step retries the call's other
steps in that org with it. Steps that fail deterministically are skips (above),
so what's left is transient database errors and bugs, which a retry or a
visible discarded job handles.

### Producers

A producer calls `eventqueue.Enqueuer`. `Enqueue` resolves the orgs the events
reach and inserts one `RouteArgs` per org, in a transaction of its own;
`EnqueueTx` does the same in the caller's transaction:

- **Orgs.** `store.ListEventOrgs(tx, userID, orgs)` returns the orgs among
  `input.Orgs` and the actor's member orgs that have a live agent, the same
  set `ListAgentsForEvent` covers today. An org with no live agent has no
  unarchived task, so nothing routes there, and it gets no job.
- **One call, one resource.** Every event of one producer call has the same
  URL, actor and orgs: GitHub, PagerDuty and custom send one event per
  request, and Jira's several are about one issue. `Enqueue` panics
  otherwise, so a job takes one lock.
- **No URL, no job.** An event with an empty URL routes nowhere (the check in
  `Route` today), so `Enqueue` drops it.

| Producer | Today | With the queue | Key | Responds |
| --- | --- | --- | --- | --- |
| GitHub webhook | `Router.Route` per event, `200 processed` | `Enqueue` | `X-GitHub-Delivery` | `202 Accepted` |
| Jira webhook | `Router.Route` per event, `200 processed` | `Enqueue` | `X-Atlassian-Webhook-Identifier` | `202 Accepted` |
| PagerDuty webhook | `Router.Route`, `200 processed` | `Enqueue` | `X-Webhook-Id` (`pagerduty.WebhookIDHeader`) | `202 Accepted` |
| Custom webhook | `Router.Route`, `200 {"routed": n}` | `Enqueue` | none | `202 Accepted`, empty body |
| `TestEvent` fire | `Router.Plan` + `Router.Apply` | no queue: `Routing.Route` inline | n/a | the outcome |
| Scheduler (schedule-events) | `ApplyTx` in the claim transaction | `EnqueueTx` in the claim transaction | none | n/a |
| `FireSchedule` (schedule-events) | `Router.Route` | no queue: `Routing.Route` inline | n/a | the outcome |

Nothing else calls `Route`, `Apply` or `Plan`. `Plan` stays a read: the
`TestEvent` dry run calls it with a nil transaction.

**What the webhook handlers return.** Everything a handler can check
synchronously stays synchronous: signature, parsing, the org lookup,
custom-event schema validation (`400` for an unknown type or an undeclared
attribute), and the enqueue itself. A failure there is `4xx` or `5xx` as
today, and a `5xx` means nothing was enqueued, so the sender's retry is safe.
Once the jobs are inserted the handler returns `202 Accepted`: the event is
durable and will be routed. Routing failures no longer reach the sender, who
couldn't act on them anyway; they are River's retries.

- GitHub doesn't retry, so today a `500` from a routing error loses the event
  unless someone redelivers it by hand. Now the only `5xx` left is a failed
  enqueue.
- Jira and PagerDuty retry on non-2xx, and their delivery IDs are stable
  across retries, so a retry after a timed-out request that did enqueue is
  dropped as a duplicate.
- The custom webhook's `{"routed": n}` goes away: `n` isn't known until a
  worker routes the event. A sender that wants to know what an event did
  uses `TestEvent` (which reports it) or looks at the tasks. The
  `integrations/custom-events` and `reference/custom-event-envelope` pages
  change accordingly; per CLAUDE.md that docs PR follows the code.

### Inline routing

`TestEvent` fire and `FireSchedule` (schedule-events) answer with what the
router did: the task created, the event delivered. They don't enqueue. Each
calls `Routing.Route` for the caller's org, which runs `RouteTx` in a
`taskservice.InTx` of its own: `store.LockResource` on (org, URL),
`Router.Route`, and the same outcome hooks as the worker. The response is
built from the returned outcomes, as today, with `created_task_id` and
`event_id` set.

It is the same lock and the same code as the worker's, so a fired test event
is serialized with webhook-born events on its resource and routed exactly as
one, which is what
[test event injection](/proposals/implemented/test-event-injection/) asks of
fire mode ("no different from a webhook-born event"). What it doesn't get is
the queue's retries: an error rolls the transaction back and is returned to
the caller, who sees it and can fire again.

### Outcome hooks

`OnRouteOutcome` is replaced by hooks that run inside the routing job's
transaction, registered on the worker by event source:

```go
type OutcomeHook func(ctx context.Context, tx *taskservice.Tx, o eventrouter.RouteOutcome) error
```

A hook does no I/O beyond the transaction. Anything slow or external is a
follow-up job it inserts with `InsertTx`, so the follow-up exists exactly when
the routing committed, and has its own retries.

- **GitHub reactions.** `githubserver` registers a hook for source `github`
  that picks the reaction as `react` does today (🚀 when `Created()`, 👀 when
  `Woke()`) and inserts `GitHubReactionArgs{OrgID, NodeID, Content}`, unique
  by those fields. `ReactionWorker` mints the installation token and calls
  `addReaction`, with River's retries instead of a detached goroutine. This is
  #2214's reaction job; only the insert site is this proposal's.
- **Schedule run state.** `gritzevents` registers a hook for source `gritz`
  that writes the occurrence's `last_task_id` (see
  [below](#changes-to-schedules-as-an-event-source)).
- Jira, PagerDuty and custom register none, as their routers set no
  `OnRouteOutcome` today.

`InputEvent.Meta`, which only `react` reads, becomes `json.RawMessage`: job
args are JSON, and the hook of the source that set it decodes it.
`GitHubMeta` keeps `NodeID` and `InstallationID`; `AtlassianMeta` and
`PagerDutyMeta` are only read in their handlers and stop being set on the
event.

### Ordering and `yield_to`

**Events on one resource in one org are routed one at a time.** The job's
first statement is the advisory lock on (org, canonical URL), held until
commit. The router runs at `READ COMMITTED`, so the plan's reads, made after
the lock is granted, see everything the previous job on that resource
committed: the task it created, the link and claim it stamped, the event it
woke a task with.

- **Within a producer call** the order is exact: the events are one job and
  are routed in sequence, as the handlers do today.
- **Across producer calls** the order is the order the jobs take the lock,
  which is close to insertion order but not guaranteed: two workers can fetch
  two jobs together, and a retried job is routed after jobs inserted later.
  Today concurrent requests are unordered too. Strict per-resource FIFO would
  need River Pro sequences; nothing in routing depends on it.
- **Across resources** nothing is ordered, and jobs run in parallel up to the
  queue's `MaxWorkers`.

**`yield_to` (#2558).** The race was a claim check (`Plan`) and a claim write
(`create`) in different transactions with nothing holding the gap. In the
routing job both happen in one transaction, under a lock that every other
routing job on the resource also takes, so the second event plans after the
first event's claim has committed and yields to it. This is #2558's proposed
advisory lock, taken once per job instead of in `create`, and without the
re-check that made #2592 hard to read: the plan is made under the lock, so
there is nothing to re-check.

What it doesn't cover is #2558's open point: `CreateLink` stamps claims too,
without the lock. A task linking with a claiming kind while a trigger checks
the same resource is still a check-then-write gap. `CreateLink` could take
`LockResource`; this proposal leaves it to #2558, which is on hold.

The lock is per org because a job is per org. Two orgs sharing a GitHub
installation route the same PR independently, which is right: claims never
cross orgs.

### Changes to Schedules as an event source

[Schedules as an event source](/proposals/implemented/schedule-events/) (#2534) is
parked on this proposal. Its file is not edited here; these are the changes it
takes once this is accepted.

**Layer 1 goes away.** `Router.ApplyTx`, `taskservice.Tx.Savepoint` and the
savepoints (draft PR [#2600](https://github.com/gritzapp/gritz/pull/2600)) are
no longer needed: the scheduler doesn't route, it enqueues. #2600 closes
unmerged.

**"Exactly once" becomes:**

> The scheduler enqueues the occurrence's event inside its claim transaction:
> `fire` calls `eventqueue.EnqueueTx` with `ScheduleEvent(sched)` and then
> `AdvanceSchedule`, so the job and the `next_run_at` advance commit together,
> and a rolled-back tick leaves neither. The job then routes the event exactly
> once (see [What a job is](/proposals/draft/event-queue/#what-a-job-is)). A
> routing failure is the job's to retry, and never touches the tick, the
> schedule, or the other schedules in the batch.

`fire` no longer needs the router, the agent, or a savepoint. The scheduler's
`Options.Router` becomes `Options.Events *eventqueue.Enqueuer`, and its
`Store` loses `GetAgent` as planned there.

**`last_task_id`.** The scheduler can't know the task when it advances the
schedule: the task is created later, by the routing job. So:

- `AdvanceSchedule` sets `last_run_at` and `next_run_at` and clears
  `last_task_id`.
- The `gritz` outcome hook sets it. `ScheduleEvent` puts
  `{"schedule_id": id, "fired_at": last_run_at}` in the event's `Meta`. The
  hook updates the schedule only `WHERE id = $1 AND last_run_at = $2`, with
  the task the schedule's agent's trigger created, so an occurrence that is
  routed after the next one has fired doesn't overwrite it. The hook writes
  in the routing transaction, so `last_task_id` and the task commit together.
- Between the tick and the job's commit (the retry backoff while a job
  retries), the schedule shows a last run with no task. That's
  the same "no task created" state as an occurrence whose trigger yielded.
  Its open question 1 (what a skipped occurrence records) gets a natural home:
  the hook sees the whole outcome and can store more than the task ID.
- **Fire now** sets no `fired_at`, so the hook leaves the schedule alone,
  which matches "without touching its run state".

**Layer 4 ("Schedules emit")** depends on this proposal's worker (slice 4) and
the `gritz` outcome hook instead of its layer 1, and calls `EnqueueTx` instead
of `Plan` and `ApplyTx`. Its verification is unchanged, with the test draining
the queue.

**Layer 5 ("Fire now").** `FireSchedule` routes inline with `Routing.Route`,
like `TestEvent` fire (see [Inline routing](#inline-routing)), and answers
with `task_ids` from the outcomes. `FireScheduleResponse` is unchanged.

**Its API section** loses `ApplyTx`, and **its Trade-offs** lose "Route outside
the claim transaction" and "Fail the tick on any routing error": both were
about routing inside the tick, which no longer happens.

### API

```go
package eventqueue // github.com/gritzapp/gritz/internal/server/eventqueue (new)

// RouteArgs is one producer call's events, to be routed in one org.
type RouteArgs struct {
	OrgID  int64
	Key    string // the sender's delivery ID; "" for none
	Events []model.InputEvent
}

// Kind names the job kind.
func (RouteArgs) Kind() string

// InsertOpts puts route jobs on the events queue with their retry budget.
func (RouteArgs) InsertOpts() river.InsertOpts

// Enqueuer inserts route jobs.
type Enqueuer struct{ ... }

// NewEnqueuer returns an Enqueuer using st to resolve orgs and c to insert jobs.
func NewEnqueuer(st *store.Store, c *jobs.Client) *Enqueuer

// Enqueue inserts one route job per org the events reach, in its own transaction.
func (e *Enqueuer) Enqueue(ctx context.Context, key string, events []model.InputEvent) error

// EnqueueTx inserts one route job per org the events reach, in tx.
func (e *Enqueuer) EnqueueTx(ctx context.Context, tx pgx.Tx, key string, events []model.InputEvent) error

// OutcomeHook runs in the routing transaction for each routed event of its source.
type OutcomeHook func(ctx context.Context, tx *taskservice.Tx, o eventrouter.RouteOutcome) error

// Routing is the routing body shared by the worker and the inline callers.
type Routing struct{ ... }

// NewRouting returns a Routing routing with r, writing through tasks, and
// running hooks by event source.
func NewRouting(r *eventrouter.Router, tasks *taskservice.Service, hooks map[string]OutcomeHook) *Routing

// RouteTx locks the events' resource in orgID, routes them in order and runs
// the outcome hooks, in tx.
func (r *Routing) RouteTx(ctx context.Context, tx *taskservice.Tx, orgID int64, events []model.InputEvent) ([]eventrouter.RouteOutcome, error)

// Route runs RouteTx in a transaction of its own, for callers that need the
// outcomes synchronously (TestEvent fire, FireSchedule).
func (r *Routing) Route(ctx context.Context, orgID int64, events []model.InputEvent) ([]eventrouter.RouteOutcome, error)

// Worker routes RouteArgs jobs.
type Worker struct {
	river.WorkerDefaults[RouteArgs]
	// ...
}

// NewWorker returns a Worker routing with r.
func NewWorker(r *Routing) *Worker

// Work runs RouteTx and completes the job, in one transaction.
func (w *Worker) Work(ctx context.Context, job *river.Job[RouteArgs]) error

// Timeout caps each attempt.
func (w *Worker) Timeout(job *river.Job[RouteArgs]) time.Duration
```

```go
package eventrouter

// Router routes events in one org.
type Router struct {
	Log      *slog.Logger
	Store    *store.Store
	Registry *SchemaRegistry
	// Tasks *taskservice.Service              // removed: Route writes in the caller's tx
	// OnRouteOutcome func(...)                // removed: see eventqueue.OutcomeHook
}

// Plan routes the event in orgID without side effects, reading in tx (nil for none). // changed: one org, a tx
func (r *Router) Plan(ctx context.Context, tx pgx.Tx, orgID int64, input model.InputEvent) (*Plan, error)

// Route plans and applies each event in orgID inside tx, in order, and returns
// one outcome per event; the caller holds the resource lock. // changed
func (r *Router) Route(ctx context.Context, tx *taskservice.Tx, orgID int64, events []model.InputEvent) ([]RouteOutcome, error)

// func (r *Router) Apply(...) // removed: Route applies in the caller's tx
```

```go
package model

type InputEvent struct {
	// ...
	// Meta is source-defined data the router doesn't interpret, decoded by
	// that source's outcome hook. // changed: was any
	Meta json.RawMessage
}
```

```go
package store

// ListEventOrgs returns the orgs an event of userID in orgs reaches: those
// among orgs and userID's member orgs with a live agent. // new
func (s *Store) ListEventOrgs(ctx context.Context, tx pgx.Tx, userID string, orgs []int64) ([]int64, error)

// LockResource takes the transaction-scoped advisory lock of url in orgID. // new
func (s *Store) LockResource(ctx context.Context, tx pgx.Tx, orgID int64, url string) error
```

```go
package githubserver

// ReactionArgs adds one reaction to one GitHub node. // new (or #2214's GitHubReactionArgs)
type ReactionArgs struct{ ... }

// ReactionWorker adds reactions as the App's installation. // new
type ReactionWorker struct{ ... }

// OutcomeHook inserts the reaction a routed GitHub event earns. // new, replaces OnRouteOutcome
func (s *Server) OutcomeHook(ctx context.Context, tx *taskservice.Tx, o eventrouter.RouteOutcome) error

// WebhookHandler's Router field becomes Events *eventqueue.Enqueuer. // changed
```

The Jira, PagerDuty and custom `WebhookHandler`s change the same way:
`Router` becomes `Events *eventqueue.Enqueuer`.

**How it fits:** `gritz server` builds the `jobs.Client` (#2214), one
`eventrouter.Router`, one `eventqueue.Routing` (with the `github` and `gritz`
hooks), one `eventqueue.Enqueuer`, and registers `eventqueue.Worker` (on that
`Routing`) and `githubserver.ReactionWorker` on the client. The webhook
handlers call `Enqueue`, the scheduler `EnqueueTx` in its tick, `TestEvent`
fire and `FireSchedule` call `Routing.Route`, and the `TestEvent` dry run
calls `Router.Plan` directly.

No proto changes.

## Implementation Plan

Slices 1 and 2 are shared with #2214 and land once, from whichever proposal
goes first.

1. **River schema migration** (shared with #2214) — Delivers: River's tables
   in a dbmate migration exported with `river migrate-get`, and `schema.sql`.
   Depends on: nothing. Verifiable by: migrating up and down on the test
   database.
2. **River client wiring** (shared with #2214) — Delivers: `internal/server/jobs`,
   the untraced capped pool, start and stop in `gritz server`,
   `--jobs-workers`, the `events` queue config. No job kinds. Depends on: (1).
   Verifiable by: the server starts and stops cleanly; a `river_client` row
   appears.
3. **Transactional routing** — Delivers: `Router.Plan` on one org with a tx,
   `Router.Route(tx, org, events)`, `store.LockResource`,
   `store.ListEventOrgs`, `Attach` locking the task on the no-wake path, and
   the deterministic skips. The handlers and `TestEvent` call it through a
   temporary synchronous wrapper (one `InTx` per org, the old
   `OnRouteOutcome` after commit), which slice 6 deletes. `Router.Apply` goes.
   Until slice 5, a step that fails with a transient error drops the event in
   that org, where today it drops only that step; slices 3 to 5 should land
   together.
   Depends on: nothing. Verifiable by: the existing router tests; a test that
   two concurrent routes of events on one resource with a `yield_to` trigger
   create one task; a delivery to a task deleted after the plan is a skip,
   not an aborted transaction.
4. **Route worker** — Delivers: `eventqueue` (`RouteArgs`, `Enqueuer`,
   `Routing`, `Worker`, outcome hooks), `InputEvent` as JSON with `Meta` as
   `json.RawMessage`, registered on the client. No producer uses it yet.
   Depends on: (2), (3). Verifiable by: `rivertest.Worker` tests on
   `riverpgxv5`: a job writes its events and completes in one transaction; a
   forced error leaves nothing written and the job retryable; a second run of
   a completed job (simulated rescue) writes nothing; uniqueness drops a
   second insert with the same key; an inserted job is picked up on `NOTIFY`
   without waiting for the poll interval.
5. **Webhook handlers enqueue, and GitHub reactions as jobs** — Delivers: the
   GitHub, Jira, PagerDuty and custom handlers calling `Enqueue` with their
   delivery keys and answering `202`; the `github` outcome hook and
   `ReactionWorker` (or #2214's reaction job moved into the hook). Depends
   on: (4).
   Verifiable by: handler tests asserting the inserted job and `202`; e2e
   tests for each source with a draining client; a redelivered GitHub webhook
   routes once; a reaction is retried after a failing GraphQL call.
6. **`TestEvent` fire routes through the shared transactional path** —
   Delivers: `TestEvent` fire calling `Routing.Route` (lock, route, hooks in
   one transaction); the synchronous wrapper and `OnRouteOutcome` deleted.
   No proto, UI or MCP changes. Depends on: (5). Verifiable by: the e2e tests that fire events,
   unchanged; a fired test event on a GitHub PR gets its reaction job.
7. **Schedules as an event source** — the schedule-events proposal's layers
   2 to 6 as amended [above](#changes-to-schedules-as-an-event-source), with
   the `gritz` outcome hook in its layer 4. Its layer 1 is dropped. Depends
   on: (4), and (6) for its **Fire now**, which calls `Routing.Route` the
   same way. Verifiable by: its own plan.

The docs task follows slice 5 with the custom webhook's `202` response
(`integrations/custom-events`, `reference/custom-event-envelope`).

## Trade-offs

- **Fan out one job per delivery and creation.** Finer isolation, but it
  loses ordering and the plan-under-lock that closes the `yield_to` race, and
  scatters the outcome; see
  [Why not one job per delivery or creation](#why-not-one-job-per-delivery-or-creation).
- **One job per event across all its orgs.** No org resolution at the
  producer, but one org's failing delivery would retry every other org's
  routing of the same event, and the plan needs one lock per org. Resolving
  the orgs is one indexed query in a request that already does several.
- **One job per event rather than per producer call.** Simpler args, but two
  events of one Jira request would no longer be routed in order.
- **Persist the raw delivery and parse it in the worker**, as #2214's
  inventory sketches. Parsing and validation would then be retried too, but
  they are deterministic, and the sender is the one who has to hear about a
  malformed request or an unknown custom type: those stay synchronous `4xx`s.
  The parsed `InputEvent`s are what the router needs, and what `TestEvent`
  and the scheduler produce.
- **Enqueue `TestEvent` fire and `FireSchedule` and wait on the job.** Every
  routed event would go through the queue and get its retries, but the caller
  needs the router's output synchronously: the test-event form, the
  `test_event` MCP tool and the e2e tests use the created task. Waiting means
  polling the job, recording outcomes as job output, and a `pending` response
  (and proto fields) for a job that doesn't finish in time. Routing inline
  through the same `RouteTx` already gives the same lock and code path, and
  an error goes straight back to a caller who can fire again.
- **Keep `ApplyTx` and savepoints for the scheduler** (#2600). It works, but
  it's a second write path, it puts routing inside the tick's lock-holding
  transaction, and a failing delivery is still logged and lost rather than
  retried.
- **River Pro sequences** for strict per-resource FIFO across producer calls.
  Nothing depends on that order, and the advisory lock gives the property
  that does matter: each plan sees the previous routing's writes.

## Open Questions

1. **Receipt time on the event.** An event row's `created_at` is now when it
   was routed, which can be minutes after it arrived while a job retries, and
   two events on one resource can commit out of arrival order. Should
   `ExternalPayload` carry the time the producer received it, for the agent
   and the timeline?
2. **Custom event idempotency.** Custom events have no delivery ID. Should
   the envelope accept an `Idempotency-Key` header as the job's key?
3. **`MaxAttempts` for events.** Eight attempts give up after about 80
   minutes. Is a wake that late still useful, or should events give up
   sooner and rely on River UI to retry by hand?
4. **The `CreateLink` half of #2558.** Take `LockResource` in `CreateLink`
   now that routing takes it, or leave it on hold with #2558?
