package apiauth

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"github.com/gritzapp/gritz/internal/auth/authscope"
)

// AppClaims contains the JWT claims for an app-issued token.
type AppClaims struct {
	jwt.RegisteredClaims
	Email  string           `json:"email"`
	Name   string           `json:"name"`
	OrgID  int64            `json:"org_id"`
	Role   string           `json:"role,omitempty"`
	Scopes authscope.Scopes `json:"scopes,omitempty"`
	// TaskID is the task a task token is for, set only on task tokens.
	TaskID int64 `json:"task_id,omitempty"`
	// TokenType is set by the other JWTs signed with the app key (OAuth auth
	// codes and refresh tokens) and never by app JWTs; VerifyAppToken rejects
	// any token carrying it.
	TokenType string `json:"token_type,omitempty"`
}

// AppTokenTTL is the default time-to-live for app JWTs.
const AppTokenTTL = 5 * time.Minute

// NewAppClaims creates AppClaims from a UserInfo.
func NewAppClaims(user *UserInfo) *AppClaims {
	now := time.Now()
	return &AppClaims{
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   user.ID,
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(AppTokenTTL)),
		},
		Email: user.Email,
		Name:  user.Name,
		OrgID: user.OrgID,
		// App JWTs are omnipotent within their org today; mint the admin
		// wildcard so behavior is unchanged once enforcement lands.
		Scopes: authscope.Admin(),
	}
}

// TaskTokenTTL is the lifetime of a task token. The runner mints a fresh token
// for every run, so it only has to outlive the run it was minted for.
const TaskTokenTTL = 8 * time.Hour

// NewTaskTokenClaims builds the AppClaims for a server-minted task token: an
// ordinary app JWT carrying the task's org and a narrow scope set instead of the
// admin wildcard. It expires TaskTokenTTL after minting; the task.archived scope
// predicate revokes it sooner once the task is archived (see
// docs/src/content/docs/proposals/implemented/eliminate-runner-socket-proxy.md
// §2/§3). The token verifies on the normal VerifyAppToken path like any other app
// JWT; its authority lives entirely in scopes. TaskID makes the caller a task
// (UserInfo.TaskID).
func NewTaskTokenClaims(orgID, taskID int64, scopes authscope.Scopes) *AppClaims {
	now := time.Now()
	return &AppClaims{
		RegisteredClaims: jwt.RegisteredClaims{
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(TaskTokenTTL)),
		},
		OrgID:  orgID,
		TaskID: taskID,
		Scopes: scopes,
	}
}

// CreateAppPrivateKey generates a new Ed25519 private key for signing app JWTs.
func CreateAppPrivateKey() (ed25519.PrivateKey, error) {
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, fmt.Errorf("generate key: %w", err)
	}
	return priv, nil
}

// DecodeAppKey decodes a hex-encoded Ed25519 seed (32 bytes) into a private key.
func DecodeAppKey(hexSeed string) (ed25519.PrivateKey, error) {
	if hexSeed == "" {
		return nil, nil
	}
	seed, err := hex.DecodeString(hexSeed)
	if err != nil {
		return nil, fmt.Errorf("failed to decode hex seed: %w", err)
	}
	if len(seed) != ed25519.SeedSize {
		return nil, fmt.Errorf("seed must be %d bytes, got %d", ed25519.SeedSize, len(seed))
	}
	return ed25519.NewKeyFromSeed(seed), nil
}

// SignAppToken creates a JWT signed with the Ed25519 private key.
func SignAppToken(key ed25519.PrivateKey, claims *AppClaims) (string, error) {
	token := jwt.NewWithClaims(jwt.SigningMethodEdDSA, claims)
	return token.SignedString(key)
}

// VerifyAppToken verifies and parses an app JWT, returning the claims.
func VerifyAppToken(key ed25519.PrivateKey, tokenStr string) (*AppClaims, error) {
	pubKey := key.Public()
	token, err := jwt.ParseWithClaims(tokenStr, &AppClaims{}, func(token *jwt.Token) (any, error) {
		if _, ok := token.Method.(*jwt.SigningMethodEd25519); !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", token.Header["alg"])
		}
		return pubKey, nil
	})
	if err != nil {
		return nil, fmt.Errorf("parse token: %w", err)
	}
	claims, ok := token.Claims.(*AppClaims)
	if !ok || !token.Valid {
		return nil, fmt.Errorf("invalid token claims")
	}
	if claims.TokenType != "" {
		return nil, fmt.Errorf("not an app token: token_type %q", claims.TokenType)
	}
	return claims, nil
}
