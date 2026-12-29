// Package servercli is gritz server's command line: it maps the flags and
// environment variables to the Config of each package that has settings, and
// composes the fx app from those values and the packages' modules. Component
// packages never see a flag.
package servercli

import (
	"crypto/ed25519"
	"fmt"

	"github.com/gritzapp/gritz/internal/auth/apiauth"
	"github.com/gritzapp/gritz/internal/auth/oauthflow"
	"github.com/gritzapp/gritz/internal/server"
	"github.com/gritzapp/gritz/internal/server/a2aserver"
	"github.com/gritzapp/gritz/internal/server/apiserver"
	"github.com/gritzapp/gritz/internal/server/archiver"
	"github.com/gritzapp/gritz/internal/server/atlassianserver"
	"github.com/gritzapp/gritz/internal/server/githubserver"
	"github.com/gritzapp/gritz/internal/server/jobqueue"
	"github.com/gritzapp/gritz/internal/server/pagerdutyserver"
	"github.com/gritzapp/gritz/internal/server/scheduler"
	"github.com/gritzapp/gritz/internal/store"
	"github.com/urfave/cli/v3"
)

// Flags are gritz server's flags, each with its environment variable.
var Flags = []cli.Flag{

	&cli.StringFlag{
		Name:    "addr",
		Aliases: []string{"a"},
		Usage:   "Address to listen on",
		Value:   ":6464",
	},
	&cli.StringFlag{
		Name:    "db",
		Aliases: []string{"d"},
		Usage:   "PostgreSQL connection string",
		Sources: cli.EnvVars("GRITZ_DATABASE_URL"),
	},
	&cli.StringFlag{
		Name:    "auth-domain",
		Usage:   "ZITADEL domain (e.g. instance.zitadel.cloud)",
		Sources: cli.EnvVars("GRITZ_AUTH_DOMAIN"),
	},
	&cli.StringFlag{
		Name:    "auth-client-id",
		Usage:   "ZITADEL client ID",
		Sources: cli.EnvVars("GRITZ_AUTH_CLIENT_ID"),
	},
	&cli.StringFlag{
		Name:    "auth-client-secret",
		Usage:   "ZITADEL client secret",
		Sources: cli.EnvVars("GRITZ_AUTH_CLIENT_SECRET"),
	},
	&cli.StringSliceFlag{
		Name:    "auth-scopes",
		Usage:   "Comma-separated OIDC scopes requested at login, replacing the default openid,profile,email,offline_access (e.g. openid,email,profile for Amazon Cognito)",
		Sources: cli.EnvVars("GRITZ_AUTH_SCOPES"),
	},
	&cli.BoolFlag{
		Name:    "auth-skip-nonce-verify",
		Usage:   "Skip checking the ID token nonce on login, for providers that set one gritz never sent (e.g. Amazon Cognito federating to another IdP)",
		Sources: cli.EnvVars("GRITZ_AUTH_SKIP_NONCE_VERIFY"),
	},
	&cli.StringFlag{
		Name:    "base-url",
		Usage:   "Base URL for the server (e.g. https://gritz.example.com)",
		Sources: cli.EnvVars("GRITZ_BASE_URL"),
	},
	&cli.StringFlag{
		Name:    "auth-encryption-key",
		Usage:   "Hex-encoded 32-byte key that encrypts session cookies and stored web UI sessions (required unless --no-auth)",
		Sources: cli.EnvVars("GRITZ_AUTH_ENCRYPTION_KEY"),
	},
	&cli.DurationFlag{
		Name:    "auth-session-max-age",
		Usage:   "How long a web UI session lasts after its last login or refresh; match the IdP's refresh token idle expiration",
		Value:   apiauth.DefaultSessionMaxAge,
		Sources: cli.EnvVars("GRITZ_AUTH_SESSION_MAX_AGE"),
	},
	&cli.StringFlag{
		Name:    "auth-app-key",
		Usage:   "Hex-encoded 32-byte Ed25519 seed that signs task and MCP OAuth tokens (a new one is generated at each start if not set, which invalidates outstanding tokens on restart)",
		Sources: cli.EnvVars("GRITZ_AUTH_APP_KEY"),
	},
	&cli.BoolFlag{
		Name:  "no-auth",
		Usage: "Disable authentication (for development only)",
	},
	&cli.BoolFlag{
		Name:    "cors",
		Usage:   "Enable permissive CORS headers (for development only)",
		Sources: cli.EnvVars("GRITZ_CORS"),
	},
	&cli.StringFlag{
		Name:    "github-app-id",
		Usage:   "GitHub App ID",
		Sources: cli.EnvVars("GRITZ_GITHUB_APP_ID"),
	},
	&cli.StringFlag{
		Name:    "github-app-slug",
		Usage:   "GitHub App slug (for install URL)",
		Sources: cli.EnvVars("GRITZ_GITHUB_APP_SLUG"),
	},
	&cli.StringFlag{
		Name:    "github-client-id",
		Usage:   "GitHub App OAuth client ID",
		Sources: cli.EnvVars("GRITZ_GITHUB_CLIENT_ID"),
	},
	&cli.StringFlag{
		Name:    "github-client-secret",
		Usage:   "GitHub App OAuth client secret",
		Sources: cli.EnvVars("GRITZ_GITHUB_CLIENT_SECRET"),
	},
	&cli.StringFlag{
		Name:    "github-webhook-secret",
		Usage:   "GitHub App webhook secret",
		Sources: cli.EnvVars("GRITZ_GITHUB_WEBHOOK_SECRET"),
	},
	&cli.StringFlag{
		Name:    "github-private-key",
		Usage:   "GitHub App private key (PEM content)",
		Sources: cli.EnvVars("GRITZ_GITHUB_APP_PRIVATE_KEY"),
	},
	&cli.StringFlag{
		Name:    "atlassian-client-id",
		Usage:   "Atlassian OAuth client ID (for account linking)",
		Sources: cli.EnvVars("GRITZ_ATLASSIAN_CLIENT_ID"),
	},
	&cli.StringFlag{
		Name:    "atlassian-client-secret",
		Usage:   "Atlassian OAuth client secret",
		Sources: cli.EnvVars("GRITZ_ATLASSIAN_CLIENT_SECRET"),
	},
	&cli.DurationFlag{
		Name:    "archive-poll",
		Usage:   "How often to scan for tasks past their auto-archive deadline. 0 (default) disables the archiver.",
		Sources: cli.EnvVars("GRITZ_ARCHIVE_POLL"),
	},
	&cli.IntFlag{
		Name:    "archive-batch",
		Usage:   "Maximum number of tasks the archiver will archive per tick",
		Value:   archiver.DefaultBatchSize,
		Sources: cli.EnvVars("GRITZ_ARCHIVE_BATCH"),
	},
	&cli.DurationFlag{
		Name:    "schedule-poll",
		Usage:   "How often to scan for due schedules and fire them into tasks. 0 disables the scheduler.",
		Value:   scheduler.DefaultInterval,
		Sources: cli.EnvVars("GRITZ_SCHEDULE_POLL"),
	},
	&cli.IntFlag{
		Name:    "schedule-batch",
		Usage:   "Maximum number of schedules the scheduler will fire per tick",
		Value:   scheduler.DefaultBatchSize,
		Sources: cli.EnvVars("GRITZ_SCHEDULE_BATCH"),
	},
	&cli.IntFlag{
		Name:    "jobs-workers",
		Usage:   "Maximum number of jobs this replica works at once in each job queue",
		Value:   10,
		Sources: cli.EnvVars("GRITZ_JOBS_WORKERS"),
	},
	&cli.IntFlag{
		Name:    "max-orgs-per-user",
		Usage:   "Maximum number of orgs a single user can be a member of",
		Value:   apiserver.DefaultMaxOrgsPerUser,
		Sources: cli.EnvVars("GRITZ_MAX_ORGS_PER_USER"),
	},
}

