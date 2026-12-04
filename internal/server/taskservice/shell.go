package taskservice

import (
	"context"
	"fmt"

	"github.com/gritzapp/gritz/internal/domain"
)

// OpenShell starts a finished task with the given debug-shell session. The
// re-spawned driver reads the session and serves a shell instead of running
// the agent.
//
// A debug shell is only for inspecting a finished task's preserved filesystem,
// never for interrupting a live run, so the task must be in a terminal status:
// starting a non-terminal task would kill or displace its running sandbox. The
// session is set in the same transaction as the start, so it is durable before
// the command becomes visible to the runner; the driver reads it once.
//
// The timeline records it as a restart: bringing a finished task back up is the
// same transition, and shell runs are deliberately indistinguishable from agent
// runs.
func (tx *Tx) OpenShell(ctx context.Context, a Actor, ref Ref, session string) error {
	_, err := tx.change(ctx, a, ref, func(task *domain.Task) (record, error) {
		if !task.Status.IsTerminal() {
			return record{}, fmt.Errorf("cannot open shell for task with status %s: task must be in a terminal state: %w", task.Status, ErrInvalidTransition)
		}
		// The task is terminal, so the start brings up a fresh (shell) run
		// against the preserved disk without killing anything.
		if !task.Start() {
			return record{}, fmt.Errorf("cannot open shell for task with status %s: %w", task.Status, ErrInvalidTransition)
		}
		task.ShellSession = session
		return record{
			kind:    domain.LifecycleKindRestarted,
			action:  "restarted",
			message: fmt.Sprintf("Shell session opened for task %d.", task.ID),
		}, nil
	})
	return err
}

// ClearShellSession clears a closed debug-shell session from the task in orgID
// that holds it, so a later start of that task runs the agent rather than
// another shell. It does nothing if no task holds the session.
func (tx *Tx) ClearShellSession(ctx context.Context, session string, orgID int64) error {
	return tx.s.store.ClearShellSession(ctx, tx.sql, session, orgID)
}
