package harness

import (
	"context"

	"github.com/gritzapp/gritz/internal/model"
	"github.com/gritzapp/gritz/internal/server/scheduler"
	"github.com/gritzapp/gritz/internal/store"
	"github.com/gritzapp/gritz/internal/x/fxx"
	"github.com/jackc/pgx/v5"
)

// FireSchedule fires the agent's schedule once through the server's
// scheduler, as a tick does when the schedule is due, whether or not it is:
// no RPC moves a schedule's clock, and the test database is shared, so the
// tick claims only this schedule rather than every due one. It returns once
// the event the tick enqueued is routed.
func (o *Org) FireSchedule(agentID, id int64) {
	t := o.server.t
	t.Helper()
	sched := scheduler.New(scheduler.Params{
		// The tick is driven below; the loop never runs.
		Lifecycle: fxx.NopLifecycle,
		Store:     claimOne{Store: o.server.Store, orgID: o.ID, agentID: agentID, id: id},
		Tasks:     o.server.tasks,
		Events:    o.server.jobs,
	})
	if err := sched.Tick(t.Context()); err != nil {
		t.Fatalf("fire schedule %d: %v", id, err)
	}
	o.server.drainEvents()
}

// claimOne is the server's store with the scheduler's claim narrowed to one
// schedule, locked as ClaimDueSchedules locks the rows it claims.
type claimOne struct {
	*store.Store
	orgID, agentID, id int64
}

func (c claimOne) ClaimDueSchedules(ctx context.Context, tx pgx.Tx, limit int) ([]*model.Schedule, error) {
	scheds, err := c.LockAgentSchedules(ctx, tx, c.orgID, c.agentID)
	if err != nil {
		return nil, err
	}
	sched, ok := scheds[c.id]
	if !ok {
		return nil, pgx.ErrNoRows
	}
	return []*model.Schedule{sched}, nil
}
