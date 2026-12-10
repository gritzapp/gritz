package store

import (
	"context"
	"encoding/json"
	"time"

	"github.com/gritzapp/gritz/internal/model"
	"github.com/gritzapp/gritz/internal/store/sqlc"
	"github.com/jackc/pgx/v5"
)

func (s *Store) CreateOrg(ctx context.Context, tx pgx.Tx, org *model.Org) error {
	now := time.Now().UTC()
	id, err := s.q(tx).CreateOrg(ctx, sqlc.CreateOrgParams{
		Name:      org.Name,
		Owner:     org.Owner,
		CreatedAt: now,
		UpdatedAt: now,
	})
	if err != nil {
		return err
	}
	org.ID = id
	org.CreatedAt = now
	org.UpdatedAt = now
	return nil
}

func (s *Store) GetOrg(ctx context.Context, tx pgx.Tx, id int64) (*model.Org, error) {
	row, err := s.q(tx).GetOrg(ctx, id)
	if err != nil {
		return nil, err
	}
	return &model.Org{
		ID:                     row.ID,
		Name:                   row.Name,
		Owner:                  row.Owner,
		Archived:               row.Archived,
		CreatedAt:              row.CreatedAt,
		UpdatedAt:              row.UpdatedAt,
		GitHubInstallationID:   row.GithubInstallationID.Int64,
		AtlassianWebhookSecret: row.AtlassianWebhookSecret,
	}, nil
}

// ListOrgsByMember returns the non-archived orgs userID is a member of, each
// with the user's role in it.
func (s *Store) ListOrgsByMember(ctx context.Context, tx pgx.Tx, userID string) ([]*model.OrgMembership, error) {
	rows, err := s.q(tx).ListOrgsByMember(ctx, userID)
	if err != nil {
		return nil, err
	}
	memberships := make([]*model.OrgMembership, len(rows))
	for i, row := range rows {
		memberships[i] = &model.OrgMembership{
			Org: model.Org{
				ID:                   row.ID,
				Name:                 row.Name,
				Owner:                row.Owner,
				Archived:             row.Archived,
				CreatedAt:            row.CreatedAt,
				UpdatedAt:            row.UpdatedAt,
				GitHubInstallationID: row.GithubInstallationID.Int64,
			},
			Role: model.OrgRole(row.Role),
		}
	}
	return memberships, nil
}

// CountOrgMembershipsByUser returns the number of non-archived orgs the user
// is a member of: the same set ListOrgsByMember returns.
func (s *Store) CountOrgMembershipsByUser(ctx context.Context, tx pgx.Tx, userID string) (int64, error) {
	return s.q(tx).CountOrgMembershipsByUser(ctx, userID)
}

func (s *Store) UpdateOrg(ctx context.Context, tx pgx.Tx, org *model.Org) error {
	org.UpdatedAt = time.Now().UTC()
	return s.q(tx).UpdateOrg(ctx, sqlc.UpdateOrgParams{
		ID:        org.ID,
		Name:      org.Name,
		UpdatedAt: org.UpdatedAt,
	})
}

func (s *Store) ArchiveOrg(ctx context.Context, tx pgx.Tx, id int64) error {
	return s.q(tx).ArchiveOrg(ctx, id)
}

func (s *Store) DestroyOrg(ctx context.Context, tx pgx.Tx, id int64) error {
	return s.q(tx).DestroyOrg(ctx, id)
}

// AddOrgMember adds member to its org and sets its Role and CreatedAt to the
// stored membership's. A user who is already a member keeps their membership
// as it is.
func (s *Store) AddOrgMember(ctx context.Context, tx pgx.Tx, member *model.OrgMember) error {
	row, err := s.q(tx).AddOrgMember(ctx, sqlc.AddOrgMemberParams{
		OrgID:     member.OrgID,
		UserID:    member.UserID,
		Role:      string(member.Role),
		CreatedAt: time.Now().UTC(),
	})
	if err != nil {
		return err
	}
	member.Role = model.OrgRole(row.Role)
	member.CreatedAt = row.CreatedAt
	return nil
}

func (s *Store) RemoveOrgMember(ctx context.Context, tx pgx.Tx, orgID int64, userID string) error {
	return s.q(tx).RemoveOrgMember(ctx, sqlc.RemoveOrgMemberParams{
		OrgID:  orgID,
		UserID: userID,
	})
}

func (s *Store) ListOrgMembers(ctx context.Context, tx pgx.Tx, orgID int64) ([]*model.OrgMember, error) {
	rows, err := s.q(tx).ListOrgMembers(ctx, orgID)
	if err != nil {
		return nil, err
	}
	members := make([]*model.OrgMember, len(rows))
	for i, row := range rows {
		members[i] = toModelOrgMember(row)
	}
	return members, nil
}

