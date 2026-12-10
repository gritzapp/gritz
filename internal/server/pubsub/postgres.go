package pubsub

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/cenkalti/backoff/v5"
	"github.com/gritzapp/gritz/internal/model"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.uber.org/fx"
)

// Channel is the Postgres channel notifications are sent on.
const Channel = "gritz_notify"

// maxPayload is the largest NOTIFY payload Postgres accepts: it must be
// shorter than 8000 bytes.
const maxPayload = 7999

// ellipsis ends a truncated ChannelMessage.
const ellipsis = "…"

// Reconnect backoff bounds.
const (
	reconnectInitialInterval = 100 * time.Millisecond
	reconnectMaxInterval     = 10 * time.Second
)

// ErrNotListening is returned by Subscribe while the listener is reconnecting.
var ErrNotListening = errors.New("pubsub: not listening")

// Params are NewPostgresPubSub's dependencies.
type Params struct {
	fx.In

	// Lifecycle starts and stops the listener.
	Lifecycle fx.Lifecycle
	Pool      *pgxpool.Pool
	Log       *slog.Logger `optional:"true"`
}

// PostgresPubSub delivers notifications to subscribers on every server replica
// over Postgres LISTEN/NOTIFY. Publish sends a notification on Channel; a
// dedicated connection LISTENs on it and hands every notification to a
// LocalPubSub, which fans it out to this replica's subscribers.
type PostgresPubSub struct {
	local *LocalPubSub
	pool  *pgxpool.Pool
	log   *slog.Logger

	// mu orders Subscribe against a listen gap: a subscription is either
	// rejected or made before the gap closes every subscription.
	mu        sync.RWMutex
	listening bool
	// closed is set by CloseAll: a reconnect no longer admits subscriptions.
	closed bool
	// listenPID is the backend PID of the current listen connection.
	listenPID uint32

	cancel context.CancelFunc
	done   chan struct{}
}

// NewPostgresPubSub returns a PostgresPubSub on the pool, and appends starting
// and stopping its listener to the Lifecycle.
func NewPostgresPubSub(params Params) *PostgresPubSub {
	log := params.Log
	if log == nil {
		log = slog.Default()
	}
	ps := &PostgresPubSub{
		local: NewLocalPubSub(),
		pool:  params.Pool,
		log:   log.With("component", "pubsub"),
	}
	params.Lifecycle.Append(fx.StartStopHook(ps.start, ps.stop))
	return ps
}

// Publish sends n to the subscribers of its org on every replica, this one
// included: it is delivered here through the listener like everywhere else.
// A ChannelMessage that would take the payload over the NOTIFY limit is
// truncated.
func (ps *PostgresPubSub) Publish(ctx context.Context, n model.Notification) error {
	b, err := json.Marshal(n)
	if err != nil {
		return fmt.Errorf("pubsub: encode notification: %w", err)
	}
	truncated := false
	for len(b) > maxPayload {
		msg := n.ChannelMessage
		if msg == "" {
			return fmt.Errorf("pubsub: notification payload is %d bytes, over the %d-byte limit", len(b), maxPayload)
		}
		// Every byte cut from the message takes at least one byte off the
		// encoding, so this fits unless escaping grew the cut part.
		cut := len(msg) - (len(b) - maxPayload) - len(ellipsis)
		for cut > 0 && !utf8.RuneStart(msg[cut]) {
			cut--
		}
		if cut > 0 {
			n.ChannelMessage = msg[:cut] + ellipsis
		} else {
			n.ChannelMessage = ""
		}
		truncated = true
		if b, err = json.Marshal(n); err != nil {
			return fmt.Errorf("pubsub: encode notification: %w", err)
		}
	}
	if truncated {
		ps.log.Warn("truncated notification channel message", "org_id", n.OrgID, "type", n.Type)
	}
	if _, err := ps.pool.Exec(ctx, "SELECT pg_notify($1, $2)", Channel, string(b)); err != nil {
		return fmt.Errorf("pubsub: notify: %w", err)
	}
	return nil
}

// Subscribe subscribes to this replica's notifications for the org; it fails
// with ErrNotListening while the listener is reconnecting, and with ErrClosed
// after CloseAll. A listen gap ends the subscription, closing its channel.
func (ps *PostgresPubSub) Subscribe(ctx context.Context, orgID int64) (<-chan model.Notification, func(), error) {
	ps.mu.RLock()
	defer ps.mu.RUnlock()
	if ps.closed {
		return nil, nil, ErrClosed
	}
	if !ps.listening {
		return nil, nil, ErrNotListening
	}
	return ps.local.Subscribe(ctx, orgID)
}

