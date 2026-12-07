package githubserver

import (
	"context"
	"encoding/json"

	"github.com/shurcooL/githubv4"

	"github.com/gritzapp/gritz/internal/server/eventrouter"
	"github.com/gritzapp/gritz/internal/x/githubx"
)

// react adds a reaction to the resource that triggered the outcome.
//
// Every reactable GitHub event carries the global node ID of its reactable
// target in GitHubMeta.NodeID — the comment for comment events, the review
// summary for review submissions, the issue/PR for assignments — and the
// reaction goes out over the GraphQL addReaction mutation, which accepts any of
// them uniformly. Returns nil (not an error) when there's nothing to do: an
// event with no Meta or no reactable target, or an org with no installation.
func (s *Server) react(ctx context.Context, outcome eventrouter.RouteOutcome) error {
	if len(outcome.Input.Meta) == 0 {
		return nil
	}
	var meta GitHubMeta
	if err := json.Unmarshal(outcome.Input.Meta, &meta); err != nil {
		return err
	}
	if meta.NodeID == "" {
		return nil
	}

	// Pick the emoji from the routing outcome: a created task gets 🚀 and a woken
	// task 👀. Anything else stays silent: a trigger that yielded is passive by
	// design, so reacting to it would just be noise.
	var content githubv4.ReactionContent
	switch {
	case outcome.Created():
		content = githubv4.ReactionContentRocket
	case outcome.Woke():
		content = githubv4.ReactionContentEyes
	default:
		return nil
	}

	org, err := s.store.GetOrg(ctx, nil, outcome.OrgID)
	if err != nil {
		return err
	}
	if org.GitHubInstallationID == 0 {
		return nil
	}

	// The GraphQL client is authenticated as the App's bot identity, backed by
	// the cached auto-refreshing installation transport so the reaction is
	// attributed to the App and repeated calls skip re-minting the token.
	client := githubv4.NewClient(s.tokens.Client(org.GitHubInstallationID))
	return githubx.AddReaction(ctx, client, meta.NodeID, content)
}