func (s *Store) ListOrgMembersWithUsers(ctx context.Context, tx pgx.Tx, orgID int64) ([]*model.OrgMemberWithUser, error) {
	rows, err := s.q(tx).ListOrgMembersWithUsers(ctx, orgID)
	if err != nil {
		return nil, err
	}
	members := make([]*model.OrgMemberWithUser, len(rows))
	for i, row := range rows {
		members[i] = &model.OrgMemberWithUser{
			OrgMember: model.OrgMember{
				OrgID:     row.OrgID,
				UserID:    row.UserID,
				Role:      model.OrgRole(row.Role),
				CreatedAt: row.CreatedAt,
			},
			Email: row.Email,
			Name:  row.Name,
		}
	}
	return members, nil
}

func (s *Store) IsOrgMember(ctx context.Context, tx pgx.Tx, orgID int64, userID string) (bool, error) {
	return s.q(tx).IsOrgMember(ctx, sqlc.IsOrgMemberParams{
		OrgID:  orgID,
		UserID: userID,
	})
}

// GetOrgMemberRole returns userID's role in orgID, or pgx.ErrNoRows when the
// user isn't a member of that unarchived org.
func (s *Store) GetOrgMemberRole(ctx context.Context, tx pgx.Tx, orgID int64, userID string) (model.OrgRole, error) {
	role, err := s.q(tx).GetOrgMemberRole(ctx, sqlc.GetOrgMemberRoleParams{
		OrgID:  orgID,
		UserID: userID,
	})
	if err != nil {
		return "", err
	}
	return model.OrgRole(role), nil
}

func (s *Store) GetOrgAtlassianWebhookSecret(ctx context.Context, tx pgx.Tx, orgID int64) (string, error) {
	return s.q(tx).GetOrgAtlassianWebhookSecret(ctx, orgID)
}

func (s *Store) SetOrgAtlassianWebhookSecret(ctx context.Context, tx pgx.Tx, orgID int64, secret string) error {
	return s.q(tx).SetOrgAtlassianWebhookSecret(ctx, sqlc.SetOrgAtlassianWebhookSecretParams{
		ID:                     orgID,
		AtlassianWebhookSecret: secret,
	})
}

func (s *Store) SetOrgGitHubInstallation(ctx context.Context, tx pgx.Tx, orgID, installationID int64) error {
	return s.q(tx).SetOrgGitHubInstallation(ctx, sqlc.SetOrgGitHubInstallationParams{
		ID:                   orgID,
		GithubInstallationID: installationID,
	})
}

func (s *Store) ClearGitHubInstallation(ctx context.Context, tx pgx.Tx, installationID int64) error {
	return s.q(tx).ClearGitHubInstallation(ctx, installationID)
}

// ListOrgIDsByGitHubInstallation returns the ids of the non-archived orgs that
// share the given GitHub App installation. It resolves a webhook's installation
// to the orgs an event belongs to, independent of the actor's membership.
func (s *Store) ListOrgIDsByGitHubInstallation(ctx context.Context, tx pgx.Tx, installationID int64) ([]int64, error) {
	return s.q(tx).ListOrgIDsByGitHubInstallation(ctx, installationID)
}

func toModelOrgMember(row sqlc.OrgMember) *model.OrgMember {
	return &model.OrgMember{
		OrgID:     row.OrgID,
		UserID:    row.UserID,
		Role:      model.OrgRole(row.Role),
		CreatedAt: row.CreatedAt,
	}
}

// LockOrg takes a row lock on the org until tx ends. It serializes changes to
// the org's custom event types and its PagerDuty webhooks.
func (s *Store) LockOrg(ctx context.Context, tx pgx.Tx, orgID int64) error {
	if tx == nil {
		panic("store: LockOrg requires a transaction")
	}
	return s.q(tx).LockOrg(ctx, orgID)
}

func (s *Store) GetOrgCustomEventTypes(ctx context.Context, tx pgx.Tx, orgID int64) ([]model.EventTypeDef, error) {
	data, err := s.q(tx).GetOrgCustomEventTypes(ctx, orgID)
	if err != nil {
		return nil, err
	}
	var defs []model.EventTypeDef
	if err := json.Unmarshal(data, &defs); err != nil {
		return nil, err
	}
	return defs, nil
}

func (s *Store) SetOrgCustomEventTypes(ctx context.Context, tx pgx.Tx, orgID int64, defs []model.EventTypeDef) error {
	data, err := json.Marshal(defs)
	if err != nil {
		return err
	}
	return s.q(tx).SetOrgCustomEventTypes(ctx, sqlc.SetOrgCustomEventTypesParams{
		ID:               orgID,
		CustomEventTypes: data,
	})
}
