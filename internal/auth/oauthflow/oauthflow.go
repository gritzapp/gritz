package oauthflow

import (
	"cmp"
	"context"
	"crypto/ed25519"
	"fmt"
	"net/url"
	"time"

	"go.uber.org/fx"
)

// OrgResolver validates that a user can act in the requested org and returns
// the resolved org id. It rejects archived orgs and users who are no longer
// members.
type OrgResolver interface {
	ResolveOrg(ctx context.Context, userID string, orgID int64) (int64, error)
}

// Params are the OAuth 2.1 authorization flow's dependencies.
type Params struct {
	fx.In

	Config      Config
	AppKey      ed25519.PrivateKey
	OrgResolver OrgResolver
}

// Config is the OAuth 2.1 authorization flow's settings.
type Config struct {
	BaseURL         string
	AuthCodeTTL     time.Duration
	RefreshTokenTTL time.Duration
}

// Auth implements the OAuth 2.1 authorization code flow with PKCE.
type Auth struct {
	appKey          ed25519.PrivateKey
	orgResolver     OrgResolver
	baseURL         *url.URL
	authCodeTTL     time.Duration
	refreshTokenTTL time.Duration
}

// New creates a new OAuth flow handler.
func New(params Params) (*Auth, error) {
	u, err := url.Parse(params.Config.BaseURL)
	if err != nil {
		return nil, fmt.Errorf("parse base URL: %w", err)
	}
	return &Auth{
		appKey:          params.AppKey,
		orgResolver:     params.OrgResolver,
		baseURL:         u,
		authCodeTTL:     cmp.Or(params.Config.AuthCodeTTL, DefaultAuthCodeTTL),
		refreshTokenTTL: cmp.Or(params.Config.RefreshTokenTTL, DefaultRefreshTokenTTL),
	}, nil
}
