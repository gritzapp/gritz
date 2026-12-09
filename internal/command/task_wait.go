package command

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/gritzapp/gritz/internal/configfile"
	"github.com/gritzapp/gritz/internal/gritzclient"
	"github.com/gritzapp/gritz/internal/model"
	gritzv1 "github.com/gritzapp/gritz/internal/proto/gritz/v1"
	"github.com/urfave/cli/v3"
)

// TaskWaitCommand blocks until the first of the given tasks stops, for callers
// that can't receive the server's notifications themselves (a Claude Code
// session without channels, a shell script).
//
// It subscribes to the org's notification stream, as `gritz notify` does, and
// reads every task with GetTask each time the stream reports ready (on connect
// and on every reconnect), so a task that stopped before the subscription went
// live, or while it was down, is still seen. Between those, it re-reads a task
// only when a notification names it.
var TaskWaitCommand = &cli.Command{
	Name:      "wait",
	Usage:     "Wait until the first of the given tasks stops",
	ArgsUsage: "<task-id>...",
	Description: "Blocks until one of the tasks is completed, failed or cancelled, or is archived, " +
		"then prints its id, status and name. Exits non-zero unless that task completed.",
	Flags: slices.Concat(configfile.Flags(), []cli.Flag{
		&cli.DurationFlag{
			Name:  "timeout",
			Usage: "Give up and exit non-zero after this long (default: wait forever)",
		},
	}),
	Action: func(ctx context.Context, cmd *cli.Command) error {
		if cmd.Args().Len() == 0 {
			return errors.New("at least one task ID is required")
		}
		var ids []int64
		for _, arg := range cmd.Args().Slice() {
			id, err := strconv.ParseInt(arg, 10, 64)
			if err != nil {
				return fmt.Errorf("invalid task ID %q: %w", arg, err)
			}
			ids = append(ids, id)
		}
		_, cfg, err := configfile.Resolve(cmd)
		if err != nil {
			return err
		}

		ctx, cancel := context.WithCancel(ctx)
		defer cancel()
		timeout := cmd.Duration("timeout")
		if timeout > 0 {
			ctx, cancel = context.WithTimeout(ctx, timeout)
			defer cancel()
		}

		client := gritzclient.New(gritzclient.Options{
			BaseURL:     cfg.Server,
			TokenSource: cfg.TokenSource(ctx),
		})
		// done receives the first outcome: the task that stopped, or the error
		// that ended the wait. The handler runs on the stream's goroutine, which
		// keeps reading until ctx is cancelled, so later outcomes are dropped.
		type outcome struct {
			task *gritzv1.Task
			err  error
		}
		done := make(chan outcome, 1)
		send := func(o outcome) {
			select {
			case done <- o:
			default:
			}
		}
		check := func(id int64) {
			resp, err := client.GetTask(ctx, &gritzv1.GetTaskRequest{Id: id})
			if err != nil {
				if ctx.Err() == nil {
					send(outcome{err: fmt.Errorf("failed to get task %d: %w", id, err)})
				}
				return
			}
			if taskStopped(resp.Task) {
				send(outcome{task: resp.Task})
			}
		}
		nc := gritzclient.NewNotificationClient(gritzclient.NotificationClientOptions{
			BaseURL:     cfg.Server,
			TokenSource: cfg.TokenSource(ctx),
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
		go func() {
			if err := nc.Run(ctx); err != nil && ctx.Err() == nil {
				send(outcome{err: err})
			}
		}()

		var o outcome
		select {
		case o = <-done:
		case <-ctx.Done():
			if errors.Is(ctx.Err(), context.DeadlineExceeded) {
				return fmt.Errorf("no task stopped within %s", timeout)
			}
			return ctx.Err()
		}
		if o.err != nil {
			return o.err
		}
		task := o.task
		status := strings.ToLower(task.Status.String())
		if task.Archived {
			status += ", archived"
		}
		fmt.Fprintf(cmd.Root().Writer, "%d\t%s\t%s\n", task.Id, status, task.Name)
		if task.Status != gritzv1.TaskStatus_COMPLETED {
			return fmt.Errorf("task %d did not complete: %s", task.Id, status)
		}
		return nil
	},
}

// taskStopped reports whether a task has stopped: it reached a terminal status,
// or was archived.
func taskStopped(task *gritzv1.Task) bool {
	switch task.Status {
	case gritzv1.TaskStatus_COMPLETED, gritzv1.TaskStatus_FAILED, gritzv1.TaskStatus_CANCELLED:
		return true
	}
	return task.Archived
}
