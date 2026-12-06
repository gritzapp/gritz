//go:generate go tool moq -out router_moq_test.go . Router

package pagerdutyserver

import (
	"context"

	"github.com/gritzapp/gritz/internal/model"
)

// Router routes events to subscribed tasks.
type Router interface {
	Route(ctx context.Context, input model.InputEvent) ([]int64, error)
}
