package store

import (
	"context"
	"time"

	"github.com/gritzapp/gritz/internal/store/sqlc"
)

// Auth sessions are web UI login sessions. Their data is opaque to the store:
// the caller encrypts it. No session is read or written inside a transaction,
// so these methods take none.

// GetAuthSession returns the data of session id. A session past its expiry is
// missing: both return pgx.ErrNoRows.
func (s *Store) GetAuthSession(ctx context.Context, id string) ([]byte, error) {
	return s.q(nil).GetAuthSession(ctx, id)
}

// PutAuthSession creates or replaces session id with data, expiring at
// expiresAt.
func (s *Store) PutAuthSession(ctx context.Context, id string, data []byte, expiresAt time.Time) error {
	return s.q(nil).PutAuthSession(ctx, sqlc.PutAuthSessionParams{
		ID:        id,
		Data:      data,
		ExpiresAt: expiresAt,
	})
}

// DeleteAuthSession deletes session id. Deleting a missing session is not an
// error.
func (s *Store) DeleteAuthSession(ctx context.Context, id string) error {
	return s.q(nil).DeleteAuthSession(ctx, id)
}

// DeleteExpiredAuthSessions deletes every session past its expiry and returns
// how many it deleted. Reads already treat those sessions as missing.
func (s *Store) DeleteExpiredAuthSessions(ctx context.Context) (int64, error) {
	return s.q(nil).DeleteExpiredAuthSessions(ctx)
}
