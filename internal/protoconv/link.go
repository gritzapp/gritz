package protoconv

import (
	"time"

	"github.com/gritzapp/gritz/internal/domain"
	gritzv1 "github.com/gritzapp/gritz/internal/proto/gritz/v1"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// LinkToProto converts a Link to its protobuf representation.
func LinkToProto(l *domain.Link) *gritzv1.TaskLink {
	return &gritzv1.TaskLink{
		Id:        l.ID,
		TaskId:    l.TaskID,
		Relevance: l.Relevance,
		Url:       l.URL,
		Title:     l.Title,
		Kind:      l.Kind,
		Claim:     l.Claim,
		CreatedAt: timestamppb.New(l.CreatedAt),
	}
}

// LinkFromProto converts a protobuf TaskLink to a domain Link.
func LinkFromProto(pb *gritzv1.TaskLink) *domain.Link {
	var createdAt time.Time
	if pb.CreatedAt != nil {
		createdAt = pb.CreatedAt.AsTime()
	}
	return &domain.Link{
		ID:        pb.Id,
		TaskID:    pb.TaskId,
		Relevance: pb.Relevance,
		URL:       pb.Url,
		Title:     pb.Title,
		Kind:      pb.Kind,
		Claim:     pb.Claim,
		CreatedAt: createdAt,
	}
}
