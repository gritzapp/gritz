//go:generate go tool moq -out store_moq_test.go . Store

package pagerdutyserver

import (
	"context"
	"database/sql"
)

// Store is the subset of store.Store the webhook handler uses.
type Store interface {
	ListPagerDutyWebhookSecrets(ctx context.Context, tx *sql.Tx, orgID int64) ([]string, error)
}
