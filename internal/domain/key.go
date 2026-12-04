package domain

import (
	"time"

	"github.com/gritzapp/gritz/internal/auth/authscope"
)

// Key represents a user-generated API key.
type Key struct {
	ID        string           `json:"id"`
	Name      string           `json:"name"`
	TokenHash string           `json:"token_hash"`
	OrgID     int64            `json:"org_id"`
	ExpiresAt *time.Time       `json:"expires_at"`
	CreatedAt time.Time        `json:"created_at"`
	Scopes    authscope.Scopes `json:"scopes"`
}

// IsExpired returns true if the key has an expiration time that has passed.
func (k *Key) IsExpired() bool {
	return k.ExpiresAt != nil && time.Now().After(*k.ExpiresAt)
}
