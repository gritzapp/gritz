//go:generate go tool moq -out store_moq_test.go . Store

package githubserver

import (
	"context"

	"github.com/gritzapp/gritz/internal/model"
	"github.com/jackc/pgx/v5"
)

// Store is the subset of store.Store used by the GitHub webhook handler.
type Store interface {
	GetUserByGitHubUserID(ctx context.Context, tx pgx.Tx, githubUserID int64) (*model.User, error)
	UpdateGitHubUsername(ctx context.Context, tx pgx.Tx, githubUserID int64, username string) error
	ClearGitHubInstallation(ctx context.Context, tx pgx.Tx, installationID int64) error
	ListOrgIDsByGitHubInstallation(ctx context.Context, tx pgx.Tx, installationID int64) ([]int64, error)
	ListOrgsByMember(ctx context.Context, tx pgx.Tx, userID string) ([]*model.Org, error)
}
