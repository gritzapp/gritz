package githubserver

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/go-github/v88/github"
	"github.com/gritzapp/gritz/internal/model"
	"github.com/gritzapp/gritz/internal/x/testx"
	"github.com/jackc/pgx/v5"
	"gotest.tools/v3/assert"
	"gotest.tools/v3/assert/cmp"
)

func TestToGithubInputEvent(t *testing.T) {
	tests := []struct {
		name         string
		event        any
		expected     []model.InputEvent
		expectedMeta GitHubMeta
	}{
		{
			name: "IssueComment",
			event: &github.IssueCommentEvent{
				Action:       github.Ptr("created"),
				Installation: &github.Installation{ID: github.Ptr[int64](42)},
				Comment: &github.IssueComment{
					ID:      github.Ptr[int64](555),
					NodeID:  github.Ptr("IC_node555"),
					Body:    github.Ptr("gritz: do something"),
					HTMLURL: github.Ptr("https://github.com/owner/repo/issues/1#issuecomment-555"),
					User: &github.User{
						ID:    github.Ptr[int64](123),
						Login: github.Ptr("testuser"),
					},
				},
				Issue: &github.Issue{
					Number:  github.Ptr(1),
					HTMLURL: github.Ptr("https://github.com/owner/repo/issues/1"),
				},
				Repo: &github.Repository{FullName: github.Ptr("owner/repo")},
			},
			expected: []model.InputEvent{{
				Source:      "github",
				Type:        "issue_comment",
				Description: "testuser commented on issue #1",
				Data:        "gritz: do something",
				URL:         "https://github.com/owner/repo/issues/1#issuecomment-555",
				Attrs:       model.Attrs{"mention": nil, "repo": {"owner/repo"}, "user": {"testuser"}},
			}},
			expectedMeta: GitHubMeta{
				AuthorID:       123,
				AuthorLogin:    "testuser",
				InstallationID: 42,
				NodeID:         "IC_node555",
			},
		},
		{
			name: "IssueComment_PullRequest",
			event: &github.IssueCommentEvent{
				Action: github.Ptr("created"),
				Comment: &github.IssueComment{
					ID:      github.Ptr[int64](556),
					NodeID:  github.Ptr("IC_node556"),
					Body:    github.Ptr("gritz: review this"),
					HTMLURL: github.Ptr("https://github.com/owner/repo/pull/2#issuecomment-556"),
					User: &github.User{
						ID:    github.Ptr[int64](456),
						Login: github.Ptr("pruser"),
					},
				},
				Issue: &github.Issue{
					Number:           github.Ptr(2),
					HTMLURL:          github.Ptr("https://github.com/owner/repo/pull/2"),
					PullRequestLinks: &github.PullRequestLinks{},
				},
				Repo: &github.Repository{FullName: github.Ptr("owner/repo")},
			},
			expected: []model.InputEvent{{
				Source:      "github",
				Type:        "pull_request_comment",
				Description: "pruser commented on PR #2",
				Data:        "gritz: review this",
				URL:         "https://github.com/owner/repo/pull/2#issuecomment-556",
				Attrs:       model.Attrs{"mention": nil, "repo": {"owner/repo"}, "user": {"pruser"}},
			}},
			expectedMeta: GitHubMeta{
				AuthorID:    456,
				AuthorLogin: "pruser",
				NodeID:      "IC_node556",
			},
		},
		{
			name: "IssueComment_NoGritzPrefix",
			event: &github.IssueCommentEvent{
				Repo:   &github.Repository{FullName: github.Ptr("owner/repo")},
				Action: github.Ptr("created"),
				Comment: &github.IssueComment{
					Body:    github.Ptr("just a regular comment"),
					HTMLURL: github.Ptr("https://github.com/owner/repo/issues/1#issuecomment-600"),
					User: &github.User{
						ID:    github.Ptr[int64](123),
						Login: github.Ptr("testuser"),
					},
				},
				Issue: &github.Issue{
					Number:  github.Ptr(1),
					HTMLURL: github.Ptr("https://github.com/owner/repo/issues/1"),
				},
			},
			expected: []model.InputEvent{{
				Source:      "github",
				Type:        "issue_comment",
				Description: "testuser commented on issue #1",
				Data:        "just a regular comment",
				URL:         "https://github.com/owner/repo/issues/1#issuecomment-600",
				Attrs:       model.Attrs{"mention": nil, "repo": {"owner/repo"}, "user": {"testuser"}},
			}},
			expectedMeta: GitHubMeta{AuthorID: 123, AuthorLogin: "testuser"},
		},
		{
			name: "IssueComment_SingleMention",
			event: &github.IssueCommentEvent{
				Repo:   &github.Repository{FullName: github.Ptr("owner/repo")},
				Action: github.Ptr("created"),
				Comment: &github.IssueComment{
					Body:    github.Ptr("hey @icholy-bot please take a look"),
					HTMLURL: github.Ptr("https://github.com/owner/repo/issues/1#issuecomment-610"),
					User: &github.User{
						ID:    github.Ptr[int64](123),
						Login: github.Ptr("testuser"),
					},
				},
				Issue: &github.Issue{
					Number:  github.Ptr(1),
					HTMLURL: github.Ptr("https://github.com/owner/repo/issues/1"),
				},
			},
			expected: []model.InputEvent{{
				Source:      "github",
				Type:        "issue_comment",
				Description: "testuser commented on issue #1",
				Data:        "hey @icholy-bot please take a look",
				URL:         "https://github.com/owner/repo/issues/1#issuecomment-610",
				Attrs:       model.Attrs{"mention": {"icholy-bot"}, "repo": {"owner/repo"}, "user": {"testuser"}},
			}},
			expectedMeta: GitHubMeta{AuthorID: 123, AuthorLogin: "testuser"},
		},
		{
			name: "IssueComment_MultipleMentions",
			event: &github.IssueCommentEvent{
				Repo:   &github.Repository{FullName: github.Ptr("owner/repo")},
				Action: github.Ptr("created"),
				Comment: &github.IssueComment{
					// Adjacent mentions and a punctuation-terminated one exercise the
					// non-consuming boundary check. "@alice/team" is a team ref, not a
					// login mention, so it is excluded.
					Body:    github.Ptr("(@alice) @bob, cc @carol! see @alice/team"),
					HTMLURL: github.Ptr("https://github.com/owner/repo/issues/1#issuecomment-611"),
					User: &github.User{
						ID:    github.Ptr[int64](123),
						Login: github.Ptr("testuser"),
					},
				},
				Issue: &github.Issue{
					Number:  github.Ptr(1),
					HTMLURL: github.Ptr("https://github.com/owner/repo/issues/1"),
				},
			},
			expected: []model.InputEvent{{
				Source:      "github",
				Type:        "issue_comment",
				Description: "testuser commented on issue #1",
				Data:        "(@alice) @bob, cc @carol! see @alice/team",
				URL:         "https://github.com/owner/repo/issues/1#issuecomment-611",
				Attrs: model.Attrs{
					"mention": {"alice", "bob", "carol"},
					"repo":    {"owner/repo"},
					"user":    {"testuser"},
				},
			}},
			expectedMeta: GitHubMeta{AuthorID: 123, AuthorLogin: "testuser"},
		},
		{
			name:     "IssueComment_NilFields",
			event:    &github.IssueCommentEvent{Comment: nil},
			expected: nil,
		},
		{
			name: "IssueComment_Edited",
			event: &github.IssueCommentEvent{
				Repo:   &github.Repository{FullName: github.Ptr("owner/repo")},
				Action: github.Ptr("edited"),
				Comment: &github.IssueComment{
					Body:    github.Ptr("gritz: do something"),
					HTMLURL: github.Ptr("https://github.com/owner/repo/issues/1#issuecomment-601"),
					User: &github.User{
						ID:    github.Ptr[int64](123),
						Login: github.Ptr("testuser"),
					},
				},
				Issue: &github.Issue{
					Number:  github.Ptr(1),
					HTMLURL: github.Ptr("https://github.com/owner/repo/issues/1"),
				},
			},
			expected: []model.InputEvent{{
				Source:      "github",
				Type:        "issue_comment",
				Description: "testuser commented on issue #1",
				Data:        "gritz: do something",
				URL:         "https://github.com/owner/repo/issues/1#issuecomment-601",
				Attrs:       model.Attrs{"mention": nil, "repo": {"owner/repo"}, "user": {"testuser"}},
			}},
			expectedMeta: GitHubMeta{AuthorID: 123, AuthorLogin: "testuser"},
		},
		{
			name: "IssueComment_Deleted",
			event: &github.IssueCommentEvent{
				Repo:   &github.Repository{FullName: github.Ptr("owner/repo")},
				Action: github.Ptr("deleted"),
				Comment: &github.IssueComment{
					Body: github.Ptr("gritz: do something"),
					User: &github.User{
						ID:    github.Ptr[int64](123),
						Login: github.Ptr("testuser"),
					},
				},
				Issue: &github.Issue{
					Number:  github.Ptr(1),
					HTMLURL: github.Ptr("https://github.com/owner/repo/issues/1"),
				},
			},
			expected: nil,
		},
		{
			// A comment on the current diff: line is set, and the full location
			// (path, line, start_line, side, diff_hunk) folds into Details and the
			// path:line into the description.
			name: "PullRequestReviewComment",
			event: &github.PullRequestReviewCommentEvent{
				Action: github.Ptr("created"),
				Comment: &github.PullRequestComment{
					ID:        github.Ptr[int64](777),
					NodeID:    github.Ptr("PRRC_node777"),
					Body:      github.Ptr("gritz: fix this"),
					HTMLURL:   github.Ptr("https://github.com/owner/repo/pull/3#discussion_r777"),
					Path:      github.Ptr("internal/server/githubserver/webhook.go"),
					Line:      github.Ptr(202),
					StartLine: github.Ptr(200),
					Side:      github.Ptr("RIGHT"),
					DiffHunk:  github.Ptr("@@ -200,3 +200,3 @@\n-old\n+new"),
					User: &github.User{
						ID:    github.Ptr[int64](789),
						Login: github.Ptr("reviewer"),
					},
				},
				PullRequest: &github.PullRequest{
					Number:  github.Ptr(3),
					HTMLURL: github.Ptr("https://github.com/owner/repo/pull/3"),
				},
				Repo: &github.Repository{FullName: github.Ptr("owner/repo")},
			},
			expected: []model.InputEvent{{
				Source:      "github",
				Type:        "pull_request_review_comment",
				Description: "reviewer reviewed PR #3 (internal/server/githubserver/webhook.go:202)",
				Data:        "gritz: fix this",
				URL:         "https://github.com/owner/repo/pull/3#discussion_r777",
				Attrs:       model.Attrs{"mention": nil, "repo": {"owner/repo"}, "user": {"reviewer"}},
				Details: map[string]string{
					"path":       "internal/server/githubserver/webhook.go",
					"line":       "202",
					"start_line": "200",
					"side":       "RIGHT",
					"diff_hunk":  "@@ -200,3 +200,3 @@\n-old\n+new",
				},
			}},
			expectedMeta: GitHubMeta{
				AuthorID:    789,
				AuthorLogin: "reviewer",
				NodeID:      "PRRC_node777",
			},
		},
		{
			// line is null (comment on an outdated diff): the line key falls back
			// to original_line, and no start_line/side/diff_hunk are present.
			name: "PullRequestReviewComment_NullLineFallsBackToOriginalLine",
			event: &github.PullRequestReviewCommentEvent{
				Repo:   &github.Repository{FullName: github.Ptr("owner/repo")},
				Action: github.Ptr("created"),
				Comment: &github.PullRequestComment{
					ID:           github.Ptr[int64](778),
					NodeID:       github.Ptr("PRRC_node778"),
					Body:         github.Ptr("gritz: outdated"),
					HTMLURL:      github.Ptr("https://github.com/owner/repo/pull/3#discussion_r778"),
					Path:         github.Ptr("main.go"),
					Line:         nil,
					OriginalLine: github.Ptr(42),
					User: &github.User{
						ID:    github.Ptr[int64](789),
						Login: github.Ptr("reviewer"),
					},
				},
				PullRequest: &github.PullRequest{
					Number:  github.Ptr(3),
					HTMLURL: github.Ptr("https://github.com/owner/repo/pull/3"),
				},
			},
			expected: []model.InputEvent{{
				Source:      "github",
				Type:        "pull_request_review_comment",
				Description: "reviewer reviewed PR #3 (main.go:42)",
				Data:        "gritz: outdated",
				URL:         "https://github.com/owner/repo/pull/3#discussion_r778",
				Attrs:       model.Attrs{"mention": nil, "repo": {"owner/repo"}, "user": {"reviewer"}},
				Details: map[string]string{
					"path": "main.go",
					"line": "42",
				},
			}},
			expectedMeta: GitHubMeta{
				AuthorID:    789,
				AuthorLogin: "reviewer",
				NodeID:      "PRRC_node778",
			},
		},
		{
			name: "PullRequestReviewComment_NoGritzPrefix",
			event: &github.PullRequestReviewCommentEvent{
				Repo:   &github.Repository{FullName: github.Ptr("owner/repo")},
				Action: github.Ptr("created"),
				Comment: &github.PullRequestComment{
					Body:    github.Ptr("looks good"),
					HTMLURL: github.Ptr("https://github.com/owner/repo/pull/3#discussion_r800"),
					Path:    github.Ptr("main.go"),
					Line:    github.Ptr(10),
					User: &github.User{
						ID:    github.Ptr[int64](789),
						Login: github.Ptr("reviewer"),
					},
				},
				PullRequest: &github.PullRequest{
					Number:  github.Ptr(3),
					HTMLURL: github.Ptr("https://github.com/owner/repo/pull/3"),
				},
			},
			expected: []model.InputEvent{{
				Source:      "github",
				Type:        "pull_request_review_comment",
				Description: "reviewer reviewed PR #3 (main.go:10)",
				Data:        "looks good",
				URL:         "https://github.com/owner/repo/pull/3#discussion_r800",
				Attrs:       model.Attrs{"mention": nil, "repo": {"owner/repo"}, "user": {"reviewer"}},
				Details: map[string]string{
					"path": "main.go",
					"line": "10",
				},
			}},
			expectedMeta: GitHubMeta{AuthorID: 789, AuthorLogin: "reviewer"},
		},
		{
			name:     "PullRequestReviewComment_NilFields",
			event:    &github.PullRequestReviewCommentEvent{Comment: nil},
			expected: nil,
		},
		{
			name: "PullRequestReviewComment_Edited",
			event: &github.PullRequestReviewCommentEvent{
				Repo:   &github.Repository{FullName: github.Ptr("owner/repo")},
				Action: github.Ptr("edited"),
				Comment: &github.PullRequestComment{
					Body:    github.Ptr("gritz: fix this"),
					HTMLURL: github.Ptr("https://github.com/owner/repo/pull/3#discussion_r801"),
					Path:    github.Ptr("main.go"),
					Line:    github.Ptr(10),
					User: &github.User{
						ID:    github.Ptr[int64](789),
						Login: github.Ptr("reviewer"),
					},
				},
				PullRequest: &github.PullRequest{
					Number:  github.Ptr(3),
					HTMLURL: github.Ptr("https://github.com/owner/repo/pull/3"),
				},
			},
			expected: []model.InputEvent{{
				Source:      "github",
				Type:        "pull_request_review_comment",
				Description: "reviewer reviewed PR #3 (main.go:10)",
				Data:        "gritz: fix this",
				URL:         "https://github.com/owner/repo/pull/3#discussion_r801",
				Attrs:       model.Attrs{"mention": nil, "repo": {"owner/repo"}, "user": {"reviewer"}},
				Details: map[string]string{
					"path": "main.go",
					"line": "10",
				},
			}},
			expectedMeta: GitHubMeta{AuthorID: 789, AuthorLogin: "reviewer"},
		},
		{
			name: "PullRequestReviewComment_Deleted",
			event: &github.PullRequestReviewCommentEvent{
				Repo:   &github.Repository{FullName: github.Ptr("owner/repo")},
				Action: github.Ptr("deleted"),
				Comment: &github.PullRequestComment{
					Body: github.Ptr("gritz: fix this"),
					User: &github.User{
						ID:    github.Ptr[int64](789),
						Login: github.Ptr("reviewer"),
					},
				},
				PullRequest: &github.PullRequest{
					Number:  github.Ptr(3),
					HTMLURL: github.Ptr("https://github.com/owner/repo/pull/3"),
				},
			},
			expected: nil,
		},
		{
			name: "PullRequestReview_Submitted",
			event: &github.PullRequestReviewEvent{
				Action: github.Ptr("submitted"),
				Review: &github.PullRequestReview{
					NodeID:  github.Ptr("PRR_node123"),
					Body:    github.Ptr("gritz: please address comments"),
					HTMLURL: github.Ptr("https://github.com/owner/repo/pull/4#pullrequestreview-123"),
					User: &github.User{
						ID:    github.Ptr[int64](101),
						Login: github.Ptr("lead"),
					},
				},
				PullRequest: &github.PullRequest{
					Number:  github.Ptr(4),
					HTMLURL: github.Ptr("https://github.com/owner/repo/pull/4"),
				},
				Repo: &github.Repository{FullName: github.Ptr("owner/repo")},
			},
			// The reactable target is the review summary, addressed by its
			// GraphQL node ID.
			expected: []model.InputEvent{{
				Source:      "github",
				Type:        "pull_request_review",
				Description: "lead reviewed PR #4",
				Data:        "gritz: please address comments",
				URL:         "https://github.com/owner/repo/pull/4#pullrequestreview-123",
				Attrs:       model.Attrs{"mention": nil, "repo": {"owner/repo"}, "user": {"lead"}},
			}},
			expectedMeta: GitHubMeta{AuthorID: 101, AuthorLogin: "lead", NodeID: "PRR_node123"},
		},
		{
			name: "PullRequestReview_NotSubmitted",
			event: &github.PullRequestReviewEvent{
				Repo:   &github.Repository{FullName: github.Ptr("owner/repo")},
				Action: github.Ptr("edited"),
				Review: &github.PullRequestReview{
					Body: github.Ptr("gritz: something"),
					User: &github.User{
						ID:    github.Ptr[int64](101),
						Login: github.Ptr("lead"),
					},
				},
				PullRequest: &github.PullRequest{
					HTMLURL: github.Ptr("https://github.com/owner/repo/pull/4"),
				},
			},
			expected: nil,
		},
		{
			name: "PullRequestReview_NoGritzPrefix",
			event: &github.PullRequestReviewEvent{
				Repo:   &github.Repository{FullName: github.Ptr("owner/repo")},
				Action: github.Ptr("submitted"),
				Review: &github.PullRequestReview{
					Body:    github.Ptr("approved"),
					HTMLURL: github.Ptr("https://github.com/owner/repo/pull/4#pullrequestreview-200"),
					User: &github.User{
						ID:    github.Ptr[int64](101),
						Login: github.Ptr("lead"),
					},
				},
				PullRequest: &github.PullRequest{
					Number:  github.Ptr(4),
					HTMLURL: github.Ptr("https://github.com/owner/repo/pull/4"),
				},
			},
			expected: []model.InputEvent{{
				Source:      "github",
				Type:        "pull_request_review",
				Description: "lead reviewed PR #4",
				Data:        "approved",
				URL:         "https://github.com/owner/repo/pull/4#pullrequestreview-200",
				Attrs:       model.Attrs{"mention": nil, "repo": {"owner/repo"}, "user": {"lead"}},
			}},
			expectedMeta: GitHubMeta{AuthorID: 101, AuthorLogin: "lead"},
		},
		{
			name:     "PullRequestReview_NilFields",
			event:    &github.PullRequestReviewEvent{Action: nil},
			expected: nil,
		},
		{
			name:     "UnknownEventType",
			event:    &github.StarEvent{},
			expected: nil,
		},
		{
			name: "Push",
			event: &github.PushEvent{
				Ref:     github.Ptr("refs/heads/master"),
				Before:  github.Ptr("aaa"),
				After:   github.Ptr("ccc"),
				Compare: github.Ptr("https://github.com/owner/repo/compare/aaa...ccc"),
				Forced:  github.Ptr(false),
				Repo:    &github.PushEventRepository{FullName: github.Ptr("owner/repo")},
				// Paths are the union over every commit, distinct or not,
				// deduplicated and sorted.
				Commits: []*github.HeadCommit{
					{
						Added:    []string{"internal/store/sql/migrations/0042.sql"},
						Modified: []string{"go.mod", "internal/store/store.go"},
					},
					{
						Distinct: github.Ptr(false),
						Modified: []string{"internal/store/store.go"},
						Removed:  []string{"docs/old.md"},
					},
				},
				HeadCommit: &github.HeadCommit{
					Message: github.Ptr("  fix the store\n\nlonger body\n"),
					URL:     github.Ptr("https://github.com/owner/repo/commit/ccc"),
				},
				// pusher carries no user ID; the actor comes from sender.
				Pusher:       &github.CommitAuthor{Name: github.Ptr("someone-else")},
				Sender:       &github.User{ID: github.Ptr[int64](999), Login: github.Ptr("octocat")},
				Installation: &github.Installation{ID: github.Ptr[int64](42)},
			},
			expected: []model.InputEvent{{
				Source:      "github",
				Type:        "push",
				Description: "octocat pushed 2 commits to master",
				Data:        "fix the store\n\nlonger body",
				URL:         "https://github.com/owner/repo/commit/ccc",
				Attrs: model.Attrs{
					"repo":   {"owner/repo"},
					"branch": {"master"},
					"path": {
						"docs/old.md",
						"go.mod",
						"internal/store/sql/migrations/0042.sql",
						"internal/store/store.go",
					},
					"user": {"octocat"},
				},
				Details: map[string]string{
					"repo":    "owner/repo",
					"branch":  "master",
					"before":  "aaa",
					"after":   "ccc",
					"compare": "https://github.com/owner/repo/compare/aaa...ccc",
					"forced":  "false",
					"commits": "2",
				},
			}},
			expectedMeta: GitHubMeta{AuthorID: 999, AuthorLogin: "octocat", InstallationID: 42},
		},
		{
			name: "Push_OneCommitForced",
			event: &github.PushEvent{
				Ref:     github.Ptr("refs/heads/feature/x"),
				Forced:  github.Ptr(true),
				Repo:    &github.PushEventRepository{FullName: github.Ptr("owner/repo")},
				Commits: []*github.HeadCommit{{Modified: []string{"main.go"}}},
				HeadCommit: &github.HeadCommit{
					Message: github.Ptr("wip"),
					URL:     github.Ptr("https://github.com/owner/repo/commit/ddd"),
				},
				Sender: &github.User{ID: github.Ptr[int64](999), Login: github.Ptr("octocat")},
			},
			expected: []model.InputEvent{{
				Source:      "github",
				Type:        "push",
				Description: "octocat pushed 1 commit to feature/x",
				Data:        "wip",
				URL:         "https://github.com/owner/repo/commit/ddd",
				Attrs: model.Attrs{
					"repo":   {"owner/repo"},
					"branch": {"feature/x"},
					"path":   {"main.go"},
					"user":   {"octocat"},
				},
				Details: map[string]string{
					"repo":    "owner/repo",
					"branch":  "feature/x",
					"before":  "",
					"after":   "",
					"compare": "",
					"forced":  "true",
					"commits": "1",
				},
			}},
			expectedMeta: GitHubMeta{AuthorID: 999, AuthorLogin: "octocat"},
		},
		{
			// A branch created at an existing commit lists no commits.
			name: "Push_BranchCreatedNoCommits",
			event: &github.PushEvent{
				Ref:     github.Ptr("refs/heads/release"),
				After:   github.Ptr("ccc"),
				Created: github.Ptr(true),
				Compare: github.Ptr("https://github.com/owner/repo/compare/release"),
				Repo:    &github.PushEventRepository{FullName: github.Ptr("owner/repo")},
				HeadCommit: &github.HeadCommit{
					Message: github.Ptr("fix the store"),
					URL:     github.Ptr("https://github.com/owner/repo/commit/ccc"),
				},
				Sender: &github.User{ID: github.Ptr[int64](999), Login: github.Ptr("octocat")},
			},
			expected: []model.InputEvent{{
				Source:      "github",
				Type:        "push",
				Description: "octocat pushed to release",
				Data:        "fix the store",
				URL:         "https://github.com/owner/repo/commit/ccc",
				Attrs: model.Attrs{
					"repo":   {"owner/repo"},
					"branch": {"release"},
					"path":   nil,
					"user":   {"octocat"},
				},
				Details: map[string]string{
					"repo":    "owner/repo",
					"branch":  "release",
					"before":  "",
					"after":   "ccc",
					"compare": "https://github.com/owner/repo/compare/release",
					"forced":  "false",
					"commits": "0",
				},
			}},
			expectedMeta: GitHubMeta{AuthorID: 999, AuthorLogin: "octocat"},
		},
		{
			name: "Push_Tag",
			event: &github.PushEvent{
				Ref:  github.Ptr("refs/tags/v1.0.0"),
				Repo: &github.PushEventRepository{FullName: github.Ptr("owner/repo")},
				HeadCommit: &github.HeadCommit{
					URL: github.Ptr("https://github.com/owner/repo/commit/ccc"),
				},
				Sender: &github.User{ID: github.Ptr[int64](999), Login: github.Ptr("octocat")},
			},
			expected: nil,
		},
		{
			name: "Push_BranchDeleted",
			event: &github.PushEvent{
				Ref:     github.Ptr("refs/heads/feature/x"),
				Deleted: github.Ptr(true),
				Repo:    &github.PushEventRepository{FullName: github.Ptr("owner/repo")},
				Sender:  &github.User{ID: github.Ptr[int64](999), Login: github.Ptr("octocat")},
			},
			expected: nil,
		},
		{
			name: "Push_NoSender",
			event: &github.PushEvent{
				Ref:  github.Ptr("refs/heads/master"),
				Repo: &github.PushEventRepository{FullName: github.Ptr("owner/repo")},
				HeadCommit: &github.HeadCommit{
					URL: github.Ptr("https://github.com/owner/repo/commit/ccc"),
				},
			},
			expected: nil,
		},
		{
			name: "Push_NoHeadCommitURL",
			event: &github.PushEvent{
				Ref:        github.Ptr("refs/heads/master"),
				Repo:       &github.PushEventRepository{FullName: github.Ptr("owner/repo")},
				HeadCommit: &github.HeadCommit{},
				Sender:     &github.User{ID: github.Ptr[int64](999), Login: github.Ptr("octocat")},
			},
			expected: nil,
		},
		{
			name: "Push_NoRepo",
			event: &github.PushEvent{
				Ref: github.Ptr("refs/heads/master"),
				HeadCommit: &github.HeadCommit{
					URL: github.Ptr("https://github.com/owner/repo/commit/ccc"),
				},
				Sender: &github.User{ID: github.Ptr[int64](999), Login: github.Ptr("octocat")},
			},
			expected: nil,
		},
		{
			name: "WhitespacePrefix",
			event: &github.IssueCommentEvent{
				Repo:   &github.Repository{FullName: github.Ptr("owner/repo")},
				Action: github.Ptr("created"),
				Comment: &github.IssueComment{
					Body:    github.Ptr("  gritz: trimmed"),
					HTMLURL: github.Ptr("https://github.com/owner/repo/issues/1#issuecomment-602"),
					User: &github.User{
						ID:    github.Ptr[int64](123),
						Login: github.Ptr("testuser"),
					},
				},
				Issue: &github.Issue{
					Number:  github.Ptr(1),
					HTMLURL: github.Ptr("https://github.com/owner/repo/issues/1"),
				},
			},
			expected: []model.InputEvent{{
				Source:      "github",
				Type:        "issue_comment",
				Description: "testuser commented on issue #1",
				Data:        "gritz: trimmed",
				URL:         "https://github.com/owner/repo/issues/1#issuecomment-602",
				Attrs:       model.Attrs{"mention": nil, "repo": {"owner/repo"}, "user": {"testuser"}},
			}},
			expectedMeta: GitHubMeta{AuthorID: 123, AuthorLogin: "testuser"},
		},
		{
			name: "IssuesEvent_Assigned",
			event: &github.IssuesEvent{
				Action: github.Ptr("assigned"),
				Issue: &github.Issue{
					Number:  github.Ptr(7),
					NodeID:  github.Ptr("I_node7"),
					HTMLURL: github.Ptr("https://github.com/owner/repo/issues/7"),
					Body:    github.Ptr("  gritz: fix the flaky test\n"),
				},
				Assignee: &github.User{
					Login: github.Ptr("icholy-bot"),
				},
				Sender: &github.User{
					ID:    github.Ptr[int64](999),
					Login: github.Ptr("octocat"),
				},
				Repo: &github.Repository{FullName: github.Ptr("owner/repo")},
			},
			// The reactable target is the issue itself, addressed by its GraphQL
			// node ID.
			expected: []model.InputEvent{{
				Source:      "github",
				Type:        "issue_assigned",
				Description: "octocat assigned issue #7 to @icholy-bot",
				Data:        "gritz: fix the flaky test",
				URL:         "https://github.com/owner/repo/issues/7",
				Attrs:       model.Attrs{"assignee": {"icholy-bot"}, "repo": {"owner/repo"}, "user": {"octocat"}},
			}},
			expectedMeta: GitHubMeta{
				AuthorID:    999,
				AuthorLogin: "octocat",
				NodeID:      "I_node7",
			},
		},
		{
			name: "IssuesEvent_Opened",
			event: &github.IssuesEvent{
				Repo:   &github.Repository{FullName: github.Ptr("owner/repo")},
				Action: github.Ptr("opened"),
				Issue: &github.Issue{
					Number:  github.Ptr(7),
					NodeID:  github.Ptr("I_node7"),
					HTMLURL: github.Ptr("https://github.com/owner/repo/issues/7"),
					Body:    github.Ptr("  gritz: fix the flaky test\n"),
				},
				Sender: &github.User{
					ID:    github.Ptr[int64](999),
					Login: github.Ptr("octocat"),
				},
				Installation: &github.Installation{ID: github.Ptr[int64](7)},
			},
			expected: []model.InputEvent{{
				Source:      "github",
				Type:        "issue_opened",
				Description: "octocat opened issue #7",
				Data:        "gritz: fix the flaky test",
				URL:         "https://github.com/owner/repo/issues/7",
				Attrs:       model.Attrs{"repo": {"owner/repo"}, "user": {"octocat"}},
			}},
			expectedMeta: GitHubMeta{
				AuthorID:       999,
				AuthorLogin:    "octocat",
				InstallationID: 7,
				NodeID:         "I_node7",
			},
		},
		{
			name: "IssuesEvent_Closed_Completed",
			event: &github.IssuesEvent{
				Repo:   &github.Repository{FullName: github.Ptr("owner/repo")},
				Action: github.Ptr("closed"),
				Issue: &github.Issue{
					Number:      github.Ptr(8),
					NodeID:      github.Ptr("I_node8"),
					HTMLURL:     github.Ptr("https://github.com/owner/repo/issues/8"),
					Body:        github.Ptr("gritz: fix it\n"),
					State:       github.Ptr("closed"),
					StateReason: github.Ptr("completed"),
				},
				Sender: &github.User{
					ID:    github.Ptr[int64](999),
					Login: github.Ptr("octocat"),
				},
				Installation: &github.Installation{ID: github.Ptr[int64](7)},
			},
			expected: []model.InputEvent{{
				Source:      "github",
				Type:        "issue_closed",
				Description: "octocat closed issue #8 as completed",
				Data:        "gritz: fix it",
				URL:         "https://github.com/owner/repo/issues/8",
				Attrs:       model.Attrs{"state": {"completed"}, "repo": {"owner/repo"}, "user": {"octocat"}},
			}},
			expectedMeta: GitHubMeta{
				AuthorID:       999,
				AuthorLogin:    "octocat",
				InstallationID: 7,
				NodeID:         "I_node8",
			},
		},
		{
			name: "IssuesEvent_Closed_NotPlanned",
			event: &github.IssuesEvent{
				Repo:   &github.Repository{FullName: github.Ptr("owner/repo")},
				Action: github.Ptr("closed"),
				Issue: &github.Issue{
					Number:      github.Ptr(9),
					NodeID:      github.Ptr("I_node9"),
					HTMLURL:     github.Ptr("https://github.com/owner/repo/issues/9"),
					Body:        github.Ptr("gritz: fix it\n"),
					State:       github.Ptr("closed"),
					StateReason: github.Ptr("not_planned"),
				},
				Sender: &github.User{
					ID:    github.Ptr[int64](999),
					Login: github.Ptr("octocat"),
				},
				Installation: &github.Installation{ID: github.Ptr[int64](7)},
			},
			expected: []model.InputEvent{{
				Source:      "github",
				Type:        "issue_closed",
				Description: "octocat closed issue #9 as not planned",
				Data:        "gritz: fix it",
				URL:         "https://github.com/owner/repo/issues/9",
				Attrs:       model.Attrs{"state": {"not_planned"}, "repo": {"owner/repo"}, "user": {"octocat"}},
			}},
			expectedMeta: GitHubMeta{
				AuthorID:       999,
				AuthorLogin:    "octocat",
				InstallationID: 7,
				NodeID:         "I_node9",
			},
		},
		{
			name: "IssuesEvent_Closed_Duplicate",
			event: &github.IssuesEvent{
				Repo:   &github.Repository{FullName: github.Ptr("owner/repo")},
				Action: github.Ptr("closed"),
				Issue: &github.Issue{
					Number:      github.Ptr(10),
					NodeID:      github.Ptr("I_node10"),
					HTMLURL:     github.Ptr("https://github.com/owner/repo/issues/10"),
					Body:        github.Ptr("gritz: fix it\n"),
					State:       github.Ptr("closed"),
					StateReason: github.Ptr("duplicate"),
				},
				Sender: &github.User{
					ID:    github.Ptr[int64](999),
					Login: github.Ptr("octocat"),
				},
				Installation: &github.Installation{ID: github.Ptr[int64](7)},
			},
			expected: []model.InputEvent{{
				Source:      "github",
				Type:        "issue_closed",
				Description: "octocat closed issue #10 as duplicate",
				Data:        "gritz: fix it",
				URL:         "https://github.com/owner/repo/issues/10",
				Attrs:       model.Attrs{"state": {"duplicate"}, "repo": {"owner/repo"}, "user": {"octocat"}},
			}},
			expectedMeta: GitHubMeta{
				AuthorID:       999,
				AuthorLogin:    "octocat",
				InstallationID: 7,
				NodeID:         "I_node10",
			},
		},
		{
			name: "IssuesEvent_Closed_NoSender",
			event: &github.IssuesEvent{
				Repo:   &github.Repository{FullName: github.Ptr("owner/repo")},
				Action: github.Ptr("closed"),
				Issue: &github.Issue{
					Number:      github.Ptr(8),
					HTMLURL:     github.Ptr("https://github.com/owner/repo/issues/8"),
					StateReason: github.Ptr("completed"),
				},
			},
			expected: nil,
		},
		{
			name: "IssuesEvent_WrongAction",
			event: &github.IssuesEvent{
				Repo:   &github.Repository{FullName: github.Ptr("owner/repo")},
				Action: github.Ptr("reopened"),
				Issue: &github.Issue{
					Number:  github.Ptr(7),
					HTMLURL: github.Ptr("https://github.com/owner/repo/issues/7"),
				},
				Assignee: &github.User{Login: github.Ptr("icholy-bot")},
				Sender: &github.User{
					ID:    github.Ptr[int64](999),
					Login: github.Ptr("octocat"),
				},
			},
			expected: nil,
		},
		{
			name: "IssuesEvent_NoSender",
			event: &github.IssuesEvent{
				Repo:   &github.Repository{FullName: github.Ptr("owner/repo")},
				Action: github.Ptr("assigned"),
				Issue: &github.Issue{
					Number:  github.Ptr(7),
					HTMLURL: github.Ptr("https://github.com/owner/repo/issues/7"),
				},
				Assignee: &github.User{Login: github.Ptr("icholy-bot")},
			},
			expected: nil,
		},
		{
			name: "PullRequestEvent_Assigned",
			event: &github.PullRequestEvent{
				Action: github.Ptr("assigned"),
				PullRequest: &github.PullRequest{
					Number:  github.Ptr(12),
					NodeID:  github.Ptr("PR_node12"),
					HTMLURL: github.Ptr("https://github.com/owner/repo/pull/12"),
					Body:    github.Ptr("gritz: review this"),
				},
				Assignee: &github.User{
					Login: github.Ptr("icholy-bot"),
				},
				Sender: &github.User{
					ID:    github.Ptr[int64](42),
					Login: github.Ptr("alice"),
				},
				Repo: &github.Repository{FullName: github.Ptr("owner/repo")},
			},
			// The reactable target is the PR itself, addressed by its GraphQL
			// node ID.
			expected: []model.InputEvent{{
				Source:      "github",
				Type:        "pull_request_assigned",
				Description: "alice assigned PR #12 to @icholy-bot",
				Data:        "gritz: review this",
				URL:         "https://github.com/owner/repo/pull/12",
				Attrs:       model.Attrs{"assignee": {"icholy-bot"}, "repo": {"owner/repo"}, "user": {"alice"}},
			}},
			expectedMeta: GitHubMeta{
				AuthorID:    42,
				AuthorLogin: "alice",
				NodeID:      "PR_node12",
			},
		},
		{
			name: "PullRequestEvent_ReviewRequested",
			event: &github.PullRequestEvent{
				Repo:   &github.Repository{FullName: github.Ptr("owner/repo")},
				Action: github.Ptr("review_requested"),
				PullRequest: &github.PullRequest{
					Number:  github.Ptr(12),
					NodeID:  github.Ptr("PR_node12"),
					HTMLURL: github.Ptr("https://github.com/owner/repo/pull/12"),
					Body:    github.Ptr("gritz: review this\n"),
				},
				RequestedReviewer: &github.User{
					Login: github.Ptr("icholy-bot"),
				},
				Sender: &github.User{
					ID:    github.Ptr[int64](42),
					Login: github.Ptr("alice"),
				},
				Installation: &github.Installation{ID: github.Ptr[int64](7)},
			},
			expected: []model.InputEvent{{
				Source:      "github",
				Type:        "pull_request_review_requested",
				Description: "alice requested a review of PR #12 from @icholy-bot",
				Data:        "gritz: review this",
				URL:         "https://github.com/owner/repo/pull/12",
				Attrs:       model.Attrs{"reviewer": {"icholy-bot"}, "repo": {"owner/repo"}, "user": {"alice"}},
			}},
			expectedMeta: GitHubMeta{
				AuthorID:       42,
				AuthorLogin:    "alice",
				InstallationID: 7,
				NodeID:         "PR_node12",
			},
		},
		{
			// A team review request names no user to put in the reviewer attr.
			name: "PullRequestEvent_ReviewRequested_Team",
			event: &github.PullRequestEvent{
				Repo:   &github.Repository{FullName: github.Ptr("owner/repo")},
				Action: github.Ptr("review_requested"),
				PullRequest: &github.PullRequest{
					Number:  github.Ptr(12),
					HTMLURL: github.Ptr("https://github.com/owner/repo/pull/12"),
				},
				RequestedTeam: &github.Team{
					Name: github.Ptr("Reviewers"),
					Slug: github.Ptr("reviewers"),
				},
				Sender: &github.User{
					ID:    github.Ptr[int64](42),
					Login: github.Ptr("alice"),
				},
			},
			expected: nil,
		},
		{
			name: "PullRequestEvent_WrongAction",
			event: &github.PullRequestEvent{
				Repo:   &github.Repository{FullName: github.Ptr("owner/repo")},
				Action: github.Ptr("edited"),
				PullRequest: &github.PullRequest{
					Number:  github.Ptr(12),
					HTMLURL: github.Ptr("https://github.com/owner/repo/pull/12"),
				},
				Assignee: &github.User{Login: github.Ptr("icholy-bot")},
				Sender: &github.User{
					ID:    github.Ptr[int64](42),
					Login: github.Ptr("alice"),
				},
			},
			expected: nil,
		},
		{
			name: "PullRequestEvent_NoSender",
			event: &github.PullRequestEvent{
				Repo:   &github.Repository{FullName: github.Ptr("owner/repo")},
				Action: github.Ptr("assigned"),
				PullRequest: &github.PullRequest{
					Number:  github.Ptr(12),
					HTMLURL: github.Ptr("https://github.com/owner/repo/pull/12"),
				},
				Assignee: &github.User{Login: github.Ptr("icholy-bot")},
			},
			expected: nil,
		},
		{
			name: "IssuesEvent_Labeled",
			event: &github.IssuesEvent{
				Action: github.Ptr("labeled"),
				Issue: &github.Issue{
					Number:  github.Ptr(7),
					NodeID:  github.Ptr("I_node7"),
					HTMLURL: github.Ptr("https://github.com/owner/repo/issues/7"),
					Body:    github.Ptr("gritz: triage"),
				},
				Label: &github.Label{Name: github.Ptr("gritz")},
				Sender: &github.User{
					ID:    github.Ptr[int64](999),
					Login: github.Ptr("octocat"),
				},
				Repo: &github.Repository{FullName: github.Ptr("owner/repo")},
			},
			expected: []model.InputEvent{{
				Source:      "github",
				Type:        "issue_label_added",
				Description: `octocat labeled issue #7 "gritz"`,
				Data:        "gritz: triage",
				Attrs:       model.Attrs{"label": {"gritz"}, "repo": {"owner/repo"}, "user": {"octocat"}},
				URL:         "https://github.com/owner/repo/issues/7",
			}},
			expectedMeta: GitHubMeta{
				AuthorID:    999,
				AuthorLogin: "octocat",
				NodeID:      "I_node7",
			},
		},
		{
			name: "IssuesEvent_Labeled_NoLabel",
			event: &github.IssuesEvent{
				Repo:   &github.Repository{FullName: github.Ptr("owner/repo")},
				Action: github.Ptr("labeled"),
				Issue: &github.Issue{
					Number:  github.Ptr(7),
					HTMLURL: github.Ptr("https://github.com/owner/repo/issues/7"),
				},
				Sender: &github.User{
					ID:    github.Ptr[int64](999),
					Login: github.Ptr("octocat"),
				},
			},
			expected: nil,
		},
		{
			name: "PullRequestEvent_Labeled",
			event: &github.PullRequestEvent{
				Action: github.Ptr("labeled"),
				PullRequest: &github.PullRequest{
					Number:  github.Ptr(12),
					NodeID:  github.Ptr("PR_node12"),
					HTMLURL: github.Ptr("https://github.com/owner/repo/pull/12"),
					Body:    github.Ptr("Adds the thing."),
				},
				Label: &github.Label{Name: github.Ptr("needs-review")},
				Sender: &github.User{
					ID:    github.Ptr[int64](42),
					Login: github.Ptr("alice"),
				},
				Repo: &github.Repository{FullName: github.Ptr("owner/repo")},
			},
			expected: []model.InputEvent{{
				Source:      "github",
				Type:        "pull_request_label_added",
				Description: `alice labeled PR #12 "needs-review"`,
				Data:        "Adds the thing.",
				Attrs:       model.Attrs{"label": {"needs-review"}, "repo": {"owner/repo"}, "user": {"alice"}},
				URL:         "https://github.com/owner/repo/pull/12",
			}},
			expectedMeta: GitHubMeta{
				AuthorID:    42,
				AuthorLogin: "alice",
				NodeID:      "PR_node12",
			},
		},
		{
			name: "PullRequestEvent_Labeled_NoSender",
			event: &github.PullRequestEvent{
				Repo:   &github.Repository{FullName: github.Ptr("owner/repo")},
				Action: github.Ptr("labeled"),
				PullRequest: &github.PullRequest{
					Number:  github.Ptr(12),
					HTMLURL: github.Ptr("https://github.com/owner/repo/pull/12"),
				},
				Label: &github.Label{Name: github.Ptr("needs-review")},
			},
			expected: nil,
		},
		{
			name: "PullRequestEvent_Closed_Merged",
			event: &github.PullRequestEvent{
				Action: github.Ptr("closed"),
				PullRequest: &github.PullRequest{
					Number:  github.Ptr(12),
					NodeID:  github.Ptr("PR_node12"),
					HTMLURL: github.Ptr("https://github.com/owner/repo/pull/12"),
					Body:    github.Ptr("Fixes #7."),
					Merged:  github.Ptr(true),
				},
				Sender: &github.User{
					ID:    github.Ptr[int64](42),
					Login: github.Ptr("alice"),
				},
				Repo: &github.Repository{FullName: github.Ptr("owner/repo")},
			},
			expected: []model.InputEvent{{
				Source:      "github",
				Type:        "pull_request_closed",
				Description: "alice merged PR #12",
				Data:        "Fixes #7.",
				Attrs:       model.Attrs{"state": {"merged"}, "repo": {"owner/repo"}, "user": {"alice"}},
				URL:         "https://github.com/owner/repo/pull/12",
			}},
			expectedMeta: GitHubMeta{
				AuthorID:    42,
				AuthorLogin: "alice",
				NodeID:      "PR_node12",
			},
		},
		{
			name: "PullRequestEvent_Closed_NotMerged",
			event: &github.PullRequestEvent{
				Action: github.Ptr("closed"),
				PullRequest: &github.PullRequest{
					Number:  github.Ptr(12),
					NodeID:  github.Ptr("PR_node12"),
					HTMLURL: github.Ptr("https://github.com/owner/repo/pull/12"),
					Body:    github.Ptr("Fixes #7."),
					Merged:  github.Ptr(false),
				},
				Sender: &github.User{
					ID:    github.Ptr[int64](42),
					Login: github.Ptr("alice"),
				},
				Repo: &github.Repository{FullName: github.Ptr("owner/repo")},
			},
			expected: []model.InputEvent{{
				Source:      "github",
				Type:        "pull_request_closed",
				Description: "alice closed PR #12",
				Data:        "Fixes #7.",
				Attrs:       model.Attrs{"state": {"closed"}, "repo": {"owner/repo"}, "user": {"alice"}},
				URL:         "https://github.com/owner/repo/pull/12",
			}},
			expectedMeta: GitHubMeta{
				AuthorID:    42,
				AuthorLogin: "alice",
				NodeID:      "PR_node12",
			},
		},
		{
			name: "PullRequestEvent_Closed_NoSender",
			event: &github.PullRequestEvent{
				Repo:   &github.Repository{FullName: github.Ptr("owner/repo")},
				Action: github.Ptr("closed"),
				PullRequest: &github.PullRequest{
					Number:  github.Ptr(12),
					HTMLURL: github.Ptr("https://github.com/owner/repo/pull/12"),
					Merged:  github.Ptr(true),
				},
			},
			expected: nil,
		},
		{
			name: "PullRequestEvent_Synchronize",
			event: &github.PullRequestEvent{
				Action: github.Ptr("synchronize"),
				Before: github.Ptr("1111111"),
				After:  github.Ptr("2222222"),
				PullRequest: &github.PullRequest{
					Number:  github.Ptr(12),
					NodeID:  github.Ptr("PR_node12"),
					HTMLURL: github.Ptr("https://github.com/owner/repo/pull/12"),
					Body:    github.Ptr("Fixes #7."),
					Head:    &github.PullRequestBranch{Ref: github.Ptr("feature")},
				},
				Sender: &github.User{
					ID:    github.Ptr[int64](42),
					Login: github.Ptr("alice"),
				},
				Repo: &github.Repository{FullName: github.Ptr("owner/repo")},
			},
			expected: []model.InputEvent{{
				Source:      "github",
				Type:        "pull_request_push",
				Description: "alice pushed to PR #12",
				Data:        "Fixes #7.",
				URL:         "https://github.com/owner/repo/pull/12",
				Attrs:       model.Attrs{"repo": {"owner/repo"}, "branch": {"feature"}, "user": {"alice"}},
				Details: map[string]string{
					"repo":   "owner/repo",
					"branch": "feature",
					"before": "1111111",
					"after":  "2222222",
				},
			}},
			expectedMeta: GitHubMeta{
				AuthorID:    42,
				AuthorLogin: "alice",
				NodeID:      "PR_node12",
			},
		},
		{
			name: "PullRequestEvent_Synchronize_NoSender",
			event: &github.PullRequestEvent{
				Repo:   &github.Repository{FullName: github.Ptr("owner/repo")},
				Action: github.Ptr("synchronize"),
				PullRequest: &github.PullRequest{
					Number:  github.Ptr(12),
					HTMLURL: github.Ptr("https://github.com/owner/repo/pull/12"),
					Head:    &github.PullRequestBranch{Ref: github.Ptr("feature")},
				},
			},
			expected: nil,
		},
		{
			name: "PullRequestEvent_Opened",
			event: &github.PullRequestEvent{
				Action: github.Ptr("opened"),
				PullRequest: &github.PullRequest{
					Number:  github.Ptr(12),
					NodeID:  github.Ptr("PR_node12"),
					HTMLURL: github.Ptr("https://github.com/owner/repo/pull/12"),
					Body:    github.Ptr("Fixes #7."),
				},
				Sender: &github.User{
					ID:    github.Ptr[int64](42),
					Login: github.Ptr("alice"),
				},
				Repo: &github.Repository{FullName: github.Ptr("owner/repo")},
			},
			expected: []model.InputEvent{{
				Source:      "github",
				Type:        "pull_request_opened",
				Description: "alice opened PR #12",
				Data:        "Fixes #7.",
				URL:         "https://github.com/owner/repo/pull/12",
				Attrs:       model.Attrs{"repo": {"owner/repo"}, "user": {"alice"}},
			}},
			expectedMeta: GitHubMeta{
				AuthorID:    42,
				AuthorLogin: "alice",
				NodeID:      "PR_node12",
			},
		},
		{
			name: "PullRequestEvent_Opened_NoSender",
			event: &github.PullRequestEvent{
				Repo:   &github.Repository{FullName: github.Ptr("owner/repo")},
				Action: github.Ptr("opened"),
				PullRequest: &github.PullRequest{
					Number:  github.Ptr(12),
					HTMLURL: github.Ptr("https://github.com/owner/repo/pull/12"),
				},
			},
			expected: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, meta := toInputEvents(tt.event)
			assert.DeepEqual(t, got, tt.expected)
			assert.DeepEqual(t, meta, tt.expectedMeta)
		})
	}
}

