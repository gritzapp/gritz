package apiserver

import (
	"context"
	"errors"
	"fmt"

	"connectrpc.com/connect"
	"github.com/gritzapp/gritz/internal/auth/apiauth"
	"github.com/gritzapp/gritz/internal/auth/authscope"
	"github.com/gritzapp/gritz/internal/model"
	gritzv1 "github.com/gritzapp/gritz/internal/proto/gritz/v1"
	"github.com/gritzapp/gritz/internal/protoconv"
	"github.com/gritzapp/gritz/internal/server/errconv"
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
		return tx.CreateLink(ctx, taskservice.Caller(caller), ref, taskservice.CreateLinkParams{
			Kind:      req.Kind,
			URL:       req.Url,
			Title:     req.Title,
			Relevance: req.Relevance,
		})
	})
	if err != nil {
		return nil, errconv.TaskChange(err)
	}
	s.log.InfoContext(ctx, "link created", "relevance", link.Relevance, "url", link.URL, "kind", link.Kind)
	return &gritzv1.CreateLinkResponse{
		Link: protoconv.LinkToProto(link),
	}, nil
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
		return tx.DisableLink(ctx, taskservice.Caller(caller), ref, req.LinkId)
	})
	if err != nil {
		return nil, errconv.TaskChange(err)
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
