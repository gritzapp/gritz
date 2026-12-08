package apiserver

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"connectrpc.com/connect"
	"github.com/gritzapp/gritz/internal/auth/apiauth"
	"github.com/gritzapp/gritz/internal/auth/authscope"
	"github.com/gritzapp/gritz/internal/model"
	gritzv1 "github.com/gritzapp/gritz/internal/proto/gritz/v1"
	"github.com/gritzapp/gritz/internal/protoconv"
	"github.com/gritzapp/gritz/internal/server/eventrouter"
	"github.com/gritzapp/gritz/internal/x/slicex"
	"github.com/jackc/pgx/v5"
)

func (s *Server) CreateLink(ctx context.Context, req *gritzv1.CreateLinkRequest) (*gritzv1.CreateLinkResponse, error) {
	caller := apiauth.MustCaller(ctx)
	// Coarse, fail-fast capability gate before the DB read (AllowOp ignores
	// predicates); the instance check happens after the row is loaded.
	if !caller.Scopes.AllowOp(authscope.OpTaskWrite) {
		return nil, connect.NewError(connect.CodePermissionDenied, errors.New("cannot write task"))
	}
	// Load the row (org-scoped for tenancy) so the instance check can see the
	// task's id/parent/archived attributes.
	task, err := s.store.GetTask(ctx, nil, req.TaskId, caller.OrgID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, connect.NewError(connect.CodeNotFound, fmt.Errorf("task %d not found", req.TaskId))
		}
		return nil, connect.NewError(connect.CodeInternal, err)
	}
	if !caller.Scopes.Allow(authscope.OpTaskWrite, task.ScopeAttr()...) {
		return nil, connect.NewError(connect.CodePermissionDenied, errors.New("cannot write task"))
	}
	if task.Archived {
		return nil, connect.NewError(connect.CodeFailedPrecondition, fmt.Errorf("task %d is archived", task.ID))
	}
	link, err := s.newLink(ctx, task, req.Kind, req.Url, req.Relevance)
	if err != nil {
		return nil, err
	}
	link.TaskID = req.TaskId
	link.Title = req.Title
	// task_links is the subscription/list projection; the link event is the
	// timeline source of truth. Upsert the projection and append the event in one
	// transaction so they can't drift. link_id points back at the task_links row.
	err = s.store.WithTx(ctx, nil, func(tx pgx.Tx) error {
		if err := s.store.CreateLink(ctx, tx, link); err != nil {
			return err
		}
		if err := s.store.CreateEvent(ctx, tx, &model.Event{
			TaskID:  task.ID,
			OrgID:   task.OrgID,
			Payload: link.EventPayload(),
		}); err != nil {
			return err
		}
		return tx.Commit(ctx)
	})
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, err)
	}
	s.log.InfoContext(ctx, "link created", "relevance", link.Relevance, "url", link.URL, "kind", link.Kind)
	s.publish(model.Notification{
		Type: "change",
		Resources: []model.NotificationResource{
			{Action: "created", Type: "task_links", ID: req.TaskId},
			{Action: "created", Type: "link", ID: link.ID},
		},
		OrgID:    caller.OrgID,
		UserID:   caller.ID,
		ClientID: caller.ClientID,
		Time:     time.Now(),
	})
	return &gritzv1.CreateLinkResponse{
		Link: protoconv.LinkToProto(link),
	}, nil
}

