package apiserver

import (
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
	"github.com/gritzapp/gritz/internal/server/pagerdutyserver"
	"github.com/gritzapp/gritz/internal/x/slicex"
	"github.com/jackc/pgx/v5"
)

func (s *Server) CreateOrg(ctx context.Context, req *gritzv1.CreateOrgRequest) (*gritzv1.CreateOrgResponse, error) {
	caller := apiauth.MustCaller(ctx)
	if !caller.Scopes.Allow(authscope.OpOrgCreate) {
		return nil, connect.NewError(connect.CodePermissionDenied, errors.New("cannot create org"))
	}
	if req.Name == "" {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("name is required"))
	}
	org := &model.Org{
		Name:  req.Name,
		Owner: caller.ID,
	}
	err := s.store.WithTx(ctx, nil, func(tx pgx.Tx) error {
		// Not locked: concurrent adds can overshoot the cap slightly.
		n, err := s.store.CountOrgMembershipsByUser(ctx, tx, caller.ID)
		if err != nil {
			return err
		}
		if n >= int64(s.maxOrgsPerUser) {
			return connect.NewError(connect.CodeResourceExhausted, fmt.Errorf("user is already in the maximum of %d orgs", s.maxOrgsPerUser))
		}
		if err := s.store.CreateOrg(ctx, tx, org); err != nil {
			return err
		}
		if err := s.store.AddOrgMember(ctx, tx, &model.OrgMember{
			OrgID:  org.ID,
			UserID: caller.ID,
			Role:   "owner",
		}); err != nil {
			return err
		}
		return tx.Commit(ctx)
	})
	if err != nil {
		if connect.CodeOf(err) != connect.CodeUnknown {
			return nil, err
		}
		return nil, connect.NewError(connect.CodeInternal, err)
	}
	s.log.InfoContext(ctx, "org created", "id", org.ID, "name", org.Name, "owner", caller.ID)
	return &gritzv1.CreateOrgResponse{Org: protoconv.OrgToProto(org)}, nil
}

func (s *Server) ListOrgs(ctx context.Context, req *gritzv1.ListOrgsRequest) (*gritzv1.ListOrgsResponse, error) {
	caller := apiauth.MustCaller(ctx)
	if !caller.Scopes.Allow(authscope.OpOrgRead) {
		return nil, connect.NewError(connect.CodePermissionDenied, errors.New("cannot list orgs"))
	}
	orgs, err := s.store.ListOrgsByMember(ctx, nil, caller.ID)
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, err)
	}
	return &gritzv1.ListOrgsResponse{Orgs: slicex.Map(orgs, protoconv.OrgToProto)}, nil
}

func (s *Server) DeleteOrg(ctx context.Context, req *gritzv1.DeleteOrgRequest) (*gritzv1.DeleteOrgResponse, error) {
	caller := apiauth.MustCaller(ctx)
	if !caller.Scopes.Allow(authscope.OpOrgDelete) {
		return nil, connect.NewError(connect.CodePermissionDenied, errors.New("cannot delete org"))
	}
	org, err := s.store.GetOrg(ctx, nil, req.Id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, connect.NewError(connect.CodeNotFound, errors.New("org not found"))
		}
		return nil, connect.NewError(connect.CodeInternal, err)
	}
	if org.Owner != caller.ID {
		return nil, connect.NewError(connect.CodePermissionDenied, errors.New("only the org owner can delete it"))
	}
	user, err := s.store.GetUser(ctx, nil, caller.ID)
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, err)
	}
	if user.DefaultOrgID == req.Id {
		return nil, connect.NewError(connect.CodeFailedPrecondition, errors.New("cannot delete your default org"))
	}
	// Archiving the org closes its auth, including the runner's key. A task's
	// sandbox is destroyed when the runner sees the task archived, so the
	// user must archive every task while the runner can still see it.
	err = s.store.WithTx(ctx, nil, func(tx pgx.Tx) error {
		if err := s.store.ArchiveOrg(ctx, tx, req.Id); err != nil {
			return err
		}
		unarchived, err := s.store.HasUnarchivedTasks(ctx, tx, req.Id)
		if err != nil {
			return err
		}
		if unarchived {
			return connect.NewError(connect.CodeFailedPrecondition, errors.New("org has unarchived tasks; archive them before deleting the org"))
		}
		if err := s.store.DisableSchedules(ctx, tx, req.Id); err != nil {
			return err
		}
		return tx.Commit(ctx)
	})
	if err != nil {
		if connect.CodeOf(err) != connect.CodeUnknown {
			return nil, err
		}
		return nil, connect.NewError(connect.CodeInternal, err)
	}
	s.log.InfoContext(ctx, "org archived", "id", req.Id, "owner", caller.ID)
	return &gritzv1.DeleteOrgResponse{}, nil
}

