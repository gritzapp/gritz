package store

import (
	"context"
	"database/sql"

	"github.com/gritzapp/gritz/internal/domain"
	"github.com/gritzapp/gritz/internal/store/sqlc"
)

// ListPagerDutyWebhookSecrets returns the secrets of a non-archived org.
func (s *Store) ListPagerDutyWebhookSecrets(ctx context.Context, tx *sql.Tx, orgID int64) ([]string, error) {
	return s.q(tx).ListPagerDutyWebhookSecrets(ctx, orgID)
}

// ListPagerDutyWebhooks returns the org's webhooks, oldest first, without
// secrets.
func (s *Store) ListPagerDutyWebhooks(ctx context.Context, tx *sql.Tx, orgID int64) ([]*domain.PagerDutyWebhook, error) {
	rows, err := s.q(tx).ListPagerDutyWebhooks(ctx, orgID)
	if err != nil {
		return nil, err
	}
	var webhooks []*domain.PagerDutyWebhook
	for _, row := range rows {
		webhooks = append(webhooks, &domain.PagerDutyWebhook{
			ID:        row.ID,
			OrgID:     row.OrgID,
			Label:     row.Label,
			CreatedAt: row.CreatedAt,
		})
	}
	return webhooks, nil
}

// CountPagerDutyWebhooks returns how many webhooks the org has.
func (s *Store) CountPagerDutyWebhooks(ctx context.Context, tx *sql.Tx, orgID int64) (int, error) {
	n, err := s.q(tx).CountPagerDutyWebhooks(ctx, orgID)
	return int(n), err
}

// CreatePagerDutyWebhook stores a webhook secret for the org.
func (s *Store) CreatePagerDutyWebhook(ctx context.Context, tx *sql.Tx, orgID int64, label, secret string) (*domain.PagerDutyWebhook, error) {
	row, err := s.q(tx).CreatePagerDutyWebhook(ctx, sqlc.CreatePagerDutyWebhookParams{
		OrgID:  orgID,
		Label:  label,
		Secret: secret,
	})
	if err != nil {
		return nil, err
	}
	return &domain.PagerDutyWebhook{
		ID:        row.ID,
		OrgID:     row.OrgID,
		Label:     row.Label,
		CreatedAt: row.CreatedAt,
	}, nil
}

// DeletePagerDutyWebhook removes the org's webhook id. Deleting an id the org
// doesn't have is a no-op.
func (s *Store) DeletePagerDutyWebhook(ctx context.Context, tx *sql.Tx, orgID, id int64) error {
	return s.q(tx).DeletePagerDutyWebhook(ctx, sqlc.DeletePagerDutyWebhookParams{
		ID:    id,
		OrgID: orgID,
	})
}
