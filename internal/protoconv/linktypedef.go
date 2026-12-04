package protoconv

import (
	"github.com/gritzapp/gritz/internal/domain"
	gritzv1 "github.com/gritzapp/gritz/internal/proto/gritz/v1"
)

// LinkTypeDefToProto converts def to its protobuf representation.
func LinkTypeDefToProto(def domain.LinkTypeDef) *gritzv1.LinkTypeDef {
	return &gritzv1.LinkTypeDef{
		Name:   def.Name,
		Source: def.Source,
		Label:  def.Label,
	}
}
