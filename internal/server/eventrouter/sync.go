package eventrouter

import (
	"context"

	"github.com/gritzapp/gritz/internal/model"
	"github.com/gritzapp/gritz/internal/server/taskservice"
)

// Sync routes events synchronously, in the request that produced them, in a
// transaction of its own.
//
// It is temporary. TestEvent fire and FireSchedule move to the event queue's
// shared routing with its outcome hooks in a later slice of the event-queue
// proposal, which deletes it.
type Sync struct {
	Router *Router
	// Tasks opens the transaction each routing runs in.
	Tasks *taskservice.Service
}

// RouteOrg routes events in orgID in a transaction of its own (see
// Router.Route), and returns one outcome per event. An error rolls every
// event back.
func (s *Sync) RouteOrg(ctx context.Context, orgID int64, events []model.InputEvent) ([]RouteOutcome, error) {
	return s.Tasks.InTxValue(ctx, func(tx *taskservice.Tx) ([]RouteOutcome, error) {
		return s.Router.Route(ctx, tx, orgID, events)
	})
}
