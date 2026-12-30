package servercli

import (
	"context"
	"log/slog"

	"github.com/gritzapp/gritz/internal/auth/apiauth"
	"github.com/gritzapp/gritz/internal/auth/oauthflow"
	"github.com/gritzapp/gritz/internal/server"
	"github.com/gritzapp/gritz/internal/server/a2aserver"
	"github.com/gritzapp/gritz/internal/server/a2aservice"
	"github.com/gritzapp/gritz/internal/server/agentservice"
	"github.com/gritzapp/gritz/internal/server/archiver"
	"github.com/gritzapp/gritz/internal/server/atlassianserver"
	"github.com/gritzapp/gritz/internal/server/customserver"
	"github.com/gritzapp/gritz/internal/server/eventrouter"
	"github.com/gritzapp/gritz/internal/server/githubserver"
	"github.com/gritzapp/gritz/internal/server/jobqueue"
	"github.com/gritzapp/gritz/internal/server/notifyserver"
	"github.com/gritzapp/gritz/internal/server/pagerdutyserver"
	"github.com/gritzapp/gritz/internal/server/pubsub"
	"github.com/gritzapp/gritz/internal/server/scheduler"
	"github.com/gritzapp/gritz/internal/server/sessionsweeper"
	"github.com/gritzapp/gritz/internal/server/taskservice"
	"github.com/gritzapp/gritz/internal/store"
	"github.com/gritzapp/gritz/internal/x/otelx"
	"go.uber.org/fx"
	"go.uber.org/fx/fxevent"
)

// App returns gritz server's fx options: ctx, which the constructors
// that do I/O take, each package's module and the config value it reads.
// Optional integrations are included or left out whole, config and module.
func App(ctx context.Context, cfg *Config) fx.Option {
	opts := []fx.Option{
		fx.Supply(
			fx.Annotate(ctx, fx.As(new(context.Context))),
			cfg.AppKey,
			cfg.Store,
			cfg.Auth,
			cfg.OAuth,
			cfg.Server,
			cfg.Jobs,
			cfg.PagerDuty,
			cfg.A2A,
		),
		otelx.Module,
		store.Module,
		apiauth.Module,
		oauthflow.Module,
		server.Module,
		pubsub.Module,
		taskservice.Module,
		agentservice.Module,
		notifyserver.Module,
		eventrouter.Module,
		jobqueue.Module,
		jobqueue.ClientModule,
		customserver.Module,
		pagerdutyserver.Module,
		a2aservice.Module,
		a2aservice.WorkerModule,
		a2aserver.Module,
	}
	if cfg.NoAuth {
		opts = append(opts, server.DevUserModule)
	} else {
		opts = append(opts, sessionsweeper.Module)
	}
	if cfg.GitHub != nil {
		opts = append(opts, fx.Supply(*cfg.GitHub), githubserver.Module)
	}
	if cfg.Atlassian != nil {
		opts = append(opts, fx.Supply(*cfg.Atlassian), atlassianserver.Module)
	}
	if cfg.Archiver != nil {
		opts = append(opts, fx.Supply(*cfg.Archiver), archiver.Module)
	} else {
		opts = append(opts, fx.Invoke(func() { slog.Info("auto-archive disabled (--archive-poll=0)") }))
	}
	if cfg.Scheduler != nil {
		opts = append(opts, fx.Supply(*cfg.Scheduler), scheduler.Module)
	} else {
		opts = append(opts, fx.Invoke(func() { slog.Info("scheduler disabled (--schedule-poll=0)") }))
	}
	// Last: its OnStart runs last, so its OnStop runs first.
	return fx.Options(append(opts, server.HTTPModule)...)
}

// FxLogger logs fx's events to log at debug level, failures included: fx
// returns those from New, Start and Stop, and the action reports them.
func FxLogger(log *slog.Logger) fxevent.Logger {
	l := &fxevent.SlogLogger{Logger: log}
	l.UseLogLevel(slog.LevelDebug)
	l.UseErrorLevel(slog.LevelDebug)
	return l
}
