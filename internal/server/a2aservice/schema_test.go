package a2aservice

import (
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp/cmpopts"
	"github.com/gritzapp/gritz/internal/model"
	"github.com/gritzapp/gritz/internal/server/eventrouter"
	"gotest.tools/v3/assert"
)

func TestSchemaRegistration(t *testing.T) {
	// Arrange
	reg := eventrouter.NewSchemaRegistry()

	// Act
	RegisterSchemas(reg)

	// Assert
	assert.DeepEqual(t, reg.EventTypes(), []model.EventTypeDef{
		{
			Source:    "a2a",
			Type:      "message",
			Label:     "A2A: Message",
			LinkTypes: []string{"a2a.context"},
			Public:    true,
			Attrs: []model.AttrDef{
				{
					Key:         "body",
					Label:       "Message",
					Placeholder: "gritz:",
					Help:        "Matched against the text of the client's message.",
				},
				{
					Key:         "url",
					Label:       "Context URN",
					Placeholder: "urn:gritz:a2a:context:",
					Help:        "Matched against the URN of the message's context, urn:gritz:a2a:context:<contextId>.",
				},
			},
		},
		{
			Source:    "a2a",
			Type:      "cancel",
			Label:     "A2A: Cancel",
			LinkTypes: []string{"a2a.context"},
			Public:    true,
			Attrs: []model.AttrDef{{
				Key:         "url",
				Label:       "Context URN",
				Placeholder: "urn:gritz:a2a:context:",
				Help:        "Matched against the URN of the cancelled task's context, urn:gritz:a2a:context:<contextId>.",
			}},
		},
	})
	assert.DeepEqual(t,
		reg.LinkTypes(),
		[]model.LinkTypeDef{{Name: "a2a.context", Source: "a2a", Label: "A2A: Context"}},
		cmpopts.IgnoreFields(model.LinkTypeDef{}, "Canonical"),
	)
}

func TestLinkTypeCanonical(t *testing.T) {
	reg := eventrouter.NewSchemaRegistry()
	RegisterSchemas(reg)
	lt, ok := reg.LinkType(LinkTypeContext)
	assert.Assert(t, ok)

	tests := []struct {
		name string
		raw  string
		ok   bool
	}{
		{"uuid", "urn:gritz:a2a:context:0b8f6c1e-4d0a-4f4e-9c55-2a6f1d3b7e90", true},
		{"every allowed character", "urn:gritz:a2a:context:Az09._-", true},
		{"one character", "urn:gritz:a2a:context:x", true},
		{"128 characters", "urn:gritz:a2a:context:" + strings.Repeat("a", 128), true},
		{"129 characters", "urn:gritz:a2a:context:" + strings.Repeat("a", 129), false},
		{"empty id", "urn:gritz:a2a:context:", false},
		{"slash", "urn:gritz:a2a:context:a/b", false},
		{"colon", "urn:gritz:a2a:context:a:b", false},
		{"space", "urn:gritz:a2a:context:a b", false},
		{"uppercase prefix", "URN:gritz:a2a:context:abc", false},
		{"other urn", "urn:gritz:a2a:task:abc", false},
		{"http url", "https://example.com/a2a/context/abc", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			got, ok := lt.Canonical(tt.raw)

			// Assert - a context's URN is its own canonical form.
			assert.Equal(t, ok, tt.ok)
			if tt.ok {
				assert.Equal(t, got, tt.raw)
			}
		})
	}
}

func TestValidateAgent(t *testing.T) {
	// Arrange - the agent published over A2A in the proposal's setup.
	reg := eventrouter.NewSchemaRegistry()
	RegisterSchemas(reg)
	agent := &model.Agent{
		Name: "fixer",
		Triggers: []model.AgentTrigger{{
			Source:  "a2a",
			Type:    "message",
			Public:  true,
			Link:    "a2a",
			YieldTo: []string{"a2a"},
			Prompt:  "You are serving an A2A client.",
		}},
		Links: []model.AgentLink{{
			Type:        "a2a.context",
			Kind:        "a2a",
			Claim:       "a2a",
			Description: "The A2A context this task serves.",
			Events: []model.AgentLinkEvent{
				{Type: "message", Public: true, Wake: true},
				{Type: "cancel", Public: true},
			},
		}},
	}

	// Act
	err := reg.ValidateAgent(agent)

	// Assert
	assert.NilError(t, err)
}

func TestValidateAgent_NotPublic(t *testing.T) {
	tests := []struct {
		name    string
		trigger model.AgentTrigger
		events  []model.AgentLinkEvent
		err     string
	}{
		{
			name:    "trigger",
			trigger: model.AgentTrigger{Source: "a2a", Type: "message", Link: "a2a"},
			events: []model.AgentLinkEvent{
				{Type: "message", Public: true, Wake: true},
				{Type: "cancel", Public: true},
			},
			err: `trigger 1: event type "a2a"/"message" requires public`,
		},
		{
			name:    "message entry",
			trigger: model.AgentTrigger{Source: "a2a", Type: "message", Public: true, Link: "a2a"},
			events: []model.AgentLinkEvent{
				{Type: "message", Wake: true},
				{Type: "cancel", Public: true},
			},
			err: `link kind "a2a": event type "a2a"/"message" requires public`,
		},
		{
			name:    "cancel entry",
			trigger: model.AgentTrigger{Source: "a2a", Type: "message", Public: true, Link: "a2a"},
			events: []model.AgentLinkEvent{
				{Type: "message", Public: true, Wake: true},
				{Type: "cancel"},
			},
			err: `link kind "a2a": event type "a2a"/"cancel" requires public`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			reg := eventrouter.NewSchemaRegistry()
			RegisterSchemas(reg)
			agent := &model.Agent{
				Name:     "fixer",
				Triggers: []model.AgentTrigger{tt.trigger},
				Links:    []model.AgentLink{{Type: "a2a.context", Kind: "a2a", Claim: "a2a", Events: tt.events}},
			}

			// Act
			err := reg.ValidateAgent(agent)

			// Assert
			assert.ErrorContains(t, err, tt.err)
		})
	}
}