// makeWebhookRequest creates an HTTP request that mimics a GitHub webhook delivery.
func makeWebhookRequest(t *testing.T, eventType string, payload any) *http.Request {
	t.Helper()
	body, err := json.Marshal(payload)
	assert.NilError(t, err)
	req := httptest.NewRequest(http.MethodPost, "/webhook/github", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-GitHub-Event", eventType)
	req.Header.Set("X-GitHub-Delivery", "test-delivery-id")
	return req
}

func TestHandleGitHubWebhookRoutesToTask(t *testing.T) {
	var ghUserID int64 = 12345
	var installationID int64 = 99
	queue := &EventsMock{
		EnqueueFunc: func(ctx context.Context, key string, events []model.InputEvent) error {
			return nil
		},
	}
	store := &StoreMock{
		GetUserByGitHubUserIDFunc: func(ctx context.Context, tx pgx.Tx, id int64) (*model.User, error) {
			if id == ghUserID {
				return &model.User{
					ID:             "user-1",
					GitHubUserID:   ghUserID,
					GitHubUsername: "testuser",
				}, nil
			}
			return nil, pgx.ErrNoRows
		},
		UpdateGitHubUsernameFunc: func(ctx context.Context, tx pgx.Tx, id int64, username string) error {
			return nil
		},
		ListOrgIDsByGitHubInstallationFunc: func(ctx context.Context, tx pgx.Tx, id int64) ([]int64, error) {
			return []int64{7}, nil
		},
		// The actor is a member of the installation's org and of another.
		ListOrgsByMemberFunc: func(ctx context.Context, tx pgx.Tx, userID string) ([]*model.Org, error) {
			return []*model.Org{{ID: 7}, {ID: 3}}, nil
		},
	}
	h := &WebhookHandler{Events: queue, Store: store}

	payload := github.IssueCommentEvent{
		Repo:         &github.Repository{FullName: github.Ptr("owner/repo")},
		Action:       github.Ptr("created"),
		Installation: &github.Installation{ID: github.Ptr(installationID)},
		Comment: &github.IssueComment{
			Body:    github.Ptr("gritz: please fix the tests"),
			HTMLURL: github.Ptr("https://github.com/owner/repo/pull/10#issuecomment-1000"),
			User: &github.User{
				ID:    github.Ptr(ghUserID),
				Login: github.Ptr("testuser"),
			},
		},
		Issue: &github.Issue{
			Number:           github.Ptr(10),
			HTMLURL:          github.Ptr("https://github.com/owner/repo/pull/10"),
			PullRequestLinks: &github.PullRequestLinks{},
		},
	}
	req := makeWebhookRequest(t, "issue_comment", payload)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	assert.Equal(t, rec.Code, http.StatusAccepted)
	assert.Equal(t, rec.Body.String(), "")

	assert.DeepEqual(t, queue.EnqueuedInputs(), []model.InputEvent{{
		Source:      "github",
		Type:        "pull_request_comment",
		Description: "testuser commented on PR #10",
		Data:        "gritz: please fix the tests",
		URL:         "https://github.com/owner/repo/pull/10#issuecomment-1000",
		Attrs:       model.Attrs{"mention": nil, "repo": {"owner/repo"}, "user": {"testuser"}},
		UserID:      "user-1",
		Orgs:        []int64{3, 7},
		Meta: GitHubMeta{
			AuthorID:       ghUserID,
			AuthorLogin:    "testuser",
			InstallationID: installationID,
		}.JSON(),
	}})

	// The installation is resolved with the event's installation id, and the
	// member orgs with the linked user.
	listCalls := store.ListOrgIDsByGitHubInstallationCalls()
	assert.DeepEqual(t, testx.ExtractField(listCalls, "InstallationID"), []int64{installationID})
	assert.DeepEqual(t, testx.ExtractField(store.ListOrgsByMemberCalls(), "UserID"), []string{"user-1"})
}

func TestHandleGitHubWebhookIgnoredEventType(t *testing.T) {
	h := &WebhookHandler{}

	payload := github.StarEvent{}
	req := makeWebhookRequest(t, "star", payload)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	assert.Equal(t, rec.Code, http.StatusOK)
	assert.Equal(t, rec.Body.String(), "ignored")
}

func TestHandleGitHubWebhookPushProcessed(t *testing.T) {
	queue := &EventsMock{
		EnqueueFunc: func(ctx context.Context, key string, events []model.InputEvent) error {
			return nil
		},
	}
	store := &StoreMock{
		GetUserByGitHubUserIDFunc: func(ctx context.Context, tx pgx.Tx, id int64) (*model.User, error) {
			return nil, pgx.ErrNoRows
		},
		ListOrgIDsByGitHubInstallationFunc: func(ctx context.Context, tx pgx.Tx, id int64) ([]int64, error) {
			return []int64{7}, nil
		},
	}
	h := &WebhookHandler{Events: queue, Store: store}

	payload := github.PushEvent{
		Ref:  github.Ptr("refs/heads/master"),
		Repo: &github.PushEventRepository{FullName: github.Ptr("owner/repo")},
		HeadCommit: &github.HeadCommit{
			Message: github.Ptr("fix"),
			URL:     github.Ptr("https://github.com/owner/repo/commit/ccc"),
		},
		Sender:       &github.User{ID: github.Ptr[int64](999), Login: github.Ptr("octocat")},
		Installation: &github.Installation{ID: github.Ptr[int64](99)},
	}
	req := makeWebhookRequest(t, "push", payload)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	assert.Equal(t, rec.Code, http.StatusAccepted)
	assert.Equal(t, rec.Body.String(), "")
	routed := queue.EnqueuedInputs()
	assert.Equal(t, len(routed), 1)
	assert.Equal(t, routed[0].Type, EventTypePush)
	assert.DeepEqual(t, routed[0].Orgs, []int64{7})
	assert.DeepEqual(t, testx.ExtractField(store.GetUserByGitHubUserIDCalls(), "GithubUserID"), []int64{999})
}

func TestHandleGitHubWebhookCheckRunCompleted(t *testing.T) {
	queue := &EventsMock{
		EnqueueFunc: func(ctx context.Context, key string, events []model.InputEvent) error {
			return nil
		},
	}
	store := &StoreMock{
		GetUserByGitHubUserIDFunc: func(ctx context.Context, tx pgx.Tx, id int64) (*model.User, error) {
			return nil, pgx.ErrNoRows
		},
		ListOrgIDsByGitHubInstallationFunc: func(ctx context.Context, tx pgx.Tx, id int64) ([]int64, error) {
			return []int64{7}, nil
		},
	}
	h := &WebhookHandler{Events: queue, Store: store}
	checkRun := func(headBranch *string) github.CheckRunEvent {
		return github.CheckRunEvent{
			Action: github.Ptr("completed"),
			CheckRun: &github.CheckRun{
				Name:       github.Ptr("test"),
				HeadSHA:    github.Ptr("abc1234def5678"),
				Status:     github.Ptr("completed"),
				Conclusion: github.Ptr("failure"),
				HTMLURL:    github.Ptr("https://github.com/owner/repo/actions/runs/11/job/22"),
				DetailsURL: github.Ptr("https://github.com/owner/repo/actions/runs/11/job/22"),
				Output: &github.CheckRunOutput{
					Title:   github.Ptr("Process completed with exit code 1."),
					Summary: github.Ptr(""),
				},
				CheckSuite: &github.CheckSuite{HeadBranch: headBranch},
				App:        &github.App{Slug: github.Ptr("github-actions")},
			},
			Repo:         &github.Repository{FullName: github.Ptr("owner/repo")},
			Sender:       &github.User{ID: github.Ptr[int64](999), Login: github.Ptr("octocat")},
			Installation: &github.Installation{ID: github.Ptr[int64](99)},
		}
	}

	// A failure on master, then the same check for a commit pushed to a fork,
	// which GitHub delivers with a null head_branch.
	for _, payload := range []github.CheckRunEvent{checkRun(github.Ptr("master")), checkRun(nil)} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, makeWebhookRequest(t, "check_run", payload))
		assert.Equal(t, rec.Code, http.StatusAccepted)
		assert.Equal(t, rec.Body.String(), "")
	}

	meta := GitHubMeta{AuthorID: 999, AuthorLogin: "octocat", InstallationID: 99}.JSON()
	assert.DeepEqual(t, queue.EnqueuedInputs(), []model.InputEvent{
		{
			Source:      "github",
			Type:        EventTypeCheckRunCompleted,
			Description: `check "test" failed on master (abc1234)`,
			Data:        "Process completed with exit code 1.",
			URL:         "https://github.com/owner/repo/actions/runs/11/job/22",
			Attrs: model.Attrs{
				"repo":       {"owner/repo"},
				"branch":     {"master"},
				"conclusion": {"failure"},
				"check":      {"test"},
				"app":        {"github-actions"},
				"user":       {"octocat"},
			},
			Details: map[string]string{
				"repo":          "owner/repo",
				"branch":        "master",
				"check":         "test",
				"conclusion":    "failure",
				"head_sha":      "abc1234def5678",
				"app":           "github-actions",
				"details_url":   "https://github.com/owner/repo/actions/runs/11/job/22",
				"check_run_url": "https://github.com/owner/repo/actions/runs/11/job/22",
			},
			Orgs: []int64{7},
			Meta: meta,
		},
		{
			Source:      "github",
			Type:        EventTypeCheckRunCompleted,
			Description: `check "test" failed (abc1234)`,
			Data:        "Process completed with exit code 1.",
			URL:         "https://github.com/owner/repo/actions/runs/11/job/22",
			Attrs: model.Attrs{
				"repo":       {"owner/repo"},
				"conclusion": {"failure"},
				"check":      {"test"},
				"app":        {"github-actions"},
				"user":       {"octocat"},
			},
			Details: map[string]string{
				"repo":          "owner/repo",
				"check":         "test",
				"conclusion":    "failure",
				"head_sha":      "abc1234def5678",
				"app":           "github-actions",
				"details_url":   "https://github.com/owner/repo/actions/runs/11/job/22",
				"check_run_url": "https://github.com/owner/repo/actions/runs/11/job/22",
			},
			Orgs: []int64{7},
			Meta: meta,
		},
	})
}

