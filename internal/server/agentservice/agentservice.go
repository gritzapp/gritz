// Package agentservice makes every change to an agent. Transports call it
// instead of writing agents to the store themselves: it opens the transaction,
// validates the agent, reschedules its schedules, writes the rows, and
// publishes the notification after commit.
package agentservice

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/gritzapp/gritz/internal/model"
	"github.com/gritzapp/gritz/internal/server/eventrouter"
	"github.com/gritzapp/gritz/internal/server/pubsub"
	"github.com/gritzapp/gritz/internal/store"
	"github.com/gritzapp/gritz/internal/taskvar"
	"github.com/jackc/pgx/v5"
	"go.uber.org/fx"
)

// ErrNotFound reports that the org has no such live agent.
var ErrNotFound = errors.New("agent not found")

// ErrInUse reports that an unarchived task still belongs to the agent.
var ErrInUse = errors.New("agent in use")

// InvalidError reports that the agent was rejected by validation. Its message
// is the reason alone, as the caller should read it.
type InvalidError struct {
	Err error
}

func (e *InvalidError) Error() string { return e.Err.Error() }

func (e *InvalidError) Unwrap() error { return e.Err }

func invalidf(format string, args ...any) error {
	return &InvalidError{Err: fmt.Errorf(format, args...)}
}

// Params configures a Service.
type Params struct {
	fx.In

	Log       *slog.Logger `optional:"true"`
	Store     *store.Store
	Publisher pubsub.Publisher
}

// Service makes every change to an agent.
type Service struct {
	log       *slog.Logger
	store     *store.Store
	publisher pubsub.Publisher
}

// New returns a Service. Store and Publisher are required.
func New(params Params) *Service {
	if params.Store == nil || params.Publisher == nil {
		panic("agentservice: New requires a Store and a Publisher")
	}
	return &Service{
		log:       cmp.Or(params.Log, slog.Default()),
		store:     params.Store,
		publisher: params.Publisher,
	}
}

// Actor is who makes a change. UserID and ClientID are stamped on the
// change's notification.
type Actor struct {
	UserID   string
	ClientID string
}

// Create validates agent and saves it as a new agent of agent.OrgID, with
// new schedules: any IDs it carries are dropped. It returns an *InvalidError
// when the agent is rejected.
func (s *Service) Create(ctx context.Context, actor Actor, agent *model.Agent) error {
	agent.ID = 0
	now := time.Now()
	for _, sched := range agent.Schedules {
		sched.ID = 0
	}
	err := s.store.WithTx(ctx, nil, func(tx pgx.Tx) error {
		if err := s.validateAgent(ctx, tx, agent); err != nil {
			return err
		}
		for _, sched := range agent.Schedules {
			// Validated above, so Next can't fail.
			if err := sched.Reschedule(nil, now); err != nil {
				return err
			}
		}
		if err := s.store.CreateAgent(ctx, tx, agent); err != nil {
			return err
		}
		return tx.Commit(ctx)
	})
	if err != nil {
		return err
	}
	s.log.InfoContext(ctx, "agent created", "id", agent.ID, "name", agent.Name)
	s.publish(actor, agent.OrgID, "created", agent.ID)
	return nil
}

