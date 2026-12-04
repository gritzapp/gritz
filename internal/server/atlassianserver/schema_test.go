package atlassianserver

import (
	"testing"

	"github.com/gritzapp/gritz/internal/domain"
	"github.com/gritzapp/gritz/internal/server/eventrouter"
	"gotest.tools/v3/assert"
)

func TestSchemaRegistration(t *testing.T) {
	reg := eventrouter.NewSchemaRegistry()
	RegisterSchemas(reg)

	def, ok := reg.EventTypeFor("atlassian", EventTypeCommentCreated)
	assert.Assert(t, ok, "EventTypeFor(atlassian, %q) = _, false; want hit", EventTypeCommentCreated)

	// AttrDefs carry Jira-flavoured display copy declared inline per event type;
	// the mention placeholder is an Atlassian account id, not a GitHub username.
	assert.DeepEqual(t, def.Attrs, []domain.AttrDef{
		{
			Key:         "body",
			Label:       "Comment Body",
			Placeholder: "gritz:",
			Help:        "Matched against the comment text.",
		},
		{
			Key:         "url",
			Label:       "Comment URL",
			Placeholder: "https://your-domain.atlassian.net/browse/PROJ-",
			Help:        "Matched against the comment's own URL (the issue URL followed by ?focusedCommentId=…), e.g. to scope a rule to a single project.",
		},
		{
			Key:         "mention",
			Label:       "Mention",
			Placeholder: "5b10ac8d82e05b22cc7d4ef5",
			Help:        "Atlassian account id @-mentioned in the comment. Enter the bare id (no [~accountid:…] wrapper).",
		},
		{
			Key:         "user",
			Label:       "User",
			Placeholder: "5b10ac8d82e05b22cc7d4ef5",
			Help:        "Atlassian account id of the user who commented. Enter the bare id (no [~accountid:…] wrapper).",
		},
	})

	// label_added matches on the added label; like every issue event, it also
	// carries the issue's priority and reporter.
	def, ok = reg.EventTypeFor("atlassian", EventTypeLabelAdded)
	assert.Assert(t, ok, "EventTypeFor(atlassian, %q) = _, false; want hit", EventTypeLabelAdded)
	var keys []string
	for _, a := range def.Attrs {
		keys = append(keys, a.Key)
	}
	assert.DeepEqual(t, keys, []string{"body", "url", "label", "priority", "reporter", "user"})

	// issue_assigned matches on the new assignee's account id.
	def, ok = reg.EventTypeFor("atlassian", EventTypeIssueAssigned)
	assert.Assert(t, ok, "EventTypeFor(atlassian, %q) = _, false; want hit", EventTypeIssueAssigned)
	keys = nil
	for _, a := range def.Attrs {
		keys = append(keys, a.Key)
	}
	assert.DeepEqual(t, keys, []string{"body", "url", "assignee", "priority", "reporter", "user"})

	// issue_created carries the labels and assignee the issue was created with.
	def, ok = reg.EventTypeFor("atlassian", EventTypeIssueCreated)
	assert.Assert(t, ok, "EventTypeFor(atlassian, %q) = _, false; want hit", EventTypeIssueCreated)
	keys = nil
	for _, a := range def.Attrs {
		keys = append(keys, a.Key)
	}
	assert.DeepEqual(t, keys, []string{"body", "url", "label", "assignee", "priority", "reporter", "user"})

	// issue_status_changed matches on the new and previous status names.
	def, ok = reg.EventTypeFor("atlassian", EventTypeIssueStatusChanged)
	assert.Assert(t, ok, "EventTypeFor(atlassian, %q) = _, false; want hit", EventTypeIssueStatusChanged)
	keys = nil
	for _, a := range def.Attrs {
		keys = append(keys, a.Key)
	}
	assert.DeepEqual(t, keys, []string{"body", "url", "status", "from", "priority", "reporter", "user"})
}

func TestLinkTypeCanonical(t *testing.T) {
	reg := eventrouter.NewSchemaRegistry()
	RegisterSchemas(reg)
	lt, found := reg.LinkType(LinkTypeIssue)
	assert.Assert(t, found)

	tests := []struct {
		name string
		raw  string
		want string
		ok   bool
	}{
		{"browse", "https://site.atlassian.net/browse/X-1", "https://site.atlassian.net/browse/X-1", true},
		{
			"browse focused comment",
			"https://site.atlassian.net/browse/X-1?focusedCommentId=2",
			"https://site.atlassian.net/browse/X-1",
			true,
		},
		{"api", "https://site.atlassian.net/rest/api/2/issue/X-1", "https://site.atlassian.net/browse/X-1", true},
		{"api v3", "https://site.atlassian.net/rest/api/3/issue/X-1", "https://site.atlassian.net/browse/X-1", true},
		{
			"api comment",
			"https://site.atlassian.net/rest/api/2/issue/X-1/comment/9",
			"https://site.atlassian.net/browse/X-1",
			true,
		},
		{"api numeric id", "https://site.atlassian.net/rest/api/2/issue/12345", "", false},
		{"browse without key", "https://site.atlassian.net/browse/", "", false},
		{"other host", "https://example.com/browse/X-1", "", false},
		{"github", "https://github.com/o/r/issues/5", "", false},
		{"empty", "", "", false},
		{"plain text", "not a url", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := lt.Canonical(tt.raw)

			assert.Equal(t, got, tt.want)
			assert.Equal(t, ok, tt.ok)
		})
	}
}

func TestSchemaLinkTypes(t *testing.T) {
	reg := eventrouter.NewSchemaRegistry()
	RegisterSchemas(reg)

	for _, def := range reg.EventTypes() {
		assert.DeepEqual(t, def.LinkTypes, []string{LinkTypeIssue})
	}
}
