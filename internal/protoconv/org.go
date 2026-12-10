package protoconv

import (
	"github.com/gritzapp/gritz/internal/model"
	gritzv1 "github.com/gritzapp/gritz/internal/proto/gritz/v1"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// OrgToProto converts an Org to its protobuf representation, with role as the
// caller's role in it; role is empty for a caller with no membership.
func OrgToProto(o *model.Org, role model.OrgRole) *gritzv1.Org {
	return &gritzv1.Org{
		Id:        o.ID,
		Name:      o.Name,
		Owner:     o.Owner,
		CreatedAt: timestamppb.New(o.CreatedAt),
		UpdatedAt: timestamppb.New(o.UpdatedAt),
		Role:      string(role),
	}
}

// OrgMembershipToProto converts an OrgMembership to an Org carrying the
// membership's role.
func OrgMembershipToProto(m *model.OrgMembership) *gritzv1.Org {
	return OrgToProto(&m.Org, m.Role)
}
