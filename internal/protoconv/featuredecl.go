package protoconv

import (
	"github.com/gritzapp/gritz/internal/domain"
	gritzv1 "github.com/gritzapp/gritz/internal/proto/gritz/v1"
)

// FeatureDeclsToProto converts decls to their protobuf representation.
func FeatureDeclsToProto(decls []domain.FeatureDecl) []*gritzv1.FeatureDecl {
	var pb []*gritzv1.FeatureDecl
	for _, d := range decls {
		pb = append(pb, &gritzv1.FeatureDecl{Name: d.Name, Description: d.Description})
	}
	return pb
}

// FeatureDeclsFromProto converts protobuf feature declarations to the domain
// type.
func FeatureDeclsFromProto(pbs []*gritzv1.FeatureDecl) []domain.FeatureDecl {
	var decls []domain.FeatureDecl
	for _, d := range pbs {
		decls = append(decls, domain.FeatureDecl{Name: d.Name, Description: d.Description})
	}
	return decls
}