// Config is gritz server's flags, mapped to the Config of each package that
// has settings.
type Config struct {
	// AppKey signs task and MCP OAuth tokens: --auth-app-key, or generated.
	AppKey    ed25519.PrivateKey
	NoAuth    bool
	Store     store.Config
	Auth      apiauth.Config
	OAuth     oauthflow.Config
	Server    server.Config
	Jobs      jobqueue.Config
	PagerDuty pagerdutyserver.Config
	A2A       a2aserver.Config
	// GitHub is nil unless --github-client-id is set.
	GitHub *githubserver.Config
	// Atlassian is nil unless --atlassian-client-id is set.
	Atlassian *atlassianserver.Config
	// Archiver is nil when --archive-poll is 0.
	Archiver *archiver.Config
	// Scheduler is nil when --schedule-poll is 0.
	Scheduler *scheduler.Config
}

// Parse reads cmd's Flags into a Config.
func Parse(cmd *cli.Command) (*Config, error) {
	noAuth := cmd.Bool("no-auth")
	key, err := apiauth.DecodeEncryptionKey(cmd.String("auth-encryption-key"))
	if err != nil && !noAuth {
		return nil, fmt.Errorf("invalid encryption key: %w", err)
	}
	appKey, err := apiauth.DecodeAppKey(cmd.String("auth-app-key"))
	if err != nil {
		return nil, fmt.Errorf("invalid app key: %w", err)
	}
	if appKey == nil {
		appKey, err = apiauth.CreateAppPrivateKey()
		if err != nil {
			return nil, fmt.Errorf("failed to generate app key: %w", err)
		}
	}
	baseURL := cmd.String("base-url")
	cfg := &Config{
		AppKey: appKey,
		NoAuth: noAuth,
		Store:  store.Config{DSN: cmd.String("db")},
		Auth: apiauth.Config{
			Domain:          cmd.String("auth-domain"),
			ClientID:        cmd.String("auth-client-id"),
			ClientSecret:    cmd.String("auth-client-secret"),
			RedirectURI:     baseURL + "/auth/callback",
			PostLogoutURI:   baseURL,
			EncryptionKey:   key,
			SessionMaxAge:   cmd.Duration("auth-session-max-age"),
			Scopes:          cmd.StringSlice("auth-scopes"),
			SkipNonceVerify: cmd.Bool("auth-skip-nonce-verify"),
		},
		OAuth: oauthflow.Config{BaseURL: baseURL},
		Server: server.Config{
			Addr:           cmd.String("addr"),
			BaseURL:        baseURL,
			CORS:           cmd.Bool("cors"),
			MaxOrgsPerUser: cmd.Int("max-orgs-per-user"),
		},
		Jobs: jobqueue.Config{
			DSN:     cmd.String("db"),
			Workers: cmd.Int("jobs-workers"),
		},
		PagerDuty: pagerdutyserver.Config{BaseURL: baseURL},
		// The server always serves the OAuth routes.
		A2A: a2aserver.Config{BaseURL: baseURL, OAuth: true},
	}
	if noAuth {
		cfg.Auth.DevUser = &apiauth.UserInfo{
			ID:    "dev",
			Email: "dev@localhost",
			Name:  "Developer",
		}
	}
	if cmd.IsSet("github-client-id") {
		cfg.GitHub = &githubserver.Config{
			BaseURL:       baseURL,
			AppID:         cmd.String("github-app-id"),
			AppSlug:       cmd.String("github-app-slug"),
			ClientID:      cmd.String("github-client-id"),
			ClientSecret:  cmd.String("github-client-secret"),
			WebhookSecret: cmd.String("github-webhook-secret"),
			PrivateKey:    []byte(cmd.String("github-private-key")),
		}
	}
	if cmd.IsSet("atlassian-client-id") {
		cfg.Atlassian = &atlassianserver.Config{
			BaseURL:      baseURL,
			ClientID:     cmd.String("atlassian-client-id"),
			ClientSecret: cmd.String("atlassian-client-secret"),
		}
	}
	if poll := cmd.Duration("archive-poll"); poll > 0 {
		cfg.Archiver = &archiver.Config{Interval: poll, BatchSize: cmd.Int("archive-batch")}
	}
	if poll := cmd.Duration("schedule-poll"); poll > 0 {
		cfg.Scheduler = &scheduler.Config{Interval: poll, BatchSize: cmd.Int("schedule-batch")}
	}
	return cfg, nil
}
