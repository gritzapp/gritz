//go:generate go tool moq -out store_moq_test.go . Store

package pagerdutyserver

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// Store is the subset of store.Store the webhook handler uses.
type Store interface {
	ListPagerDutyWebhookSecrets(ctx context.Context, tx pgx.Tx, orgID int64) ([]string, error)
}
