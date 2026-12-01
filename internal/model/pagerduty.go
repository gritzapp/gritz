package model

import (
	"time"

	gritzv1 "github.com/gritzapp/gritz/internal/proto/gritz/v1"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// PagerDutyWebhook is a PagerDuty subscription's signing secret stored for an
// org. The secret itself is never read back out of the store with it.
type PagerDutyWebhook struct {
	ID        int64
	OrgID     int64
	Label     string
	CreatedAt time.Time
}

// Proto converts a PagerDutyWebhook to its protobuf representation.
func (w *PagerDutyWebhook) Proto() *gritzv1.PagerDutyWebhook {
	return &gritzv1.PagerDutyWebhook{
		Id:        w.ID,
		Label:     w.Label,
		CreatedAt: timestamppb.New(w.CreatedAt),
	}
}
