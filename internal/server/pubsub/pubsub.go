//go:generate go tool moq -with-resets -out publisher_moq.go . Publisher

package pubsub

import (
	"context"
	"errors"

	"github.com/gritzapp/gritz/internal/model"
)

// Publisher publishes notifications to subscribers of the notification's org.
type Publisher interface {
	Publish(ctx context.Context, n model.Notification) error
}

// Subscriber subscribes to notifications for the given org. The returned
// channel receives notifications until the cancel func is called or the
// context is cancelled. The channel is closed when the subscription ends.
// Calling the cancel func more than once is safe.
//
// CloseAll ends every subscription, closing its channel, and makes every
// later Subscribe fail with ErrClosed, so that a server shutting down doesn't
// wait on its streams. Publish keeps working after it.
type Subscriber interface {
	Subscribe(ctx context.Context, orgID int64) (<-chan model.Notification, func(), error)
	CloseAll()
}

// ErrClosed is returned by Subscribe after CloseAll.
var ErrClosed = errors.New("pubsub: closed")