func TestHandleGitHubWebhookPullRequestCheckRunCompleted(t *testing.T) {
	queue := &EventsMock{
		EnqueueFunc: func(ctx context.Context, key string, events []model.InputEvent) error {
			return nil
		},
	}
	store := &StoreMock{
		GetUserByGitHubUserIDFunc: func(ctx context.Context, tx pgx.Tx, id int64) (*model.User, error) {
			return nil, pgx.ErrNoRows
		},
		ListOrgIDsByGitHubInstallationFunc: func(ctx context.Context, tx pgx.Tx, id int64) ([]int64, error) {
			return []int64{7}, nil
		},
	}
	h := &WebhookHandler{Events: queue, Store: store}
	pullRequest := func(number int, repoID int64) *github.PullRequest {
		return &github.PullRequest{
			Number: github.Ptr(number),
			Base:   &github.PullRequestBranch{Repo: &github.Repository{ID: github.Ptr(repoID)}},
		}
	}
	// The branch is open against master (#12) and a release branch (#13), and
	// another repository has a PR (#5) with the same head ref.
	payload := github.CheckRunEvent{
		Action: github.Ptr("completed"),
		CheckRun: &github.CheckRun{
			Name:         github.Ptr("test"),
			HeadSHA:      github.Ptr("abc1234def5678"),
			Status:       github.Ptr("completed"),
			Conclusion:   github.Ptr("failure"),
			HTMLURL:      github.Ptr("https://github.com/owner/repo/actions/runs/11/job/22"),
			DetailsURL:   github.Ptr("https://github.com/owner/repo/actions/runs/11/job/22"),
			Output:       &github.CheckRunOutput{Title: github.Ptr(""), Summary: github.Ptr("")},
			CheckSuite:   &github.CheckSuite{HeadBranch: github.Ptr("feature")},
			App:          &github.App{Slug: github.Ptr("github-actions")},
			PullRequests: []*github.PullRequest{pullRequest(12, 1), pullRequest(5, 2), pullRequest(13, 1)},
		},
		Repo: &github.Repository{
			ID:       github.Ptr[int64](1),
			FullName: github.Ptr("owner/repo"),
			HTMLURL:  github.Ptr("https://github.com/owner/repo"),
		},
		Sender:       &github.User{ID: github.Ptr[int64](999), Login: github.Ptr("octocat")},
		Installation: &github.Installation{ID: github.Ptr[int64](99)},
	}

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, makeWebhookRequest(t, "check_run", payload))
	assert.Equal(t, rec.Code, http.StatusAccepted)
	assert.Equal(t, rec.Body.String(), "")

	attrs := model.Attrs{
		"repo":       {"owner/repo"},
		"branch":     {"feature"},
		"conclusion": {"failure"},
		"check":      {"test"},
		"app":        {"github-actions"},
		"user":       {"octocat"},
	}
	details := func(pr string) map[string]string {
		d := map[string]string{
			"repo":          "owner/repo",
			"branch":        "feature",
			"check":         "test",
			"conclusion":    "failure",
			"head_sha":      "abc1234def5678",
			"app":           "github-actions",
			"details_url":   "https://github.com/owner/repo/actions/runs/11/job/22",
			"check_run_url": "https://github.com/owner/repo/actions/runs/11/job/22",
		}
		if pr != "" {
			d["pull_request"] = pr
		}
		return d
	}
	meta := GitHubMeta{AuthorID: 999, AuthorLogin: "octocat", InstallationID: 99}.JSON()
	assert.DeepEqual(t, queue.EnqueuedInputs(), []model.InputEvent{
		{
			Source:      "github",
			Type:        EventTypeCheckRunCompleted,
			Description: `check "test" failed on feature (abc1234)`,
			URL:         "https://github.com/owner/repo/actions/runs/11/job/22",
			Attrs:       attrs,
			Details:     details(""),
			Orgs:        []int64{7},
			Meta:        meta,
		},
		{
			Source:      "github",
			Type:        EventTypePullRequestCheckRunCompleted,
			Description: `check "test" failed on PR #12 (abc1234)`,
			URL:         "https://github.com/owner/repo/pull/12",
			Attrs:       attrs,
			Details:     details("12"),
			Orgs:        []int64{7},
			Meta:        meta,
		},
		{
			Source:      "github",
			Type:        EventTypePullRequestCheckRunCompleted,
			Description: `check "test" failed on PR #13 (abc1234)`,
			URL:         "https://github.com/owner/repo/pull/13",
			Attrs:       attrs,
			Details:     details("13"),
			Orgs:        []int64{7},
			Meta:        meta,
		},
	})
	assert.DeepEqual(t, testx.ExtractField(queue.EnqueueCalls(), "Key"), []string{"test-delivery-id"})
	// The delivery's actor and orgs are resolved once for all three events.
	assert.DeepEqual(t, testx.ExtractField(store.GetUserByGitHubUserIDCalls(), "GithubUserID"), []int64{999})
	assert.Equal(t, len(store.ListOrgIDsByGitHubInstallationCalls()), 1)
}

