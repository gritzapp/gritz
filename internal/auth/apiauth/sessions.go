package apiauth

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/zitadel/zitadel-go/v4/pkg/authentication"
	openid "github.com/zitadel/zitadel-go/v4/pkg/authentication/oidc"
)

// DefaultSessionMaxAge is how long a web UI session lasts after its last
// login or refresh: 30 days, ZITADEL's default refresh token idle expiration.
const DefaultSessionMaxAge = 720 * time.Hour

// SessionStore persists web UI sessions as opaque data. GetAuthSession fails
// for a session that is missing or past its expiry.
type SessionStore interface {
	GetAuthSession(ctx context.Context, id string) ([]byte, error)
	PutAuthSession(ctx context.Context, id string, data []byte, expiresAt time.Time) error
	DeleteAuthSession(ctx context.Context, id string) error
}

// Sessions stores web UI sessions in a SessionStore. A session holds the
// user's access, ID and refresh tokens, so it is stored encrypted.
type Sessions struct {
	store  SessionStore
	aead   cipher.AEAD
	maxAge time.Duration
}

var _ authentication.Sessions[*openid.DefaultContext] = (*Sessions)(nil)

// NewSessions returns Sessions that store sessions in store, encrypted with a
// key derived from the 32-byte encryptionKey, each expiring maxAge after it
// was last set.
func NewSessions(store SessionStore, encryptionKey []byte, maxAge time.Duration) (*Sessions, error) {
	// The encryption key also encrypts the session cookies, so the sessions
	// get a key of their own derived from it.
	key, err := hkdf.Key(sha256.New, encryptionKey, nil, "gritz auth sessions", 32)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return &Sessions{store: store, aead: aead, maxAge: maxAge}, nil
}

// Get returns session id, failing if it is missing or expired.
func (s *Sessions) Get(ctx context.Context, id string) (*openid.DefaultContext, error) {
	data, err := s.store.GetAuthSession(ctx, id)
	if err != nil {
		return nil, err
	}
	nonceSize := s.aead.NonceSize()
	if len(data) < nonceSize {
		return nil, errors.New("session data too short")
	}
	// The session id is the additional data, so a row's data can't be
	// read back under another id.
	plain, err := s.aead.Open(nil, data[:nonceSize], data[nonceSize:], []byte(id))
	if err != nil {
		return nil, fmt.Errorf("decrypt session: %w", err)
	}
	var session openid.DefaultContext
	if err := json.Unmarshal(plain, &session); err != nil {
		return nil, fmt.Errorf("decode session: %w", err)
	}
	return &session, nil
}

// Set creates or replaces session id, expiring maxAge from now. A refresh
// sets the session again, so an active session keeps extending.
func (s *Sessions) Set(ctx context.Context, id string, session *openid.DefaultContext) error {
	plain, err := json.Marshal(session)
	if err != nil {
		return fmt.Errorf("encode session: %w", err)
	}
	nonce := make([]byte, s.aead.NonceSize())
	rand.Read(nonce)
	data := s.aead.Seal(nonce, nonce, plain, []byte(id))
	return s.store.PutAuthSession(ctx, id, data, time.Now().Add(s.maxAge))
}

// Delete deletes session id. Deleting a missing session is not an error.
func (s *Sessions) Delete(ctx context.Context, id string) error {
	return s.store.DeleteAuthSession(ctx, id)
}
