package apiserver

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"time"

	"connectrpc.com/connect"
	"github.com/gritzapp/gritz/internal/auth/apiauth"
	"github.com/gritzapp/gritz/internal/auth/authscope"
	"github.com/gritzapp/gritz/internal/model"
	gritzv1 "github.com/gritzapp/gritz/internal/proto/gritz/v1"
	"github.com/gritzapp/gritz/internal/protoconv"
	"github.com/gritzapp/gritz/internal/store"
	"github.com/gritzapp/gritz/internal/x/pagination"
	"github.com/gritzapp/gritz/internal/x/slicex"
	"github.com/jackc/pgx/v5"
)

func (s *Server) ListExternalEvents(ctx context.Context, req *gritzv1.ListExternalEventsRequest) (*gritzv1.ListExternalEventsResponse, error) {
	const maxLimit = 100
	limit := cmp.Or(int(req.Limit), maxLimit)
	if limit < 0 || limit > maxLimit {
		return nil, connect.NewError(connect.CodeInvalidArgument, fmt.Errorf("limit must be at most %d", maxLimit))
	}
	caller := apiauth.MustCaller(ctx)
	if !caller.Scopes.Allow(authscope.OpEventRead) {
		return nil, connect.NewError(connect.CodePermissionDenied, errors.New("cannot list events"))
	}
	// The org feed is external-only; narrow the parameterized store query to the
	// external arm.
	events, err := s.store.ListEvents(ctx, nil, limit, caller.OrgID, []string{model.EventTypeExternal})
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, err)
	}
	return &gritzv1.ListExternalEventsResponse{
		Events: slicex.Map(events, protoconv.EventToProto),
	}, nil
}

func (s *Server) GetEvent(ctx context.Context, req *gritzv1.GetEventRequest) (*gritzv1.GetEventResponse, error) {
	caller := apiauth.MustCaller(ctx)
	if !caller.Scopes.Allow(authscope.OpEventRead) {
		return nil, connect.NewError(connect.CodePermissionDenied, errors.New("cannot read event"))
	}
	event, err := s.store.GetEvent(ctx, nil, req.Id, caller.OrgID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, connect.NewError(connect.CodeNotFound, fmt.Errorf("event %d not found", req.Id))
		}
		return nil, connect.NewError(connect.CodeInternal, err)
	}
	return &gritzv1.GetEventResponse{
		Event: protoconv.EventToProto(event),
	}, nil
}

func (s *Server) DeleteEvent(ctx context.Context, req *gritzv1.DeleteEventRequest) (*gritzv1.DeleteEventResponse, error) {
	caller := apiauth.MustCaller(ctx)
	if !caller.Scopes.Allow(authscope.OpEventWrite) {
		return nil, connect.NewError(connect.CodePermissionDenied, errors.New("cannot write event"))
	}
	if err := s.store.DeleteEvent(ctx, nil, req.Id, caller.OrgID); err != nil {
		return nil, connect.NewError(connect.CodeInternal, err)
	}
	s.log.InfoContext(ctx, "event deleted", "id", req.Id)
	s.publish(model.Notification{
		Type:      "change",
		Resources: []model.NotificationResource{{Action: "deleted", Type: "event", ID: req.Id}},
		OrgID:     caller.OrgID,
		UserID:    caller.ID,
		ClientID:  caller.ClientID,
		Time:      time.Now(),
	})
	return &gritzv1.DeleteEventResponse{}, nil
}

func (s *Server) ListEventsByTask(ctx context.Context, req *gritzv1.ListEventsByTaskRequest) (*gritzv1.ListEventsByTaskResponse, error) {
	caller := apiauth.MustCaller(ctx)
	if !caller.Scopes.AllowOp(authscope.OpTaskRead) {
		return nil, connect.NewError(connect.CodePermissionDenied, errors.New("cannot read task"))
	}
	// A blanket task.read (admin/coarse) is authorized without inspecting the row,
	// and the list query is already org-scoped. Only a predicated caller needs the
	// row loaded to check task.id/parent/archived.
	if !caller.Scopes.Allow(authscope.OpTaskRead) {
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
	}
	// History page (empty token → newest page).
	page, err := s.store.ListEventsByTaskPage(ctx, nil, store.ListEventsByTaskPageParams{
		TaskID:    req.TaskId,
		OrgID:     caller.OrgID,
		PageSize:  req.PageSize,
		PageToken: req.PageToken,
		Types:     req.Types,
	})
	if err != nil {
		code := connect.CodeInternal
		if errors.Is(err, pagination.ErrInvalidRequest) {
			code = connect.CodeInvalidArgument
		}
		return nil, connect.NewError(code, err)
	}
	return &gritzv1.ListEventsByTaskResponse{
		Events:        slicex.Map(page.Items, protoconv.EventToProto),
		PrevPageToken: page.OlderToken,
		NextPageToken: page.FollowToken,
		More:          page.More,
	}, nil
}
