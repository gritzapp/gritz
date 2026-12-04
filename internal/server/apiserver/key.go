package apiserver

import (
	"context"
	"errors"
	"time"

	"connectrpc.com/connect"
	"github.com/google/uuid"
	"github.com/gritzapp/gritz/internal/auth/apiauth"
	"github.com/gritzapp/gritz/internal/auth/authscope"
	"github.com/gritzapp/gritz/internal/domain"
	gritzv1 "github.com/gritzapp/gritz/internal/proto/gritz/v1"
	"github.com/gritzapp/gritz/internal/protoconv"
	"github.com/gritzapp/gritz/internal/x/slicex"
)

func (s *Server) CreateKey(ctx context.Context, req *gritzv1.CreateKeyRequest) (*gritzv1.CreateKeyResponse, error) {
	caller := apiauth.MustCaller(ctx)
	if !caller.Scopes.Allow(authscope.OpKeyCreate) {
		return nil, connect.NewError(connect.CodePermissionDenied, errors.New("cannot create key"))
	}
	rawKey, err := apiauth.GenerateKey()
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, err)
	}
	var expiresAt *time.Time
	if req.ExpiresAt != nil {
		t := req.ExpiresAt.AsTime()
		expiresAt = &t
	}
	key := &domain.Key{
		ID:        uuid.NewString(),
		Name:      req.Name,
		TokenHash: apiauth.HashKey(rawKey),
		OrgID:     caller.OrgID,
		ExpiresAt: expiresAt,
		// Every key is admin (*.*) for now; there is intentionally no way to
		// choose narrower scopes yet (later phase).
		// TODO: limit API keys to a smaller scope surface, and expose
		// UI-configurable scopes here if a need arises.
		Scopes: authscope.Admin(),
	}
	if err := s.store.CreateKey(ctx, nil, key); err != nil {
		return nil, connect.NewError(connect.CodeInternal, err)
	}
	s.log.InfoContext(ctx, "key created", "id", key.ID)
	s.publish(domain.Notification{
		Type:      "change",
		Resources: []domain.NotificationResource{{Action: "created", Type: "keys"}},
		OrgID:     caller.OrgID,
		UserID:    caller.ID,
		ClientID:  caller.ClientID,
		Time:      time.Now(),
	})
	return &gritzv1.CreateKeyResponse{
		Key:      protoconv.KeyToProto(key),
		RawToken: rawKey,
	}, nil
}

func (s *Server) ListKeys(ctx context.Context, req *gritzv1.ListKeysRequest) (*gritzv1.ListKeysResponse, error) {
	caller := apiauth.MustCaller(ctx)
	if !caller.Scopes.Allow(authscope.OpKeyRead) {
		return nil, connect.NewError(connect.CodePermissionDenied, errors.New("cannot list keys"))
	}
	keys, err := s.store.ListKeys(ctx, nil, caller.OrgID)
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, err)
	}
	return &gritzv1.ListKeysResponse{
		Keys: slicex.Map(keys, protoconv.KeyToProto),
	}, nil
}

func (s *Server) DeleteKey(ctx context.Context, req *gritzv1.DeleteKeyRequest) (*gritzv1.DeleteKeyResponse, error) {
	caller := apiauth.MustCaller(ctx)
	if !caller.Scopes.Allow(authscope.OpKeyWrite) {
		return nil, connect.NewError(connect.CodePermissionDenied, errors.New("cannot write key"))
	}
	if err := s.store.DeleteKey(ctx, nil, req.Id, caller.OrgID); err != nil {
		return nil, connect.NewError(connect.CodeInternal, err)
	}
	s.log.InfoContext(ctx, "key deleted", "id", req.Id)
	s.publish(domain.Notification{
		Type:      "change",
		Resources: []domain.NotificationResource{{Action: "deleted", Type: "keys"}},
		OrgID:     caller.OrgID,
		UserID:    caller.ID,
		ClientID:  caller.ClientID,
		Time:      time.Now(),
	})
	return &gritzv1.DeleteKeyResponse{}, nil
}
