package command

import (
	"context"
	"log/slog"
	"os"
	"time"

	"github.com/gritzapp/gritz/internal/server/servercli"
	"github.com/gritzapp/gritz/internal/x/logctx"
	"github.com/urfave/cli/v3"
	"go.uber.org/fx"
	"go.uber.org/fx/fxevent"
)

var ServerCommand = &cli.Command{
	Name:  "server",
	Usage: "Start the gritz server",
	Flags: servercli.Flags,
	Action: func(ctx context.Context, cmd *cli.Command) error {
		// Enrich logs with org_id, task_id and trace_id from the context. The
		// handler must be a concrete one (not slog.Default().Handler()): the
		// default handler emits through the log package, and slog.SetDefault
		// reroutes the log package back through this handler, so wrapping the
		// default handler would deadlock on the first record.
		slog.SetDefault(slog.New(logctx.NewHandler(slog.NewTextHandler(os.Stderr, nil))))
		cfg, err := servercli.Parse(cmd)
		if err != nil {
			return err
		}
		app := fx.New(
			servercli.App(ctx, cfg),
			fx.WithLogger(func() fxevent.Logger { return servercli.FxLogger(slog.Default()) }),
			// HTTP's drain, the loops and the job queue's soft stop, one after
			// another.
			fx.StopTimeout(60*time.Second),
		)
		if err := app.Err(); err != nil {
			return err
		}
		if err := app.Start(ctx); err != nil {
			return err
		}
		sig := <-app.Wait() // SIGINT, SIGTERM or a Shutdowner call
		stopCtx, cancel := context.WithTimeout(context.Background(), app.StopTimeout())
		defer cancel()
		if err := app.Stop(stopCtx); err != nil {
			return err
		}
		slog.Info("server stopped")
		if sig.ExitCode != 0 {
			return cli.Exit("server stopped on an error", sig.ExitCode)
		}
		return nil
	},
}