// start opens the listen connection and issues LISTEN before returning, so a
// replica that can't listen fails to start.
func (ps *PostgresPubSub) start(ctx context.Context) error {
	conn, err := ps.connect(ctx)
	if err != nil {
		return err
	}
	ps.setListening(conn)
	runCtx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	ps.cancel = cancel
	ps.done = make(chan struct{})
	go ps.run(runCtx, conn)
	return nil
}

// CloseAll ends every subscription and rejects later ones with ErrClosed, even
// after the listener reconnects. Publish keeps working.
func (ps *PostgresPubSub) CloseAll() {
	ps.mu.Lock()
	defer ps.mu.Unlock()
	ps.closed = true
	ps.listening = false
	ps.listenPID = 0
	ps.local.CloseAll()
}

// stop stops the listener and ends every subscription.
func (ps *PostgresPubSub) stop(ctx context.Context) error {
	ps.cancel()
	select {
	case <-ps.done:
	case <-ctx.Done():
		return ctx.Err()
	}
	ps.CloseAll()
	return nil
}

// connect opens a dedicated connection, outside the pool, with the pool's
// connection config, and LISTENs on Channel.
func (ps *PostgresPubSub) connect(ctx context.Context) (*pgx.Conn, error) {
	conn, err := pgx.ConnectConfig(ctx, ps.pool.Config().ConnConfig)
	if err != nil {
		return nil, fmt.Errorf("pubsub: connect listener: %w", err)
	}
	if _, err := conn.Exec(ctx, "LISTEN "+pgx.Identifier{Channel}.Sanitize()); err != nil {
		_ = conn.Close(context.WithoutCancel(ctx))
		return nil, fmt.Errorf("pubsub: listen: %w", err)
	}
	return conn, nil
}

// run receives notifications on conn until it fails, then ends every
// subscription and reconnects, until ctx is cancelled.
func (ps *PostgresPubSub) run(ctx context.Context, conn *pgx.Conn) {
	defer close(ps.done)
	for {
		err := ps.receive(ctx, conn)
		_ = conn.Close(context.WithoutCancel(ctx))
		if ctx.Err() != nil {
			return
		}
		ps.log.Warn("pubsub listener failed, ending subscriptions and reconnecting", "err", err)
		ps.endSubscriptions()

		conn, err = ps.reconnect(ctx)
		if err != nil {
			// Only a cancelled ctx stops the retries.
			return
		}
		ps.setListening(conn)
		ps.log.Info("pubsub listener reconnected")
	}
}

// receive hands every notification on conn to the local fan-out until
// waiting fails.
func (ps *PostgresPubSub) receive(ctx context.Context, conn *pgx.Conn) error {
	for {
		pn, err := conn.WaitForNotification(ctx)
		if err != nil {
			return err
		}
		var n model.Notification
		if err := json.Unmarshal([]byte(pn.Payload), &n); err != nil {
			ps.log.Warn("dropping undecodable notification", "err", err)
			continue
		}
		_ = ps.local.Publish(ctx, n)
	}
}

// reconnect connects and LISTENs with capped exponential backoff until it
// succeeds or ctx is cancelled.
func (ps *PostgresPubSub) reconnect(ctx context.Context) (*pgx.Conn, error) {
	bo := backoff.NewExponentialBackOff()
	bo.InitialInterval = reconnectInitialInterval
	bo.MaxInterval = reconnectMaxInterval
	return backoff.Retry(ctx, func() (*pgx.Conn, error) {
		conn, err := ps.connect(ctx)
		if err != nil {
			ps.log.Warn("pubsub listener reconnect failed", "err", err)
		}
		return conn, err
	},
		backoff.WithBackOff(bo),
		backoff.WithMaxElapsedTime(0),
	)
}

// setListening records conn as the listen connection and admits
// subscriptions, unless CloseAll has run.
func (ps *PostgresPubSub) setListening(conn *pgx.Conn) {
	ps.mu.Lock()
	defer ps.mu.Unlock()
	ps.listenPID = conn.PgConn().PID()
	ps.listening = !ps.closed
}

// endSubscriptions rejects new subscriptions and closes every current one.
func (ps *PostgresPubSub) endSubscriptions() {
	ps.mu.Lock()
	defer ps.mu.Unlock()
	ps.listening = false
	ps.listenPID = 0
	ps.local.endAll()
}
