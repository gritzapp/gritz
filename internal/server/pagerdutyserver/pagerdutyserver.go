package pagerdutyserver

import (
	"cmp"
	"context"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/gritzapp/gritz/internal/model"
	"github.com/gritzapp/gritz/internal/server/jobqueue"
	"github.com/gritzapp/gritz/internal/store"
	"github.com/jackc/pgx/v5"
	"go.uber.org/fx"
)

// MaxWebhooks is the most webhook secrets an org can have. A delivery is
// checked against every one of them.
const MaxWebhooks = 20

// ErrTooManyWebhooks is returned by AddWebhook when the org already has
// MaxWebhooks secrets.
var ErrTooManyWebhooks = fmt.Errorf("an org can have at most %d PagerDuty webhooks", MaxWebhooks)

// Server handles the PagerDuty webhook route and the org's webhook secrets.
type Server struct {
	log     *slog.Logger
	store   *store.Store
	baseURL string
	jobs    *jobqueue.Client
}

// Params configures a Server.
type Params struct {
	fx.In

	Log    *slog.Logger `optional:"true"`
	Config Config
	Store  *store.Store
	Jobs   *jobqueue.Client
}

// Config is the PagerDuty webhook server's settings.
type Config struct {
	// BaseURL is the server's public URL, which webhook URLs are built on.
	BaseURL string
}

// New returns a new Server.
func New(params Params) *Server {
	return &Server{
		log:     cmp.Or(params.Log, slog.Default()),
		store:   params.Store,
		baseURL: params.Config.BaseURL,
		jobs:    params.Jobs,
	}
}

// WebhookHandler returns the HTTP handler for PagerDuty v3 webhooks.
func (s *Server) WebhookHandler() http.Handler {
	return &WebhookHandler{Events: s.jobs, Store: s.store}
}

// WebhookURL returns the webhook URL for the given org.
func (s *Server) WebhookURL(orgID int64) string {
	return fmt.Sprintf("%s/webhook/pagerduty?org=%d", s.baseURL, orgID)
}

// AddWebhook stores secret under label for the org, refusing more than
// MaxWebhooks with ErrTooManyWebhooks.
func (s *Server) AddWebhook(ctx context.Context, orgID int64, label, secret string) (*model.PagerDutyWebhook, error) {
	var webhook *model.PagerDutyWebhook
	err := s.store.WithTx(ctx, nil, func(tx pgx.Tx) error {
		// Locked so that concurrent adds can't overshoot the cap.
		if err := s.store.LockOrg(ctx, tx, orgID); err != nil {
			return err
		}
		n, err := s.store.CountPagerDutyWebhooks(ctx, tx, orgID)
		if err != nil {
			return err
		}
		if n >= MaxWebhooks {
			return ErrTooManyWebhooks
		}
		webhook, err = s.store.CreatePagerDutyWebhook(ctx, tx, orgID, label, secret)
		if err != nil {
			return err
		}
		return tx.Commit(ctx)
	})
	if err != nil {
		return nil, err
	}
	s.log.InfoContext(ctx, "pagerduty webhook added", "org_id", orgID, "id", webhook.ID)
	return webhook, nil
}

// DeleteWebhook removes one of the org's webhook secrets. Deleting an id the
// org doesn't have is a no-op.
func (s *Server) DeleteWebhook(ctx context.Context, orgID, id int64) error {
	if err := s.store.DeletePagerDutyWebhook(ctx, nil, orgID, id); err != nil {
		return err
	}
	s.log.InfoContext(ctx, "pagerduty webhook deleted", "org_id", orgID, "id", id)
	return nil
}
