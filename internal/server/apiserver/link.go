package apiserver

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"connectrpc.com/connect"
	"github.com/gritzapp/gritz/internal/auth/apiauth"
	"github.com/gritzapp/gritz/internal/auth/authscope"
	"github.com/gritzapp/gritz/internal/model"
	gritzv1 "github.com/gritzapp/gritz/internal/proto/gritz/v1"
	"github.com/gritzapp/gritz/internal/protoconv"
	"github.com/gritzapp/gritz/internal/server/errconv"
	"github.com/gritzapp/gritz/internal/server/eventrouter"
	"github.com/gritzapp/gritz/internal/server/taskservice"
	"github.com/gritzapp/gritz/internal/x/slicex"
	"github.com/jackc/pgx/v5"
)

func (s *Server) CreateLink(ctx context.Context, req *gritzv1.CreateLinkRequest) (*gritzv1.CreateLinkResponse, error) {
	caller := apiauth.MustCaller(ctx)
	// Coarse, fail-fast capability gate; the service checks the loaded task.
	if !caller.Scopes.AllowOp(authscope.OpTaskWrite) {
		return nil, connect.NewError(connect.CodePermissionDenied, errors.New("cannot write task"))
	}
	ref := taskservice.Ref{ID: req.TaskId, OrgID: caller.OrgID}
	link, err := s.tasks.InTxValue(ctx, func(tx *taskservice.Tx) (*model.Link, error) {
		return tx.CreateLink(ctx, taskservice.User(caller), ref, func(task *model.Task) (*model.Link, error) {
			link, err := s.newLink(ctx, task, req.Kind, req.Url, req.Relevance)
			if err != nil {
				return nil, err
			}
			link.Title = req.Title
			return link, nil
		})
	})
	if err != nil {
		// newLink's errors are already Connect errors.
		if connect.CodeOf(err) != connect.CodeUnknown {
			return nil, err
		}
		return nil, errconv.TaskChange(err, req.TaskId)
	}
	s.log.InfoContext(ctx, "link created", "relevance", link.Relevance, "url", link.URL, "kind", link.Kind)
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

// DisableLink disables one of the task's links.
func (s *Server) DisableLink(ctx context.Context, req *gritzv1.DisableLinkRequest) (*gritzv1.DisableLinkResponse, error) {
	caller := apiauth.MustCaller(ctx)
	// Coarse, fail-fast capability gate; the service checks the loaded task.
	if !caller.Scopes.AllowOp(authscope.OpTaskWrite) {
		return nil, connect.NewError(connect.CodePermissionDenied, errors.New("cannot write task"))
	}
	ref := taskservice.Ref{ID: req.TaskId, OrgID: caller.OrgID}
	link, err := s.tasks.InTxValue(ctx, func(tx *taskservice.Tx) (*model.Link, error) {
		return tx.DisableLink(ctx, taskservice.User(caller), ref, req.LinkId)
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, connect.NewError(connect.CodeNotFound, fmt.Errorf("task %d has no enabled link %d", req.TaskId, req.LinkId))
		}
		return nil, errconv.TaskChange(err, req.TaskId)
	}
	s.log.InfoContext(ctx, "link disabled", "id", link.ID, "url", link.URL, "kind", link.Kind)
	return &gritzv1.DisableLinkResponse{
		Link: protoconv.LinkToProto(link),
	}, nil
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
