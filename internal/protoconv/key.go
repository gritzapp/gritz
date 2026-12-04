package protoconv

import (
	"github.com/gritzapp/gritz/internal/domain"
	gritzv1 "github.com/gritzapp/gritz/internal/proto/gritz/v1"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// KeyToProto converts a Key to its protobuf representation.
func KeyToProto(k *domain.Key) *gritzv1.Key {
	pb := &gritzv1.Key{
		Id:        k.ID,
		Name:      k.Name,
		CreatedAt: timestamppb.New(k.CreatedAt),
	}
	if k.ExpiresAt != nil {
		pb.ExpiresAt = timestamppb.New(*k.ExpiresAt)
	}
	return pb
}
