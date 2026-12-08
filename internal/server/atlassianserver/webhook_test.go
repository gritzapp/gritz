package atlassianserver

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"github.com/gritzapp/gritz/internal/model"
	"github.com/gritzapp/gritz/internal/x/atlassian"
	"github.com/gritzapp/gritz/internal/x/testx"
	"github.com/jackc/pgx/v5"
	"gotest.tools/v3/assert"
	"gotest.tools/v3/assert/cmp"
)

func TestToAtlassianInputEvents(t *testing.T) {
	tests := []struct {
		name     string
		payload  atlassian.WebhookPayload
		expected []model.InputEvent
		meta     AtlassianMeta
	}{
		{
			name: "CommentCreated",
			payload: atlassian.WebhookPayload{
				WebhookEvent: "comment_created",
				Comment: &atlassian.Comment{
					ID:     "10001",
					Body:   "gritz: do something",
					Author: atlassian.User{AccountID: "abc123", DisplayName: "Test User"},
				},
				// A comment's reduced issue carries no reporter, and its
				// priority is not an attr of comment_created.
				Issue: &atlassian.Issue{
					Key:    "PROJ-123",
					Self:   "https://mycompany.atlassian.net/rest/api/2/issue/12345",
					Fields: atlassian.IssueFields{Priority: &atlassian.Priority{ID: "1", Name: "Highest"}},
				},
			},
			expected: []model.InputEvent{{
				Source:      "atlassian",
				Type:        "comment_created",
				Description: "Test User commented on PROJ-123",
				Data:        "gritz: do something",
				URL:         "https://mycompany.atlassian.net/browse/PROJ-123?focusedCommentId=10001",
				Attrs:       model.Attrs{"mention": nil, "user": {"abc123"}},
			}},
			meta: AtlassianMeta{AuthorAccountID: "abc123", AuthorDisplayName: "Test User"},
		},
		{
			name: "CommentWithMentions",
			payload: atlassian.WebhookPayload{
				WebhookEvent: "comment_created",
				Comment: &atlassian.Comment{
					ID:     "10009",
					Body:   "[~accountid:557058:abc] and [~accountid:5b10ac] please review",
					Author: atlassian.User{AccountID: "abc123", DisplayName: "Test User"},
				},
				Issue: &atlassian.Issue{
					Key:  "PROJ-123",
					Self: "https://mycompany.atlassian.net/rest/api/2/issue/12345",
				},
			},
			expected: []model.InputEvent{{
				Source:      "atlassian",
				Type:        "comment_created",
				Description: "Test User commented on PROJ-123",
				Data:        "[~accountid:557058:abc] and [~accountid:5b10ac] please review",
				URL:         "https://mycompany.atlassian.net/browse/PROJ-123?focusedCommentId=10009",
				Attrs: model.Attrs{
					"mention": {"557058:abc", "5b10ac"},
					"user":    {"abc123"},
				},
			}},
			meta: AtlassianMeta{AuthorAccountID: "abc123", AuthorDisplayName: "Test User"},
		},
		{
			name: "NoGritzPrefix",
			payload: atlassian.WebhookPayload{
				WebhookEvent: "comment_created",
				Comment: &atlassian.Comment{
					Body:   "just a regular comment",
					Author: atlassian.User{AccountID: "abc123", DisplayName: "Test User"},
				},
				Issue: &atlassian.Issue{
					Key:  "PROJ-123",
					Self: "https://mycompany.atlassian.net/rest/api/2/issue/12345",
				},
			},
			expected: []model.InputEvent{{
				Source:      "atlassian",
				Type:        "comment_created",
				Description: "Test User commented on PROJ-123",
				Data:        "just a regular comment",
				URL:         "https://mycompany.atlassian.net/browse/PROJ-123",
				Attrs:       model.Attrs{"mention": nil, "user": {"abc123"}},
			}},
			meta: AtlassianMeta{AuthorAccountID: "abc123", AuthorDisplayName: "Test User"},
		},
		{
			name: "NilComment",
			payload: atlassian.WebhookPayload{
				WebhookEvent: "comment_created",
				Comment:      nil,
				Issue: &atlassian.Issue{
					Key:  "PROJ-123",
					Self: "https://mycompany.atlassian.net/rest/api/2/issue/12345",
				},
			},
			expected: nil,
		},
		{
			name: "NilIssue",
			payload: atlassian.WebhookPayload{
				WebhookEvent: "comment_created",
				Comment: &atlassian.Comment{
					Body:   "gritz: test",
					Author: atlassian.User{AccountID: "abc123", DisplayName: "Test User"},
				},
				Issue: nil,
			},
			expected: nil,
		},
		{
			name: "UnknownEventType",
			payload: atlassian.WebhookPayload{
				WebhookEvent: "issue_updated",
			},
			expected: nil,
		},
		{
			name: "CommentUpdatedIgnored",
			payload: atlassian.WebhookPayload{
				WebhookEvent: "comment_updated",
				Comment: &atlassian.Comment{
					Body:   "gritz: test",
					Author: atlassian.User{AccountID: "abc123", DisplayName: "Test User"},
				},
				Issue: &atlassian.Issue{
					Key:  "PROJ-123",
					Self: "https://mycompany.atlassian.net/rest/api/2/issue/12345",
				},
			},
			expected: nil,
		},
		{
			name: "WhitespacePrefix",
			payload: atlassian.WebhookPayload{
				WebhookEvent: "comment_created",
				Comment: &atlassian.Comment{
					ID:     "20002",
					Body:   "  gritz: trimmed",
					Author: atlassian.User{AccountID: "abc123", DisplayName: "Test User"},
				},
				Issue: &atlassian.Issue{
					Key:  "PROJ-1",
					Self: "https://mycompany.atlassian.net/rest/api/2/issue/1",
				},
			},
			expected: []model.InputEvent{{
				Source:      "atlassian",
				Type:        "comment_created",
				Description: "Test User commented on PROJ-1",
				Data:        "gritz: trimmed",
				URL:         "https://mycompany.atlassian.net/browse/PROJ-1?focusedCommentId=20002",
				Attrs:       model.Attrs{"mention": nil, "user": {"abc123"}},
			}},
			meta: AtlassianMeta{AuthorAccountID: "abc123", AuthorDisplayName: "Test User"},
		},
		{
			name: "LabelAdded",
			payload: atlassian.WebhookPayload{
				WebhookEvent: "jira:issue_updated",
				User:         &atlassian.User{AccountID: "abc123", DisplayName: "Test User"},
				Issue: &atlassian.Issue{
					Key:  "PROJ-7",
					Self: "https://mycompany.atlassian.net/rest/api/2/issue/7",
					Fields: atlassian.IssueFields{
						Description: "gritz: triage this",
						Priority:    &atlassian.Priority{ID: "2", Name: "High"},
					},
				},
				Changelog: &atlassian.Changelog{
					Items: []atlassian.ChangelogItem{
						{Field: "labels", FromString: "bug", ToString: "bug gritz"},
					},
				},
			},
			expected: []model.InputEvent{{
				Source:      "atlassian",
				Type:        "label_added",
				Description: `Test User added label(s) "gritz" to PROJ-7`,
				Data:        "gritz: triage this",
				Attrs:       model.Attrs{"label": {"gritz"}, "priority": {"High"}, "user": {"abc123"}},
				URL:         "https://mycompany.atlassian.net/browse/PROJ-7",
			}},
			meta: AtlassianMeta{AuthorAccountID: "abc123", AuthorDisplayName: "Test User"},
		},
		{
			name: "MultipleLabelsAdded",
			payload: atlassian.WebhookPayload{
				WebhookEvent: "jira:issue_updated",
				User:         &atlassian.User{AccountID: "abc123", DisplayName: "Test User"},
				Issue: &atlassian.Issue{
					Key:  "PROJ-8",
					Self: "https://mycompany.atlassian.net/rest/api/2/issue/8",
				},
				Changelog: &atlassian.Changelog{
					Items: []atlassian.ChangelogItem{
						{Field: "labels", FromString: "", ToString: "gritz urgent"},
					},
				},
			},
			expected: []model.InputEvent{{
				Source:      "atlassian",
				Type:        "label_added",
				Description: `Test User added label(s) "gritz", "urgent" to PROJ-8`,
				Attrs:       model.Attrs{"label": {"gritz", "urgent"}, "user": {"abc123"}},
				URL:         "https://mycompany.atlassian.net/browse/PROJ-8",
			}},
			meta: AtlassianMeta{AuthorAccountID: "abc123", AuthorDisplayName: "Test User"},
		},
		{
			name: "IssueUpdatedNoTrackedChange",
			payload: atlassian.WebhookPayload{
				WebhookEvent: "jira:issue_updated",
				User:         &atlassian.User{AccountID: "abc123", DisplayName: "Test User"},
				Issue: &atlassian.Issue{
					Key:  "PROJ-9",
					Self: "https://mycompany.atlassian.net/rest/api/2/issue/9",
				},
				Changelog: &atlassian.Changelog{
					Items: []atlassian.ChangelogItem{
						{Field: "summary", FromString: "Old title", ToString: "New title"},
					},
				},
			},
			expected: nil,
		},
		{
			name: "IssueStatusChanged",
			payload: atlassian.WebhookPayload{
				WebhookEvent: "jira:issue_updated",
				User:         &atlassian.User{AccountID: "abc123", DisplayName: "Test User"},
				Issue: &atlassian.Issue{
					Key:  "PROJ-10",
					Self: "https://mycompany.atlassian.net/rest/api/2/issue/10",
					Fields: atlassian.IssueFields{
						Description: "gritz: ship it\n",
						Priority:    &atlassian.Priority{ID: "3", Name: "Medium"},
						Reporter:    &atlassian.User{AccountID: "rep789", DisplayName: "Reporter"},
					},
				},
				Changelog: &atlassian.Changelog{
					Items: []atlassian.ChangelogItem{
						{Field: "status", From: "10000", FromString: "To Do", To: "3", ToString: "In Progress"},
					},
				},
			},
			expected: []model.InputEvent{{
				Source:      "atlassian",
				Type:        "issue_status_changed",
				Description: `Test User moved PROJ-10 from "To Do" to "In Progress"`,
				Data:        "gritz: ship it",
				Attrs: model.Attrs{
					"status":   {"In Progress"},
					"from":     {"To Do"},
					"priority": {"Medium"},
					"reporter": {"rep789"},
					"user":     {"abc123"},
				},
				URL: "https://mycompany.atlassian.net/browse/PROJ-10",
			}},
			meta: AtlassianMeta{AuthorAccountID: "abc123", AuthorDisplayName: "Test User"},
		},
		{
			name: "LabelRemovedIgnored",
			payload: atlassian.WebhookPayload{
				WebhookEvent: "jira:issue_updated",
				User:         &atlassian.User{AccountID: "abc123", DisplayName: "Test User"},
				Issue: &atlassian.Issue{
					Key:  "PROJ-9",
					Self: "https://mycompany.atlassian.net/rest/api/2/issue/9",
				},
				Changelog: &atlassian.Changelog{
					Items: []atlassian.ChangelogItem{
						{Field: "labels", FromString: "bug gritz", ToString: "bug"},
					},
				},
			},
			expected: nil,
		},
		{
			name: "IssueAssigned",
			payload: atlassian.WebhookPayload{
				WebhookEvent: "jira:issue_updated",
				User:         &atlassian.User{AccountID: "abc123", DisplayName: "Test User"},
				Issue: &atlassian.Issue{
					Key:  "PROJ-11",
					Self: "https://mycompany.atlassian.net/rest/api/2/issue/11",
					Fields: atlassian.IssueFields{
						Description: "  gritz: pick this up\n",
						Reporter:    &atlassian.User{AccountID: "rep789", DisplayName: "Reporter"},
					},
				},
				Changelog: &atlassian.Changelog{
					Items: []atlassian.ChangelogItem{
						{Field: "assignee", From: "old123", FromString: "Old User", To: "bot456", ToString: "Gritz Bot"},
					},
				},
			},
			expected: []model.InputEvent{{
				Source:      "atlassian",
				Type:        "issue_assigned",
				Description: "Test User assigned PROJ-11 to Gritz Bot",
				Data:        "gritz: pick this up",
				Attrs:       model.Attrs{"assignee": {"bot456"}, "reporter": {"rep789"}, "user": {"abc123"}},
				URL:         "https://mycompany.atlassian.net/browse/PROJ-11",
			}},
			meta: AtlassianMeta{AuthorAccountID: "abc123", AuthorDisplayName: "Test User"},
		},
		{
			name: "IssueUnassignedIgnored",
			payload: atlassian.WebhookPayload{
				WebhookEvent: "jira:issue_updated",
				User:         &atlassian.User{AccountID: "abc123", DisplayName: "Test User"},
				Issue: &atlassian.Issue{
					Key:  "PROJ-11",
					Self: "https://mycompany.atlassian.net/rest/api/2/issue/11",
				},
				Changelog: &atlassian.Changelog{
					Items: []atlassian.ChangelogItem{
						{Field: "assignee", From: "bot456", FromString: "Gritz Bot"},
					},
				},
			},
			expected: nil,
		},
		{
			name: "LabelAddedAndIssueAssigned",
			payload: atlassian.WebhookPayload{
				WebhookEvent: "jira:issue_updated",
				User:         &atlassian.User{AccountID: "abc123", DisplayName: "Test User"},
				Issue: &atlassian.Issue{
					Key:    "PROJ-12",
					Self:   "https://mycompany.atlassian.net/rest/api/2/issue/12",
					Fields: atlassian.IssueFields{Description: "gritz: both"},
				},
				Changelog: &atlassian.Changelog{
					Items: []atlassian.ChangelogItem{
						{Field: "assignee", To: "bot456", ToString: "Gritz Bot"},
						{Field: "labels", FromString: "", ToString: "gritz"},
					},
				},
			},
			expected: []model.InputEvent{
				{
					Source:      "atlassian",
					Type:        "label_added",
					Description: `Test User added label(s) "gritz" to PROJ-12`,
					Data:        "gritz: both",
					Attrs:       model.Attrs{"label": {"gritz"}, "user": {"abc123"}},
					URL:         "https://mycompany.atlassian.net/browse/PROJ-12",
				},
				{
					Source:      "atlassian",
					Type:        "issue_assigned",
					Description: "Test User assigned PROJ-12 to Gritz Bot",
					Data:        "gritz: both",
					Attrs:       model.Attrs{"assignee": {"bot456"}, "user": {"abc123"}},
					URL:         "https://mycompany.atlassian.net/browse/PROJ-12",
				},
			},
			meta: AtlassianMeta{AuthorAccountID: "abc123", AuthorDisplayName: "Test User"},
		},
		{
			name: "IssueStatusChangedAndLabelAddedAndAssigned",
			payload: atlassian.WebhookPayload{
				WebhookEvent: "jira:issue_updated",
				User:         &atlassian.User{AccountID: "abc123", DisplayName: "Test User"},
				Issue: &atlassian.Issue{
					Key:  "PROJ-14",
					Self: "https://mycompany.atlassian.net/rest/api/2/issue/14",
					Fields: atlassian.IssueFields{
						Priority: &atlassian.Priority{ID: "1", Name: "Highest"},
						Reporter: &atlassian.User{AccountID: "rep789", DisplayName: "Reporter"},
					},
				},
				Changelog: &atlassian.Changelog{
					Items: []atlassian.ChangelogItem{
						{Field: "status", From: "3", FromString: "In Progress", To: "10001", ToString: "In Review"},
						{Field: "labels", FromString: "", ToString: "gritz"},
						{Field: "assignee", To: "bot456", ToString: "Gritz Bot"},
					},
				},
			},
			expected: []model.InputEvent{
				{
					Source:      "atlassian",
					Type:        "label_added",
					Description: `Test User added label(s) "gritz" to PROJ-14`,
					Attrs: model.Attrs{
						"label":    {"gritz"},
						"priority": {"Highest"},
						"reporter": {"rep789"},
						"user":     {"abc123"},
					},
					URL: "https://mycompany.atlassian.net/browse/PROJ-14",
				},
				{
					Source:      "atlassian",
					Type:        "issue_assigned",
					Description: "Test User assigned PROJ-14 to Gritz Bot",
					Attrs: model.Attrs{
						"assignee": {"bot456"},
						"priority": {"Highest"},
						"reporter": {"rep789"},
						"user":     {"abc123"},
					},
					URL: "https://mycompany.atlassian.net/browse/PROJ-14",
				},
				{
					Source:      "atlassian",
					Type:        "issue_status_changed",
					Description: `Test User moved PROJ-14 from "In Progress" to "In Review"`,
					Attrs: model.Attrs{
						"status":   {"In Review"},
						"from":     {"In Progress"},
						"priority": {"Highest"},
						"reporter": {"rep789"},
						"user":     {"abc123"},
					},
					URL: "https://mycompany.atlassian.net/browse/PROJ-14",
				},
			},
			meta: AtlassianMeta{AuthorAccountID: "abc123", AuthorDisplayName: "Test User"},
		},
		{
			name: "LabelAddedNilUser",
			payload: atlassian.WebhookPayload{
				WebhookEvent: "jira:issue_updated",
				Issue: &atlassian.Issue{
					Key:  "PROJ-9",
					Self: "https://mycompany.atlassian.net/rest/api/2/issue/9",
				},
				Changelog: &atlassian.Changelog{
					Items: []atlassian.ChangelogItem{
						{Field: "labels", FromString: "", ToString: "gritz"},
					},
				},
			},
			expected: nil,
		},
		{
			name: "IssueCreatedLabelledAndAssigned",
			payload: atlassian.WebhookPayload{
				WebhookEvent: "jira:issue_created",
				User:         &atlassian.User{AccountID: "scanner1", DisplayName: "Scanner"},
				Issue: &atlassian.Issue{
					Key:  "SEC-7",
					Self: "https://mycompany.atlassian.net/rest/api/2/issue/7",
					Fields: atlassian.IssueFields{
						Description: "  CVE-2026-0001 in libfoo  ",
						Labels:      []string{"gritz", "sec"},
						Assignee:    &atlassian.User{AccountID: "bot456", DisplayName: "Gritz Bot"},
						Priority:    &atlassian.Priority{ID: "1", Name: "Highest"},
						Reporter:    &atlassian.User{AccountID: "oncall1", DisplayName: "On-call"},
					},
				},
			},
			expected: []model.InputEvent{{
				Source:      "atlassian",
				Type:        "issue_created",
				Description: "Scanner created SEC-7",
				Data:        "CVE-2026-0001 in libfoo",
				URL:         "https://mycompany.atlassian.net/browse/SEC-7",
				Attrs: model.Attrs{
					"label":    {"gritz", "sec"},
					"assignee": {"bot456"},
					"priority": {"Highest"},
					"reporter": {"oncall1"},
					"user":     {"scanner1"},
				},
			}},
			meta: AtlassianMeta{AuthorAccountID: "scanner1", AuthorDisplayName: "Scanner"},
		},
		{
			name: "IssueCreatedUnlabelledAndUnassigned",
			payload: atlassian.WebhookPayload{
				WebhookEvent: "jira:issue_created",
				User:         &atlassian.User{AccountID: "abc123", DisplayName: "Test User"},
				Issue: &atlassian.Issue{
					Key:    "PROJ-8",
					Self:   "https://mycompany.atlassian.net/rest/api/2/issue/8",
					Fields: atlassian.IssueFields{Description: "a new issue"},
				},
			},
			expected: []model.InputEvent{{
				Source:      "atlassian",
				Type:        "issue_created",
				Description: "Test User created PROJ-8",
				Data:        "a new issue",
				URL:         "https://mycompany.atlassian.net/browse/PROJ-8",
				Attrs: model.Attrs{
					"label":    nil,
					"assignee": nil,
					"user":     {"abc123"},
				},
			}},
			meta: AtlassianMeta{AuthorAccountID: "abc123", AuthorDisplayName: "Test User"},
		},
		{
			name: "IssueCreatedNilUser",
			payload: atlassian.WebhookPayload{
				WebhookEvent: "jira:issue_created",
				Issue: &atlassian.Issue{
					Key:  "PROJ-8",
					Self: "https://mycompany.atlassian.net/rest/api/2/issue/8",
				},
			},
			expected: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			body, err := json.Marshal(tt.payload)
			assert.NilError(t, err)
			got, meta, err := toInputEvents(body)
			assert.NilError(t, err)
			assert.DeepEqual(t, got, tt.expected)
			assert.DeepEqual(t, meta, tt.meta)
		})
	}
}

