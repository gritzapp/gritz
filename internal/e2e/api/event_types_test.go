package api_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/gritzapp/gritz/internal/e2e/harness"
	gritzv1 "github.com/gritzapp/gritz/internal/proto/gritz/v1"
	"google.golang.org/protobuf/testing/protocmp"
	"gotest.tools/v3/assert"
)

func TestGetEventTypes(t *testing.T) {
	t.Parallel()
	// Arrange
	h := harness.New(t, nil)

	// Act
	resp, err := h.Org.Client.GetEventTypes(t.Context(), &gritzv1.GetEventTypesRequest{})

	// Assert
	assert.NilError(t, err)
	byKey := map[string]*gritzv1.EventTypeDef{}
	for _, et := range resp.EventTypes {
		byKey[et.Source+":"+et.Type] = et
	}

	// The handler exposes the registry: the type comes through with its label and
	// its attr keys in order. The exact per-source display copy is owned by the
	// producer schema tests (githubserver/atlassianserver); here we only prove the
	// RPC surfaces it.
	issueComment, ok := byKey["github:issue_comment"]
	assert.Assert(t, ok, "expected github/issue_comment to be registered")
	assert.Equal(t, issueComment.Label, "GitHub: Issue Comment")
	var keys []string
	for _, a := range issueComment.Attrs {
		keys = append(keys, a.Key)
	}
	assert.DeepEqual(t, keys, []string{"body", "url", "repo", "mention", "user"})
	assert.DeepEqual(t, issueComment.LinkTypes, []string{"github.issue"})

	// One type asserted whole to prove the AttrDef -> proto conversion carries
	// every display field (label/placeholder/help/values), not just the key.
	prClosed, ok := byKey["github:pull_request_closed"]
	assert.Assert(t, ok, "expected github/pull_request_closed to be registered")
	assert.DeepEqual(t, prClosed.Attrs, []*gritzv1.AttrDef{
		{
			Key:         "body",
			Label:       "PR Description",
			Placeholder: "gritz:",
			Help:        "Matched against the description of the closed pull request.",
		},
		{
			Key:         "url",
			Label:       "PR URL",
			Placeholder: "https://github.com/owner/repo/pull/123",
			Help:        "Matched against the closed PR URL.",
		},
		{
			Key:         "repo",
			Label:       "Repository",
			Placeholder: "owner/repo",
			Help:        "The repository of the closed pull request, as owner/name.",
		},
		{
			Key:         "state",
			Label:       "Merged or Closed",
			Placeholder: "merged",
			Help:        `"merged" if the PR was merged, "closed" if it was closed without merging.`,
			Values:      []string{"merged", "closed"},
		},
		{
			Key:         "user",
			Label:       "User",
			Placeholder: "octocat",
			Help:        "The GitHub username of the user who closed the pull request (no leading @).",
		},
	}, protocmp.Transform())

	// The atlassian producer registers too, confirming the handler exposes the
	// whole global registry, not just one source.
	_, ok = byKey["atlassian:comment_created"]
	assert.Assert(t, ok, "expected atlassian/comment_created to be registered")

	// The a2a types come through as public, which the editor needs to require
	// public on a trigger or link kind entry that selects one.
	for _, key := range []string{"a2a:message", "a2a:cancel"} {
		def, ok := byKey[key]
		assert.Assert(t, ok, "expected %s to be registered", key)
		assert.Assert(t, def.Public, "%s: public = false", key)
	}

	// Every registered link type comes through, with its source and label.
	// Sorted, because registration order is package init order, which moves
	// with the import graph.
	slices.SortFunc(resp.LinkTypes, func(a, b *gritzv1.LinkTypeDef) int { return strings.Compare(a.Name, b.Name) })
	assert.DeepEqual(t, resp.LinkTypes, []*gritzv1.LinkTypeDef{
		{Name: "a2a.context", Source: "a2a", Label: "A2A: Context"},
		{Name: "custom.url", Source: "custom", Label: "Custom: URL"},
		{Name: "github.issue", Source: "github", Label: "GitHub: Issue"},
		{Name: "github.pr", Source: "github", Label: "GitHub: Pull Request"},
		{Name: "github.workflow_run", Source: "github", Label: "GitHub: Workflow Run"},
		{Name: "gritz.schedule", Source: "gritz", Label: "gritz: Schedule"},
		{Name: "jira.issue", Source: "atlassian", Label: "Jira: Issue"},
		{Name: "pagerduty.incident", Source: "pagerduty", Label: "PagerDuty: Incident"},
	}, protocmp.Transform())
}

func TestGetEventTypes_IncludesOrgCustomTypes(t *testing.T) {
	t.Parallel()
	// Arrange
	h := harness.New(t, nil)
	other := h.Server.CreateOrg()
	problem := &gritzv1.EventTypeDef{
		Source: "custom",
		Type:   "problem",
		Label:  "Monitoring: Problem",
		Public: true,
		Attrs: []*gritzv1.AttrDef{
			{Key: "body", Label: "Description"},
			{Key: "url", Label: "Problem URL"},
			{Key: "severity", Label: "Severity", Help: "e.g. critical", Placeholder: "critical"},
		},
	}
	_, err := h.Org.Client.SetCustomEventTypes(t.Context(), &gritzv1.SetCustomEventTypesRequest{
		EventTypes: []*gritzv1.EventTypeDef{problem},
	})
	assert.NilError(t, err)

	// Act
	resp, err := h.Org.Client.GetEventTypes(t.Context(), &gritzv1.GetEventTypesRequest{})

	// Assert: the custom type follows the built-in ones.
	assert.NilError(t, err)
	assert.Assert(t, len(resp.EventTypes) > 1)
	assert.DeepEqual(t, resp.EventTypes[len(resp.EventTypes)-1], problem, protocmp.Transform())

	// Act
	otherResp, err := other.Client.GetEventTypes(t.Context(), &gritzv1.GetEventTypesRequest{})

	// Assert: another org doesn't see it.
	assert.NilError(t, err)
	assert.Equal(t, len(otherResp.EventTypes), len(resp.EventTypes)-1)
	for _, et := range otherResp.EventTypes {
		assert.Assert(t, et.Source != "custom", "unexpected custom type %s", et.Type)
	}
}
