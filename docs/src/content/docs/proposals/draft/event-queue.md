---
title: Route events through a durable queue
description: Event routing writes inline in the request or tick that produced the event, so failures are handled with transactions, a failed write loses the whole event, and a producer that needs exactly-once has to route inside its own transaction.
---

Issue: https://github.com/gritzapp/gritz/issues/2601

Related:
[River as the server's job queue](https://github.com/gritzapp/gritz/pull/2214)
(issue [#2213](https://github.com/gritzapp/gritz/issues/2213), not merged),
[Schedules as an event source](/proposals/implemented/schedule-events/)
([#2534](https://github.com/gritzapp/gritz/issues/2534)), and
the `yield_to` race ([#2558](https://github.com/gritzapp/gritz/issues/2558)).

## Problem

An event is routed in the request or tick that produced it, and its failure
handling is done with transactions:

- **The webhook handlers route inline.** `githubserver`, `atlassianserver`,
  `pagerdutyserver` and `customserver` each call
  [`Router.Route`](https://github.com/gritzapp/gritz/blob/master/internal/server/eventrouter/eventrouter.go)
  inside the HTTP request. `Route` calls `Plan` (reads, no transaction) and
  then `Apply`, which writes every delivery and creation of the plan, in every
  org, in one `taskservice.InTx` transaction. A task or agent deleted since
  the plan is skipped; any other failing step rolls the whole event back and
  the handler answers `500`. GitHub doesn't retry, so the event is lost, and
  nothing on our side retries it.
- **Exactly-once needs one big transaction.** The scheduler fires inside its
  claim transaction, so a fire and its `next_run_at` advance commit together.
  To get that, `fire` routes `schedule.fired` with `Router.ApplyTx` in the
  tick's transaction: routing runs while the tick holds its claim locks, and
  one occurrence that fails to route rolls back the whole tick, every schedule
  claimed with it, on every retry if the failure is deterministic.
  `FireSchedule` routes inline with `Plan` and `Apply`.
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
transactions.

## Design

### River

**Edition and driver.** Open-source River on `riverpgxv5`. The store is a
`pgxpool.Pool`, so `eventqueue.Client`'s `InsertTx` and `CompleteTx` take the
store's own `pgx.Tx` (`taskservice.Tx.SQL()`) and a job commits with the
writes around it.
Nothing here needs River Pro.

**Fetching.** With `riverpgxv5`, River uses `LISTEN`/`NOTIFY`: an insert
notifies the queue (with `InsertTx`, when the transaction commits) and an idle
client fetches at once, so pickup takes milliseconds. Polling remains only as
a fallback. `LISTEN` needs a session-level connection, which the client's pool
provides: production connects to Postgres directly, with no transaction pooler
in between.

**Migrations.** River migrates itself. `store.Migrate`, which `gritz server`
runs at startup and the test database setup runs through `cmd/migrate`,
applies gritz's dbmate migrations and then `rivermigrate` on line `main`, up
to the latest version the linked River knows. A failure fails startup. River's
tables (`river_job`, `river_leader`, `river_queue`, `river_client`,
`river_client_queue`, `river_migration` and their types and functions) live in
their own `river` schema, so they stay out of dbmate, `schema.sql` (dumped
with `mise run dump:schema`, which excludes that schema) and sqlc. Neither
dbmate nor `rivermigrate` locks, so `store.Migrate` holds a Postgres advisory
lock throughout: replicas starting at once migrate one after the other, and
the later ones find nothing to apply. A River upgrade that adds a migration is
applied by the next start.

**Client.** A new `internal/server/eventqueue` package wraps the server's one
`river.Client` in an `eventqueue.Client`, which owns its pool, its worker
bundle and its queue config, and doesn't expose the River client. `gritz
server` passes it the store, the DSN and the worker count, and doesn't import
River:

- **Its own pool.** River polls as a fallback and runs maintenance queries; on
  the store's pool, traced with `otelpgx`, each would be a span. `eventqueue.New`
  opens a second `pgxpool.Pool` with no tracer, capped (`MaxConns` 10).
  `InsertTx` and `CompleteTx` still run on the store's traced transaction.
- **Schema.** The client's `Schema` is `store.RiverSchema` (`river`), where
  the migrator put the tables.
- **Queues.** Events get an `events` queue, with `MaxWorkers` from a
  `--jobs-workers` flag (default 10, and above 0: every replica works the
  queues; there is no insert-only mode). GitHub reactions get a `reactions`
  queue of their own, so a slow GitHub API never delays routing. `InsertTx`
  panics on a job that names neither: River would put it on its default
  queue, which no client works. `Options.QueueSuffix` is appended to every
  queue name, worked and inserted; production leaves it empty, and each e2e
  test process sets its own (see Testing).
- **Lifecycle.** Workers are registered with `AddWorker` before `Start`.
  `gritz server` calls `Start` next to the archiver and the scheduler. `Start` runs River on a context that
  the signal doesn't cancel, because cancelling River's start context is its
  hard stop, which cancels running jobs. On `SIGTERM` the server calls `Stop`
  with the same 30s budget as the HTTP server's shutdown: running jobs
  finish, then the pool closes.

**Operations.**

- **Replicas.** Every replica runs a client on the same queues. Jobs are
  fetched with `FOR UPDATE SKIP LOCKED`, so a job runs on one replica at a
  time, and leader election (`river_leader`) picks one replica for
  maintenance: the job cleaner, the stuck-job rescuer and scheduled-job
  promotion. No extra infrastructure.
- **Rescue.** A hard-killed job stays `running` until `RescueStuckJobsAfter`,
  River's default of one hour, far above the job timeout. A run that stalls past it
  and still commits routes its job's events twice, which is accepted (see
  [What a job is](#what-a-job-is)).
- **Retention.** River's defaults: completed jobs for 24h, discarded jobs for
  7d. The completed-job retention is also the dedupe window for redelivered
  webhooks.
- **River UI.** `riverui` shows jobs across every org, and gritz has no
  operator role, so it runs as a separate internal-only service, not behind
  org auth. It is how an operator sees and retries a discarded job.
- **Maturity.** River is pre-1.0, so upgrades can change its API. Renovate
  handles bumps, and a bump's new River migrations apply at the next start.

**Testing.** The test database gets River's tables from `store.Migrate`, the
same function the server runs.

- **Webhook handlers** depend on an `Events` interface (`Enqueue`), which
  `*eventqueue.Client` satisfies, and their unit tests assert the mock's
  calls: the org and the events with their keys, and the `202`.
- **End to end**, `internal/e2e` runs a real client, one per test process,
  started on the first harness. Test processes share the database, so the
  client's queues carry a suffix of the process's own
  (`eventqueue.Options.QueueSuffix`): it never works another process's jobs. A
  route job is dispatched by its `OrgID` to the worker of the harness that
  created the org, so the routing publishes to that harness's subscribers.
  The harness's webhook `Send` methods drain before returning: they wait
  until no route job of the harness's orgs on the process's queue is
  unfinished.

### What a job is

**One job is one event in one org.** The job routes it inside a single
transaction that also completes the job:

```go
// RouteArgs routes one event in one org.
type RouteArgs struct {
	OrgID int64            `json:"org_id" river:"unique"`
	Key   string           `json:"key" river:"unique"` // the event's Key, or ""
	Event model.InputEvent `json:"event"`
}

func (RouteArgs) Kind() string { return "route_events" }
```

`Worker.Work` does, in one `taskservice.InTx`:

1. **Route the event.** `Router.Route` first locks the resource:
   `store.LockResource(tx, orgID, url)` takes `pg_advisory_xact_lock` on a
   hash of the org and the event's canonical URL (see
   [Ordering](#ordering-and-yield_to)). It then plans the event (`Plan` now
   reads in the transaction, after the lock) and applies the plan: `Attach`
   for each delivery, `create` for each trigger match that doesn't yield.
2. **Run the outcome hooks** for the event's source (see
   [Outcome hooks](#outcome-hooks)), which insert follow-up jobs in the same
   transaction.
3. **Complete the job** with `eventqueue.Client.CompleteTx` (River's
   `JobCompleteTx`) on the same transaction.

The transaction commits, and `InTx` publishes the queued notifications.

Steps 1 and 2 are one function, `Routing.RouteTx`, shared with the callers
that route inline (`TestEvent` fire and `FireSchedule`, see
[Inline routing](#inline-routing)). The worker adds only step 3.

**What a retry does.** Any error rolls the whole transaction back: no event
row, no task, no claim, no follow-up job, and the job is still `running`.
River records the error and schedules the next attempt. The retry re-plans
from scratch, against whatever has committed since, so it routes the event as
if it had arrived then. A job that keeps failing is discarded after
`MaxAttempts` and stays visible in River UI; it holds back nothing but its own
event in its own org.

- `MaxAttempts: 5` with River's default backoff (`attempt^4` seconds): the
  last attempt is about 6 minutes after the first. An event delivered later
  than that is worth less than a visible failure, which River UI can retry
  by hand.
- `Timeout`: 30s. A route job is a handful of queries.

**Idempotency.** The writes and the job's completion commit together, so a job
is applied once, except after a rescue:

- A crash or error before commit leaves no writes and a job to retry.
- A commit leaves the writes and a completed job, which is never run again.
- If River rescues a job that is still running (a replica that stalled past
  `RescueStuckJobsAfter`), River runs the job again while the stalled run
  is still going. `JobCompleteTx` doesn't stop the stalled run from
  committing: on a job that is no longer running, it returns the row
  without an error (checked against River 0.51 on `riverpgxv5`). So both
  runs commit, and the job's event is routed twice. This is accepted: it
  takes a run stalled for an hour on a job whose timeout is 30s.
- A redelivered webhook is deduplicated at insert: `RouteArgs` is unique by
  `(org_id, key)` when the event has a `Key` (see
  [Producers](#producers)). River's default unique states include
  `completed`, so a redelivery within the completed-job retention (24h) is
  dropped, and one after a discarded job is routed again. An event without a
  `Key` inserts with no uniqueness.

**Deterministic skips don't fail the job.** Some writes fail for reasons a
retry won't change: the task or the agent was deleted between the plan and
the write. Routing already detects these before anything is written, because
a failed statement aborts a Postgres transaction: `Attach` loads and locks the
task on both paths, so a deleted task is `ErrNotFound`, and `Create` returns
`ErrAgentDeleted` from `LockLiveAgent`. `Router.Route` keeps recording them as
a skipped step (zero `EventID` or `TaskID`, as `ApplyTx` does today) and
returns every other error.

### Why not one job per delivery or creation

The alternative is a routing job that plans and fans out one job per
delivery and per creation (River `InsertManyTx` plus `JobCompleteTx`), each
applying one write with its own `JobCompleteTx`. Each step is idempotent the
same way, and isolation is finer: a broken delivery to one task doesn't hold
back the others. It loses on everything else:

- **Plans see half-applied routings.** Event B's routing job plans as soon as
  it runs, which can be after event A's routing job planned a creation but
  before A's creation job commits, so B isn't delivered to the task A
  creates. Fixing that needs per-resource sequencing across job kinds, which
  open source River doesn't have (River Pro sequences do).
- **`yield_to` needs a re-check** in the creation job, under a lock, of what
  the routing job planned. That's the part of #2558's fix (#2592) that read as
  too complex.
- **Outcomes are scattered.** A GitHub reaction depends on whether any
  delivery woke or any creation created, which is now spread over several
  jobs.

With one transaction per event and org, the plan and its writes can't
disagree, and the cost is that one failing step retries the event's other
steps in that org with it. Steps that fail deterministically are skips (above),
so what's left is transient database errors and bugs, which a retry or a
visible discarded job handles.

### Producers

A producer calls `eventqueue.Client` once per org it routes a delivery in,
with all the delivery's events. `Enqueue(ctx, orgID, events)` inserts one
`RouteArgs` per event for that org, in a transaction of its own;
`EnqueueTx(ctx, tx, orgID, events)` does the same in the caller's transaction:

- **Orgs.** An event routes in the orgs the producer enqueues it for, and
  nowhere else: the actor's member orgs are not added. `UserID` only decides
  member or non-member within each org. An org with no live agent still gets
  a job, which routes nothing. GitHub enqueues once per org of the
  installation, and each org's insert commits on its own: a failure leaves
  the orgs before it enqueued.
- **Keys.** `InputEvent.Key` is the producer's dedupe key for the event, ""
  for none; the job copies it. GitHub and Jira key each event
  `<delivery>/<index>`, so a delivery of several (a Jira `issue_updated` with
  several changes, a GitHub completed check run and one
  `pull_request_check_run_completed` per PR it ran for) is still dropped on
  redelivery, and its other events aren't taken for duplicates of its first.
  PagerDuty, which sends one event per delivery, keys it with the delivery
  ID.
- **No URL, no job.** An event with an empty URL routes nowhere (the check in
  `Route` today), so `Enqueue` drops it.

| Producer | Today | With the queue | Key | Responds |
| --- | --- | --- | --- | --- |
| GitHub webhook | `Router.Route` per event, `200 processed` | `Enqueue` per installation org | `X-GitHub-Delivery`/index | `202 Accepted`, empty body |
| Jira webhook | `Router.Route` per event, `200 processed` | `Enqueue` | `X-Atlassian-Webhook-Identifier`/index | `202 Accepted`, empty body |
| PagerDuty webhook | `Router.Route`, `200 processed` | `Enqueue` | `X-Webhook-Id` (`pagerduty.WebhookIDHeader`) | `202 Accepted`, empty body |
| Custom webhook | `Router.Route`, `200 {"routed": n}` | `Enqueue` | none | `202 Accepted`, empty body |
| `TestEvent` fire | `Router.Plan` + `Router.Apply` | no queue: `Routing.Route` inline | n/a | the outcome |
| Scheduler | `Router.Plan` + `Router.ApplyTx` in the claim transaction | `EnqueueTx` in the claim transaction | none | n/a |
| `FireSchedule` | `Router.Plan` + `Router.Apply` | no queue: `Routing.Route` inline | n/a | the outcome |

Nothing else calls `Route`, `Apply`, `ApplyTx` or `Plan`. `Plan` stays a read: the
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

`TestEvent` fire and `FireSchedule` answer with what the
router did: the task created, the event delivered. They don't enqueue. Each
calls `Routing.Route` for the caller's org, which runs `RouteTx` in a
`taskservice.InTx` of its own: `Router.Route`, which takes the lock on
(org, URL), and the same outcome hooks as the worker. The response is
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
follow-up job it inserts with `eventqueue.Client.InsertTx`, so the follow-up exists exactly when
the routing committed, and has its own retries.

- **GitHub reactions.** `githubserver` registers a hook for source `github`
  that picks the reaction as `react` did (🚀 when `Created()`, 👀 when
  `Woke()`) and inserts `ReactionArgs{OrgID, InstallationID, NodeID,
  Content}` on the `reactions` queue, with `MaxAttempts: 5`. The
  installation is the one the delivery came through (`GitHubMeta`), not the
  org's: the hook reads nothing, and that installation is the one with access
  to the node. The job is unique by installation, node and content, so the
  orgs one delivery reaches through a shared installation react once; `OrgID`
  only records which routing earned it. `ReactionWorker` gets its token from
  the App's token cache and calls `addReaction`, with River's retries instead
  of the goroutine on a detached 10s context.
- **Schedule run state.** `gritzevents.OutcomeHook` is the hook for source
  `gritz`, registered by `gritz server` and the e2e harness, that writes the
  occurrence's `last_task_id` (see [The scheduler](#the-scheduler)).
- Jira, PagerDuty and custom register none, as their routers set no
  `OnRouteOutcome` today.

`InputEvent.Meta`, which only `react` reads, becomes `json.RawMessage`: job
args are JSON, and the hook of the source that set it decodes it.
The GitHub handler sets it to `GitHubMeta`'s JSON, which carries `NodeID` and
`InstallationID` (the author fields are only read in the handler). A
`TestEvent` fire composes no `Meta`, so the `github` hook returns without a
reaction when it is empty: a fired test event names no reactable node.
`AtlassianMeta` is only read in its handler and stops being set on the event;
`PagerDutyMeta` had no reader and goes.

### Ordering and `yield_to`

**Events on one resource in one org are routed one at a time.** Before it
plans anything, `Router.Route` takes the advisory lock on (org, canonical
URL), held until commit. The router runs at `READ COMMITTED`, so the plan's reads, made after
the lock is granted, see everything the previous job on that resource
committed: the task it created, the link and claim it stamped, the event it
woke a task with.

- **Between jobs**, even the events of one delivery, the order is the order the jobs take the lock,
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

### The scheduler

[Schedules as an event source](/proposals/implemented/schedule-events/) (#2534)
made the scheduler route inside its tick. With the queue it enqueues instead:

> The scheduler enqueues the occurrence's event inside its claim transaction:
> `fire` calls `eventqueue.EnqueueTx` with `ScheduleEvent(sched)` and then
> `AdvanceSchedule`, so the job and the `next_run_at` advance commit together,
> and a rolled-back tick leaves neither. The job then routes the event exactly
> once (see [What a job is](#what-a-job-is)). A routing failure is the job's
> to retry, and never touches the tick, the schedule, or the other schedules
> in the batch.

`fire` no longer needs the router, and `Router.ApplyTx` goes. The scheduler's
`Options.Router` becomes `Options.Events`, an `Events` interface with
`EnqueueTx` that `*eventqueue.Client` satisfies, so the scheduler's tests
enqueue to a queue they drain themselves.

**`last_task_id`.** Today `fire` takes it from `ApplyTx`'s outcomes in the
tick. With the queue the scheduler can't know the task when it advances the
schedule: the task is created later, by the routing job. So:

- `AdvanceSchedule` sets `last_run_at` and `next_run_at` and clears
  `last_task_id`.
- The `gritz` outcome hook sets it. `ScheduleEvent` puts
  `{"schedule_id": id, "fired_at": last_run_at}` in the event's `Meta`. The
  hook updates the schedule only `WHERE id = $1 AND last_run_at = $2`, with
  the task the schedule's agent's trigger created, so an occurrence that is
  routed after the next one has fired doesn't overwrite it. The hook writes
  in the routing transaction, so `last_task_id` and the task commit together,
  and notifies the agent, which shows its schedules' last task.
- Between the tick and the job's commit (the retry backoff while a job
  retries), the schedule shows a last run with no task. That's
  the same "no task created" state as an occurrence whose trigger yielded.
  If a skipped occurrence should one day record why it created nothing, the
  hook sees the whole outcome and can store more than the task ID.
- **Fire now** sets no `fired_at`, so the hook leaves the schedule's run
  state alone, as `FireSchedule` does today.

**Fire now.** `FireSchedule` routes inline with `Routing.Route`, like
`TestEvent` fire (see [Inline routing](#inline-routing)), and answers with
`task_ids` from the outcomes. `FireScheduleResponse` is unchanged.

### API

```go
package eventqueue // github.com/gritzapp/gritz/internal/server/eventqueue (new)

// Queue names, for InsertOpts.
const (
	QueueEvents    = "events"
	QueueReactions = "reactions"
)

// Options configures the server's River client.
type Options struct {
	Store       *store.Store // runs Enqueue's transactions
	DSN         string
	Workers     int // max jobs per queue; above 0
	Log         *slog.Logger
	QueueSuffix string // appended to every queue name; set by e2e test processes
}

// Client is the server's River client, shared by every job kind. It owns its
// pool, its worker bundle and the queue config.
type Client struct{ ... }

// New returns a client on riverpgxv5 in store.RiverSchema, with an untraced,
// capped pool of its own.
func New(ctx context.Context, opts Options) (*Client, error)

// AddWorker registers w; call before Start.
func (c *Client) AddWorker[T river.JobArgs](w river.Worker[T])

// Start works the queues.
func (c *Client) Start() error

// Stop lets running jobs finish, then closes the pool.
func (c *Client) Stop(ctx context.Context) error

// InsertTx inserts a job in tx, on the events or reactions queue.
func (c *Client) InsertTx(ctx context.Context, tx pgx.Tx, args river.JobArgs, opts *river.InsertOpts) error

// CompleteTx completes job in tx; ctx is the worker's.
func (c *Client) CompleteTx[T river.JobArgs](ctx context.Context, tx pgx.Tx, job *river.Job[T]) error

// RouteArgs is one event, to be routed in one org.
type RouteArgs struct {
	OrgID int64
	Key   string // the event's Key; "" for none
	Event model.InputEvent
}

// Kind names the job kind.
func (RouteArgs) Kind() string

// InsertOpts puts route jobs on the events queue with their retry budget.
func (RouteArgs) InsertOpts() river.InsertOpts

// Enqueue inserts one route job per event for orgID, in its own transaction.
func (c *Client) Enqueue(ctx context.Context, orgID int64, events []model.InputEvent) error

// EnqueueTx inserts one route job per event for orgID, in tx.
func (c *Client) EnqueueTx(ctx context.Context, tx pgx.Tx, orgID int64, events []model.InputEvent) error

// OutcomeHook runs in the routing transaction for each routed event of its source.
type OutcomeHook func(ctx context.Context, tx *taskservice.Tx, o eventrouter.RouteOutcome) error

// Routing is the routing body shared by the worker and the inline callers.
type Routing struct{ ... }

// NewRouting returns a Routing routing with r, writing through tasks, and
// running hooks by event source.
func NewRouting(r *eventrouter.Router, tasks *taskservice.Service, hooks map[string]OutcomeHook) *Routing

// RouteTx routes the event in orgID (Router.Route takes the resource lock)
// and runs its outcome hook, in tx.
func (r *Routing) RouteTx(ctx context.Context, tx *taskservice.Tx, orgID int64, input model.InputEvent) (eventrouter.RouteOutcome, error)

// Route runs RouteTx in a transaction of its own, for callers that need the
// outcome synchronously (TestEvent fire, FireSchedule).
func (r *Routing) Route(ctx context.Context, orgID int64, input model.InputEvent) (eventrouter.RouteOutcome, error)

// Worker routes RouteArgs jobs.
type Worker struct {
	river.WorkerDefaults[RouteArgs]
	// ...
}

// NewWorker returns a Worker routing with r and completing its jobs with c.
func NewWorker(r *Routing, c *Client) *Worker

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

// Route takes the lock of the event's resource in orgID, then plans and
// applies the event inside tx, and returns its outcome. // changed
func (r *Router) Route(ctx context.Context, tx *taskservice.Tx, orgID int64, input model.InputEvent) (RouteOutcome, error)

// func (r *Router) Apply(...)   // removed: Route applies in the caller's tx
// func (r *Router) ApplyTx(...) // removed: likewise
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

// LockResource takes the transaction-scoped advisory lock of url in orgID. // new
func (s *Store) LockResource(ctx context.Context, tx pgx.Tx, orgID int64, url string) error
```

```go
package githubserver

// ReactionArgs adds one reaction to one GitHub node. // new
type ReactionArgs struct{ ... }

// ReactionWorker adds reactions as the App's installation. // new
type ReactionWorker struct{ ... }

// OutcomeHook inserts the reaction a routed GitHub event earns. // new, replaces OnRouteOutcome
func (s *Server) OutcomeHook(ctx context.Context, tx *taskservice.Tx, o eventrouter.RouteOutcome) error

// ReactionWorker returns the worker for OutcomeHook's jobs. // new
func (s *Server) ReactionWorker() *ReactionWorker

// Events enqueues a delivery's events for routing; *eventqueue.Client
// satisfies it. // new, replaces the Router interface
type Events interface {
	Enqueue(ctx context.Context, orgID int64, events []model.InputEvent) error
}

// WebhookHandler's Router field becomes Events Events. // changed
// Options' Tasks becomes Events *eventqueue.Client, which also inserts the
// reaction jobs. // changed
```

The Jira, PagerDuty and custom packages change the same way: their
`Router` interface becomes `Events`, the `WebhookHandler`'s `Router` field
`Events`, and `Options.Tasks` becomes `Events *eventqueue.Client`.

**How it fits:** `gritz server` builds the `eventqueue.Client`, one
`eventrouter.Router`, one `eventqueue.Routing` (with the `github` and `gritz`
hooks), and registers `eventqueue.Worker` (on that
`Routing`) and `githubserver.ReactionWorker` on the client with `AddWorker`,
then calls `Start`. The webhook
handlers call `Enqueue`, the scheduler `EnqueueTx` in its tick, `TestEvent`
fire and `FireSchedule` call `Routing.Route`, and the `TestEvent` dry run
calls `Router.Plan` directly.

No proto changes.

## Implementation Plan

1. **River schema migration** — Delivers: the River dependency, and
   `store.Migrate` running `rivermigrate` (line `main`, into the `river`
   schema) after the dbmate migrations, under an advisory lock; the
   `dump:schema` task that leaves the `river` schema out of `schema.sql`.
   Depends on: nothing. Verifiable by: a fresh test database has River's
   tables after startup, `river_migration` has a row per version, a second
   start is a no-op, and `schema.sql` is unchanged.
2. **River client wiring** — Delivers: `internal/server/jobs`, the untraced
   capped pool, start and stop in `gritz server`, `--jobs-workers`, the
   `events` and `reactions` queue config. No job kinds. River refuses to
   start a client with no registered worker, so `--jobs-workers` defaulted to
   0 (insert-only) until (4) registered the route worker, defaulted it to 10
   and removed the insert-only mode.
   Depends on: (1). Verifiable by: the server starts and stops cleanly.
3. **Transactional routing** — Delivers: `Router.Plan` on one org with a tx,
   `Router.Route(tx, org, events)`, `store.LockResource`. The handlers, `TestEvent` fire and `FireSchedule`
   call it through a temporary synchronous wrapper (one `InTx` per org, the
   old `OnRouteOutcome` after commit), which slice 6 deletes; the scheduler
   calls `Router.Route` for the schedule's org in its tick. `Router.Route`
   takes the resource lock itself.
   `Router.Apply` and `Router.ApplyTx` go.
   Depends on: nothing. Verifiable by: the existing router tests.
4. **Route worker** — Delivers: `eventqueue` (`RouteArgs`, `Enqueuer`,
   `Routing`, `Worker`, outcome hooks), `InputEvent` as JSON with `Meta` as
   `json.RawMessage`, registered on the client;
   `--jobs-workers` defaulting to 10 with no insert-only mode. No producer
   uses it yet. Depends on: (2), (3). Verified by: the existing tests, and a
   throwaway test (not committed) running a real client on the test database:
   an enqueued job created its task and completed within milliseconds of the
   insert's `NOTIFY`; a second `Enqueue` with the same key inserted nothing; a
   failing outcome hook left nothing written and the job `retryable`; and
   River's `JobCompleteTx` on a job already completed returned no error. No
   tests are added in this slice: the e2e tests cover the
   worker once (5) moves the handlers onto the queue.
5. **Webhook handlers enqueue, and GitHub reactions as jobs** — Delivers: the
   GitHub, Jira, PagerDuty and custom handlers calling `Enqueue` with their
   delivery keys and answering `202`; the `github` outcome hook and
   `ReactionWorker`, registered in `gritz server`; `OnRouteOutcome` and
   `eventrouter.Sync.Route`, left without a caller, deleted (`Sync.RouteOrg`
   stays for (6)); the e2e harness's per-process client and draining `Send`.
   Depends on: (4).
   Verified by: the handler tests asserting the `Enqueue` calls (key and
   events) and the `202`; the e2e custom, PagerDuty and Jira webhook tests
   through the harness's real client, with each `Send` draining (the harness
   has no GitHub integration, so there is no GitHub e2e test); the router
   tests, routing every org through `RouteOrg`; and a throwaway test (not
   committed) running a real client on the test database with a fake GitHub:
   one GitHub delivery sent twice under one `X-GitHub-Delivery` made one route
   job and one task, and its reaction job failed on a `502` from GraphQL, was
   retried by River and completed on attempt 2, with one token mint.
6. **`TestEvent` fire and `FireSchedule` route through the shared
   transactional path** — Delivers: both calling `Routing.Route` (lock,
   route, hooks in one transaction); `eventrouter.Sync`, the synchronous
   wrapper, deleted, its router tests routing through `Routing.Route`; the
   `github` hook skipping an event with no `Meta`.
   No proto, UI or MCP changes. Depends on: (5). Verifiable by: the e2e tests
   that fire events and schedules, unchanged; a fired GitHub test event,
   which has no `Meta`, routes and earns no reaction job.
7. **The scheduler enqueues** — Delivers: `fire` calling `EnqueueTx` as
   described in [The scheduler](#the-scheduler), the scheduler's `Events`
   option, `AdvanceSchedule` clearing `last_task_id`, and the `gritz` outcome
   hook setting it. Depends on: (4). Verifiable by: the scheduler and e2e
   schedule tests, with the test draining the queue; a failing route job
   doesn't roll back the tick or the other schedules claimed with it.

8. **River UI for operators** — Delivers: an internal-only `riverui`
   deployment in the infra repo. Depends on: (1). Verifiable by: viewing the
   `events` and `reactions` jobs.
9. **One route job per event** — Delivers: `RouteArgs` carrying one event,
   `Router.Route` and `Routing.Route`/`RouteTx` taking one event and returning
   one outcome, `Enqueue` inserting one job per event and org with
   `<delivery>/<index>` keys for a delivery of several events, and the GitHub
   handler calling `Enqueue` once per delivery. Until this slice a job
   carried one producer call's events, which had to share URL, actor and
   orgs. Depends on: (7). Verifiable by: the existing handler, router,
   scheduler and e2e tests.
10. **Org argument, key on the event** — Delivers: `InputEvent.Orgs`
    removed and `InputEvent.Key` added; `Enqueue`/`EnqueueTx` taking the
    org instead of a key and inserting one job per event for it, unique only
    when the event has a `Key`; the GitHub and Jira handlers keying each
    event `<delivery>/<index>`, and GitHub calling `Enqueue` once per
    installation org. Depends on: (9). Verifiable by: the existing handler,
    router, scheduler and e2e tests.
11. **One package** — Delivers: `internal/server/jobs` merged into
    `eventqueue`: its client becomes `eventqueue.Client`, which takes the
    store and carries `Enqueue`/`EnqueueTx`, so `Enqueuer` goes and
    `githubserver` holds one client for its events and reaction jobs.
    Depends on: (10). Verifiable by: the existing tests.

The docs task follows slice 5 with the custom webhook's `202` response
(`integrations/custom-events`, `reference/custom-event-envelope`).

## Trade-offs

- **Fan out one job per delivery and creation.** Finer isolation, but it
  loses the plan-under-lock that closes the `yield_to` race, and
  scatters the outcome; see
  [Why not one job per delivery or creation](#why-not-one-job-per-delivery-or-creation).
- **One job per event across all its orgs.** No org resolution at the
  producer, but one org's failing delivery would retry every other org's
  routing of the same event, and the plan needs one lock per org. Resolving
  the orgs is one indexed query in a request that already does several.
- **One job per producer call rather than per event.** The events of one
  Jira request, which share their issue, would be routed in order in one
  transaction, but nothing depends on that order, and it requires every
  event of a call to share URL, actor and orgs, which the GitHub check run's
  events don't.
- **Persist the raw delivery and parse it in the worker.** Parsing and validation would then be retried too, but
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
- **Keep routing the scheduler's events in its tick** (`ApplyTx`). It works,
  but it's a second write path, it puts routing inside the tick's
  lock-holding transaction, and one occurrence that fails to route rolls back
  every schedule claimed with it instead of being retried on its own.
- **River Pro sequences** for strict per-resource FIFO across jobs.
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
3. ~~**`MaxAttempts` for events.**~~ Resolved: 5 attempts, giving up about
   6 minutes after the first; a later wake is rarely useful, and River UI
   retries a discarded job by hand.
4. **The `CreateLink` half of #2558.** Take `LockResource` in `CreateLink`
   now that routing takes it, or leave it on hold with #2558?
