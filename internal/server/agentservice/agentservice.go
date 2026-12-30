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
	"slices"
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
		if err := s.validate(ctx, tx, agent); err != nil {
			return err
		}
		if err := prepareAutolinks(agent); err != nil {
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
		if err := s.resolveReferences(ctx, tx, agent); err != nil {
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
		if err := s.validate(ctx, tx, agent); err != nil {
			return err
		}
		if err := prepareAutolinks(agent); err != nil {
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
		if err := s.resolveReferences(ctx, tx, agent); err != nil {
			return err
		}
		return tx.Commit(ctx)
	})
	if err != nil {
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

// prepareAutolinks replaces every autolink entry of the agent's kinds with its
// canonical URL, once ValidateAgent has accepted its link kinds, and checks
// that its schedule autolinks name its schedules (see
// model.Agent.ResolveReferences). It returns an *InvalidError for an entry
// that isn't of its kind's link type, is listed twice in the kind, or doesn't
// name one of the agent's schedules. A reference in a gritz.schedule kind is
// left as it is.
func prepareAutolinks(agent *model.Agent) error {
	for _, l := range agent.Links {
		kind := l.Name()
		lt, ok := eventrouter.DefaultSchemaRegistry.LinkType(l.Type)
		if !ok {
			panic(fmt.Sprintf("agentservice: agent %q link kind %q names unregistered link type %q", agent.Name, kind, l.Type))
		}
		seen := map[string]bool{}
		for i, entry := range l.Autolink {
			canonical := entry
			if _, ref := model.ParseReference(entry); !ref || l.Type != model.LinkTypeSchedule {
				if canonical, ok = lt.Canonical(entry); !ok {
					return invalidf("link kind %q: autolink: url %q is not a %s, the link type of kind %q", kind, entry, lt.Label, kind)
				}
			}
			if seen[canonical] {
				return invalidf("link kind %q: autolink: duplicate url %q", kind, canonical)
			}
			seen[canonical] = true
			l.Autolink[i] = canonical
		}
	}
	if _, err := agent.ResolveReferences(false); err != nil {
		return &InvalidError{Err: err}
	}
	return nil
}

// resolveReferences replaces the agent's references with its schedules' URLs,
// once the store has given them their IDs in tx, and writes the agent's links
// when it replaced any.
func (s *Service) resolveReferences(ctx context.Context, tx pgx.Tx, agent *model.Agent) error {
	updated, err := agent.ResolveReferences(true)
	if err != nil || !updated {
		return err
	}
	return s.store.UpdateAgentLinks(ctx, tx, agent)
}

// validate checks an agent before it is saved in tx, returning an
// *InvalidError when it is rejected: against the built-in and the org's
// custom event types, its template: a name, a workspace registered on its
// runner, and variables the workspace accepts, and its schedules' cron
// expressions and timezones, and the agents it may call, of which it drops
// the deleted ones.
func (s *Service) validate(ctx context.Context, tx pgx.Tx, agent *model.Agent) error {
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
	return s.validateA2AAgents(ctx, tx, agent)
}

// validateA2AAgents checks the agents the agent's tasks may call, and drops
// the deleted ones from the list: an agent deleted after it was listed stays
// in the stored list, where it can't be called, until this next save. An
// agent may list itself: a task then hands work to another task of its own
// agent.
func (s *Service) validateA2AAgents(ctx context.Context, tx pgx.Tx, agent *model.Agent) error {
	if len(agent.A2AAgents) == 0 {
		return nil
	}
	deleted, err := s.store.ListAgentsDeleted(ctx, tx, agent.OrgID, agent.A2AAgents)
	if err != nil {
		return err
	}
	var live []int64
	for i, id := range agent.A2AAgents {
		if slices.Contains(agent.A2AAgents[:i], id) {
			return invalidf("a2a_agents lists agent %d twice", id)
		}
		gone, ok := deleted[id]
		if !ok {
			return invalidf("a2a_agents: agent %d not found", id)
		}
		if !gone {
			live = append(live, id)
		}
	}
	agent.A2AAgents = live
	return nil
}
