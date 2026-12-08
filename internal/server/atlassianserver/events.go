//go:generate go tool moq -out events_moq_test.go . Events

package atlassianserver

import (
	"context"

	"github.com/gritzapp/gritz/internal/model"
)

// Events enqueues a delivery's events for routing (see eventqueue.Client).
type Events interface {
	Enqueue(ctx context.Context, orgID int64, events []model.InputEvent) error
}