// installation "created" no longer records any state: linking is verified on
// demand against live GitHub membership, so the handler ignores it.
func TestHandleGitHubWebhookInstallationCreated(t *testing.T) {
	store := &StoreMock{}
	h := &WebhookHandler{Store: store}

	payload := github.InstallationEvent{
		Action: github.Ptr("created"),
		Installation: &github.Installation{
			ID: github.Ptr[int64](42),
			Account: &github.User{
				Login: github.Ptr("acme"),
				Type:  github.Ptr("Organization"),
			},
		},
		Sender: &github.User{
			ID: github.Ptr[int64](777),
		},
	}
	req := makeWebhookRequest(t, "installation", payload)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	assert.Equal(t, rec.Code, http.StatusOK)
	assert.Equal(t, rec.Body.String(), "ignored")
	assert.Assert(t, cmp.Len(store.ClearGitHubInstallationCalls(), 0))
}

func TestHandleGitHubWebhookInstallationDeleted(t *testing.T) {
	store := &StoreMock{
		ClearGitHubInstallationFunc: func(ctx context.Context, tx pgx.Tx, installationID int64) error {
			return nil
		},
	}
	h := &WebhookHandler{Store: store}

	payload := github.InstallationEvent{
		Action: github.Ptr("deleted"),
		Installation: &github.Installation{
			ID: github.Ptr[int64](42),
		},
	}
	req := makeWebhookRequest(t, "installation", payload)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	assert.Equal(t, rec.Code, http.StatusOK)
	assert.Equal(t, rec.Body.String(), "cleared")
	clears := store.ClearGitHubInstallationCalls()
	assert.DeepEqual(t, testx.ExtractField(clears, "InstallationID"), []int64{42})
}

