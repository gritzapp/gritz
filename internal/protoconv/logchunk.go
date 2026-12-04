package protoconv

import (
	"github.com/gritzapp/gritz/internal/domain"
	gritzv1 "github.com/gritzapp/gritz/internal/proto/gritz/v1"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// LogChunkToProto converts a LogChunk to its protobuf representation. OrgID is
// not on the wire: it is the caller's tenancy, enforced by the handler, not
// data a reader needs.
func LogChunkToProto(c *domain.LogChunk) *gritzv1.LogChunk {
	return &gritzv1.LogChunk{
		Id:        c.ID,
		TaskId:    c.TaskID,
		Version:   c.Version,
		Data:      c.Data,
		CreatedAt: timestamppb.New(c.CreatedAt),
	}
}