func (s *Server) AddOrgMember(ctx context.Context, req *gritzv1.AddOrgMemberRequest) (*gritzv1.AddOrgMemberResponse, error) {
	caller := apiauth.MustCaller(ctx)
	if !caller.Scopes.Allow(authscope.OpOrgWrite) {
		return nil, connect.NewError(connect.CodePermissionDenied, errors.New("cannot write org"))
	}
	org, err := s.store.GetOrg(ctx, nil, caller.OrgID)
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, err)
	}
	if org.Owner != caller.ID {
		return nil, connect.NewError(connect.CodePermissionDenied, errors.New("only the org owner can add members"))
	}
	if req.Email == "" {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("email is required"))
	}
	user, err := s.store.GetUserByEmail(ctx, nil, req.Email)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, connect.NewError(connect.CodeNotFound, fmt.Errorf("no user found with email %q", req.Email))
		}
		return nil, connect.NewError(connect.CodeInternal, err)
	}
	member := &model.OrgMember{
		OrgID:  caller.OrgID,
		UserID: user.ID,
		Role:   "member",
	}
	err = s.store.WithTx(ctx, nil, func(tx pgx.Tx) error {
		// Not locked: concurrent adds can overshoot the cap slightly.
		n, err := s.store.CountOrgMembershipsByUser(ctx, tx, user.ID)
		if err != nil {
			return err
		}
		if n >= int64(s.maxOrgsPerUser) {
			return connect.NewError(connect.CodeResourceExhausted, fmt.Errorf("user %q is already in the maximum of %d orgs", req.Email, s.maxOrgsPerUser))
		}
		if err := s.store.AddOrgMember(ctx, tx, member); err != nil {
			return err
		}
		return tx.Commit(ctx)
	})
	if err != nil {
		if connect.CodeOf(err) != connect.CodeUnknown {
			return nil, err
		}
		return nil, connect.NewError(connect.CodeInternal, err)
	}
	s.log.InfoContext(ctx, "org member added", "user_id", user.ID, "email", req.Email)
	s.publish(model.Notification{
		Type:      "change",
		Resources: []model.NotificationResource{{Action: "added", Type: "org_members"}},
		OrgID:     caller.OrgID,
		UserID:    caller.ID,
		ClientID:  caller.ClientID,
		Time:      time.Now(),
	})
	return &gritzv1.AddOrgMemberResponse{
		Member: protoconv.OrgMemberWithUserToProto(&model.OrgMemberWithUser{
			OrgMember: *member,
			Email:     user.Email,
			Name:      user.Name,
		}),
	}, nil
}

func (s *Server) RemoveOrgMember(ctx context.Context, req *gritzv1.RemoveOrgMemberRequest) (*gritzv1.RemoveOrgMemberResponse, error) {
	caller := apiauth.MustCaller(ctx)
	if !caller.Scopes.Allow(authscope.OpOrgWrite) {
		return nil, connect.NewError(connect.CodePermissionDenied, errors.New("cannot write org"))
	}
	org, err := s.store.GetOrg(ctx, nil, caller.OrgID)
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, err)
	}
	if org.Owner != caller.ID {
		return nil, connect.NewError(connect.CodePermissionDenied, errors.New("only the org owner can remove members"))
	}
	if req.UserId == org.Owner {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("cannot remove the org owner"))
	}
	if err := s.store.RemoveOrgMember(ctx, nil, caller.OrgID, req.UserId); err != nil {
		return nil, connect.NewError(connect.CodeInternal, err)
	}
	s.log.InfoContext(ctx, "org member removed", "user_id", req.UserId)
	s.publish(model.Notification{
		Type:      "change",
		Resources: []model.NotificationResource{{Action: "removed", Type: "org_members"}},
		OrgID:     caller.OrgID,
		UserID:    caller.ID,
		ClientID:  caller.ClientID,
		Time:      time.Now(),
	})
	return &gritzv1.RemoveOrgMemberResponse{}, nil
}

func (s *Server) ListOrgMembers(ctx context.Context, req *gritzv1.ListOrgMembersRequest) (*gritzv1.ListOrgMembersResponse, error) {
	caller := apiauth.MustCaller(ctx)
	if !caller.Scopes.Allow(authscope.OpOrgRead) {
		return nil, connect.NewError(connect.CodePermissionDenied, errors.New("cannot read org"))
	}
	members, err := s.store.ListOrgMembersWithUsers(ctx, nil, caller.OrgID)
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, err)
	}
	return &gritzv1.ListOrgMembersResponse{Members: slicex.Map(members, protoconv.OrgMemberWithUserToProto)}, nil
}

