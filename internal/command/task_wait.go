package command

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/gritzapp/gritz/internal/configfile"
	"github.com/gritzapp/gritz/internal/model"
	"github.com/gritzapp/gritz/internal/taskcli"
	"github.com/urfave/cli/v3"
)

// TaskWaitCommand blocks until the first of the given tasks stops, for callers
// that can't receive the server's notifications themselves (a Claude Code
// session without channels, a shell script).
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

		timeout := cmd.Duration("timeout")
		if timeout > 0 {
			var cancel context.CancelFunc
			ctx, cancel = context.WithTimeout(ctx, timeout)
			defer cancel()
		}
		waiter := taskcli.NewWaiter(taskcli.WaiterOptions{
			BaseURL:     cfg.Server,
			TokenSource: cfg.TokenSource(ctx),
		})
		task, err := waiter.Wait(ctx, ids)
		if errors.Is(err, context.DeadlineExceeded) {
			return fmt.Errorf("no task stopped within %s", timeout)
		}
		if err != nil {
			return err
		}

		status := strings.ToLower(task.Status.String())
		if task.Archived {
			status += ", archived"
		}
		fmt.Fprintf(cmd.Root().Writer, "%d\t%s\t%s\n", task.ID, status, task.Name)
		if task.Status != model.TaskStatusCompleted {
			return fmt.Errorf("task %d did not complete: %s", task.ID, status)
		}
		return nil
	},
}
