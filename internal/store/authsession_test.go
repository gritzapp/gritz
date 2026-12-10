package store_test

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/gritzapp/gritz/internal/store/teststore"
	"github.com/jackc/pgx/v5"
	"gotest.tools/v3/assert"
)

func TestGetAuthSession(t *testing.T) {
	t.Parallel()
	// Arrange
	s := teststore.New(t)
	id := uuid.NewString()
	err := s.PutAuthSession(t.Context(), id, []byte("data"), time.Now().Add(time.Hour))
	assert.NilError(t, err)

	// Act
	got, err := s.GetAuthSession(t.Context(), id)

	// Assert
	assert.NilError(t, err)
	assert.DeepEqual(t, got, []byte("data"))
}

func TestGetAuthSession_Missing(t *testing.T) {
	t.Parallel()
	// Arrange
	s := teststore.New(t)

	// Act
	_, err := s.GetAuthSession(t.Context(), uuid.NewString())

	// Assert
	assert.ErrorIs(t, err, pgx.ErrNoRows)
}

func TestGetAuthSession_Expired(t *testing.T) {
	t.Parallel()
	// Arrange
	s := teststore.New(t)
	id := uuid.NewString()
	err := s.PutAuthSession(t.Context(), id, []byte("data"), time.Now().Add(-time.Second))
	assert.NilError(t, err)

	// Act
	_, err = s.GetAuthSession(t.Context(), id)

	// Assert
	assert.ErrorIs(t, err, pgx.ErrNoRows)
}

func TestPutAuthSession_Replaces(t *testing.T) {
	t.Parallel()
	// Arrange - an expired session
	s := teststore.New(t)
	id := uuid.NewString()
	err := s.PutAuthSession(t.Context(), id, []byte("old"), time.Now().Add(-time.Second))
	assert.NilError(t, err)

	// Act - putting it again replaces its data and extends it
	err = s.PutAuthSession(t.Context(), id, []byte("new"), time.Now().Add(time.Hour))

	// Assert
	assert.NilError(t, err)
	got, err := s.GetAuthSession(t.Context(), id)
	assert.NilError(t, err)
	assert.DeepEqual(t, got, []byte("new"))
}

func TestDeleteAuthSession(t *testing.T) {
	t.Parallel()
	// Arrange
	s := teststore.New(t)
	id := uuid.NewString()
	err := s.PutAuthSession(t.Context(), id, []byte("data"), time.Now().Add(time.Hour))
	assert.NilError(t, err)

	// Act
	err = s.DeleteAuthSession(t.Context(), id)

	// Assert
	assert.NilError(t, err)
	_, err = s.GetAuthSession(t.Context(), id)
	assert.ErrorIs(t, err, pgx.ErrNoRows)
}

func TestDeleteAuthSession_Missing(t *testing.T) {
	t.Parallel()
	// Arrange
	s := teststore.New(t)

	// Act
	err := s.DeleteAuthSession(t.Context(), uuid.NewString())

	// Assert
	assert.NilError(t, err)
}

func TestDeleteExpiredAuthSessions(t *testing.T) {
	t.Parallel()
	// Arrange - an expired session and a live one
	s := teststore.New(t)
	expired := uuid.NewString()
	err := s.PutAuthSession(t.Context(), expired, []byte("expired"), time.Now().Add(-time.Second))
	assert.NilError(t, err)
	live := uuid.NewString()
	err = s.PutAuthSession(t.Context(), live, []byte("live"), time.Now().Add(time.Hour))
	assert.NilError(t, err)

	// Act
	_, err = s.DeleteExpiredAuthSessions(t.Context())

	// Assert - the expired row is gone and the live one is kept
	assert.NilError(t, err)
	var kept []string
	err = s.WithTx(t.Context(), nil, func(tx pgx.Tx) error {
		rows, err := tx.Query(t.Context(), "SELECT id::text FROM auth_sessions WHERE id = ANY($1::uuid[])", []string{expired, live})
		if err != nil {
			return err
		}
		kept, err = pgx.CollectRows(rows, pgx.RowTo[string])
		return err
	})
	assert.NilError(t, err)
	assert.DeepEqual(t, kept, []string{live})
}
