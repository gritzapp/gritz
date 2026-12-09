// Package taskcli holds the logic behind the `gritz task` commands that is
// more than a single RPC.
package taskcli

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"time"

	"golang.org/x/oauth2"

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
			BaseURL:     opts.BaseURL,
			TokenSource: opts.TokenSource,
		}),
	}
}

// outcome is how a Wait ends: the task that stopped, or the error that ended
// it.
type outcome struct {
	task *model.Task
	err  error
}

// Wait blocks until the first of ids stops (a terminal status, or archived)
// and returns it.
func (w *Waiter) Wait(ctx context.Context, ids []int64) (*model.Task, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	// done receives the first outcome. The handler runs on the stream's
	// goroutine, which keeps reading until ctx is cancelled, so later outcomes
	// are dropped.
	done := make(chan outcome, 1)
	send := func(o outcome) {
		select {
		case done <- o:
		default:
		}
	}
	check := func(id int64) {
		resp, err := w.client.GetTask(ctx, &gritzv1.GetTaskRequest{Id: id})
		if err != nil {
			if ctx.Err() == nil {
				send(outcome{err: fmt.Errorf("failed to get task %d: %w", id, err)})
			}
			return
		}
		task := protoconv.TaskFromProto(resp.Task)
		if task.Archived || task.Status.IsTerminal() {
			send(outcome{task: task})
		}
	}
	nc := gritzclient.NewNotificationClient(gritzclient.NotificationClientOptions{
		BaseURL:     w.baseURL,
		TokenSource: w.tokenSource,
		Handler: func(n model.Notification) {
			switch n.Type {
			case "ready":
				for _, id := range ids {
					check(id)
				}
			case "change":
				var changed []int64
				for _, r := range n.Resources {
					if r.Type == "task" && slices.Contains(ids, r.ID) && !slices.Contains(changed, r.ID) {
						changed = append(changed, r.ID)
					}
				}
				for _, id := range changed {
					check(id)
				}
			}
		},
	})
	// The poll runs beside the stream's handler, so check may run on both at
	// once; send keeps only the first outcome either way.
	go func() {
		ticker := time.NewTicker(w.pollInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				for _, id := range ids {
					check(id)
				}
			case <-ctx.Done():
				return
			}
		}
	}()
	go func() {
		if err := nc.Run(ctx); err != nil && ctx.Err() == nil {
			send(outcome{err: err})
		}
	}()

	select {
	case o := <-done:
		return o.task, o.err
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}
