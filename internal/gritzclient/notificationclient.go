package gritzclient

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"golang.org/x/oauth2"

	"github.com/gritzapp/gritz/internal/compat"
	"github.com/gritzapp/gritz/internal/model"
	"github.com/gritzapp/gritz/internal/x/common"
	"github.com/gritzapp/gritz/internal/x/sse"
)

// DefaultSSEReconnectInterval is the wait between reconnect attempts when
// the SSE connection drops.
const DefaultSSEReconnectInterval = 5 * time.Second

// NotificationClient connects to the server's /events SSE endpoint,
// decodes each event into a model.Notification, and hands it to a caller
// supplied handler. Reconnects automatically on disconnect.
type NotificationClient struct {
	baseURL   string
	runner    string
	clientID  string
	http      *http.Client
	log       *slog.Logger
	reconnect time.Duration
	handler   func(model.Notification)
	onHealth  func(Health)
	err       error // the last reported state, nil meaning connected
}

// Health is the state of the notification stream, reported to
// NotificationClientOptions.OnHealth.
type Health struct {
	Connected bool  // the stream is up
	Err       error // why it is down; nil while connected
}

// NotificationClientOptions configures a NotificationClient.
type NotificationClientOptions struct {
	// BaseURL is the server URL (e.g. https://gritz.dev).
	BaseURL string
	// Runner is sent as the ?runner= filter; when empty, no filter is sent
	// and the server forwards the whole-org stream.
	Runner string
	// TokenSource supplies the bearer token for each SSE request; if nil,
	// no authentication is performed. The client builds its own no-timeout
	// http.Client internally (SSE connections are long-lived).
	TokenSource oauth2.TokenSource
	// ClientID, when non-empty, is the per-process id paired with the
	// Connect client's X-Client-ID header. Notifications whose ClientID
	// matches are dropped before the handler runs so a caller that
	// issues mutations and subscribes to notifications doesn't echo
	// its own events back to itself.
	ClientID string
	// Log is used for connection diagnostics.
	Log *slog.Logger
	// ReconnectInterval is the wait between reconnect attempts after a
	// disconnect. Defaults to DefaultSSEReconnectInterval.
	ReconnectInterval time.Duration
	// Handler is called once per received event with the decoded
	// notification. Required.
	Handler func(model.Notification)
	// OnHealth, if set, is called from Run whenever Connected changes. The
	// stream starts out as connected, so a successful first connect isn't
	// reported and a first failure is reported as a drop. Retries that keep
	// failing don't call it again.
	OnHealth func(Health)
	// Component names the client in Gritz-Compat and the User-Agent.
	// Required.
	Component compat.Component
}

// NewNotificationClient returns a new NotificationClient.
func NewNotificationClient(opts NotificationClientOptions) *NotificationClient {
	if opts.Component == "" {
		panic("gritzclient: NotificationClientOptions.Component is required")
	}
	transport := &Transport{
		Transport: http.DefaultTransport,
		Source:    opts.TokenSource,
		ClientID:  opts.ClientID,
		Component: opts.Component,
	}
	return &NotificationClient{
		baseURL:   opts.BaseURL,
		runner:    opts.Runner,
		clientID:  opts.ClientID,
		http:      &http.Client{Transport: transport},
		log:       cmp.Or(opts.Log, slog.Default()),
		reconnect: cmp.Or(opts.ReconnectInterval, DefaultSSEReconnectInterval),
		handler:   opts.Handler,
		onHealth:  opts.OnHealth,
	}
}

// Run connects to the SSE endpoint and dispatches events to the handler
// until ctx is done. It reconnects automatically on disconnect.
func (c *NotificationClient) Run(ctx context.Context) error {
	for {
		err := c.connect(ctx)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		c.log.Warn("SSE connection lost, reconnecting", "err", err)
		c.health(err)
		if !common.SleepContext(ctx, c.reconnect) {
			return ctx.Err()
		}
	}
}

// health records the stream's state, err nil meaning connected, and calls
// OnHealth when it changes.
func (c *NotificationClient) health(err error) {
	if (c.err == nil) == (err == nil) {
		return
	}
	c.err = err
	if c.onHealth != nil {
		c.onHealth(Health{Connected: err == nil, Err: err})
	}
}

// connect streams events to the handler until the connection ends,
// reporting the stream as connected once the server accepts it. It returns
// io.EOF on a clean end of stream.
func (c *NotificationClient) connect(ctx context.Context) error {
	u, err := url.Parse(strings.TrimRight(c.baseURL, "/") + "/events")
	if err != nil {
		return fmt.Errorf("parse url: %w", err)
	}
	if c.runner != "" {
		q := u.Query()
		q.Set("runner", c.runner)
		u.RawQuery = q.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "text/event-stream")
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return fmt.Errorf("unexpected status: %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	c.health(nil)
	r := sse.NewReader(resp.Body)
	for {
		ev, err := r.Read()
		if err != nil {
			return err
		}
		// The reader returns a zero Event with nil error on clean EOF.
		// Real events always carry an Event type from the server.
		if ev.Event == "" {
			return io.EOF
		}
		// Keep-alives exist only to put bytes on an idle stream. They carry
		// no data, so drop them before decoding.
		if ev.Event == "keepalive" {
			continue
		}
		var n model.Notification
		if err := json.Unmarshal(ev.Data, &n); err != nil {
			c.log.Warn("failed to decode notification", "err", err)
			continue
		}
		// Drop notifications that originated from this client so callers
		// that both mutate and subscribe don't echo their own events.
		if c.clientID != "" && n.ClientID == c.clientID {
			continue
		}
		c.handler(n)
	}
}