func makeAtlassianWebhookRequest(t *testing.T, orgID int64, payload any, secret string) *http.Request {
	t.Helper()
	body, err := json.Marshal(payload)
	assert.NilError(t, err)
	req := httptest.NewRequest(http.MethodPost, "/webhook/atlassian?org="+strconv.FormatInt(orgID, 10), bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Hub-Signature", atlassian.SignWebhook(body, secret))
	req.Header.Set(WebhookIDHeader, "delivery-1")
	return req
}

func TestHandleAtlassianWebhookRoutesToTask(t *testing.T) {
	secret := "test-webhook-secret"
	accountID := "atlassian-abc123"
	queue := &EventsMock{
		EnqueueFunc: func(ctx context.Context, key string, events []model.InputEvent) error {
			return nil
		},
	}
	h := &WebhookHandler{
		Events: queue,
		Store: &StoreMock{
			GetOrgAtlassianWebhookSecretFunc: func(ctx context.Context, tx pgx.Tx, orgID int64) (string, error) {
				return secret, nil
			},
			GetUserByAtlassianAccountIDFunc: func(ctx context.Context, tx pgx.Tx, id string) (*model.User, error) {
				if id == accountID {
					return &model.User{ID: "user-1"}, nil
				}
				return nil, pgx.ErrNoRows
			},
			// The actor is a member of the ?org= org and of another.
			ListOrgsByMemberFunc: func(ctx context.Context, tx pgx.Tx, userID string) ([]*model.Org, error) {
				return []*model.Org{{ID: 2}, {ID: 1}}, nil
			},
		},
	}

	payload := atlassian.WebhookPayload{
		WebhookEvent: "comment_created",
		Comment: &atlassian.Comment{
			ID:     "30003",
			Body:   "gritz: please fix the tests",
			Author: atlassian.User{AccountID: accountID, DisplayName: "Test User"},
		},
		Issue: &atlassian.Issue{
			Key:  "PROJ-10",
			Self: "https://mycompany.atlassian.net/rest/api/2/issue/10",
		},
	}

	req := makeAtlassianWebhookRequest(t, 1, payload, secret)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	assert.Equal(t, rec.Code, http.StatusAccepted)
	assert.Equal(t, rec.Body.String(), "")

	assert.DeepEqual(t, queue.EnqueuedInputs(), []model.InputEvent{{
		Source:      "atlassian",
		Type:        "comment_created",
		Description: "Test User commented on PROJ-10",
		Data:        "gritz: please fix the tests",
		URL:         "https://mycompany.atlassian.net/browse/PROJ-10?focusedCommentId=30003",
		Attrs:       model.Attrs{"mention": nil, "user": {"atlassian-abc123"}},
		UserID:      "user-1",
		Orgs:        []int64{1, 2},
	}})
}

func TestHandleAtlassianWebhookRoutesLabelAdded(t *testing.T) {
	secret := "test-webhook-secret"
	accountID := "atlassian-abc123"
	queue := &EventsMock{
		EnqueueFunc: func(ctx context.Context, key string, events []model.InputEvent) error {
			return nil
		},
	}
	h := &WebhookHandler{
		Events: queue,
		Store: &StoreMock{
			GetOrgAtlassianWebhookSecretFunc: func(ctx context.Context, tx pgx.Tx, orgID int64) (string, error) {
				return secret, nil
			},
			GetUserByAtlassianAccountIDFunc: func(ctx context.Context, tx pgx.Tx, id string) (*model.User, error) {
				if id == accountID {
					return &model.User{ID: "user-1"}, nil
				}
				return nil, pgx.ErrNoRows
			},
			ListOrgsByMemberFunc: func(ctx context.Context, tx pgx.Tx, userID string) ([]*model.Org, error) {
				return []*model.Org{{ID: 1}}, nil
			},
		},
	}

	payload := atlassian.WebhookPayload{
		WebhookEvent: "jira:issue_updated",
		User:         &atlassian.User{AccountID: accountID, DisplayName: "Test User"},
		Issue: &atlassian.Issue{
			Key:  "PROJ-10",
			Self: "https://mycompany.atlassian.net/rest/api/2/issue/10",
		},
		Changelog: &atlassian.Changelog{
			Items: []atlassian.ChangelogItem{
				{Field: "labels", FromString: "bug", ToString: "bug gritz urgent"},
			},
		},
	}

	req := makeAtlassianWebhookRequest(t, 1, payload, secret)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	assert.Equal(t, rec.Code, http.StatusAccepted)
	assert.Equal(t, rec.Body.String(), "")

	assert.DeepEqual(t, queue.EnqueuedInputs(), []model.InputEvent{{
		Source:      "atlassian",
		Type:        "label_added",
		Description: `Test User added label(s) "gritz", "urgent" to PROJ-10`,
		Attrs:       model.Attrs{"label": {"gritz", "urgent"}, "user": {"atlassian-abc123"}},
		URL:         "https://mycompany.atlassian.net/browse/PROJ-10",
		UserID:      "user-1",
		Orgs:        []int64{1},
	}})
}

// A payload carrying both a label and an assignee change routes one event per
// change, each resolved to the same linked actor.
func TestHandleAtlassianWebhookRoutesEachChange(t *testing.T) {
	secret := "test-webhook-secret"
	accountID := "atlassian-abc123"
	queue := &EventsMock{
		EnqueueFunc: func(ctx context.Context, key string, events []model.InputEvent) error {
			return nil
		},
	}
	h := &WebhookHandler{
		Events: queue,
		Store: &StoreMock{
			GetOrgAtlassianWebhookSecretFunc: func(ctx context.Context, tx pgx.Tx, orgID int64) (string, error) {
				return secret, nil
			},
			GetUserByAtlassianAccountIDFunc: func(ctx context.Context, tx pgx.Tx, id string) (*model.User, error) {
				if id == accountID {
					return &model.User{ID: "user-1"}, nil
				}
				return nil, pgx.ErrNoRows
			},
			ListOrgsByMemberFunc: func(ctx context.Context, tx pgx.Tx, userID string) ([]*model.Org, error) {
				return []*model.Org{{ID: 1}}, nil
			},
		},
	}

	payload := atlassian.WebhookPayload{
		WebhookEvent: "jira:issue_updated",
		User:         &atlassian.User{AccountID: accountID, DisplayName: "Test User"},
		Issue: &atlassian.Issue{
			Key:  "PROJ-13",
			Self: "https://mycompany.atlassian.net/rest/api/2/issue/13",
		},
		Changelog: &atlassian.Changelog{
			Items: []atlassian.ChangelogItem{
				{Field: "labels", FromString: "", ToString: "gritz"},
				{Field: "assignee", To: "bot456", ToString: "Gritz Bot"},
			},
		},
	}

	req := makeAtlassianWebhookRequest(t, 1, payload, secret)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	assert.Equal(t, rec.Code, http.StatusAccepted)
	assert.Equal(t, rec.Body.String(), "")

	// One Enqueue, under the delivery's ID.
	assert.DeepEqual(t, testx.ExtractField(queue.EnqueueCalls(), "Key"), []string{"delivery-1"})
	assert.DeepEqual(t, queue.EnqueuedInputs(), []model.InputEvent{
		{
			Source:      "atlassian",
			Type:        "label_added",
			Description: `Test User added label(s) "gritz" to PROJ-13`,
			Attrs:       model.Attrs{"label": {"gritz"}, "user": {"atlassian-abc123"}},
			URL:         "https://mycompany.atlassian.net/browse/PROJ-13",
			UserID:      "user-1",
			Orgs:        []int64{1},
		},
		{
			Source:      "atlassian",
			Type:        "issue_assigned",
			Description: "Test User assigned PROJ-13 to Gritz Bot",
			Attrs:       model.Attrs{"assignee": {"bot456"}, "user": {"atlassian-abc123"}},
			URL:         "https://mycompany.atlassian.net/browse/PROJ-13",
			UserID:      "user-1",
			Orgs:        []int64{1},
		},
	})
}

func TestHandleAtlassianWebhookIgnoredEventType(t *testing.T) {
	secret := "test-webhook-secret"
	h := &WebhookHandler{
		Store: &StoreMock{
			GetOrgAtlassianWebhookSecretFunc: func(ctx context.Context, tx pgx.Tx, orgID int64) (string, error) {
				return secret, nil
			},
		},
	}

	payload := atlassian.WebhookPayload{
		WebhookEvent: "issue_updated",
	}
	req := makeAtlassianWebhookRequest(t, 1, payload, secret)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	assert.Equal(t, rec.Code, http.StatusOK)
	assert.Equal(t, rec.Body.String(), "ignored")
}

// An unlinked actor is no longer dropped: the handler leaves UserID empty and
// routes via the org named in the ?org= param, where a Public rule can match.
func TestHandleAtlassianWebhookUnlinkedActorRoutesViaOrg(t *testing.T) {
	secret := "test-webhook-secret"
	queue := &EventsMock{
		EnqueueFunc: func(ctx context.Context, key string, events []model.InputEvent) error {
			return nil
		},
	}
	h := &WebhookHandler{
		Events: queue,
		Store: &StoreMock{
			GetOrgAtlassianWebhookSecretFunc: func(ctx context.Context, tx pgx.Tx, orgID int64) (string, error) {
				return secret, nil
			},
			GetUserByAtlassianAccountIDFunc: func(ctx context.Context, tx pgx.Tx, id string) (*model.User, error) {
				return nil, pgx.ErrNoRows
			},
		},
	}

	payload := atlassian.WebhookPayload{
		WebhookEvent: "comment_created",
		Comment: &atlassian.Comment{
			Body:   "gritz: test",
			Author: atlassian.User{AccountID: "unknown-account", DisplayName: "Unknown"},
		},
		Issue: &atlassian.Issue{
			Key:  "PROJ-1",
			Self: "https://mycompany.atlassian.net/rest/api/2/issue/1",
		},
	}
	req := makeAtlassianWebhookRequest(t, 1, payload, secret)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	assert.Equal(t, rec.Code, http.StatusAccepted)
	assert.Equal(t, rec.Body.String(), "")

	// The event routes with an empty UserID and the ?org= org, so a Public rule
	// on that org can fire.
	inputs := queue.EnqueuedInputs()
	assert.Assert(t, cmp.Len(inputs, 1))
	assert.Equal(t, inputs[0].UserID, "")
	assert.DeepEqual(t, inputs[0].Orgs, []int64{1})
}

// An issue filed by an unlinked integration user, such as a scanner, routes
// via the org, so only Public rules act on it.
func TestHandleAtlassianWebhookIssueCreatedUnlinkedCreator(t *testing.T) {
	// Arrange
	secret := "test-webhook-secret"
	queue := &EventsMock{
		EnqueueFunc: func(ctx context.Context, key string, events []model.InputEvent) error {
			return nil
		},
	}
	h := &WebhookHandler{
		Events: queue,
		Store: &StoreMock{
			GetOrgAtlassianWebhookSecretFunc: func(ctx context.Context, tx pgx.Tx, orgID int64) (string, error) {
				return secret, nil
			},
			GetUserByAtlassianAccountIDFunc: func(ctx context.Context, tx pgx.Tx, id string) (*model.User, error) {
				return nil, pgx.ErrNoRows
			},
		},
	}
	payload := atlassian.WebhookPayload{
		WebhookEvent: "jira:issue_created",
		User:         &atlassian.User{AccountID: "scanner1", DisplayName: "Scanner"},
		Issue: &atlassian.Issue{
			Key:    "SEC-7",
			Self:   "https://mycompany.atlassian.net/rest/api/2/issue/7",
			Fields: atlassian.IssueFields{Description: "CVE-2026-0001 in libfoo"},
		},
	}
	req := makeAtlassianWebhookRequest(t, 1, payload, secret)
	rec := httptest.NewRecorder()

	// Act
	h.ServeHTTP(rec, req)

	// Assert
	assert.Equal(t, rec.Code, http.StatusAccepted)
	assert.Equal(t, rec.Body.String(), "")
	inputs := queue.EnqueuedInputs()
	assert.Assert(t, cmp.Len(inputs, 1))
	assert.Equal(t, inputs[0].Type, EventTypeIssueCreated)
	assert.Equal(t, inputs[0].UserID, "")
	assert.DeepEqual(t, inputs[0].Orgs, []int64{1})
}

func TestHandleAtlassianWebhookInvalidSignature(t *testing.T) {
	secret := "test-webhook-secret"
	h := &WebhookHandler{
		Store: &StoreMock{
			GetOrgAtlassianWebhookSecretFunc: func(ctx context.Context, tx pgx.Tx, orgID int64) (string, error) {
				return secret, nil
			},
		},
	}

	payload := atlassian.WebhookPayload{WebhookEvent: "comment_created"}
	body, err := json.Marshal(payload)
	assert.NilError(t, err)

	req := httptest.NewRequest(http.MethodPost, "/webhook/atlassian?org=1", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Hub-Signature", "sha256=deadbeef")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	assert.Equal(t, rec.Code, http.StatusForbidden)
}

func TestHandleAtlassianWebhookMissingOrg(t *testing.T) {
	h := &WebhookHandler{}

	req := httptest.NewRequest(http.MethodPost, "/webhook/atlassian", bytes.NewReader([]byte("{}")))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	assert.Equal(t, rec.Code, http.StatusBadRequest)
}
