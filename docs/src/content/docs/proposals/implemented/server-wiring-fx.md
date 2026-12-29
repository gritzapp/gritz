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

Wire the server with [`go.uber.org/fx`](https://pkg.go.dev/go.uber.org/fx),
in the conventional fx layout: each component package exports its own
`Module`, with its providers, its lifecycle hooks and what it contributes to
shared collections. The package constructors stay as they are, plain
`New(Options)` functions. Each provider is a small unexported function beside
`New`. `internal/command/server.go` parses the flags, supplies each package's
configuration, and lists the modules. The e2e harness lists the package
modules directly. It leaves out the modules it replaces or doesn't run, and
supplies its substitutes.

### Where fx lives

fx is imported by every component package that `gritz server` builds (about
twenty), by `internal/command/server.go` and by the harness. There's no
central package of providers:

- A package's wiring sits next to its constructor. `githubserver.Module`
  provides the server, contributes its outcome hook and registers its reaction
  worker in one place, the package that knows all three. Adding a component
  edits its own package plus one line in the command's module list.
- Constructors keep taking an `Options` struct, and `Module` is added beside
  them, so unit tests (the `eventrouter` route tests and the `scheduler` tests
  call `jobqueue.NewRouting` directly) don't change.
- `server.Options` doesn't embed `fx.In`. `server.Module`'s provider takes an
  unexported params struct and maps it onto `server.Options`, so the fx struct
  tags (`optional`) stay out of the package's API.
- The harness's substitutions mostly follow package lines: it leaves out
  `store.Module`, `apiauth.Module`, `oauthflow.Module` and `jobqueue.Module`,
  and supplies or provides their values itself. The one place they don't is
  `jobqueue`, which exports two modules (see below).

The alternative, one central `serverfx` package that holds every provider, is
under Trade-offs.

### Config

`internal/command/server.go` is the one place that parses flags. Each package
reads its own part of the configuration from a value the command supplies,
and the simplest such value is the package's existing `Options` or `Config`.
The command sets the configuration fields, and the package's provider fills
in the dependency fields from the graph. Packages without configuration
(`taskservice`, `pubsub`, `customserver`, `eventrouter`, ...) get nothing
supplied. `store`, whose `Open` takes a bare DSN, gets one new type,
`store.Config`. Optional integrations are supplied, and their modules listed,
only when configured. That replaces the `IsSet` checks scattered through the
action:

```go
// serverApp returns the fx options of gritz server, from its flags.
func serverApp(cmd *cli.Command) (fx.Option, error) {
	baseURL := cmd.String("base-url")
	appKey, err := appKeyFromFlag(cmd) // decoded, or generated when unset
	if err != nil {
		return nil, err
	}
	opts := []fx.Option{
		fx.Supply(
			appKey,
			store.Config{DSN: cmd.String("db")},
			jobqueue.Options{DSN: cmd.String("db"), Workers: cmd.Int("jobs-workers"), Log: slog.With("component", "jobs")},
			apiauth.Config{ /* auth flags */ },
			oauthflow.Options{BaseURL: baseURL},
			pagerdutyserver.Options{BaseURL: baseURL},
			server.Options{BaseURL: baseURL, CORS: cmd.Bool("cors"), MaxOrgsPerUser: cmd.Int("max-orgs-per-user")},
		),
		// Start order (see Lifecycle): otelx first, then the rest as needed.
		otelx.Module, store.Module, server.Module, apiauth.Module, oauthflow.Module,
		pubsub.Module, taskservice.Module, notifyserver.Module,
		eventrouter.Module, gritzevents.Module, jobqueue.Module, jobqueue.RoutingModule,
		customserver.Module, pagerdutyserver.Module,
	}
	if cmd.Bool("no-auth") {
		opts = append(opts, devAuthModule)
	}
	if cmd.IsSet("github-client-id") {
		opts = append(opts, fx.Supply(githubserver.Options{BaseURL: baseURL, Config: &githubserver.Config{ /* six flags */ }}), githubserver.Module)
	}
	if cmd.IsSet("atlassian-client-id") {
		opts = append(opts, fx.Supply(atlassianserver.Options{ /* ... */ }), atlassianserver.Module)
	}
	if d := cmd.Duration("archive-poll"); d > 0 {
		opts = append(opts, fx.Supply(archiver.Options{Interval: d, BatchSize: cmd.Int("archive-batch")}), archiver.Module)
	}
	if d := cmd.Duration("schedule-poll"); d > 0 {
		opts = append(opts, fx.Supply(scheduler.Options{Interval: d, BatchSize: cmd.Int("schedule-batch")}), scheduler.Module)
	}
	// Last: its OnStart runs last, so its OnStop runs first.
	return fx.Options(append(opts, httpModule(cmd.String("addr")))...), nil
}
```

A supplied `Options` value carries only configuration. Its dependency fields
(`Store`, `Jobs`, `Tasks`, ...) are left zero and set by the provider.

### Modules and providers

| Module | Provides | Contributes / invokes | Lifecycle | Supplied config |
| --- | --- | --- | --- | --- |
| `otelx.Module` | `*otelx.Provider` | invokes its own provider, so it's constructed first | `OnStop`: `Shutdown` | none |
| `store.Module` | `*pgxpool.Pool`, `*store.Store` | | `OnStop`: `pool.Close` | `store.Config` (new) |
| `server.Module` | `*server.StoreUserResolver` (also as `apiauth.UserResolver` and the org resolvers), the store key validator (as `apiauth.KeyValidator`), `*server.Server` | | none | `server.Options` |
| `apiauth.Module` | `*apiauth.Auth` | | none | `apiauth.Config`, `ed25519.PrivateKey` |
| `oauthflow.Module` | `*oauthflow.Auth` | | none | `oauthflow.Options` |
| `pubsub.Module` | `*pubsub.LocalPubSub` as `Publisher` and `Subscriber` | | none | none |
| `taskservice.Module` | `*taskservice.Service` | | none | none |
| `notifyserver.Module` | `*notifyserver.Server` | | none | none |
| `eventrouter.Module` | `*eventrouter.Router` | | none | none |
| `gritzevents.Module` | | gritz's hook to `outcome_hooks` | none | none |
| `jobqueue.Module` | `*jobqueue.Client` | invokes `AddWorker` of the route worker | `OnStart`: `Start`; `OnStop`: `Stop` (soft) | `jobqueue.Options` |
| `jobqueue.RoutingModule` | `*jobqueue.Routing` (from `outcome_hooks`), `*jobqueue.Worker` | | none | none |
| `customserver.Module` | `*customserver.Server` | | none | none |
| `pagerdutyserver.Module` | `*pagerdutyserver.Server` | | none | `pagerdutyserver.Options` |
| `githubserver.Module` (configured only) | `*githubserver.Server` | its hook to `outcome_hooks`; invokes `AddWorker` of its `ReactionWorker` | none | `githubserver.Options` |
| `atlassianserver.Module` (configured only) | `*atlassianserver.Server` | | none | `atlassianserver.Options` |
| `archiver.Module` (`--archive-poll` > 0) | | invokes the loop | `OnStart`: `go Run`; `OnStop`: cancel and wait | `archiver.Options` |
| `scheduler.Module` (`--schedule-poll` > 0) | | invokes the loop | `OnStart`: `go Run`; `OnStop`: cancel and wait | `scheduler.Options` |
| `devAuthModule` (command, `--no-auth` only) | | invokes the dev user and `xat_dev` key provisioning | none | the dev user, set in `apiauth.Config.DevUser` |
| `httpModule` (command) | | invokes the listener | `OnStart`: `net.Listen`, `go Serve`; `OnStop`: `Shutdown` | the address |

The listener and the dev-user bootstrap belong to `gritz server`, not to a
component, so they stay unexported in `internal/command`. `shellserver` and
`apiserver` stay inside `server.New`, as they are now. They get no module,
because `server.New` builds them from its own options, and
`apiserver.Options` is only ever filled there. Pulling them out would change
the `server` package's API, which is outside this proposal.

Optional integrations are handled by including the module or leaving it out.
Constructors that return `nil` for "not configured" aren't used. A consumer of
an optional component takes it with `optional:"true"` and gets `nil` when the
module is absent. In `server`:

```go
type params struct {
	fx.In
	Options   Options // supplied: BaseURL, CORS, MaxOrgsPerUser, Wrap
	Store     *store.Store
	Auth      *apiauth.Auth
	OAuth     *oauthflow.Auth `optional:"true"` // the harness has none
	Publisher pubsub.Publisher
	Tasks     *taskservice.Service
	Notify    *notifyserver.Server
	Router    *eventrouter.Router
	Routing   *jobqueue.Routing
	AppKey    ed25519.PrivateKey
	Resolver  *StoreUserResolver
	Custom    *customserver.Server
	PagerDuty *pagerdutyserver.Server
	GitHub    *githubserver.Server    `optional:"true"`
	Atlassian *atlassianserver.Server `optional:"true"`
}

func provide(p params) *Server {
	opts := p.Options
	opts.Store, opts.Auth, opts.OAuth = p.Store, p.Auth, p.OAuth
	// ... and the rest, field for field
	return New(opts)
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

After, each piece in the package it belongs to. In `jobqueue`, which also
owns the group element type and its tag, since several packages contribute
to it:

```go
package jobqueue

// SourceHook is one event source's outcome hook, as an element of the
// outcome_hooks group.
type SourceHook struct {
	Source string
	Hook   OutcomeHook
}

// HooksGroup tags a provider's SourceHook result into the outcome_hooks group.
const HooksGroup = `group:"outcome_hooks"`

// Module provides the Client, started with the app and stopped softly, and
// registers the route worker with it.
var Module = fx.Module("jobqueue",
	fx.Provide(provideClient),
	fx.Invoke(func(c *Client, w *Worker) { c.AddWorker(w) }),
)

// RoutingModule provides the Routing, with every hook in the outcome_hooks
// group, and the route Worker.
var RoutingModule = fx.Module("jobqueue.routing",
	fx.Provide(
		fx.Annotate(provideRouting, fx.ParamTags(``, ``, HooksGroup)),
		NewWorker,
	),
)

func provideClient(lc fx.Lifecycle, opts Options, st *store.Store) (*Client, error) {
	opts.Store = st
	c, err := New(context.Background(), opts)
	if err != nil {
		return nil, fmt.Errorf("jobs client: %w", err)
	}
	// Start runs after every Invoke, so after every AddWorker.
	lc.Append(fx.StartStopHook(c.Start, c.Stop))
	return c, nil
}

func provideRouting(r *eventrouter.Router, tasks *taskservice.Service, hooks []SourceHook) (*Routing, error) {
	m := map[string]OutcomeHook{}
	for _, h := range hooks {
		if _, dup := m[h.Source]; dup {
			return nil, fmt.Errorf("two outcome hooks for source %q", h.Source)
		}
		m[h.Source] = h.Hook
	}
	return NewRouting(r, tasks, m), nil
}
```

In `gritzevents`:

```go
// Module contributes gritz's outcome hook.
var Module = fx.Module("gritzevents",
	fx.Provide(fx.Annotate(
		func(st *store.Store) jobqueue.SourceHook {
			return jobqueue.SourceHook{Source: Source, Hook: OutcomeHook(st)}
		},
		fx.ResultTags(jobqueue.HooksGroup),
	)),
)
```

In `githubserver`:

```go
// Module provides the Server, contributes its outcome hook and registers its
// reaction worker. The command lists it only when GitHub is configured.
var Module = fx.Module("githubserver",
	fx.Provide(
		provide,
		fx.Annotate(
			func(s *Server) jobqueue.SourceHook { return jobqueue.SourceHook{Source: Source, Hook: s.OutcomeHook} },
			fx.ResultTags(jobqueue.HooksGroup),
		),
	),
	fx.Invoke(func(c *jobqueue.Client, s *Server) { c.AddWorker(s.ReactionWorker()) }),
)

func provide(opts Options, st *store.Store, jobs *jobqueue.Client) (*Server, error) {
	opts.Store, opts.Jobs = st, jobs
	return New(opts)
}
```

And in the command, the GitHub part of `serverApp` is the one `if` that
supplies `githubserver.Options` and lists `githubserver.Module`.

The chain from the problem statement is still there, but nothing in the
source spells out its order. fx works it out from the parameters. An
integration's contributions to the shared collections (hook, worker, routes)
sit in its own package's module, so including or leaving out the module
includes or leaves out all of them.

### Collections

- **Outcome hooks: a value group.** `jobqueue.NewRouting` takes the whole map
  at construction, so the hooks have to be collected before `Routing` is
  built. That is what a value group is for. The group element is
  `jobqueue.SourceHook` (source plus hook), because a group yields a slice
  and `NewRouting` wants a map keyed by source. It lives in `jobqueue`, with
  the `HooksGroup` tag, because `gritzevents` and `githubserver` both
  contribute to it. `provideRouting` turns a duplicate source into a startup
  error. Today a duplicate would silently overwrite in the map literal.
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
  be Invokes like workers, and `SourceHook` and `HooksGroup` would go away.
- The route `Worker` needs the `Client` to complete its jobs, and the `Client`
  needs the `Worker` registered. That isn't a cycle only because `AddWorker`
  mutates instead of taking workers in `jobqueue.Options`. It's also why
  `jobqueue` exports two modules. The harness needs `Routing` and the
  `Worker` without the client's lifecycle and without the route worker's
  registration, because its shared client is already started with a
  dispatcher (see below). With a single `jobqueue.Module`, the harness's
  `AddWorker` on that started client would panic.
- `githubserver.Server` is three things at once: an HTTP handler, an outcome
  hook and a worker factory. `githubserver.Module` has to contribute to three
  places, which is fine in fx and was the awkward part by hand.

### Lifecycle

fx runs `OnStart` hooks in the order they're appended, which is the order the
constructors run in. It runs `OnStop` hooks in reverse, and only for hooks
whose `OnStart` succeeded. Constructors run the first time something needs
them. Invokes run module by module, in the order the modules are listed. So
the command's list sets the start order, and `httpModule` goes last:

1. `otelx.Module` invokes its own provider, so telemetry is set up before
   `store.Open` installs its otelpgx tracer. `OnStop` is `Shutdown`.
2. `store.Module`: no `OnStart`. `store.Open` migrates and builds the pool in
   the provider, as today. `OnStop` closes the pool.
3. `jobqueue.Module`: constructed by its own `AddWorker` Invoke. `OnStart` is
   `Client.Start` (River's start, on `context.Background()` as now so that a
   cancelled start context is not a hard stop). `OnStop` is `Client.Stop(ctx)`,
   the soft stop that lets running jobs finish and then closes its pool.
4. `archiver.Module`, `scheduler.Module`: `OnStart` spawns `Run` on a context
   of its own. `OnStop` cancels it and waits for `Run` to return, or for the
   stop context.
5. `httpModule`: `OnStart` calls `net.Listen` synchronously, so a bound port
   fails `app.Start` instead of a goroutine, then `go Serve(ln)`. A `Serve`
   error other than `http.ErrServerClosed` calls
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
	opts, err := serverApp(cmd)
	if err != nil {
		return err
	}
	app := fx.New(
		opts,
		fx.WithLogger(func() fxevent.Logger { return fxLogger(slog.Default()) }),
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
`signal.NotifyContext` goes away. `fxLogger` is `fxevent.SlogLogger` with its
records at debug level, so a normal start doesn't log fx's provide and invoke
lines.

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
- **The per-test graph is an fx app** that lists the package modules
  directly. The harness leaves out the modules whose values it substitutes or
  doesn't run, supplies or provides the substitutes, and keeps its own
  `httptest` server. Because each substituted value's module is left out, a
  plain `fx.Supply` or `fx.Provide` is enough. Nothing needs `fx.Replace` or
  `fx.Decorate`, so the replaced constructors and their lifecycle hooks never
  enter the test's app:

  | Package module | In the harness |
  | --- | --- |
  | `otelx`, `store` | left out; `fx.Supply(st)` from `teststore.New(t)` |
  | `apiauth`, `oauthflow`, `devAuthModule` | left out; a harness provider, `newTestAuth`, builds `*apiauth.Auth` with the `e2e-dev` `DevUser`, and the app key is supplied |
  | `server`, `pubsub`, `taskservice`, `notifyserver`, `eventrouter`, `gritzevents`, `customserver`, `pagerdutyserver`, `atlassianserver` | kept as they are |
  | `jobqueue.RoutingModule` | kept |
  | `jobqueue.Module` | left out; `fx.Supply(processJobs)`, so the shared client gets no lifecycle hooks in the test's app, and the route worker isn't registered on it. The harness `Populate`s `*jobqueue.Worker` into `routeWorkers` instead |
  | `githubserver`, `archiver`, `scheduler`, `httpModule` | left out (`FireSchedule` keeps building its one-shot scheduler on `claimOne`) |

  ```go
  var srv *server.Server
  app := fxtest.New(t,
  	fx.NopLogger,
  	fx.Supply(st, appKey, jobs),
  	fx.Supply(
  		server.Options{BaseURL: baseURL, MaxOrgsPerUser: opts.MaxOrgsPerUser, Wrap: s.route},
  		pagerdutyserver.Options{BaseURL: baseURL},
  		atlassianserver.Options{BaseURL: baseURL},
  	),
  	fx.Provide(newTestAuth),
  	server.Module, pubsub.Module, taskservice.Module, notifyserver.Module,
  	eventrouter.Module, gritzevents.Module, jobqueue.RoutingModule,
  	customserver.Module, pagerdutyserver.Module, atlassianserver.Module,
  	fx.Populate(&srv, &s.tasks, &s.routes),
  )
  app.RequireStart()
  t.Cleanup(app.RequireStop)
  ```

  With those modules left out, the test's app registers no lifecycle hooks,
  so `RequireStart` and `RequireStop` are no-ops that keep the harness honest
  if a kept module ever adds one. Construction is the part that was duplicated,
  and it's the part fx takes over. The RPC mocks reach the server through
  `server.Options.Wrap`, supplied like any other configuration. `newTestAuth`
  is the one provider only the harness has.

The harness's teardown order (mocks, runs, runner, sandboxes, then the server)
is unchanged. The `httptest` server is still closed by its own `t.Cleanup`,
registered before the app's.

### Other commands

Only `gritz server` builds this graph. `gritz runner`, `gritz driver`,
`gritz mcp` and the rest build unrelated, smaller graphs (`runner.Serve`,
`driverserver.New`) and stay hand-wired. Some of them import packages that
now export a `Module` (`otelx`, `store`) but don't use it. Nothing outside the
command and the harness calls `server.New`, `jobqueue.New` or
`githubserver.New`. The unit tests that call `jobqueue.NewRouting`,
`scheduler.New` or `shellserver.New` directly are untouched, because the
constructors don't change.

### Catching wiring errors before startup

A missing provider is an `fx.New` error at startup, not a compile error. A
test in `internal/command`, `TestAppGraph`, runs `fx.ValidateApp` on
`serverApp` for each combination of optional modules (GitHub, Atlassian,
`--no-auth`, archiver, scheduler: 32 flag sets). It does this without a
database, because `ValidateApp` checks the graph without calling
constructors. Missing types, cycles and missing non-optional inputs then fail
`go test ./...` the same way they would fail `go build` today. The harness's
options get the same check implicitly: every e2e test builds them.

### API

Each package below adds a `Module` and nothing else, apart from `store` and
`jobqueue`:

```go
package otelx // github.com/gritzapp/gritz/internal/x/otelx — changed

// Module sets up OpenTelemetry first and flushes it on stop. // new
var Module fx.Option
```

```go
package store // github.com/gritzapp/gritz/internal/store — changed

// Config configures the server's database. // new
type Config struct{ DSN string }

// Module opens and migrates the database and closes it on stop. // new
var Module fx.Option
```

```go
package jobqueue // github.com/gritzapp/gritz/internal/server/jobqueue — changed

// SourceHook is one event source's outcome hook, as an outcome_hooks group element. // new
type SourceHook struct {
	Source string
	Hook   OutcomeHook
}

// HooksGroup tags a SourceHook into the outcome_hooks group. // new
const HooksGroup = `group:"outcome_hooks"`

// Module provides the Client, started and stopped softly with the app, and registers the route worker. // new
var Module fx.Option

// RoutingModule provides the Routing, from the outcome_hooks group, and the route Worker. // new
var RoutingModule fx.Option
```

```go
// Each of these packages adds one declaration. // new

// Module provides the user resolver, the key validator and the Server. (server)
// Module provides Auth from the supplied Config and app key. (apiauth)
// Module provides the OAuth flow from the supplied Options. (oauthflow)
// Module provides the local pubsub as Publisher and Subscriber. (pubsub)
// Module provides the task Service. (taskservice)
// Module provides the notification Server. (notifyserver)
// Module provides the Router. (eventrouter)
// Module contributes gritz's outcome hook. (gritzevents)
// Module provides the custom webhook Server. (customserver)
// Module provides the PagerDuty Server. (pagerdutyserver)
// Module provides the Server, its outcome hook and its reaction worker. (githubserver)
// Module provides the Atlassian Server. (atlassianserver)
// Module runs the auto-archive loop between start and stop. (archiver)
// Module runs the schedule loop between start and stop. (scheduler)
var Module fx.Option
```

```go
package command // github.com/gritzapp/gritz/internal/command — changed

// ServerCommand's flags are unchanged; its Action builds the app from them
// (the unexported serverApp, httpModule, devAuthModule and fxLogger) and
// runs it.
var ServerCommand *cli.Command
```

**How it fits:** `gritz server` parses its flags in `serverApp`, which
supplies each package's configuration and lists the package modules. It then
builds `fx.New`, starts the app, waits for a signal or a `Shutdowner` call,
and stops it. `harness.New` builds an `fxtest` app from the package modules
it keeps, plus its own store, auth, process-wide client and `server.Options`
with its RPC wrapper. Each component's constructor is unchanged. Its module's
provider fills the constructor's dependency fields from the graph.

## Implementation Plan

1. **Flag parsing** — Delivers: the action reads its flags into the
   packages' `Options` and `Config` values (and `store.Config`) up front, and
   keeps wiring by hand. No fx yet.
   Depends on: nothing. Verifiable by: `mise run test`, and `mise run dev`
   with and without GitHub configured.
2. **fx and the core modules** — Delivers: the `go.uber.org/fx` dependency,
   and the `Module` of `otelx`, `store`, `apiauth`, `oauthflow`, `pubsub`,
   `taskservice` and `notifyserver`, the resolver and key validator part of
   `server.Module`, and `devAuthModule`.
   The action builds them with `fx.New`, `fx.Populate`s their values into the
   rest of the hand-wiring, and calls `app.Start` and `app.Stop` around it, so
   the pool and telemetry close through `OnStop`. It also adds the
   `ValidateApp` test over the modules that exist. Depends on: (1).
   Verifiable by: the graph test, `mise run dev` with and without `--no-auth`
   (the `xat_dev` key still works).
3. **Job queue, routing and GitHub** — Delivers: `jobqueue.Module`,
   `jobqueue.RoutingModule` (with `SourceHook` and `HooksGroup`), and the
   `Module` of `eventrouter`, `gritzevents` and `githubserver`, and the
   client's start and soft stop as lifecycle hooks. These move together
   because the GitHub hook has to join the group that `RoutingModule` consumes. The
   remaining hand-wired servers `Populate` the client. Depends on: (2).
   Verifiable by: the graph test with GitHub on and off, the e2e suite, and in
   the dev stack a GitHub-configured server reacting to a webhook event.
4. **Background loops** — Delivers: `archiver.Module` and `scheduler.Module`,
   with stops that wait for the loops. Depends on: (3) (the scheduler takes the
   client). Verifiable by: the graph test, and a schedule firing in the dev
   stack and being stopped cleanly with SIGTERM.
5. **Webhooks, API and HTTP** — Delivers: the `Module` of `customserver`,
   `pagerdutyserver` and `atlassianserver`, the rest of `server.Module`,
   `httpModule`, `Shutdowner` on a `Serve` error, and the final action
   (start, wait, stop). The `WaitGroup` and `signal.NotifyContext` go away.
   Depends on: (4). Verifiable by: the graph test, `mise run dev`, a bound
   `--addr` failing startup with an error, and SIGTERM during a long request
   draining it before the job queue stops.
6. **e2e harness on the modules** — Delivers: `harness.New` building its graph
   with `fxtest` from the package modules, supplying `server.Options` with
   its `Wrap`. Depends on: (5). Verifiable by:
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
  `httpModule` being last in the command's list and on `otelx.Module` being
  first and invoking its own provider. Both are comments, not types. `fx.DotGraph` can dump
  the graph, but nobody will look at it often.
- **Test setup gets a second idiom.** The harness reads as module selection
  plus `Supply`, not calls, and the one-off unit tests keep calling
  constructors directly. Contributors need to know both.
- **New dependency.** `go.uber.org/fx` and `go.uber.org/dig` are new.
  `go.uber.org/zap` and `multierr` are already indirect dependencies. fx is
  stable and maintained by Uber, but it's reflection-based. Startup cost is
  negligible at this graph size, but errors come back as runtime strings.
- **fx in every component package.** About twenty packages import fx, so
  the dependency isn't confined to the wiring. Their providers fill a
  supplied `Options` value's dependency fields, which means one struct now
  carries configuration from the command and dependencies from the graph, and
  a dependency field set in the supplied value is silently overwritten.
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
  then live in its own package's module, and because the harness reuses the server's units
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
- **One central `serverfx` package of providers.** Component packages stay
  fx-free, and a single `internal/server/serverfx` package holds every
  provider, cut into modules by what the harness substitutes (`Database`,
  `Auth`, `Services`, `Jobs`, `Routing`, `RouteWorker`, `Webhooks`, `GitHub`,
  `API`, `HTTP`, ...), with one `Config` struct and an `App(cfg)` that lists
  them. It keeps fx and its struct tags in one package, and it needs neither
  `store.Config` nor a second `jobqueue` module. It was rejected for the
  conventional layout because it puts each provider away from the
  constructor it calls. An integration's hook, worker and server would be
  wired in a package that has to import every component. A new component
  would mean editing `serverfx` as well as its own package, and the harness
  would compose modules defined by someone else's cut, not by the packages it
  uses.

## Open Questions

- **Is the gap over restructured hand wiring worth the dependency?** The
  first PR (parsing the flags up front) is useful either way. Reviewers may prefer to
  stop after it and restructure by hand.
- **Constructor I/O.** Should `store.Open`'s migration and `apiauth.New`'s
  OIDC discovery move into `OnStart` hooks, so `fx.StartTimeout` bounds them
  and `ValidateApp`-style checks stay I/O-free? That would need `*store.Store`
  and `*apiauth.Auth` to exist before they're ready, which their APIs don't
  allow today.
- **Config delivery.** Supplying each package's existing `Options` (with its
  dependency fields left zero) needs only one new type. Per-package `Config`
  types that hold only configuration would be cleaner to read and harder to
  misuse, but they add a type to about a dozen packages.
- **fx's event log.** Debug-level slog (proposed), or `fx.NopLogger` with
  `fx.DotGraph` behind a flag for when the wiring needs debugging.
