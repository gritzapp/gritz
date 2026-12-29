package protoconv

import (
	"github.com/gritzapp/gritz/internal/model"
	gritzv1 "github.com/gritzapp/gritz/internal/proto/gritz/v1"
)

// EventTypeDefToProto converts def to its protobuf representation.
func EventTypeDefToProto(def model.EventTypeDef) *gritzv1.EventTypeDef {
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

// EventTypeDefFromProto converts a protobuf EventTypeDef to a model
// EventTypeDef.
func EventTypeDefFromProto(pb *gritzv1.EventTypeDef) model.EventTypeDef {
	def := model.EventTypeDef{
		Source:    pb.GetSource(),
		Type:      pb.GetType(),
		Label:     pb.GetLabel(),
		LinkTypes: pb.GetLinkTypes(),
		Public:    pb.GetPublic(),
	}
	if len(pb.GetAttrs()) > 0 {
		def.Attrs = make([]model.AttrDef, len(pb.GetAttrs()))
		for i, attr := range pb.GetAttrs() {
			def.Attrs[i] = model.AttrDef{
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
