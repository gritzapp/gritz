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
