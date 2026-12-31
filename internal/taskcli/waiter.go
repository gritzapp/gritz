// Package taskcli holds the logic behind the `gritz task` commands that is
// more than a single RPC.
package taskcli

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"sync"
	"time"

	"golang.org/x/oauth2"

	"github.com/gritzapp/gritz/internal/compat"
	"github.com/gritzapp/gritz/internal/gritzclient"
	"github.com/gritzapp/gritz/internal/model"
	gritzv1 "github.com/gritzapp/gritz/internal/proto/gritz/v1"
	"github.com/gritzapp/gritz/internal/protoconv"
)

// WaiterOptions configures a Waiter.
type WaiterOptions struct {
	// BaseURL is the server URL (e.g. https://gritz.dev).
	BaseURL string
	// TokenSource supplies the bearer token for the RPCs and the
	// notification stream.
	TokenSource oauth2.TokenSource
	// PollInterval is how often Wait reads every task regardless of
	// notifications, as a backstop for ones the stream drops. Defaults to
	// DefaultPollInterval.
	PollInterval time.Duration
}

// DefaultPollInterval is the default WaiterOptions.PollInterval.
const DefaultPollInterval = 30 * time.Second

// Waiter waits for tasks to stop.
//
// It subscribes to the org's notification stream, as `gritz notify` does, and
// reads every task with GetTask each time the stream reports ready (on connect
// and on every reconnect), so a task that stopped before the subscription went
// live, or while it was down, is still seen. Between those, it re-reads a task
// only when a notification names it. Notifications aren't guaranteed to
// arrive, so it also reads every task each PollInterval.
type Waiter struct {
	baseURL      string
	tokenSource  oauth2.TokenSource
	pollInterval time.Duration
	client       gritzclient.Client
}

// NewWaiter returns a new Waiter.
func NewWaiter(opts WaiterOptions) *Waiter {
	return &Waiter{
		baseURL:      opts.BaseURL,
		tokenSource:  opts.TokenSource,
		pollInterval: cmp.Or(opts.PollInterval, DefaultPollInterval),
		client: gritzclient.New(gritzclient.Options{
			Component:   compat.CLI,
			BaseURL:     opts.BaseURL,
			TokenSource: opts.TokenSource,
		}),
	}
}

// Wait blocks until the first of ids stops (a terminal status, or archived)
// and returns it.
//
// The stream's handler and the poll only decide which tasks to look at: they
// send their ids over checks. Wait itself ranges over checks, reads each task
// and returns the first that has stopped. checks closes once ctx is done and
// both producers have returned.
func (w *Waiter) Wait(ctx context.Context, ids []int64) (*model.Task, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	checks := make(chan int64)
	send := func(ids ...int64) {
		for _, id := range ids {
			select {
			case checks <- id:
			case <-ctx.Done():
				return
			}
		}
	}
	nc := gritzclient.NewNotificationClient(gritzclient.NotificationClientOptions{
		Component:   compat.CLI,
		BaseURL:     w.baseURL,
		TokenSource: w.tokenSource,
		Handler: func(n model.Notification) {
			switch n.Type {
			case "ready":
				send(ids...)
			case "change":
				var changed []int64
				for _, r := range n.Resources {
					if r.Type == "task" && slices.Contains(ids, r.ID) && !slices.Contains(changed, r.ID) {
						changed = append(changed, r.ID)
					}
				}
				send(changed...)
			}
		},
	})
	var wg sync.WaitGroup
	// Run reconnects on its own and only returns once ctx is done, so the
	// stream has no error for Wait to return.
	wg.Go(func() {
		if err := nc.Run(ctx); ctx.Err() == nil {
			panic(fmt.Sprintf("taskcli: NotificationClient.Run returned before ctx was done: %v", err))
		}
	})
	wg.Go(func() {
		ticker := time.NewTicker(w.pollInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				send(ids...)
			case <-ctx.Done():
				return
			}
		}
	})
	go func() {
		wg.Wait()
		close(checks)
	}()

	for id := range checks {
		resp, err := w.client.GetTask(ctx, &gritzv1.GetTaskRequest{Id: id})
		if err != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			return nil, fmt.Errorf("failed to get task %d: %w", id, err)
		}
		task := protoconv.TaskFromProto(resp.Task)
		if task.Archived || task.Status.IsTerminal() {
			return task, nil
		}
	}
	return nil, ctx.Err()
}
