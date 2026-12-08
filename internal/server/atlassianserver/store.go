//go:generate go tool moq -out store_moq_test.go . Store

package atlassianserver

import (
	"context"

	"github.com/gritzapp/gritz/internal/model"
	"github.com/jackc/pgx/v5"
)

// Store is the subset of store.Store used by the Atlassian webhook handler.
type Store interface {
	GetOrgAtlassianWebhookSecret(ctx context.Context, tx pgx.Tx, orgID int64) (string, error)
	GetUserByAtlassianAccountID(ctx context.Context, tx pgx.Tx, atlassianAccountID string) (*model.User, error)
	ListOrgsByMember(ctx context.Context, tx pgx.Tx, userID string) ([]*model.Org, error)
}
