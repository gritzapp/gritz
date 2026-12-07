package githubserver

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/google/go-github/v88/github"
	"github.com/gritzapp/gritz/internal/model"
	"github.com/gritzapp/gritz/internal/x/githubx"
	"github.com/jackc/pgx/v5"
)

// Source is the source of the events the GitHub webhook produces.
const Source = "github"

// DeliveryHeader is the header carrying a GitHub delivery's ID, which a
// redelivery keeps.
const DeliveryHeader = "X-GitHub-Delivery"

// WebhookHandler handles incoming GitHub App webhook events: it enqueues a
// delivery's events for routing and answers 202 Accepted.
type WebhookHandler struct {
	Events        Events
	Store         Store
	WebhookSecret string
}

func (h *WebhookHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		slog.Error("failed to read webhook body", "err", err)
		http.Error(w, "failed to read body", http.StatusBadRequest)
		return
	}
	webhookEvent, err := githubx.ParseWebHook(body, r.Header, []byte(h.WebhookSecret))
	if err != nil {
		slog.Error("failed to parse GitHub webhook", "err", err)
		http.Error(w, "invalid webhook", http.StatusBadRequest)
		return
	}
	if event, ok := webhookEvent.(*github.InstallationEvent); ok {
		h.handleInstallationEvent(w, r, event)
		return
	}
	// Every event of a delivery shares its sender and installation, so meta
	// resolves the orgs and the actor once for all of them.
	inputs, meta := toInputEvents(webhookEvent)
	if len(inputs) == 0 {
		eventType := r.Header.Get("X-GitHub-Event")
		slog.Debug("ignoring GitHub webhook event", "event_type", eventType)
		fmt.Fprintf(w, "ignored")
		return
	}

	// Resolve the App installation to the orgs the event belongs to,
	// independent of the actor's membership. These gate non-member routing: a
	// Public rule on one of these orgs can fire even when the actor is unlinked.
	orgs, err := h.Store.ListOrgIDsByGitHubInstallation(r.Context(), nil, meta.InstallationID)
	if err != nil {
		slog.Error("failed to list orgs for GitHub installation", "err", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}

	// Look up the gritz user by GitHub user ID. A linked actor routes to their
	// member orgs as before; an unlinked actor keeps an empty UserID and routes
	// only via Public rules on the installation's orgs.
	var userID string
	user, err := h.Store.GetUserByGitHubUserID(r.Context(), nil, meta.AuthorID)
	switch {
	case err == nil:
		userID = user.ID
		// Update cached username if it changed.
		if meta.AuthorLogin != "" && meta.AuthorLogin != user.GitHubUsername {
			if err := h.Store.UpdateGitHubUsername(r.Context(), nil, user.GitHubUserID, meta.AuthorLogin); err != nil {
				slog.Warn("failed to update GitHub username", "err", err)
			}
		}
	case errors.Is(err, pgx.ErrNoRows):
		slog.Info("no linked GitHub account; routing via installation orgs", "github_user_id", meta.AuthorID)
	default:
		slog.Error("failed to look up GitHub account", "err", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}

	// A delivery's events can be about different resources (a check run and
	// the PRs it ran for), so each is enqueued on its own, keyed by the
	// delivery and its index: a redelivery is routed once, and its other
	// events aren't taken for duplicates of the first.
	delivery := r.Header.Get(DeliveryHeader)
	for i, input := range inputs {
		input.Orgs = orgs
		input.UserID = userID
		input.Meta = meta.JSON()
		var key string
		if delivery != "" {
			key = fmt.Sprintf("%s/%d", delivery, i)
		}
		if err := h.Events.Enqueue(r.Context(), key, []model.InputEvent{input}); err != nil {
			slog.Error("failed to enqueue event", "err", err)
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		slog.Info("GitHub webhook enqueued", "url", input.URL, "type", input.Type)
	}
	w.WriteHeader(http.StatusAccepted)
}

// handleInstallationEvent reacts only to App uninstalls. Linking is now
// verified on demand against live GitHub membership (see
// Server.VerifyInstallationAccess), so the App no longer records a pending row
// on "created"; routing is author-keyed and needs no installation bookkeeping
// either. The only remaining bookkeeping is clearing the stored installation id
// across every org sharing it when the App is uninstalled, so Settings stops
// showing "Installed" and reactions stop minting tokens against a dead install.
func (h *WebhookHandler) handleInstallationEvent(w http.ResponseWriter, r *http.Request, event *github.InstallationEvent) {
	installationID := event.GetInstallation().GetID()
	action := event.GetAction()
	if action != "deleted" {
		slog.Info("github installation event", "action", action, "installation_id", installationID)
		fmt.Fprintf(w, "ignored")
		return
	}
	if err := h.Store.ClearGitHubInstallation(r.Context(), nil, installationID); err != nil {
		slog.Error("failed to clear github installation", "err", err, "installation_id", installationID)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	slog.Info("github installation cleared", "installation_id", installationID)
	fmt.Fprintf(w, "cleared")
}

// GitHubMeta is a delivery's GitHub-native identity, which the router does not
// interpret. The handler resolves the author and the installation's orgs from
// it; the event's Meta carries its JSON, the installation and the node, for
// the reaction.
type GitHubMeta struct {
	AuthorID    int64  `json:"-"`
	AuthorLogin string `json:"-"`

	// InstallationID is the GitHub App installation the event was delivered
	// through. The handler resolves it to the orgs the event belongs to
	// (model.InputEvent.Orgs) so non-member actors can route via Public
	// rules on those orgs.
	InstallationID int64 `json:"installation_id,omitempty"`

	// NodeID is the GraphQL global node ID of this event's reactable target: the
	// comment for issue_comment, pull_request_comment and
	// pull_request_review_comment events, the review summary for
	// pull_request_review events, and the issue/PR for issue_opened,
	// issue_closed, issue_assigned, pull_request_assigned,
	// pull_request_review_requested, pull_request_push, issue_label_added and
	// pull_request_label_added events. All reactions go through the GraphQL addReaction mutation, which
	// accepts any reactable node uniformly, so this single ID is all react needs
	// regardless of event type.
	// It is empty when the event has no reactable target.
	NodeID string `json:"node_id,omitempty"`
}

// JSON encodes m for model.InputEvent.Meta.
func (m GitHubMeta) JSON() json.RawMessage {
	b, err := json.Marshal(m)
	if err != nil {
		panic(fmt.Sprintf("githubserver: encode GitHubMeta: %v", err))
	}
	return b
}

// Event-type strings set on model.InputEvent.Type by toInputEvents. They
// form a contract between the extractor (producer) and any consumer that
// dispatches on InputEvent.Type.
const (
	EventTypeIssueComment               = "issue_comment"
	EventTypePullRequestComment         = "pull_request_comment"
	EventTypePullRequestReviewComment   = "pull_request_review_comment"
	EventTypePullRequestReview          = "pull_request_review"
	EventTypeIssueOpened                = "issue_opened"
	EventTypeIssueClosed                = "issue_closed"
	EventTypeIssueAssigned              = "issue_assigned"
	EventTypePullRequestAssigned        = "pull_request_assigned"
	EventTypePullRequestReviewRequested = "pull_request_review_requested"
	EventTypePullRequestOpened          = "pull_request_opened"
	EventTypePullRequestClosed          = "pull_request_closed"
	EventTypePullRequestPush            = "pull_request_push"
	EventTypeIssueLabelAdded            = "issue_label_added"
	EventTypePullRequestLabelAdded      = "pull_request_label_added"
	EventTypePush                       = "push"
	EventTypeCheckRunCompleted          = "check_run_completed"
	// EventTypePullRequestCheckRunCompleted is a completed check run keyed by
	// one of the PRs it ran for, so it routes to the tasks subscribed to that PR.
	EventTypePullRequestCheckRunCompleted = "pull_request_check_run_completed"
)

// toInputEvents extracts the routable events from a webhook payload. Every
// event of a delivery shares its sender and installation, which are returned
// once as meta for the caller to resolve and set on each event's Meta. It returns no events
// for payloads that should be ignored.
func toInputEvents(webhookEvent any) ([]model.InputEvent, GitHubMeta) {
	switch event := webhookEvent.(type) {
	case *github.IssueCommentEvent:
		if action := event.GetAction(); action != "created" && action != "edited" {
			return nil, GitHubMeta{}
		}
		if event.Comment == nil || event.Issue == nil ||
			event.Comment.Body == nil || event.Comment.HTMLURL == nil ||
			event.Comment.User == nil || event.Comment.User.ID == nil ||
			event.Repo == nil || event.Repo.FullName == nil {
			return nil, GitHubMeta{}
		}
		body := strings.TrimSpace(*event.Comment.Body)
		login := event.Comment.User.GetLogin()
		number := event.Issue.GetNumber()
		// GitHub sends comments on a PR's conversation as issue comments too.
		typ, description := EventTypeIssueComment, fmt.Sprintf("%s commented on issue #%d", login, number)
		if event.Issue.IsPullRequest() {
			typ, description = EventTypePullRequestComment, fmt.Sprintf("%s commented on PR #%d", login, number)
		}
		return []model.InputEvent{{
			Source:      "github",
			Type:        typ,
			Description: description,
			Data:        body,
			// The expressive trigger URL is the comment itself; the router
			// derives the parent routing key from it via model.RoutingKey.
			URL:   *event.Comment.HTMLURL,
			Attrs: model.Attrs{"mention": githubx.Mentions(body), "repo": {*event.Repo.FullName}, "user": {login}},
		}}, GitHubMeta{
			AuthorID:       *event.Comment.User.ID,
			AuthorLogin:    login,
			InstallationID: event.GetInstallation().GetID(),
			NodeID:         event.GetComment().GetNodeID(),
		}

	case *github.PullRequestReviewCommentEvent:
		if action := event.GetAction(); action != "created" && action != "edited" {
			return nil, GitHubMeta{}
		}
		if event.Comment == nil || event.PullRequest == nil ||
			event.Comment.Body == nil || event.Comment.HTMLURL == nil ||
			event.Comment.User == nil || event.Comment.User.ID == nil ||
			event.Repo == nil || event.Repo.FullName == nil {
			return nil, GitHubMeta{}
		}
		body := strings.TrimSpace(*event.Comment.Body)
		login := event.Comment.User.GetLogin()
		number := event.PullRequest.GetNumber()

		// Carry the comment's code location into the persisted payload so the
		// agent and UI see the anchored file/line and diff without a GitHub API
		// round trip. line/start_line are capture-time hints; diff_hunk is the
		// durable anchor (see
		// docs/src/content/docs/proposals/implemented/pr-review-comment-code-location.md).
		c := event.Comment
		// GitHub sends a null line for comments on an outdated diff; fall back to
		// original_line, which still points at the reviewed commit. This records
		// no freshness claim about the number (see the proposal).
		line := cmp.Or(c.GetLine(), c.GetOriginalLine())
		details := map[string]string{
			"path": c.GetPath(),
			"line": strconv.Itoa(line),
		}
		if s := c.GetStartLine(); s != 0 {
			details["start_line"] = strconv.Itoa(s)
		}
		if s := c.GetSide(); s != "" {
			details["side"] = s
		}
		if h := c.GetDiffHunk(); h != "" {
			details["diff_hunk"] = h
		}

		// Fold path:line into the description so even the timeline row and the
		// data channel read better before any UI change lands.
		description := fmt.Sprintf("%s reviewed PR #%d", login, number)
		if path := c.GetPath(); path != "" {
			description = fmt.Sprintf("%s reviewed PR #%d (%s:%d)", login, number, path, line)
		}
		return []model.InputEvent{{
			Source:      "github",
			Type:        EventTypePullRequestReviewComment,
			Description: description,
			Data:        body,
			Details:     details,
			// The expressive trigger URL is the review comment itself; the
			// router derives the parent PR routing key via model.RoutingKey.
			URL:   *event.Comment.HTMLURL,
			Attrs: model.Attrs{"mention": githubx.Mentions(body), "repo": {*event.Repo.FullName}, "user": {login}},
		}}, GitHubMeta{
			AuthorID:       *event.Comment.User.ID,
			AuthorLogin:    login,
			InstallationID: event.GetInstallation().GetID(),
			NodeID:         event.GetComment().GetNodeID(),
		}

	case *github.PullRequestReviewEvent:
		if event.Action == nil || *event.Action != "submitted" ||
			event.Review == nil || event.PullRequest == nil ||
			event.Review.Body == nil || event.Review.HTMLURL == nil ||
			event.Review.User == nil || event.Review.User.ID == nil ||
			event.Repo == nil || event.Repo.FullName == nil {
			return nil, GitHubMeta{}
		}
		body := strings.TrimSpace(*event.Review.Body)
		login := event.Review.User.GetLogin()
		number := event.PullRequest.GetNumber()
		return []model.InputEvent{{
			Source:      "github",
			Type:        EventTypePullRequestReview,
			Description: fmt.Sprintf("%s reviewed PR #%d", login, number),
			Data:        body,
			// The expressive trigger URL is the review itself; the router
			// derives the parent PR routing key via model.RoutingKey.
			URL:   *event.Review.HTMLURL,
			Attrs: model.Attrs{"mention": githubx.Mentions(body), "repo": {*event.Repo.FullName}, "user": {login}},
		}}, GitHubMeta{
			AuthorID:       *event.Review.User.ID,
			AuthorLogin:    login,
			InstallationID: event.GetInstallation().GetID(),
			NodeID:         event.GetReview().GetNodeID(),
		}

	case *github.IssuesEvent:
		// GitHub delivers "issues" webhooks for issues only; pull request
		// activity arrives as "pull_request" deliveries.
		switch event.GetAction() {
		case "opened":
			if event.Issue == nil || event.Issue.HTMLURL == nil ||
				event.Repo == nil || event.Repo.FullName == nil ||
				event.Sender == nil || event.Sender.ID == nil {
				return nil, GitHubMeta{}
			}
			senderLogin := event.Sender.GetLogin()
			number := event.Issue.GetNumber()
			return []model.InputEvent{{
				Source:      "github",
				Type:        EventTypeIssueOpened,
				Description: fmt.Sprintf("%s opened issue #%d", senderLogin, number),
				Data:        strings.TrimSpace(event.Issue.GetBody()),
				URL:         *event.Issue.HTMLURL,
				Attrs:       model.Attrs{"repo": {*event.Repo.FullName}, "user": {senderLogin}},
			}}, GitHubMeta{
				AuthorID:       *event.Sender.ID,
				AuthorLogin:    senderLogin,
				InstallationID: event.GetInstallation().GetID(),
				NodeID:         event.GetIssue().GetNodeID(),
			}
		case "closed":
			if event.Issue == nil || event.Issue.HTMLURL == nil ||
				event.Repo == nil || event.Repo.FullName == nil ||
				event.Sender == nil || event.Sender.ID == nil {
				return nil, GitHubMeta{}
			}
			senderLogin := event.Sender.GetLogin()
			number := event.Issue.GetNumber()
			// The "state" attr carries GitHub's state_reason as sent
			// ("completed", "not_planned", "duplicate"), so a trigger can
			// target one outcome.
			reason := event.Issue.GetStateReason()
			description := fmt.Sprintf("%s closed issue #%d", senderLogin, number)
			attrs := model.Attrs{"repo": {*event.Repo.FullName}, "user": {senderLogin}}
			if reason != "" {
				description += " as " + strings.ReplaceAll(reason, "_", " ")
				attrs["state"] = []string{reason}
			}
			return []model.InputEvent{{
				Source:      "github",
				Type:        EventTypeIssueClosed,
				Description: description,
				Data:        strings.TrimSpace(event.Issue.GetBody()),
				URL:         *event.Issue.HTMLURL,
				Attrs:       attrs,
			}}, GitHubMeta{
				AuthorID:       *event.Sender.ID,
				AuthorLogin:    senderLogin,
				InstallationID: event.GetInstallation().GetID(),
				NodeID:         event.GetIssue().GetNodeID(),
			}
		case "assigned":
			if event.Issue == nil || event.Issue.HTMLURL == nil ||
				event.Assignee == nil || event.Assignee.Login == nil ||
				event.Repo == nil || event.Repo.FullName == nil ||
				event.Sender == nil || event.Sender.ID == nil {
				return nil, GitHubMeta{}
			}
			senderLogin := event.Sender.GetLogin()
			assigneeLogin := event.Assignee.GetLogin()
			number := event.Issue.GetNumber()
			return []model.InputEvent{{
				Source:      "github",
				Type:        EventTypeIssueAssigned,
				Description: fmt.Sprintf("%s assigned issue #%d to @%s", senderLogin, number, assigneeLogin),
				Data:        strings.TrimSpace(event.Issue.GetBody()),
				URL:         *event.Issue.HTMLURL,
				Attrs:       model.Attrs{"assignee": {assigneeLogin}, "repo": {*event.Repo.FullName}, "user": {senderLogin}},
			}}, GitHubMeta{
				AuthorID:       *event.Sender.ID,
				AuthorLogin:    senderLogin,
				InstallationID: event.GetInstallation().GetID(),
				NodeID:         event.GetIssue().GetNodeID(),
			}
		case "labeled":
			if event.Issue == nil || event.Issue.HTMLURL == nil ||
				event.Label == nil || event.Label.Name == nil ||
				event.Repo == nil || event.Repo.FullName == nil ||
				event.Sender == nil || event.Sender.ID == nil {
				return nil, GitHubMeta{}
			}
			senderLogin := event.Sender.GetLogin()
			label := event.Label.GetName()
			number := event.Issue.GetNumber()
			// GitHub fires a separate "labeled" delivery per label, so the "label"
			// attr carries the single added label for a label condition to match.
			return []model.InputEvent{{
				Source:      "github",
				Type:        EventTypeIssueLabelAdded,
				Description: fmt.Sprintf("%s labeled issue #%d %q", senderLogin, number, label),
				Data:        strings.TrimSpace(event.Issue.GetBody()),
				Attrs:       model.Attrs{"label": {label}, "repo": {*event.Repo.FullName}, "user": {senderLogin}},
				URL:         *event.Issue.HTMLURL,
			}}, GitHubMeta{
				AuthorID:       *event.Sender.ID,
				AuthorLogin:    senderLogin,
				InstallationID: event.GetInstallation().GetID(),
				NodeID:         event.GetIssue().GetNodeID(),
			}
		}
		return nil, GitHubMeta{}

	case *github.PullRequestEvent:
		switch event.GetAction() {
		case "opened":
			if event.PullRequest == nil || event.PullRequest.HTMLURL == nil ||
				event.Repo == nil || event.Repo.FullName == nil ||
				event.Sender == nil || event.Sender.ID == nil {
				return nil, GitHubMeta{}
			}
			senderLogin := event.Sender.GetLogin()
			number := event.PullRequest.GetNumber()
			return []model.InputEvent{{
				Source:      "github",
				Type:        EventTypePullRequestOpened,
				Description: fmt.Sprintf("%s opened PR #%d", senderLogin, number),
				Data:        strings.TrimSpace(event.PullRequest.GetBody()),
				Attrs:       model.Attrs{"repo": {*event.Repo.FullName}, "user": {senderLogin}},
				// model.RoutingKey reduces this PR URL to the canonical /pull/N,
				// matching the link the agent created when it opened the PR.
				URL: *event.PullRequest.HTMLURL,
			}}, GitHubMeta{
				AuthorID:       *event.Sender.ID,
				AuthorLogin:    senderLogin,
				InstallationID: event.GetInstallation().GetID(),
				NodeID:         event.GetPullRequest().GetNodeID(),
			}
		case "assigned":
			if event.PullRequest == nil || event.PullRequest.HTMLURL == nil ||
				event.Assignee == nil || event.Assignee.Login == nil ||
				event.Repo == nil || event.Repo.FullName == nil ||
				event.Sender == nil || event.Sender.ID == nil {
				return nil, GitHubMeta{}
			}
			senderLogin := event.Sender.GetLogin()
			assigneeLogin := event.Assignee.GetLogin()
			number := event.PullRequest.GetNumber()
			return []model.InputEvent{{
				Source:      "github",
				Type:        EventTypePullRequestAssigned,
				Description: fmt.Sprintf("%s assigned PR #%d to @%s", senderLogin, number, assigneeLogin),
				Data:        strings.TrimSpace(event.PullRequest.GetBody()),
				URL:         *event.PullRequest.HTMLURL,
				Attrs:       model.Attrs{"assignee": {assigneeLogin}, "repo": {*event.Repo.FullName}, "user": {senderLogin}},
			}}, GitHubMeta{
				AuthorID:       *event.Sender.ID,
				AuthorLogin:    senderLogin,
				InstallationID: event.GetInstallation().GetID(),
				NodeID:         event.GetPullRequest().GetNodeID(),
			}
		case "review_requested":
			// GitHub fires a separate delivery per requested reviewer. A team
			// request carries requested_team instead of requested_reviewer; it is
			// dropped, since the "reviewer" attr is a username and a team slug in
			// it could match a trigger meant for a user of the same name.
			if event.PullRequest == nil || event.PullRequest.HTMLURL == nil ||
				event.RequestedReviewer == nil || event.RequestedReviewer.Login == nil ||
				event.Repo == nil || event.Repo.FullName == nil ||
				event.Sender == nil || event.Sender.ID == nil {
				return nil, GitHubMeta{}
			}
			senderLogin := event.Sender.GetLogin()
			reviewerLogin := event.RequestedReviewer.GetLogin()
			number := event.PullRequest.GetNumber()
			return []model.InputEvent{{
				Source:      "github",
				Type:        EventTypePullRequestReviewRequested,
				Description: fmt.Sprintf("%s requested a review of PR #%d from @%s", senderLogin, number, reviewerLogin),
				Data:        strings.TrimSpace(event.PullRequest.GetBody()),
				URL:         *event.PullRequest.HTMLURL,
				Attrs:       model.Attrs{"reviewer": {reviewerLogin}, "repo": {*event.Repo.FullName}, "user": {senderLogin}},
			}}, GitHubMeta{
				AuthorID:       *event.Sender.ID,
				AuthorLogin:    senderLogin,
				InstallationID: event.GetInstallation().GetID(),
				NodeID:         event.GetPullRequest().GetNodeID(),
			}
		case "labeled":
			if event.PullRequest == nil || event.PullRequest.HTMLURL == nil ||
				event.Label == nil || event.Label.Name == nil ||
				event.Repo == nil || event.Repo.FullName == nil ||
				event.Sender == nil || event.Sender.ID == nil {
				return nil, GitHubMeta{}
			}
			senderLogin := event.Sender.GetLogin()
			label := event.Label.GetName()
			number := event.PullRequest.GetNumber()
			// GitHub fires a separate "labeled" delivery per label, so the "label"
			// attr carries the single added label for a label condition to match.
			return []model.InputEvent{{
				Source:      "github",
				Type:        EventTypePullRequestLabelAdded,
				Description: fmt.Sprintf("%s labeled PR #%d %q", senderLogin, number, label),
				Data:        strings.TrimSpace(event.PullRequest.GetBody()),
				Attrs:       model.Attrs{"label": {label}, "repo": {*event.Repo.FullName}, "user": {senderLogin}},
				URL:         *event.PullRequest.HTMLURL,
			}}, GitHubMeta{
				AuthorID:       *event.Sender.ID,
				AuthorLogin:    senderLogin,
				InstallationID: event.GetInstallation().GetID(),
				NodeID:         event.GetPullRequest().GetNodeID(),
			}
		case "synchronize":
			if event.PullRequest == nil || event.PullRequest.HTMLURL == nil ||
				event.PullRequest.Head == nil || event.PullRequest.Head.Ref == nil ||
				event.Repo == nil || event.Repo.FullName == nil ||
				event.Sender == nil || event.Sender.ID == nil {
				return nil, GitHubMeta{}
			}
			senderLogin := event.Sender.GetLogin()
			number := event.PullRequest.GetNumber()
			repo := *event.Repo.FullName
			branch := *event.PullRequest.Head.Ref
			return []model.InputEvent{{
				Source:      "github",
				Type:        EventTypePullRequestPush,
				Description: fmt.Sprintf("%s pushed to PR #%d", senderLogin, number),
				Data:        strings.TrimSpace(event.PullRequest.GetBody()),
				Attrs:       model.Attrs{"repo": {repo}, "branch": {branch}, "user": {senderLogin}},
				// model.RoutingKey reduces this PR URL to the canonical /pull/N,
				// matching the link the agent created when it opened the PR.
				URL: *event.PullRequest.HTMLURL,
				// The agent diffs before..after for what was pushed.
				Details: map[string]string{
					"repo":   repo,
					"branch": branch,
					"before": event.GetBefore(),
					"after":  event.GetAfter(),
				},
			}}, GitHubMeta{
				AuthorID:       *event.Sender.ID,
				AuthorLogin:    senderLogin,
				InstallationID: event.GetInstallation().GetID(),
				NodeID:         event.GetPullRequest().GetNodeID(),
			}
		case "closed":
			if event.PullRequest == nil || event.PullRequest.HTMLURL == nil ||
				event.Repo == nil || event.Repo.FullName == nil ||
				event.Sender == nil || event.Sender.ID == nil {
				return nil, GitHubMeta{}
			}
			senderLogin := event.Sender.GetLogin()
			number := event.PullRequest.GetNumber()
			// GitHub fires "closed" for both merges and plain closes; the
			// "state" attr carries which, so a trigger can target merges.
			state := "closed"
			if event.PullRequest.GetMerged() {
				state = "merged"
			}
			return []model.InputEvent{{
				Source:      "github",
				Type:        EventTypePullRequestClosed,
				Description: fmt.Sprintf("%s %s PR #%d", senderLogin, state, number),
				Data:        strings.TrimSpace(event.PullRequest.GetBody()),
				Attrs:       model.Attrs{"state": {state}, "repo": {*event.Repo.FullName}, "user": {senderLogin}},
				// model.RoutingKey reduces this PR URL to the canonical /pull/N,
				// matching the link the agent created when it opened the PR.
				URL: *event.PullRequest.HTMLURL,
			}}, GitHubMeta{
				AuthorID:       *event.Sender.ID,
				AuthorLogin:    senderLogin,
				InstallationID: event.GetInstallation().GetID(),
				NodeID:         event.GetPullRequest().GetNodeID(),
			}
		}
		return nil, GitHubMeta{}

	case *github.PushEvent:
		branch, ok := strings.CutPrefix(event.GetRef(), "refs/heads/")
		if !ok || event.GetDeleted() ||
			event.HeadCommit == nil || event.HeadCommit.URL == nil ||
			event.Repo == nil || event.Repo.FullName == nil ||
			event.Sender == nil || event.Sender.ID == nil {
			return nil, GitHubMeta{} // tag push, branch deletion, or malformed payload
		}
		senderLogin := event.Sender.GetLogin()
		repo := *event.Repo.FullName
		// path covers every commit in the push, distinct or not: a commit
		// already on another branch is still new to this one. The agent diffs
		// before..after for the full list, so the paths aren't persisted.
		var paths []string
		for _, c := range event.Commits {
			paths = append(paths, c.Added...)
			paths = append(paths, c.Modified...)
			paths = append(paths, c.Removed...)
		}
		slices.Sort(paths)
		paths = slices.Compact(paths)
		description := fmt.Sprintf("%s pushed to %s", senderLogin, branch)
		switch n := len(event.Commits); n {
		case 0:
			// A branch created at an existing commit.
		case 1:
			description = fmt.Sprintf("%s pushed 1 commit to %s", senderLogin, branch)
		default:
			description = fmt.Sprintf("%s pushed %d commits to %s", senderLogin, n, branch)
		}
		return []model.InputEvent{{
			Source:      "github",
			Type:        EventTypePush,
			Description: description,
			Data:        strings.TrimSpace(event.HeadCommit.GetMessage()),
			// The head commit URL is unique per tip and stable across
			// redeliveries, unlike the compare URL, which is just
			// .../compare/<branch> for a branch creation and so repeats when a
			// branch is deleted and recreated.
			URL: *event.HeadCommit.URL,
			Attrs: model.Attrs{
				"repo":   {repo},
				"branch": {branch},
				"path":   paths,
				"user":   {senderLogin},
			},
			Details: map[string]string{
				"repo":    repo,
				"branch":  branch,
				"before":  event.GetBefore(),
				"after":   event.GetAfter(),
				"compare": event.GetCompare(),
				"forced":  strconv.FormatBool(event.GetForced()),
				"commits": strconv.Itoa(len(event.Commits)),
			},
		}}, GitHubMeta{
			AuthorID:       *event.Sender.ID,
			AuthorLogin:    senderLogin,
			InstallationID: event.GetInstallation().GetID(),
			// A push has no reactable node.
		}

	case *github.CheckRunEvent:
		if event.GetAction() != "completed" ||
			event.CheckRun == nil || event.CheckRun.HTMLURL == nil ||
			event.Repo == nil || event.Repo.FullName == nil ||
			event.Sender == nil || event.Sender.ID == nil {
			return nil, GitHubMeta{}
		}
		run := event.CheckRun
		senderLogin := event.Sender.GetLogin()
		repo := *event.Repo.FullName
		check := run.GetName()
		conclusion := run.GetConclusion()
		app := run.GetApp().GetSlug()
		sha := run.GetHeadSHA()
		attrs := model.Attrs{
			"repo":       {repo},
			"conclusion": {conclusion},
			"check":      {check},
			"app":        {app},
			"user":       {senderLogin},
		}
		details := map[string]string{
			"repo":          repo,
			"check":         check,
			"conclusion":    conclusion,
			"head_sha":      sha,
			"app":           app,
			"details_url":   run.GetDetailsURL(),
			"check_run_url": *run.HTMLURL,
		}
		// GitHub sends a null head_branch for a commit pushed to a fork, so
		// such a run carries no branch and a branch condition can't match it.
		var on string
		if branch := run.GetCheckSuite().GetHeadBranch(); branch != "" {
			attrs["branch"] = []string{branch}
			details["branch"] = branch
			on = " on " + branch
		}
		output := run.GetOutput()
		data := strings.TrimSpace(output.GetTitle() + "\n\n" + output.GetSummary())
		outcome := checkRunOutcome(conclusion)
		events := []model.InputEvent{{
			Source:      "github",
			Type:        EventTypeCheckRunCompleted,
			Description: fmt.Sprintf("check %q %s%s (%.7s)", check, outcome, on, sha),
			Data:        data,
			// For Actions this is the job: .../actions/runs/R/job/J.
			URL:     *run.HTMLURL,
			Attrs:   attrs,
			Details: details,
		}}
		// One PR variant per open PR whose head is the run's commit. GitHub
		// can also list PRs of other repositories that share the head ref;
		// their number means nothing under this repository's URL, so skip them.
		for _, pr := range run.PullRequests {
			if pr.GetBase().GetRepo().GetID() != event.Repo.GetID() {
				continue
			}
			number := pr.GetNumber()
			prDetails := maps.Clone(details)
			prDetails["pull_request"] = strconv.Itoa(number)
			events = append(events, model.InputEvent{
				Source:      "github",
				Type:        EventTypePullRequestCheckRunCompleted,
				Description: fmt.Sprintf("check %q %s on PR #%d (%.7s)", check, outcome, number, sha),
				Data:        data,
				// The PR's web URL, the routing key of the link the agent
				// created when it opened the PR.
				URL:     fmt.Sprintf("%s/pull/%d", event.Repo.GetHTMLURL(), number),
				Attrs:   attrs,
				Details: prDetails,
			})
		}
		return events, GitHubMeta{
			AuthorID:       *event.Sender.ID,
			AuthorLogin:    senderLogin,
			InstallationID: event.GetInstallation().GetID(),
			// A check run has no reactable node.
		}
	}

	return nil, GitHubMeta{}
}

// checkRunOutcome phrases a check run's conclusion as a past-tense verb for
// its event description, falling back to "completed (<conclusion>)".
func checkRunOutcome(conclusion string) string {
	switch conclusion {
	case "success":
		return "succeeded"
	case "failure":
		return "failed"
	case "cancelled":
		return "was cancelled"
	case "timed_out":
		return "timed out"
	case "skipped":
		return "was skipped"
	case "startup_failure":
		return "failed to start"
	}
	return fmt.Sprintf("completed (%s)", conclusion)
}
