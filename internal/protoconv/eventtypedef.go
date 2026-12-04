package protoconv

import (
	"github.com/gritzapp/gritz/internal/domain"
	gritzv1 "github.com/gritzapp/gritz/internal/proto/gritz/v1"
)

// EventTypeDefToProto converts def to its protobuf representation.
func EventTypeDefToProto(def domain.EventTypeDef) *gritzv1.EventTypeDef {
	attrs := make([]*gritzv1.AttrDef, len(def.Attrs))
	for i, attr := range def.Attrs {
		attrs[i] = &gritzv1.AttrDef{
			Key:         attr.Key,
			Label:       attr.Label,
			Help:        attr.Help,
			Placeholder: attr.Placeholder,
			Values:      attr.Values,
		}
	}
	return &gritzv1.EventTypeDef{
		Source:    def.Source,
		Type:      def.Type,
		Label:     def.Label,
		Attrs:     attrs,
		LinkTypes: def.LinkTypes,
		Public:    def.Public,
	}
}

// EventTypeDefFromProto converts a protobuf EventTypeDef to a domain
// EventTypeDef.
func EventTypeDefFromProto(pb *gritzv1.EventTypeDef) domain.EventTypeDef {
	def := domain.EventTypeDef{
		Source:    pb.GetSource(),
		Type:      pb.GetType(),
		Label:     pb.GetLabel(),
		LinkTypes: pb.GetLinkTypes(),
		Public:    pb.GetPublic(),
	}
	if len(pb.GetAttrs()) > 0 {
		def.Attrs = make([]domain.AttrDef, len(pb.GetAttrs()))
		for i, attr := range pb.GetAttrs() {
			def.Attrs[i] = domain.AttrDef{
				Key:         attr.GetKey(),
				Label:       attr.GetLabel(),
				Help:        attr.GetHelp(),
				Placeholder: attr.GetPlaceholder(),
				Values:      attr.GetValues(),
			}
		}
	}
	return def
}
