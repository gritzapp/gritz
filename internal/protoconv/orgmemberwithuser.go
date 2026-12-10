package protoconv

import (
	"github.com/gritzapp/gritz/internal/model"
	gritzv1 "github.com/gritzapp/gritz/internal/proto/gritz/v1"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// OrgMemberWithUserToProto converts an OrgMemberWithUser to its protobuf
// representation, an OrgMember.
func OrgMemberWithUserToProto(m *model.OrgMemberWithUser) *gritzv1.OrgMember {
	return &gritzv1.OrgMember{
		OrgId:     m.OrgID,
		UserId:    m.UserID,
		Email:     m.Email,
		Name:      m.Name,
		Role:      string(m.Role),
		CreatedAt: timestamppb.New(m.CreatedAt),
	}
}
