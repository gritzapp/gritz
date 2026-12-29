package a2aserver

import (
	"fmt"

	"github.com/gritzapp/gritz/internal/model"
	"github.com/gritzapp/gritz/internal/version"
)

// card returns the card of the agent, published in orgID. Only the URLs and
// the agent's name vary.
func (s *Server) card(orgID int64, agent *model.Agent) AgentCard {
	base := s.cfg.BaseURL
	card := AgentCard{
		Name:        agent.Name,
		Description: "A gritz agent. Each message is delivered to a coding agent running in a sandbox; poll GetTask for the outcome.",
		Version:     version.String(),
		SupportedInterfaces: []AgentInterface{{
			URL:             fmt.Sprintf("%s/a2a/%d/%d", base, orgID, agent.ID),
			ProtocolBinding: "JSONRPC",
			ProtocolVersion: ProtocolVersion,
		}},
		DefaultInputModes:  []string{"text/plain"},
		DefaultOutputModes: []string{"text/plain"},
		Skills: []AgentSkill{{
			ID:          "task",
			Name:        agent.Name,
			Description: "Hand a unit of work to a gritz agent.",
			Tags:        []string{"gritz"},
		}},
		SecuritySchemes: map[string]SecurityScheme{
			"apiKey": {HTTPAuth: &HTTPAuthSecurityScheme{Scheme: "Bearer", Description: "A gritz org API key."}},
		},
		SecurityRequirements: []SecurityRequirement{{Schemes: map[string]StringList{"apiKey": {}}}},
	}
	if s.cfg.OAuth {
		card.SecuritySchemes["oauth"] = SecurityScheme{OAuth2: &OAuth2SecurityScheme{
			OAuth2MetadataURL: base + "/.well-known/oauth-authorization-server",
			Flows: OAuthFlows{AuthorizationCode: &AuthorizationCodeOAuthFlow{
				AuthorizationURL: base + "/oauth/authorize",
				TokenURL:         base + "/oauth/token",
				Scopes:           map[string]string{},
				PKCERequired:     true,
			}},
		}}
		card.SecurityRequirements = append(card.SecurityRequirements, SecurityRequirement{Schemes: map[string]StringList{"oauth": {}}})
	}
	return card
}
