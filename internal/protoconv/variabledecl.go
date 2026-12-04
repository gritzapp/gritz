package protoconv

import (
	gritzv1 "github.com/gritzapp/gritz/internal/proto/gritz/v1"
	"github.com/gritzapp/gritz/internal/taskvar"
)

// VariableDeclsToProto converts variable declarations to their protobuf
// representation.
func VariableDeclsToProto(decls []taskvar.Decl) []*gritzv1.VariableDecl {
	var pb []*gritzv1.VariableDecl
	for _, d := range decls {
		pb = append(pb, &gritzv1.VariableDecl{
			Name:        d.Name,
			Description: d.Description,
			Required:    d.Required,
			Default:     d.Default,
		})
	}
	return pb
}

// VariableDeclsFromProto converts protobuf variable declarations to
// taskvar.Decls.
func VariableDeclsFromProto(pb []*gritzv1.VariableDecl) []taskvar.Decl {
	var decls []taskvar.Decl
	for _, d := range pb {
		decls = append(decls, taskvar.Decl{
			Name:        d.Name,
			Description: d.Description,
			Required:    d.Required,
			Default:     d.Default,
		})
	}
	return decls
}