func TestHandleGitHubWebhookInstallationOtherAction(t *testing.T) {
	store := &StoreMock{}
	h := &WebhookHandler{Store: store}

	payload := github.InstallationEvent{
		Action: github.Ptr("suspend"),
		Installation: &github.Installation{
			ID: github.Ptr[int64](42),
		},
	}
	req := makeWebhookRequest(t, "installation", payload)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	assert.Equal(t, rec.Code, http.StatusOK)
	assert.Equal(t, rec.Body.String(), "ignored")
	assert.Assert(t, cmp.Len(store.ClearGitHubInstallationCalls(), 0))
}

// An unlinked actor is no longer dropped: the handler leaves UserID empty and
// routes via the installation's orgs, where a Public rule can match.
func TestHandleGitHubWebhookUnlinkedActorRoutesViaInstallationOrgs(t *testing.T) {
	var installationID int64 = 55
	queue := &EventsMock{
		EnqueueFunc: func(ctx context.Context, key string, events []model.InputEvent) error {
			return nil
		},
	}
	store := &StoreMock{
		GetUserByGitHubUserIDFunc: func(ctx context.Context, tx pgx.Tx, id int64) (*model.User, error) {
			return nil, pgx.ErrNoRows
		},
		ListOrgIDsByGitHubInstallationFunc: func(ctx context.Context, tx pgx.Tx, id int64) ([]int64, error) {
			return []int64{3}, nil
		},
	}
	h := &WebhookHandler{Events: queue, Store: store}

	payload := github.IssueCommentEvent{
		Repo:         &github.Repository{FullName: github.Ptr("owner/repo")},
		Action:       github.Ptr("created"),
		Installation: &github.Installation{ID: github.Ptr(installationID)},
		Comment: &github.IssueComment{
			Body:    github.Ptr("gritz: test"),
			HTMLURL: github.Ptr("https://github.com/owner/repo/issues/1#issuecomment-2000"),
			User: &github.User{
				ID:    github.Ptr[int64](999999),
				Login: github.Ptr("unknown"),
			},
		},
		Issue: &github.Issue{
			Number:  github.Ptr(1),
			HTMLURL: github.Ptr("https://github.com/owner/repo/issues/1"),
		},
	}
	req := makeWebhookRequest(t, "issue_comment", payload)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	assert.Equal(t, rec.Code, http.StatusAccepted)
	assert.Equal(t, rec.Body.String(), "")

	// The event routes with an empty UserID and the installation's orgs, so a
	// Public rule on one of those orgs can fire.
	inputs := queue.EnqueuedInputs()
	assert.Assert(t, cmp.Len(inputs, 1))
	assert.Equal(t, inputs[0].UserID, "")
	assert.DeepEqual(t, inputs[0].Orgs, []int64{3})
}
