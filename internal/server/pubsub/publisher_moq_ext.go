package pubsub

import (
	"github.com/gritzapp/gritz/internal/domain"
)

// PublishedNotifications returns every notification passed to Publish across all
// calls, in call order.
func (mock *PublisherMock) PublishedNotifications() []domain.Notification {
	var notifications []domain.Notification
	for _, call := range mock.PublishCalls() {
		notifications = append(notifications, call.N)
	}
	return notifications
}
