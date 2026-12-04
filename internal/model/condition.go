package model

import (
	"strings"

	"github.com/bmatcuk/doublestar/v4"
)

// Condition constrains one attribute dimension of an event. Op is one of
// "equals", "prefix", "contains", or "glob"; comparisons are case-sensitive.
// The first three are literal string operations. "glob" matches the whole value
// against a pattern where * and ? don't cross /, ** spans path segments, and
// [a-z] and {a,b} work as in a shell. Negate inverts the condition: it holds
// exactly when the condition without Negate does not. It is the canonical conditions type the
// matcher, the eventrouter registry, and the store all operate on directly.
type Condition struct {
	Attr   string `json:"attr,omitempty"`
	Op     string `json:"op,omitempty"`
	Value  string `json:"value,omitempty"`
	Negate bool   `json:"negate,omitempty"`
}

// Match reports whether the condition holds for the given values (the
// event's values for the condition's attr): whether any of them satisfies the
// condition's op against its value, inverted when the condition is negated. An
// empty slice — an attr the event does not carry — satisfies no op, so it fails
// a condition and holds for a negated one. An unknown op satisfies no value;
// ValidateAgent rejects one before a trigger is saved.
func (c Condition) Match(values []string) bool {
	return c.anyValueMatches(values) != c.Negate
}

// anyValueMatches reports whether any of values satisfies c's op against
// c.Value, ignoring c.Negate.
func (c Condition) anyValueMatches(values []string) bool {
	for _, v := range values {
		switch c.Op {
		case "equals":
			if v == c.Value {
				return true
			}
		case "prefix":
			if strings.HasPrefix(v, c.Value) {
				return true
			}
		case "contains":
			if strings.Contains(v, c.Value) {
				return true
			}
		case "glob":
			// ValidateAgent rejects malformed patterns before a trigger is saved;
			// MatchUnvalidated reports false for one rather than erroring.
			if doublestar.MatchUnvalidated(c.Value, v) {
				return true
			}
		}
	}
	return false
}

// conditionsHold reports whether every one of conds holds for the event: as
// in AgentTrigger.Match, a condition holds when any value the event carries for
// its attr satisfies it, or with Negate, when none does.
func conditionsHold(conds []Condition, event InputEvent) bool {
	for _, cond := range conds {
		if !cond.Match(event.Attr(cond.Attr)) {
			return false
		}
	}
	return true
}
