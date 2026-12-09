// Package fxx holds fx helpers.
package fxx

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"go.uber.org/fx"
)

// AppendLoop runs run on a context of its own from start, and on stop
// cancels it and waits for run to return, or for the stop context.
func AppendLoop(lc fx.Lifecycle, log *slog.Logger, name string, run func(context.Context) error) {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	lc.Append(fx.Hook{
		OnStart: func(context.Context) error {
			go func() {
				defer close(done)
				if err := run(ctx); err != nil && !errors.Is(err, context.Canceled) {
					log.Error(name+" exited with error", "err", err)
				}
			}()
			return nil
		},
		OnStop: func(stopCtx context.Context) error {
			cancel()
			select {
			case <-done:
				return nil
			case <-stopCtx.Done():
				return fmt.Errorf("%s: %w", name, stopCtx.Err())
			}
		},
	})
}

// NopLifecycle drops the hooks appended to it, for a component built outside
// an fx app and started and stopped by hand.
var NopLifecycle fx.Lifecycle = nopLifecycle{}

type nopLifecycle struct{}

func (nopLifecycle) Append(fx.Hook) {}
