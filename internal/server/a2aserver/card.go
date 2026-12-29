package a2aserver

import (
	"fmt"

	"github.com/a2aproject/a2a-go/v2/a2a"
	"github.com/gritzapp/gritz/internal/model"
	"github.com/gritzapp/gritz/internal/version"
)

// card returns the card of the agent, published in orgID. Only the URLs and
// the agent's name vary.
func (s *Server) card(orgID int64, agent *model.Agent) *a2a.AgentCard {
	base := s.cfg.BaseURL
	card := &a2a.AgentCard{
		Name:        agent.Name,
		Description: "A gritz agent. Each message is delivered to a coding agent running in a sandbox; poll GetTask for the outcome.",
		Version:     version.String(),
		SupportedInterfaces: []*a2a.AgentInterface{{
			URL:             fmt.Sprintf("%s/a2a/%d/%d", base, orgID, agent.ID),
			ProtocolBinding: a2a.TransportProtocolJSONRPC,
			ProtocolVersion: a2a.Version,
		}},
		DefaultInputModes:  []string{"text/plain"},
		DefaultOutputModes: []string{"text/plain"},
		Skills: []a2a.AgentSkill{{
			ID:          "task",
			Name:        agent.Name,
			Description: "Hand a unit of work to a gritz agent.",
			Tags:        []string{"gritz"},
		}},
		SecuritySchemes: a2a.NamedSecuritySchemes{
			"apiKey": a2a.HTTPAuthSecurityScheme{Scheme: "Bearer", Description: "A gritz org API key."},
		},
		SecurityRequirements: a2a.SecurityRequirementsOptions{{"apiKey": {}}},
	}
	if s.cfg.OAuth {
		card.SecuritySchemes["oauth"] = a2a.OAuth2SecurityScheme{
			Oauth2MetadataURL: base + "/.well-known/oauth-authorization-server",
			Flows: a2a.AuthorizationCodeOAuthFlow{
				AuthorizationURL: base + "/oauth/authorize",
				TokenURL:         base + "/oauth/token",
				Scopes:           map[string]string{},
				PKCERequired:     true,
			},
		}
		card.SecurityRequirements = append(card.SecurityRequirements, a2a.SecurityRequirements{"oauth": {}})
	}
	return card
}
