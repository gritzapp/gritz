package pubsub

import (
	"context"
	"log/slog"
	"slices"
	"sync"

	"github.com/gritzapp/gritz/internal/model"
)

const subscriberBufSize = 64

// LocalPubSub is an in-process pub/sub implementation keyed by org ID.
type LocalPubSub struct {
	mu   sync.RWMutex
	subs map[int64][]chan model.Notification
	// closed is set by CloseAll; Subscribe fails once it is.
	closed bool
}

// NewLocalPubSub returns a new LocalPubSub.
func NewLocalPubSub() *LocalPubSub {
	return &LocalPubSub{
		subs: make(map[int64][]chan model.Notification),
	}
}

// Publish fans out the notification to all current subscribers for the
// notification's org. A slow subscriber whose buffer is full will have the
// notification dropped rather than blocking the publisher.
func (ps *LocalPubSub) Publish(ctx context.Context, n model.Notification) error {
	ps.mu.RLock()
	defer ps.mu.RUnlock()
	for _, ch := range ps.subs[n.OrgID] {
		select {
		case ch <- n:
		default:
			slog.Warn("dropping notification for slow subscriber",
				"org_id", n.OrgID,
				"type", n.Type,
				"resources", n.Resources,
			)
		}
	}
	return nil
}

// Subscribe registers a new subscriber for the given org. It returns a channel
// that receives notifications and a cancel func that removes the subscription
// and closes the channel. The cancel func is safe to call multiple times, and
// after CloseAll or endAll has ended the subscription.
// If the context is cancelled, the subscription is also removed. It fails with
// ErrClosed after CloseAll.
func (ps *LocalPubSub) Subscribe(ctx context.Context, orgID int64) (<-chan model.Notification, func(), error) {
	ch := make(chan model.Notification, subscriberBufSize)

	ps.mu.Lock()
	if ps.closed {
		ps.mu.Unlock()
		return nil, nil, ErrClosed
	}
	ps.subs[orgID] = append(ps.subs[orgID], ch)
	ps.mu.Unlock()

	// The channel is closed by whoever removes it from subs: this cancel func
	// or endAllLocked. Both hold the lock, so it is closed exactly once.
	cancel := func() {
		ps.mu.Lock()
		defer ps.mu.Unlock()
		i := slices.Index(ps.subs[orgID], ch)
		if i < 0 {
			return
		}
		ps.subs[orgID] = slices.Delete(ps.subs[orgID], i, i+1)
		close(ch)
	}

	go func() {
		<-ctx.Done()
		cancel()
	}()

	return ch, cancel, nil
}

// CloseAll ends every subscription, closing its channel, and rejects later
// ones with ErrClosed. Publish keeps working, delivering to no one.
func (ps *LocalPubSub) CloseAll() {
	ps.mu.Lock()
	defer ps.mu.Unlock()
	ps.closed = true
	ps.endAllLocked()
}

// endAll ends every current subscription, closing its channel. Later
// subscriptions are unaffected: PostgresPubSub ends them on a listen gap and
// takes new ones once it listens again.
func (ps *LocalPubSub) endAll() {
	ps.mu.Lock()
	defer ps.mu.Unlock()
	ps.endAllLocked()
}

func (ps *LocalPubSub) endAllLocked() {
	for _, chs := range ps.subs {
		for _, ch := range chs {
			close(ch)
		}
	}
	clear(ps.subs)
}
