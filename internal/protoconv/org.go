package protoconv

import (
	"github.com/gritzapp/gritz/internal/model"
	gritzv1 "github.com/gritzapp/gritz/internal/proto/gritz/v1"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// OrgToProto converts an Org to its protobuf representation.
func OrgToProto(o *model.Org) *gritzv1.Org {
	return &gritzv1.Org{
		Id:        o.ID,
		Name:      o.Name,
		Owner:     o.Owner,
		CreatedAt: timestamppb.New(o.CreatedAt),
		UpdatedAt: timestamppb.New(o.UpdatedAt),
		Role:      string(o.Role),
	}
}
