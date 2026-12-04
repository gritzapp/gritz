package protoconv

import (
	"github.com/gritzapp/gritz/internal/domain"
	gritzv1 "github.com/gritzapp/gritz/internal/proto/gritz/v1"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// WorkspaceToProto converts a Workspace to its protobuf representation.
func WorkspaceToProto(w *domain.Workspace) *gritzv1.RegisteredWorkspace {
	return &gritzv1.RegisteredWorkspace{
		Name:        w.Name,
		RunnerId:    w.RunnerID,
		Description: w.Description,
		UpdatedAt:   timestamppb.New(w.UpdatedAt),
		Variables:   VariableDeclsToProto(w.Variables),
		Features:    FeatureDeclsToProto(w.Features),
	}
}

// WorkspaceFromProto converts a protobuf RegisteredWorkspace to a domain
// Workspace.
func WorkspaceFromProto(pb *gritzv1.RegisteredWorkspace) *domain.Workspace {
	return &domain.Workspace{
		Name:        pb.Name,
		Description: pb.Description,
		Variables:   VariableDeclsFromProto(pb.Variables),
		Features:    FeatureDeclsFromProto(pb.Features),
	}
}
