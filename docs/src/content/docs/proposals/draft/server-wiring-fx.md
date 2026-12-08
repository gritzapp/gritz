---
title: Wire the server with fx
description: The gritz server's component graph is built by hand in one long function, its start and stop order is maintained by hand, and the e2e harness repeats the same graph, so every wiring change is made twice and ordered by hand.
---

Issue: https://github.com/gritzapp/gritz/issues/2649

Related: [Route events through a durable queue](/proposals/implemented/event-queue/),
[E2E harness](/proposals/implemented/e2e-harness/).

## Problem

`gritz server` builds every component by hand in the action of
[`internal/command/server.go`](https://github.com/gritzapp/gritz/blob/master/internal/command/server.go)
(about 265 lines), and
[`server.New`](https://github.com/gritzapp/gritz/blob/master/internal/server/server.go)
builds more (`shellserver`, `apiserver`) from a 20-field `server.Options`. The
e2e harness
([`internal/e2e/harness/e2e.go`](https://github.com/gritzapp/gritz/blob/master/internal/e2e/harness/e2e.go))
builds the same graph again with test substitutes. The job queue made the
strain visible:

- **Ordering chains.** `jobqueue.New` must run before `githubserver.New`,
  which takes the client. The GitHub server must exist before the outcome
  hooks map, which takes its `OutcomeHook`. The map must exist before
  `jobqueue.NewRouting`, the routing before `jobqueue.NewWorker`, and every
  `AddWorker` must run before `jobs.Start`, which panics otherwise.
- **Conditional pieces.** The GitHub hook and `ReactionWorker` are added only
  when `--github-client-id` is set, in a block far from where the GitHub server
  is built.
- **Lifecycle by hand.** `jobs.Start` is called after the archiver and
  scheduler goroutines are spawned. Shutdown is a `sync.WaitGroup` of two
  goroutines waiting on the signal context: the HTTP shutdown and the job
  queue's soft stop run concurrently. Nothing waits for the archiver and the
  scheduler, and the store and OpenTelemetry are closed by `defer`.
- **Fan-out.** The client goes to `customserver`, `pagerdutyserver`,
  `githubserver`, `atlassianserver` and the scheduler. `Router` and `Routing`
  are threaded through `server.Options` to `apiserver.Options`.
- **Two copies.** Each change is repeated in the harness. The job queue
  change added `Router`, `Routing`, the hooks map and the route worker in
  both places, and the harness's copy differs on purpose (no GitHub, a
  process-wide client) and by accident (its router logs to `slog.Default()`
  without the `component` attribute).

## Design

Wire the server with [`go.uber.org/fx`](https://pkg.go.dev/go.uber.org/fx).
The package constructors stay as they are, plain `New(Options)` functions with
no fx imports. A new package, `internal/server/serverfx`, holds the fx
providers, cut into modules, and assembles the app from a `Config` the
command parses from its flags. `gritz server` and the e2e harness both build
from those modules. The harness swaps out the modules it replaces and leaves
out the ones it doesn't run.

### Where fx lives

fx is imported only by `serverfx`, `internal/command/server.go` and the
harness. It's not in `jobqueue`, `githubserver`, `server` or any other
component package:

- Their constructors keep taking an `Options` struct, so unit tests (the
  `eventrouter` route tests and the `scheduler` tests call
  `jobqueue.NewRouting` directly) don't change.
- `server.Options` doesn't embed `fx.In`. One provider in `serverfx` maps a
  params struct onto it. That mapping duplicates the field list once, and it
  keeps the fx struct tags (`optional`, `group`) in one package.
- A `Module` var per component package was considered and rejected. It would
  spread fx across about fifteen packages, and its unit would be the package,
  while the harness needs to swap units that don't follow package lines
  (`Database` versus `Services`, `Jobs` versus `Routing`).

Each module is a group of providers that the harness either keeps whole or
replaces whole. That's how the modules are cut.

### Config

The flags are parsed into one struct before any wiring, and `fx.Supply(cfg)`
provides it. Optional integrations are `nil` sub-configs, not `IsSet` checks
scattered through the action:

```go
package serverfx // github.com/gritzapp/gritz/internal/server/serverfx

// Config is the server's configuration, parsed from gritz server's flags.
type Config struct {
	Addr           string
	DSN            string
	BaseURL        string
	CORS           bool
	MaxOrgsPerUser int
	JobsWorkers    int
	Auth           AuthConfig
	// GitHub is nil unless --github-client-id is set.
	GitHub *githubserver.Config
	// Atlassian is nil unless --atlassian-client-id is set.
	Atlassian *AtlassianConfig
	// ArchivePoll and SchedulePoll disable their loop at 0.
	ArchivePoll, SchedulePoll   time.Duration
	ArchiveBatch, ScheduleBatch int
}
```

### Modules and providers

| Module | Provides | Lifecycle | Built from |
| --- | --- | --- | --- |
| `Telemetry` | `*otelx.Provider` | `OnStop`: `Shutdown` | `otelx.Setup` |
| `Database` | `*pgxpool.Pool`, `*store.Store` | `OnStop`: `pool.Close` | `store.Open` (migrates), `store.New` |
| `Auth` | `ed25519.PrivateKey` (app key), `*apiauth.Auth`, `*oauthflow.Auth` | none | `apiauth.DecodeAppKey`/`CreateAppPrivateKey`, `apiauth.New`, `oauthflow.New` |
| `DevAuth` (`--no-auth` only) | `DevUser`; invokes the dev user and `xat_dev` key provisioning | none | `resolver.Provision`, `st.CreateKey` |
| `Services` | `*server.StoreUserResolver`, `*pubsub.LocalPubSub` (as `Publisher` and `Subscriber`), `*taskservice.Service`, `*notifyserver.Server` | none | their `New` |
| `Jobs` | `*jobqueue.Client` | `OnStart`: `Start`; `OnStop`: `Stop` (soft) | `jobqueue.New` |
| `Routing` | `*eventrouter.Router`, `*jobqueue.Routing` (from the `outcome_hooks` group), `*jobqueue.Worker`; contributes gritz's hook | none | `jobqueue.NewRouting`, `jobqueue.NewWorker`, `gritzevents.OutcomeHook` |
| `RouteWorker` | invokes `AddWorker` of the route worker | none | none |
| `Webhooks` | `*customserver.Server`, `*pagerdutyserver.Server` | none | their `New` |
| `GitHub` (configured only) | `*githubserver.Server`; contributes its hook; invokes `AddWorker` of its `ReactionWorker` | none | `githubserver.New` |
| `Atlassian` (configured only) | `*atlassianserver.Server` | none | `atlassianserver.New` |
| `API` | `*server.Server` | none | `server.New` |
| `HTTP` | invokes the listener | `OnStart`: `net.Listen`, `go Serve`; `OnStop`: `Shutdown` | `http.Server` |
| `Archiver` (`--archive-poll` > 0) | invokes the loop | `OnStart`: `go Run`; `OnStop`: cancel and wait | `archiver.New` |
| `Scheduler` (`--schedule-poll` > 0) | invokes the loop | `OnStart`: `go Run`; `OnStop`: cancel and wait | `scheduler.New` |

`shellserver` and `apiserver` stay inside `server.New`, as they are now. They
aren't providers, because `server.New` builds them from its own options, and
`apiserver.Options` is only ever filled there. Pulling them out would change
the `server` package's API, which is outside this proposal.

`App` puts the modules together:

```go
// App returns the server's fx options for cfg.
func App(cfg *Config) fx.Option {
	opts := []fx.Option{
		fx.Supply(cfg),
		Telemetry, Database, Auth, Services,
		Jobs, Routing, RouteWorker, Webhooks, API,
	}
	if cfg.Auth.NoAuth {
		opts = append(opts, DevAuth)
	}
	if cfg.GitHub != nil {
		opts = append(opts, GitHub)
	}
	if cfg.Atlassian != nil {
		opts = append(opts, Atlassian)
	}
	if cfg.ArchivePoll > 0 {
		opts = append(opts, Archiver)
	}
	if cfg.SchedulePoll > 0 {
		opts = append(opts, Scheduler)
	}
	// Last: its OnStart runs last, so its OnStop runs first.
	return fx.Options(append(opts, HTTP)...)
}
```

Optional integrations are handled by including the module or leaving it out.
Constructors that return `nil` for "not configured" aren't used. A consumer of
an optional component takes it with `optional:"true"` and gets `nil` when the
module is absent:

```go
type apiParams struct {
	fx.In
	Config    *Config
	Store     *store.Store
	Auth      *apiauth.Auth
	OAuth     *oauthflow.Auth
	Publisher pubsub.Publisher
	Tasks     *taskservice.Service
	Notify    *notifyserver.Server
	Router    *eventrouter.Router
	Routing   *jobqueue.Routing
	AppKey    ed25519.PrivateKey
	Resolver  *server.StoreUserResolver
	Custom    *customserver.Server
	PagerDuty *pagerdutyserver.Server
	GitHub    *githubserver.Server    `optional:"true"`
	Atlassian *atlassianserver.Server `optional:"true"`
	Wrap      WrapAPI                 `optional:"true"` // the harness's mocks
}

func newAPI(p apiParams) *server.Server {
	return server.New(server.Options{ /* field for field */ })
}
```

`server.New`'s typed-nil guard for `apiserver.Options.GitHub` stays. An
absent optional `*githubserver.Server` is still a nil pointer.

### The job queue and GitHub, before and after

Today, in the action, with the GitHub block and the hooks block about 40
lines apart and the client's start and stop further down:

```go
jobs, err := jobqueue.New(ctx, jobqueue.Options{
	Store: st, DSN: dbPath, Workers: cmd.Int("jobs-workers"),
	Log: slog.With("component", "jobs"),
})
// ...
if cmd.IsSet("github-client-id") {
	gh, err := githubserver.New(githubserver.Options{
		Store: st, BaseURL: baseURL, Jobs: jobs,
		Config: &githubserver.Config{ /* six flags */ },
	})
	if err != nil {
		return fmt.Errorf("failed to initialize github server: %w", err)
	}
	opts.GitHub = gh
}
// ...
router := &eventrouter.Router{
	Log: slog.With("component", "eventrouter"), Store: st,
	Registry: eventrouter.DefaultSchemaRegistry,
}
hooks := map[string]jobqueue.OutcomeHook{gritzevents.Source: gritzevents.OutcomeHook(st)}
if opts.GitHub != nil {
	hooks[githubserver.Source] = opts.GitHub.OutcomeHook
	jobs.AddWorker(opts.GitHub.ReactionWorker())
}
routing := jobqueue.NewRouting(router, tasks, hooks)
jobs.AddWorker(jobqueue.NewWorker(routing, jobs))
opts.Router = router
opts.Routing = routing
// ...
if err := jobs.Start(); err != nil {
	return fmt.Errorf("failed to start jobs client: %w", err)
}
// ...
wg.Go(func() {
	<-ctx.Done()
	stopCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := jobs.Stop(stopCtx); err != nil {
		slog.Error("jobs client stop error", "err", err)
	}
})
```

After, in `serverfx`. Each piece sits in the module of the component it
belongs to:

```go
// Jobs provides the job queue client, started with the app and stopped softly.
var Jobs = fx.Module("jobs", fx.Provide(newJobs))

func newJobs(lc fx.Lifecycle, cfg *Config, st *store.Store) (*jobqueue.Client, error) {
	jobs, err := jobqueue.New(context.Background(), jobqueue.Options{
		Store: st, DSN: cfg.DSN, Workers: cfg.JobsWorkers,
		Log: slog.With("component", "jobs"),
	})
	if err != nil {
		return nil, fmt.Errorf("jobs client: %w", err)
	}
	// Start runs after every Invoke, so after every AddWorker.
	lc.Append(fx.StartStopHook(jobs.Start, jobs.Stop))
	return jobs, nil
}

// OutcomeHook is one source's hook, contributed to the outcome_hooks group.
type OutcomeHook struct {
	Source string
	Hook   jobqueue.OutcomeHook
}

// Routing provides the router, the routing with every contributed outcome
// hook, and the route worker, and contributes gritz's own hook.
var Routing = fx.Module("routing",
	fx.Provide(
		newRouter,
		fx.Annotate(newRouting, fx.ParamTags(``, ``, `group:"outcome_hooks"`)),
		jobqueue.NewWorker,
		fx.Annotate(gritzHook, fx.ResultTags(`group:"outcome_hooks"`)),
	),
)

func gritzHook(st *store.Store) OutcomeHook {
	return OutcomeHook{Source: gritzevents.Source, Hook: gritzevents.OutcomeHook(st)}
}

func newRouting(r *eventrouter.Router, tasks *taskservice.Service, hooks []OutcomeHook) (*jobqueue.Routing, error) {
	m := map[string]jobqueue.OutcomeHook{}
	for _, h := range hooks {
		if _, dup := m[h.Source]; dup {
			return nil, fmt.Errorf("two outcome hooks for source %q", h.Source)
		}
		m[h.Source] = h.Hook
	}
	return jobqueue.NewRouting(r, tasks, m), nil
}

// RouteWorker registers the route worker with the client.
var RouteWorker = fx.Module("route_worker",
	fx.Invoke(func(c *jobqueue.Client, w *jobqueue.Worker) { c.AddWorker(w) }),
)

// GitHub provides the GitHub server and adds its outcome hook and reaction
// worker. App includes it only when GitHub is configured.
var GitHub = fx.Module("github",
	fx.Provide(
		newGitHub,
		fx.Annotate(githubHook, fx.ResultTags(`group:"outcome_hooks"`)),
	),
	fx.Invoke(func(c *jobqueue.Client, gh *githubserver.Server) { c.AddWorker(gh.ReactionWorker()) }),
)

func newGitHub(cfg *Config, st *store.Store, jobs *jobqueue.Client) (*githubserver.Server, error) {
	return githubserver.New(githubserver.Options{
		Store: st, BaseURL: cfg.BaseURL, Jobs: jobs, Config: cfg.GitHub,
	})
}

func githubHook(gh *githubserver.Server) OutcomeHook {
	return OutcomeHook{Source: githubserver.Source, Hook: gh.OutcomeHook}
}
```

The chain from the problem statement is still there, but nothing in the
source spells out its order. fx works it out from the parameters. An
integration's contributions to the shared collections (hook, worker, routes)
sit in its own module, so including or leaving out the module includes or
leaves out all of them.

### Collections

- **Outcome hooks: a value group.** `jobqueue.NewRouting` takes the whole map
  at construction, so the hooks have to be collected before `Routing` is
  built. That is what a value group is for. The group element is the wiring
  type `serverfx.OutcomeHook` (source plus hook), because a group yields a
  slice and `NewRouting` wants a map keyed by source. `newRouting` turns a
  duplicate source into a startup error. Today a duplicate would silently
  overwrite in the map literal.
- **River workers: `fx.Invoke`, not a group.** `Client.AddWorker[T]` is
  generic in the job args, and a `ReactionWorker` and a route `Worker` are
  different `river.Worker[T]` types, so no single group element type holds
  both without type-erasing them behind a registration func. An `fx.Invoke`
  per worker is simpler and gives the ordering for free: fx runs every Invoke
  during `fx.New`, and every `OnStart` hook only on `app.Start`, so all
  `AddWorker` calls happen before `jobs.Start`. `AddWorker`'s "after Start"
  panic stays as the guard.
- **HTTP routes stay in `server.Handler`.** Routes could also be a group
  (`http.Handler` plus pattern), but `server.Handler` registers each
  integration's routes behind its own middleware chain, and spreading that out
  would change the `server` package. It keeps branching on `s.github != nil`.

Boundaries that get in the way (noted, not changed here):

- `jobqueue.NewRouting` taking the hooks map in its constructor is what forces
  a group. If `Routing` had an `AddHook` like `Client.AddWorker`, hooks could
  be Invokes like workers, and the `serverfx.OutcomeHook` wrapper type would
  go away.
- The route `Worker` needs the `Client` to complete its jobs, and the `Client`
  needs the `Worker` registered. That isn't a cycle only because `AddWorker`
  mutates instead of taking workers in `jobqueue.Options`. It's also why the
  harness can register a dispatcher instead of the worker (see below).
- `githubserver.Server` is three things at once: an HTTP handler, an outcome
  hook and a worker factory. The `GitHub` module has to contribute to three
  places, which is fine in fx and was the awkward part by hand.

### Lifecycle

fx runs `OnStart` hooks in the order they're appended, which is the order the
constructors run in. It runs `OnStop` hooks in reverse, and only for hooks
whose `OnStart` succeeded. Constructors run the first time something needs
them, and Invokes run in the order given. With `HTTP` last in `App`, the start
order is:

1. `Telemetry` (needed by `Database`'s otelpgx tracer; made an explicit
   dependency of `newDatabase` so it is constructed first)
2. `Database`: no `OnStart`. `store.Open` migrates and builds the pool in the
   constructor, as today. `OnStop` closes the pool.
3. `Jobs`: `OnStart` is `jobs.Start` (River's start, on
   `context.Background()` as now so that a cancelled start context is not a
   hard stop). `OnStop` is `jobs.Stop(ctx)`, the soft stop that lets running
   jobs finish and then closes its pool.
4. `Archiver`, `Scheduler`: `OnStart` spawns `Run` on a context of its own.
   `OnStop` cancels it and waits for `Run` to return, or for the stop context.
5. `HTTP`: `OnStart` calls `net.Listen` synchronously, so a bound port fails
   `app.Start` instead of a goroutine, then `go Serve(ln)`. A `Serve` error
   other than `http.ErrServerClosed` calls
   `fx.Shutdowner.Shutdown(fx.ExitCode(1))`. `OnStop` is
   `httpServer.Shutdown(ctx)`.

Shutdown runs that in reverse. HTTP stops taking requests and drains the
in-flight ones (which may still enqueue). The scheduler and archiver finish
their tick. The job queue finishes its running jobs. Then the pool closes and
telemetry flushes. Today HTTP and the job queue stop concurrently, with 30
seconds each, and the loops aren't waited for at all. After, they stop one
after another under one `fx.StopTimeout`, set to 60s so the HTTP drain and the
soft stop together get the time they get today.

The action becomes:

```go
Action: func(ctx context.Context, cmd *cli.Command) error {
	slog.SetDefault(slog.New(logctx.NewHandler(slog.NewTextHandler(os.Stderr, nil))))
	cfg, err := serverfx.ParseConfig(cmd)
	if err != nil {
		return err
	}
	app := fx.New(
		serverfx.App(cfg),
		fx.WithLogger(func() fxevent.Logger { return serverfx.EventLogger(slog.Default()) }),
		fx.StopTimeout(60*time.Second),
	)
	if err := app.Err(); err != nil {
		return err
	}
	if err := app.Start(ctx); err != nil {
		return err
	}
	sig := <-app.Wait() // SIGINT, SIGTERM or Shutdowner
	stopCtx, cancel := context.WithTimeout(context.Background(), app.StopTimeout())
	defer cancel()
	if err := app.Stop(stopCtx); err != nil {
		return err
	}
	if sig.ExitCode != 0 {
		return cli.Exit("server stopped on an error", sig.ExitCode)
	}
	return nil
},
```

`app.Run` isn't used because it calls `os.Exit` on failure, and the CLI wants
errors returned. `app.Wait` already listens for SIGINT and SIGTERM, so
`signal.NotifyContext` goes away. `serverfx.EventLogger` is
`fxevent.SlogLogger` with its records at debug level, so a normal start
doesn't log fx's provide and invoke lines.

Constructors get no context from fx. The ones that do I/O (`store.Open`
migrating, `apiauth.New` running OIDC discovery, `jobqueue.New`) use
`context.Background()` with their own timeout, as `store.Open` and
`jobqueue.New` effectively do now with the action's context.
`fx.StartTimeout` doesn't bound them. See Open Questions.

### The e2e harness

The harness has two lifetimes:

- **One process-wide `jobqueue.Client`** (`startProcessJobs`, a `sync.Once`):
  started by the first harness, on its own queue suffix, with a
  `routeDispatcher` registered instead of a route worker. Nothing ever stops
  it.
- **One graph per test** (`harness.New`): a `teststore`, its own pubsub,
  taskservice, router, routing, webhook servers and `server.Server` behind an
  `httptest` server. Its route worker goes into the `routeWorkers` map for
  each org it creates, so the shared client's dispatcher can find it.

fx fits the second and not the first:

- **The process client stays hand-wired.** An fx app wouldn't do anything for
  it: it has one constructor, one `AddWorker`, a `Start`, and no stop. The
  `sync.Once` stays exactly as it is.
- **The per-test graph is an fx app** built from the server's own modules.
  The harness supplies the pieces it replaces, leaves out the modules it
  doesn't run, and keeps its own `httptest` server:

  | Server module | In the harness |
  | --- | --- |
  | `Telemetry`, `Database` | left out; `fx.Supply(st)` from `teststore.New(t)` |
  | `Auth`, `DevAuth` | left out; a harness provider builds `*apiauth.Auth` with the `e2e-dev` `DevUser` and supplies the app key |
  | `Services`, `Routing`, `Webhooks`, `Atlassian`, `API` | kept as they are |
  | `Jobs` | left out; `fx.Supply(processJobs)`, so the shared client gets no lifecycle hooks in the test's app |
  | `RouteWorker` | left out; the harness `Populate`s `*jobqueue.Worker` into `routeWorkers` instead |
  | `GitHub`, `Archiver`, `Scheduler`, `HTTP` | left out (`FireSchedule` keeps building its one-shot scheduler on `claimOne`) |

  ```go
  var srv *server.Server
  app := fxtest.New(t,
  	fx.NopLogger,
  	fx.Supply(&serverfx.Config{BaseURL: baseURL, MaxOrgsPerUser: opts.MaxOrgsPerUser, Atlassian: &serverfx.AtlassianConfig{}}),
  	fx.Supply(st, appKey, jobs, serverfx.WrapAPI(s.route)),
  	fx.Provide(newTestAuth),
  	serverfx.Services, serverfx.Routing, serverfx.Webhooks, serverfx.Atlassian, serverfx.API,
  	fx.Populate(&srv, &s.tasks, &s.routes),
  )
  app.RequireStart()
  t.Cleanup(app.RequireStop)
  ```

  With those modules left out, the test's app registers no lifecycle hooks,
  so `RequireStart` and `RequireStop` are no-ops that keep the harness honest
  if a kept module ever adds one. Construction is the part that was duplicated,
  and it's the part fx takes over. `newTestAuth` is the one provider only the
  harness has.

The harness's teardown order (mocks, runs, runner, sandboxes, then the server)
is unchanged. The `httptest` server is still closed by its own `t.Cleanup`,
registered before the app's.

### Other commands

Only `gritz server` builds this graph. `gritz runner`, `gritz driver`,
`gritz mcp` and the rest build unrelated, smaller graphs (`runner.Serve`,
`driverserver.New`) and stay hand-wired. Nothing outside the command and the
harness calls `server.New`, `jobqueue.New` or `githubserver.New`. The unit
tests that call `jobqueue.NewRouting`, `scheduler.New` or `shellserver.New`
directly are untouched, because the constructors don't change.

### Catching wiring errors before startup

A missing provider is an `fx.New` error at startup, not a compile error. A
test in `serverfx` runs `fx.ValidateApp` on `App(cfg)` for each combination of
optional modules (GitHub, Atlassian, `--no-auth`, archiver, scheduler: 32
configs). It does this without a database, because `ValidateApp` checks the
graph without calling constructors. Missing types, cycles and missing
non-optional inputs then fail `go test ./...` the same way they would fail
`go build` today. The harness's options get the same check implicitly: every
e2e test builds them.

### API

```go
package serverfx // github.com/gritzapp/gritz/internal/server/serverfx — new

// Config is the server's configuration, parsed from gritz server's flags.
type Config struct{ ... }

// AuthConfig configures SSO, session encryption and the app key.
type AuthConfig struct{ ... }

// AtlassianConfig is the Atlassian OAuth client; empty in the e2e harness.
type AtlassianConfig struct{ ClientID, ClientSecret string }

// ParseConfig reads gritz server's flags into a Config.
func ParseConfig(cmd *cli.Command) (*Config, error)

// App returns the server's fx options for cfg.
func App(cfg *Config) fx.Option

// EventLogger logs fx's events to log at debug level.
func EventLogger(log *slog.Logger) fxevent.Logger

// OutcomeHook is one event source's outcome hook, as an outcome_hooks group element.
type OutcomeHook struct {
	Source string
	Hook   jobqueue.OutcomeHook
}

// WrapAPI wraps the RPC implementation; the e2e harness supplies it to mock RPCs.
type WrapAPI func(gritzv1connect.GritzServiceHandler) gritzv1connect.GritzServiceHandler

// DevUser is the --no-auth user every unauthenticated request acts as.
type DevUser struct{ *apiauth.UserInfo }

// Telemetry sets up OpenTelemetry and flushes it on stop.
var Telemetry fx.Option

// Database opens and migrates the database and closes it on stop.
var Database fx.Option

// Auth provides the app key, SSO auth and the MCP OAuth flow.
var Auth fx.Option

// DevAuth provisions the --no-auth dev user and its xat_dev key.
var DevAuth fx.Option

// Services provides the user resolver, pubsub, task service and notifications.
var Services fx.Option

// Jobs provides the job queue client, started with the app and stopped softly.
var Jobs fx.Option

// Routing provides the router, routing and route worker, and gritz's outcome hook.
var Routing fx.Option

// RouteWorker registers the route worker with the job queue client.
var RouteWorker fx.Option

// Webhooks provides the custom and PagerDuty webhook servers.
var Webhooks fx.Option

// GitHub provides the GitHub server, its outcome hook and its reaction worker.
var GitHub fx.Option

// Atlassian provides the Atlassian server.
var Atlassian fx.Option

// API provides the server's HTTP handler tree.
var API fx.Option

// HTTP serves the API on Config.Addr between start and stop.
var HTTP fx.Option

// Archiver runs the auto-archive loop between start and stop.
var Archiver fx.Option

// Scheduler runs the schedule loop between start and stop.
var Scheduler fx.Option
```

```go
package command // github.com/gritzapp/gritz/internal/command — changed

// ServerCommand's flags are unchanged; its Action parses them with
// serverfx.ParseConfig and runs serverfx.App.
var ServerCommand *cli.Command
```

**How it fits:** `gritz server` parses its flags with `ParseConfig`, builds
`fx.New(serverfx.App(cfg))`, starts it, waits for a signal or a `Shutdowner`
call, and stops it. `harness.New` builds an `fxtest` app from the `Services`,
`Routing`, `Webhooks`, `Atlassian` and `API` modules, plus its own store, auth,
process-wide client and RPC wrapper. Component packages don't change.

## Implementation Plan

1. **Config struct** — Delivers: `serverfx.Config` and `ParseConfig`. The
   action reads its flags through them and keeps wiring by hand. No fx yet.
   Depends on: nothing. Verifiable by: `mise run test`, and `mise run dev`
   with and without GitHub configured.
2. **fx and the core modules** — Delivers: the `go.uber.org/fx` dependency,
   and the `Telemetry`, `Database`, `Auth`, `DevAuth` and `Services` modules.
   The action builds them with `fx.New`, `fx.Populate`s their values into the
   rest of the hand-wiring, and calls `app.Start` and `app.Stop` around it, so
   the pool and telemetry close through `OnStop`. It also adds the
   `ValidateApp` test over the modules that exist. Depends on: (1).
   Verifiable by: the graph test, `mise run dev` with and without `--no-auth`
   (the `xat_dev` key still works).
3. **Job queue, routing and GitHub** — Delivers: the `Jobs`, `Routing`,
   `RouteWorker` and `GitHub` modules, the `outcome_hooks` group, and the
   client's start and soft stop as lifecycle hooks. These move together
   because the GitHub hook has to join the group that `Routing` consumes. The
   remaining hand-wired servers `Populate` the client. Depends on: (2).
   Verifiable by: the graph test with GitHub on and off, the e2e suite, and in
   the dev stack a GitHub-configured server reacting to a webhook event.
4. **Background loops** — Delivers: the `Archiver` and `Scheduler` modules,
   with stops that wait for the loops. Depends on: (3) (the scheduler takes the
   client). Verifiable by: the graph test, and a schedule firing in the dev
   stack and being stopped cleanly with SIGTERM.
5. **Webhooks, API and HTTP** — Delivers: the `Webhooks`, `Atlassian`, `API`
   and `HTTP` modules, `Shutdowner` on a `Serve` error, and the final action
   (start, wait, stop). The `WaitGroup` and `signal.NotifyContext` go away.
   Depends on: (4). Verifiable by: the graph test, `mise run dev`, a bound
   `--addr` failing startup with an error, and SIGTERM during a long request
   draining it before the job queue stops.
6. **e2e harness on the modules** — Delivers: `harness.New` building its graph
   with `fxtest` from the server's modules. `WrapAPI` replaces
   `server.Options.Wrap` as the harness's hook. Depends on: (5). Verifiable by:
   the e2e suite, unchanged.

Every step leaves the server running the same components. Only how they're
built changes, plus the shutdown order in (2), (3) and (5), which each PR
describes.

## Trade-offs

What gets worse:

- **Wiring errors move from compile time to startup.** A missing provider, a
  wrong type (`*pubsub.LocalPubSub` provided, `pubsub.Publisher` consumed
  without `fx.As`) or a misspelled group tag compiles fine and fails in
  `fx.New`. The `ValidateApp` test takes back most of this in CI, but a type
  mistake now surfaces as a test failure with a dig error message, not a
  compiler error at the line. Group tags are strings: a misspelled
  `group:"outcome_hook"` produces an empty group, not an error, and the
  routing silently runs no hooks for that source. A test should assert that
  `Routing` has the gritz hook and, with GitHub configured, the GitHub one.
- **The graph is harder to read.** Today, reading top to bottom shows what's
  built from what. After, the order lives in fx's resolution. "Who constructs
  this?" isn't answered by go-to-definition, and the shutdown order depends on
  `HTTP` being last in `App` and on `Telemetry` being an explicit dependency
  of `Database`. Both are comments in `App`, not types. `fx.DotGraph` can dump
  the graph, but nobody will look at it often.
- **Test setup gets a second idiom.** The harness reads as module selection
  plus `Supply`, not calls, and the one-off unit tests keep calling
  constructors directly. Contributors need to know both.
- **New dependency.** `go.uber.org/fx` and `go.uber.org/dig` are new.
  `go.uber.org/zap` and `multierr` are already indirect dependencies. fx is
  stable and maintained by Uber, but it's reflection-based. Startup cost is
  negligible at this graph size, but errors come back as runtime strings.
- **Constructor I/O isn't bounded by fx's start timeout**, and constructors
  get no context, which is unidiomatic for gritz's `ctx`-first style.

Alternatives:

- **Hand wiring, restructured.** Keep plain Go, but split the action into
  `serverapp.Build(cfg *Config, deps Deps) (*App, error)`, with a function per
  concern (`buildJobs`, `buildGitHub`, ...), an `App` with explicit
  `Start(ctx)` and `Stop(ctx)` methods that walk an ordered slice of
  start/stop pairs, and a `Deps` struct the harness fills to substitute the
  store, auth and job client. This addresses the two copies and the
  hand-rolled lifecycle, and keeps every wiring error at compile time. It
  doesn't address the ordering chains or the collections. Each new
  integration still edits `Build` in the spots where it adds a hook, a worker
  and a server, and the GitHub hook, worker and server stay three edits
  apart. With about 25 components this is a real option, and much of the gain
  is here: steps (1) and the lifecycle part of (5) would be the same work. fx
  is preferred because an integration's contributions to shared collections
  then live in one module, and because the harness reuses the server's units
  by leaving modules out, not by a `Deps` struct whose fields grow with every
  substitution.
- **`google/wire` (compile-time generation).** It catches missing providers
  at `go generate` time and generates readable code. It has no lifecycle, so
  start and stop ordering stays hand-written, which is half the problem. It
  has no multibinding, so the outcome hooks map would still be assembled by a
  hand-written provider with a parameter per hook. Optional integrations need
  either an injector per combination or providers that return `nil`, the
  pattern this proposal moves away from. Upstream is no longer actively
  developed. It would add a generator to `mise run generate` for a graph that
  is built in one place.
- **`dig` alone.** The container without fx's lifecycle, modules or
  `Shutdowner`. It saves nothing over fx, since fx is a thin layer on dig, and
  lifecycle is half the problem.
- **fx modules per component package.** Rejected above (Where fx lives): fx
  would spread across about fifteen packages, and the unit of substitution
  would be wrong for the harness.

## Open Questions

- **Is the gap over restructured hand wiring worth the dependency?** The
  first PR (the `Config` struct) is useful either way. Reviewers may prefer to
  stop after it and restructure by hand.
- **Constructor I/O.** Should `store.Open`'s migration and `apiauth.New`'s
  OIDC discovery move into `OnStart` hooks, so `fx.StartTimeout` bounds them
  and `ValidateApp`-style checks stay I/O-free? That would need `*store.Store`
  and `*apiauth.Auth` to exist before they're ready, which their APIs don't
  allow today.
- **Package name and place.** `internal/server/serverfx` sits beside the
  components it wires. `internal/serverapp` would keep fx out of the
  `internal/server` tree entirely.
- **fx's event log.** Debug-level slog (proposed), or `fx.NopLogger` with
  `fx.DotGraph` behind a flag for when the wiring needs debugging.
