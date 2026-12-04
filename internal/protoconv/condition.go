package protoconv

import (
	"github.com/gritzapp/gritz/internal/domain"
	gritzv1 "github.com/gritzapp/gritz/internal/proto/gritz/v1"
)

// conditionToProto converts c to its protobuf representation.
func conditionToProto(c domain.Condition) *gritzv1.RuleCondition {
	return &gritzv1.RuleCondition{
		Attr:   c.Attr,
		Op:     c.Op,
		Value:  c.Value,
		Negate: c.Negate,
	}
}

func conditionsFromProto(pb []*gritzv1.RuleCondition) []domain.Condition {
	var conds []domain.Condition
	for _, c := range pb {
		conds = append(conds, domain.Condition{
			Attr:   c.Attr,
			Op:     c.Op,
			Value:  c.Value,
			Negate: c.Negate,
		})
	}
	return conds
}