func (s *Server) GetOrgSettings(ctx context.Context, req *gritzv1.GetOrgSettingsRequest) (*gritzv1.GetOrgSettingsResponse, error) {
	caller := apiauth.MustCaller(ctx)
	if !caller.Scopes.Allow(authscope.OpOrgRead) {
		return nil, connect.NewError(connect.CodePermissionDenied, errors.New("cannot read org"))
	}
	org, err := s.store.GetOrg(ctx, nil, caller.OrgID)
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, err)
	}
	resp := &gritzv1.GetOrgSettingsResponse{
		McpUrl:               s.baseURL + "/mcp",
		CustomWebhookUrl:     s.baseURL + "/webhook/custom",
		GithubInstallationId: org.GitHubInstallationID,
		PagerdutyWebhookUrl:  s.pagerduty.WebhookURL(caller.OrgID),
	}
	webhooks, err := s.store.ListPagerDutyWebhooks(ctx, nil, caller.OrgID)
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, err)
	}
	resp.PagerdutyWebhooks = slicex.Map(webhooks, protoconv.PagerDutyWebhookToProto)
	if s.atlassian != nil {
		resp.AtlassianWebhookSecret = org.AtlassianWebhookSecret
		resp.AtlassianWebhookUrl = s.atlassian.WebhookURL(caller.OrgID)
	}
	if s.github != nil {
		resp.GithubAppUrl = s.github.AppInstallURL()
	}
	return resp, nil
}

func (s *Server) GenerateAtlassianWebhookSecret(ctx context.Context, req *gritzv1.GenerateAtlassianWebhookSecretRequest) (*gritzv1.GenerateAtlassianWebhookSecretResponse, error) {
	caller := apiauth.MustCaller(ctx)
	if !caller.Scopes.Allow(authscope.OpOrgWrite) {
		return nil, connect.NewError(connect.CodePermissionDenied, errors.New("cannot write org"))
	}
	secret, err := s.atlassian.GenerateWebhookSecret(ctx, caller.OrgID)
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, err)
	}
	return &gritzv1.GenerateAtlassianWebhookSecretResponse{
		Secret:     secret,
		WebhookUrl: s.atlassian.WebhookURL(caller.OrgID),
	}, nil
}

func (s *Server) AddPagerDutyWebhook(ctx context.Context, req *gritzv1.AddPagerDutyWebhookRequest) (*gritzv1.AddPagerDutyWebhookResponse, error) {
	caller := apiauth.MustCaller(ctx)
	if !caller.Scopes.Allow(authscope.OpOrgWrite) {
		return nil, connect.NewError(connect.CodePermissionDenied, errors.New("cannot write org"))
	}
	if req.Label == "" {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("label is required"))
	}
	if req.Secret == "" {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("secret is required"))
	}
	webhook, err := s.pagerduty.AddWebhook(ctx, caller.OrgID, req.Label, req.Secret)
	if errors.Is(err, pagerdutyserver.ErrTooManyWebhooks) {
		return nil, connect.NewError(connect.CodeResourceExhausted, err)
	}
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, err)
	}
	return &gritzv1.AddPagerDutyWebhookResponse{Webhook: protoconv.PagerDutyWebhookToProto(webhook)}, nil
}

func (s *Server) DeletePagerDutyWebhook(ctx context.Context, req *gritzv1.DeletePagerDutyWebhookRequest) (*gritzv1.DeletePagerDutyWebhookResponse, error) {
	caller := apiauth.MustCaller(ctx)
	if !caller.Scopes.Allow(authscope.OpOrgWrite) {
		return nil, connect.NewError(connect.CodePermissionDenied, errors.New("cannot write org"))
	}
	if err := s.pagerduty.DeleteWebhook(ctx, caller.OrgID, req.Id); err != nil {
		return nil, connect.NewError(connect.CodeInternal, err)
	}
	return &gritzv1.DeletePagerDutyWebhookResponse{}, nil
}

func (s *Server) UnlinkGitHubAccount(ctx context.Context, req *gritzv1.UnlinkGitHubAccountRequest) (*gritzv1.UnlinkGitHubAccountResponse, error) {
	caller := apiauth.MustCaller(ctx)
	if !caller.Scopes.Allow(authscope.OpAccountWrite) {
		return nil, connect.NewError(connect.CodePermissionDenied, errors.New("cannot write account"))
	}
	if err := s.store.UnlinkGitHubAccount(ctx, nil, caller.ID); err != nil {
		return nil, connect.NewError(connect.CodeInternal, err)
	}
	s.log.InfoContext(ctx, "github account unlinked", "owner", caller.ID)
	return &gritzv1.UnlinkGitHubAccountResponse{}, nil
}

func (s *Server) UnlinkAtlassianAccount(ctx context.Context, req *gritzv1.UnlinkAtlassianAccountRequest) (*gritzv1.UnlinkAtlassianAccountResponse, error) {
	caller := apiauth.MustCaller(ctx)
	if !caller.Scopes.Allow(authscope.OpAccountWrite) {
		return nil, connect.NewError(connect.CodePermissionDenied, errors.New("cannot write account"))
	}
	if err := s.atlassian.UnlinkAccount(ctx, caller.ID); err != nil {
		return nil, connect.NewError(connect.CodeInternal, err)
	}
	s.log.InfoContext(ctx, "atlassian account unlinked", "owner", caller.ID)
	return &gritzv1.UnlinkAtlassianAccountResponse{}, nil
}