// newLink returns a new link of kind, which must be a link kind of the task's
// agent, on the canonical URL of the kind's link type for url, rejecting a URL
// the type doesn't accept. An empty or unknown kind is rejected with the
// agent's valid kinds, which is how a caller discovers them.
func (s *Server) newLink(ctx context.Context, task *model.Task, kind, url, relevance string) (*model.Link, error) {
	agent, err := s.store.GetAgent(ctx, nil, task.OrgID, task.AgentID)
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, err)
	}
	entry, ok := agent.Link(kind)
	if !ok {
		problem := fmt.Sprintf("unknown link kind %q", kind)
		if kind == "" {
			problem = "kind is required"
		}
		var kinds []string
		for _, l := range agent.Links {
			kinds = append(kinds, strconv.Quote(l.Name()))
		}
		if len(kinds) == 0 {
			return nil, connect.NewError(connect.CodeInvalidArgument, fmt.Errorf("%s: agent %q has no link kinds, so its tasks cannot create links", problem, agent.Name))
		}
		return nil, connect.NewError(connect.CodeInvalidArgument, fmt.Errorf("%s: agent %q has link kinds %s", problem, agent.Name, strings.Join(kinds, ", ")))
	}
	lt, ok := eventrouter.DefaultSchemaRegistry.LinkType(entry.Type)
	if !ok {
		panic(fmt.Sprintf("apiserver: agent %d link kind %q names unregistered link type %q", agent.ID, kind, entry.Type))
	}
	canonical, ok := lt.Canonical(url)
	if !ok {
		return nil, connect.NewError(connect.CodeInvalidArgument, fmt.Errorf("url %q is not a %s, the link type of kind %q", url, lt.Label, kind))
	}
	return entry.NewLink(canonical, relevance), nil
}

// DisableLink disables the task's links on a URL.
func (s *Server) DisableLink(ctx context.Context, req *gritzv1.DisableLinkRequest) (*gritzv1.DisableLinkResponse, error) {
	caller := apiauth.MustCaller(ctx)
	// Gated like CreateLink: coarse check first, then against the loaded row.
	if !caller.Scopes.AllowOp(authscope.OpTaskWrite) {
		return nil, connect.NewError(connect.CodePermissionDenied, errors.New("cannot write task"))
	}
	task, err := s.store.GetTask(ctx, nil, req.TaskId, caller.OrgID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, connect.NewError(connect.CodeNotFound, fmt.Errorf("task %d not found", req.TaskId))
		}
		return nil, connect.NewError(connect.CodeInternal, err)
	}
	if !caller.Scopes.Allow(authscope.OpTaskWrite, task.ScopeAttr()...) {
		return nil, connect.NewError(connect.CodePermissionDenied, errors.New("cannot write task"))
	}
	if task.Archived {
		return nil, connect.NewError(connect.CodeFailedPrecondition, fmt.Errorf("task %d is archived", task.ID))
	}
	agent, err := s.store.GetAgent(ctx, nil, task.OrgID, task.AgentID)
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, err)
	}
	var matched, disabled []*model.Link
	err = s.store.WithTx(ctx, nil, func(tx pgx.Tx) error {
		links, err := s.store.ListLinksByTask(ctx, tx, task.ID, task.OrgID)
		if err != nil {
			return err
		}
		matched = matchLinks(agent, links, req.Url)
		if len(matched) == 0 {
			var enabled []string
			for _, l := range links {
				if l.DisabledAt == nil {
					enabled = append(enabled, strconv.Quote(l.URL))
				}
			}
			if len(enabled) == 0 {
				return connect.NewError(connect.CodeNotFound, fmt.Errorf("task %d has no link on %q, and no enabled links", task.ID, req.Url))
			}
			return connect.NewError(connect.CodeNotFound, fmt.Errorf("task %d has no link on %q: its enabled links are on %s", task.ID, req.Url, strings.Join(slices.Compact(slices.Sorted(slices.Values(enabled))), ", ")))
		}
		// Take the lock routing takes on each resource, so a route already
		// planning on it finishes first and none that starts later sees the
		// links. Sorted, so two callers lock in the same order.
		urls := slices.Sorted(slices.Values(slicex.Map(matched, func(l *model.Link) string { return l.URL })))
		for _, url := range slices.Compact(urls) {
			if err := s.store.LockResource(ctx, tx, task.OrgID, url); err != nil {
				return err
			}
		}
		// Truncated to the column's precision, so the response matches what
		// ListLinks returns later.
		at := time.Now().UTC().Truncate(time.Microsecond)
		ids, err := s.store.DisableLinks(ctx, tx, slicex.Map(matched, func(l *model.Link) int64 { return l.ID }), at)
		if err != nil {
			return err
		}
		for _, l := range matched {
			if !slices.Contains(ids, l.ID) {
				continue
			}
			l.DisabledAt = &at
			disabled = append(disabled, l)
			if err := s.store.CreateEvent(ctx, tx, &model.Event{
				TaskID:  task.ID,
				OrgID:   task.OrgID,
				Payload: l.DisableEventPayload(),
			}); err != nil {
				return err
			}
		}
		return tx.Commit(ctx)
	})
	if err != nil {
		if connect.CodeOf(err) != connect.CodeUnknown {
			return nil, err
		}
		return nil, connect.NewError(connect.CodeInternal, err)
	}
	if len(disabled) > 0 {
		s.log.InfoContext(ctx, "links disabled", "url", req.Url, "count", len(disabled))
		resources := []model.NotificationResource{{Action: "updated", Type: "task_links", ID: task.ID}}
		for _, l := range disabled {
			resources = append(resources, model.NotificationResource{Action: "updated", Type: "link", ID: l.ID})
		}
		s.publish(model.Notification{
			Type:      "change",
			Resources: resources,
			OrgID:     caller.OrgID,
			UserID:    caller.ID,
			ClientID:  caller.ClientID,
			Time:      time.Now(),
		})
	}
	return &gritzv1.DisableLinkResponse{
		Links: slicex.Map(matched, protoconv.LinkToProto),
	}, nil
}

