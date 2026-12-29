package protoconv

import (
	"github.com/gritzapp/gritz/internal/model"
	gritzv1 "github.com/gritzapp/gritz/internal/proto/gritz/v1"
)

// conditionToProto converts c to its protobuf representation.
func conditionToProto(c model.Condition) *gritzv1.RuleCondition {
	return &gritzv1.RuleCondition{
		Attr:   c.Attr,
		Op:     c.Op,
		Value:  c.Value,
		Negate: c.Negate,
	}
}

func conditionsFromProto(pb []*gritzv1.RuleCondition) []model.Condition {
	var conds []model.Condition
	for _, c := range pb {
		conds = append(conds, model.Condition{
			Attr:   c.Attr,
			Op:     c.Op,
			Value:  c.Value,
			Negate: c.Negate,
		})
	}
	return conds
}
