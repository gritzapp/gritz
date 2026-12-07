package eventrouter

import (
	"context"

	"github.com/gritzapp/gritz/internal/model"
	"github.com/gritzapp/gritz/internal/server/taskservice"
)

// Sync routes events synchronously, in the request that produced them: in
// each org they reach, it locks their resource and routes them in a
// transaction of its own, then hands the outcomes to OnRouteOutcome.
//
// It is temporary. The webhook handlers move to the event queue, and
// TestEvent fire and FireSchedule to the queue's shared routing with its
// outcome hooks, in later slices of the event-queue proposal, which delete it.
type Sync struct {
	Router *Router
	// Tasks opens the transaction each org's routing runs in.
	Tasks *taskservice.Service

	// OnRouteOutcome, if set, is called synchronously once per event and org
	// with a delivery or a trigger match, after that org's transaction
	// commits, with the request context. Sync imposes no concurrency or
	// lifetime policy — the callback owns that (e.g. spawning its own
	// goroutine). Optional — nil disables it.
	OnRouteOutcome func(ctx context.Context, outcome RouteOutcome)
}

// Route routes the event in every org it reaches (see store.ListEventOrgs),
// one transaction per org (see RouteOrg). An error stops at the org it
// happened in; the orgs before it stay routed. An event with no URL names no
// resource and routes nowhere. Returns the number of tasks the event was
// added to or created.
func (s *Sync) Route(ctx context.Context, input model.InputEvent) (int, error) {
	if input.URL == "" {
		return 0, nil
	}
	orgs, err := s.Router.Store.ListEventOrgs(ctx, nil, input.UserID, input.Orgs)
	if err != nil {
		return 0, err
	}
	var n int
	for _, orgID := range orgs {
		outcomes, err := s.RouteOrg(ctx, orgID, []model.InputEvent{input})
		if err != nil {
			return 0, err
		}
		for _, outcome := range outcomes {
			for _, d := range outcome.Deliveries {
				if d.EventID != 0 {
					n++
				}
			}
			for _, m := range outcome.Triggers {
				if m.TaskID != 0 {
					n++
				}
			}
		}
	}
	return n, nil
}

// RouteOrg routes events in orgID in a transaction of its own: it takes the
// lock of their resource and routes them in order (see Router.Route). Once
// the transaction commits it hands each outcome with a delivery or a trigger
// match to OnRouteOutcome, and returns one outcome per event. An error rolls
// every event back.
//
// The events are one producer call's, about one resource: they share their
// URL.
func (s *Sync) RouteOrg(ctx context.Context, orgID int64, events []model.InputEvent) ([]RouteOutcome, error) {
	for _, input := range events[1:] {
		if input.URL != events[0].URL {
			panic("eventrouter: RouteOrg of events on different resources")
		}
	}
	outcomes, err := s.Tasks.InTxValue(ctx, func(tx *taskservice.Tx) ([]RouteOutcome, error) {
		resource, err := s.Router.Resource(ctx, tx.SQL(), orgID, events[0])
		if err != nil {
			return nil, err
		}
		if err := s.Router.Store.LockResource(ctx, tx.SQL(), orgID, resource); err != nil {
			return nil, err
		}
		return s.Router.Route(ctx, tx, orgID, events)
	})
	if err != nil {
		return nil, err
	}
	if s.OnRouteOutcome != nil {
		for _, outcome := range outcomes {
			if len(outcome.Deliveries) > 0 || len(outcome.Triggers) > 0 {
				s.OnRouteOutcome(ctx, outcome)
			}
		}
	}
	return outcomes, nil
}
