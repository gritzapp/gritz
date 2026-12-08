package protoconv

import (
	"time"

	"github.com/gritzapp/gritz/internal/model"
	gritzv1 "github.com/gritzapp/gritz/internal/proto/gritz/v1"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// LinkToProto converts a Link to its protobuf representation.
func LinkToProto(l *model.Link) *gritzv1.TaskLink {
	pb := &gritzv1.TaskLink{
		Id:        l.ID,
		TaskId:    l.TaskID,
		Relevance: l.Relevance,
		Url:       l.URL,
		Title:     l.Title,
		Kind:      l.Kind,
		Claim:     l.Claim,
		CreatedAt: timestamppb.New(l.CreatedAt),
	}
	if l.DisabledAt != nil {
		pb.DisabledAt = timestamppb.New(*l.DisabledAt)
	}
	return pb
}

// LinkFromProto converts a protobuf TaskLink to a model Link.
func LinkFromProto(pb *gritzv1.TaskLink) *model.Link {
	var createdAt time.Time
	if pb.CreatedAt != nil {
		createdAt = pb.CreatedAt.AsTime()
	}
	var disabledAt *time.Time
	if pb.DisabledAt != nil {
		t := pb.DisabledAt.AsTime()
		disabledAt = &t
	}
	return &model.Link{
		DisabledAt: disabledAt,
		ID:         pb.Id,
		TaskID:     pb.TaskId,
		Relevance:  pb.Relevance,
		URL:        pb.Url,
		Title:      pb.Title,
		Kind:       pb.Kind,
		Claim:      pb.Claim,
		CreatedAt:  createdAt,
	}
}
