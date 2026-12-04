package protoconv

import (
	"github.com/gritzapp/gritz/internal/domain"
	gritzv1 "github.com/gritzapp/gritz/internal/proto/gritz/v1"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// PagerDutyWebhookToProto converts a PagerDutyWebhook to its protobuf
// representation.
func PagerDutyWebhookToProto(w *domain.PagerDutyWebhook) *gritzv1.PagerDutyWebhook {
	return &gritzv1.PagerDutyWebhook{
		Id:        w.ID,
		Label:     w.Label,
		CreatedAt: timestamppb.New(w.CreatedAt),
	}
}