// matchLinks returns the links url names: those whose URL equals it, or is
// what the link type of the link's kind canonicalizes it to. A link whose kind
// the agent no longer has matches by equality only.
func matchLinks(agent *model.Agent, links []*model.Link, url string) []*model.Link {
	var matched []*model.Link
	for _, l := range links {
		if l.URL == url {
			matched = append(matched, l)
			continue
		}
		entry, ok := agent.Link(l.Kind)
		if !ok {
			continue
		}
		lt, ok := eventrouter.DefaultSchemaRegistry.LinkType(entry.Type)
		if !ok {
			panic(fmt.Sprintf("apiserver: agent %d link kind %q names unregistered link type %q", agent.ID, l.Kind, entry.Type))
		}
		if canonical, ok := lt.Canonical(url); ok && canonical == l.URL {
			matched = append(matched, l)
		}
	}
	return matched
}

func (s *Server) ListLinks(ctx context.Context, req *gritzv1.ListLinksRequest) (*gritzv1.ListLinksResponse, error) {
	caller := apiauth.MustCaller(ctx)
	if !caller.Scopes.AllowOp(authscope.OpTaskRead) {
		return nil, connect.NewError(connect.CodePermissionDenied, errors.New("cannot read task"))
	}
	// The row is loaded for every caller: a predicated caller needs it to check
	// task.id/parent/archived, and the response carries its agent's link kinds.
	task, err := s.store.GetTask(ctx, nil, req.TaskId, caller.OrgID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, connect.NewError(connect.CodeNotFound, fmt.Errorf("task %d not found", req.TaskId))
		}
		return nil, connect.NewError(connect.CodeInternal, err)
	}
	if !caller.Scopes.Allow(authscope.OpTaskRead, task.ScopeAttr()...) {
		return nil, connect.NewError(connect.CodePermissionDenied, errors.New("cannot read task"))
	}
	links, err := s.store.ListLinksByTask(ctx, nil, req.TaskId, caller.OrgID)
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, err)
	}
	agent, err := s.store.GetAgent(ctx, nil, task.OrgID, task.AgentID)
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, err)
	}
	return &gritzv1.ListLinksResponse{
		Links: slicex.Map(links, protoconv.LinkToProto),
		Kinds: protoconv.AgentToProto(agent).Links,
	}, nil
}
