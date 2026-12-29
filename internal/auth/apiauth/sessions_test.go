package apiauth

import (
	"bytes"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp/cmpopts"
	"github.com/google/uuid"
	"github.com/gritzapp/gritz/internal/store/teststore"
	"github.com/jackc/pgx/v5"
	"github.com/zitadel/oidc/v3/pkg/oidc"
	openid "github.com/zitadel/zitadel-go/v4/pkg/authentication/oidc"
	"golang.org/x/oauth2"
	"gotest.tools/v3/assert"
)

func TestSessions(t *testing.T) {
	t.Parallel()
	// Arrange
	st := teststore.New(t)
	sessions, err := NewSessions(st, bytes.Repeat([]byte{1}, 32), time.Hour)
	assert.NilError(t, err)
	id := uuid.NewString()
	session := &openid.DefaultContext{
		// Decoding fills Claims with every claim, as a fetched UserInfo has.
		UserInfo: &oidc.UserInfo{Subject: "user-1", Claims: map[string]any{"sub": "user-1"}},
		Tokens: &oidc.Tokens[*oidc.IDTokenClaims]{
			Token: &oauth2.Token{AccessToken: "access-token", RefreshToken: "refresh-token"},
		},
	}
	err = sessions.Set(t.Context(), id, session)
	assert.NilError(t, err)

	// Act
	got, err := sessions.Get(t.Context(), id)

	// Assert
	assert.NilError(t, err)
	assert.DeepEqual(t, got, session, cmpopts.IgnoreUnexported(oauth2.Token{}))
}

func TestSessions_Encrypted(t *testing.T) {
	t.Parallel()
	// Arrange
	st := teststore.New(t)
	sessions, err := NewSessions(st, bytes.Repeat([]byte{1}, 32), time.Hour)
	assert.NilError(t, err)
	id := uuid.NewString()

	// Act
	err = sessions.Set(t.Context(), id, &openid.DefaultContext{
		UserInfo: &oidc.UserInfo{Subject: "user-1"},
		Tokens: &oidc.Tokens[*oidc.IDTokenClaims]{
			Token: &oauth2.Token{AccessToken: "access-token", RefreshToken: "refresh-token"},
		},
	})

	// Assert - the stored data holds neither token
	assert.NilError(t, err)
	data, err := st.GetAuthSession(t.Context(), id)
	assert.NilError(t, err)
	assert.Assert(t, !bytes.Contains(data, []byte("access-token")))
	assert.Assert(t, !bytes.Contains(data, []byte("refresh-token")))
}

func TestSessions_Get_OtherKey(t *testing.T) {
	t.Parallel()
	// Arrange - a session set with one key
	st := teststore.New(t)
	sessions, err := NewSessions(st, bytes.Repeat([]byte{1}, 32), time.Hour)
	assert.NilError(t, err)
	id := uuid.NewString()
	err = sessions.Set(t.Context(), id, &openid.DefaultContext{UserInfo: &oidc.UserInfo{Subject: "user-1"}})
	assert.NilError(t, err)
	other, err := NewSessions(st, bytes.Repeat([]byte{2}, 32), time.Hour)
	assert.NilError(t, err)

	// Act - read with another
	_, err = other.Get(t.Context(), id)

	// Assert
	assert.ErrorContains(t, err, "decrypt session")
}

func TestSessions_Get_Expired(t *testing.T) {
	t.Parallel()
	// Arrange - a max age that has passed by the time the session is read
	st := teststore.New(t)
	sessions, err := NewSessions(st, bytes.Repeat([]byte{1}, 32), -time.Second)
	assert.NilError(t, err)
	id := uuid.NewString()
	err = sessions.Set(t.Context(), id, &openid.DefaultContext{UserInfo: &oidc.UserInfo{Subject: "user-1"}})
	assert.NilError(t, err)

	// Act
	_, err = sessions.Get(t.Context(), id)

	// Assert
	assert.ErrorIs(t, err, pgx.ErrNoRows)
}

func TestSessions_Delete(t *testing.T) {
	t.Parallel()
	// Arrange
	st := teststore.New(t)
	sessions, err := NewSessions(st, bytes.Repeat([]byte{1}, 32), time.Hour)
	assert.NilError(t, err)
	id := uuid.NewString()
	err = sessions.Set(t.Context(), id, &openid.DefaultContext{UserInfo: &oidc.UserInfo{Subject: "user-1"}})
	assert.NilError(t, err)

	// Act
	err = sessions.Delete(t.Context(), id)

	// Assert
	assert.NilError(t, err)
	_, err = sessions.Get(t.Context(), id)
	assert.ErrorIs(t, err, pgx.ErrNoRows)
}