// Update replaces the agent wholesale: agent carries its full desired state,
// validated as on create. Its schedules are matched to the stored ones by ID,
// keeping their run state; see Schedule.Reschedule. It returns an
// *InvalidError when the agent is rejected, and ErrNotFound when the org has
// no such live agent.
func (s *Service) Update(ctx context.Context, actor Actor, agent *model.Agent) error {
	now := time.Now()
	err := s.store.WithTx(ctx, nil, func(tx pgx.Tx) error {
		if err := s.validateAgent(ctx, tx, agent); err != nil {
			return err
		}
		// The schedules' locks before the agent's, as the scheduler takes
		// them: a save waits for a fire in flight, and a tick skips the
		// schedules until the save commits.
		stored, err := s.store.LockAgentSchedules(ctx, tx, agent.OrgID, agent.ID)
		if err != nil {
			return err
		}
		seen := make(map[int64]bool, len(agent.Schedules))
		for _, sched := range agent.Schedules {
			var prev *model.Schedule
			if sched.ID != 0 {
				if prev = stored[sched.ID]; prev == nil {
					return invalidf("schedule %d is not a schedule of agent %d", sched.ID, agent.ID)
				}
				if seen[sched.ID] {
					return invalidf("schedule %d is listed twice", sched.ID)
				}
				seen[sched.ID] = true
			}
			// Validated above, so Next can't fail.
			if err := sched.Reschedule(prev, now); err != nil {
				return err
			}
		}
		if err := s.store.UpdateAgent(ctx, tx, agent); err != nil {
			return err
		}
		return tx.Commit(ctx)
	})
	if err != nil {
		if _, ok := errors.AsType[*InvalidError](err); ok {
			return err
		}
		if errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("%w: %d", ErrNotFound, agent.ID)
		}
		return err
	}
	s.log.InfoContext(ctx, "agent updated", "id", agent.ID, "name", agent.Name)
	s.publish(actor, agent.OrgID, "updated", agent.ID)
	return nil
}

// Delete deletes the org's agent id. It returns ErrNotFound when the org has
// no such live agent, and ErrInUse while an unarchived task belongs to it.
func (s *Service) Delete(ctx context.Context, actor Actor, orgID, id int64) error {
	err := s.store.WithTx(ctx, nil, func(tx pgx.Tx) error {
		if err := s.store.DeleteAgent(ctx, tx, orgID, id); err != nil {
			return err
		}
		return tx.Commit(ctx)
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("%w: %d", ErrNotFound, id)
		}
		if errors.Is(err, store.ErrAgentInUse) {
			return fmt.Errorf("%w: %d", ErrInUse, id)
		}
		return err
	}
	s.log.InfoContext(ctx, "agent deleted", "id", id)
	s.publish(actor, orgID, "deleted", id)
	return nil
}

// publish publishes the change notification of the org's agent id.
func (s *Service) publish(actor Actor, orgID int64, action string, id int64) {
	n := model.Notification{
		Type:      "change",
		Resources: []model.NotificationResource{{Action: action, Type: "agent", ID: id}},
		OrgID:     orgID,
		UserID:    actor.UserID,
		ClientID:  actor.ClientID,
		Time:      time.Now(),
	}
	if err := s.publisher.Publish(context.Background(), n); err != nil {
		s.log.Warn("failed to publish notification", "err", err, "type", n.Type, "resources", n.Resources)
	}
}

// validateAgent checks an agent before it is saved in tx, returning an
// *InvalidError when it is rejected: against the built-in and the org's
// custom event types, its template: a name, a workspace registered on its
// runner, and variables the workspace accepts, and its schedules' cron
// expressions and timezones.
func (s *Service) validateAgent(ctx context.Context, tx pgx.Tx, agent *model.Agent) error {
	if agent.Name == "" {
		return invalidf("name is required")
	}
	for i, sched := range agent.Schedules {
		if err := sched.Validate(); err != nil {
			return invalidf("schedule %d: %w", i+1, err)
		}
	}
	custom, err := s.store.GetOrgCustomEventTypes(ctx, tx, agent.OrgID)
	if err != nil {
		return err
	}
	if err := eventrouter.DefaultSchemaRegistry.With(custom...).ValidateAgent(agent); err != nil {
		return &InvalidError{Err: err}
	}
	ws, err := s.store.GetWorkspace(ctx, tx, agent.Runner, agent.Workspace, agent.OrgID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return invalidf("workspace %q not found on runner %q", agent.Workspace, agent.Runner)
		}
		return err
	}
	if _, err := taskvar.Resolve(ws.Variables, agent.Variables); err != nil {
		return invalidf("workspace %q: %w", agent.Workspace, err)
	}
	if err := ws.CheckFeatures(agent.Features); err != nil {
		return invalidf("workspace %q: %w", agent.Workspace, err)
	}
	return nil
}
