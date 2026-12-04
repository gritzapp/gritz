package atlassianserver

import (
	"database/sql"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/gritzapp/gritz/internal/server/eventrouter"
	"github.com/gritzapp/gritz/internal/x/atlassian"
)

// WebhookHandler handles incoming Atlassian (Jira) webhook events.
type WebhookHandler struct {
	Router Router
	Store  Store
}

func (h *WebhookHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// Extract org ID from query parameter
	orgIDStr := r.URL.Query().Get("org")
	if orgIDStr == "" {
		http.Error(w, "missing org query parameter", http.StatusBadRequest)
		return
	}
	orgID, err := strconv.ParseInt(orgIDStr, 10, 64)
	if err != nil {
		http.Error(w, "invalid org query parameter", http.StatusBadRequest)
		return
	}

	// Look up the org's webhook secret. A missing or archived org has none.
	secret, err := h.Store.GetOrgAtlassianWebhookSecret(r.Context(), nil, orgID)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		slog.Error("failed to get Atlassian webhook secret", "org_id", orgID, "err", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	if secret == "" {
		slog.Warn("no Atlassian webhook secret configured", "org_id", orgID)
		http.Error(w, "webhook not configured", http.StatusForbidden)
		return
	}

	body, err := io.ReadAll(r.Body)
	if err != nil {
		slog.Error("failed to read webhook body", "err", err)
		http.Error(w, "failed to read body", http.StatusBadRequest)
		return
	}

	// Verify HMAC-SHA256 signature
	if err := atlassian.VerifyWebhook(body, r.Header.Get("X-Hub-Signature"), secret); err != nil {
		slog.Error("failed to verify Atlassian webhook signature", "err", err)
		http.Error(w, "invalid signature", http.StatusForbidden)
		return
	}

	// Parse and extract the events. No events means the webhook should be
	// ignored.
	inputs, meta, err := toInputEvents(body)
	if err != nil {
		slog.Error("failed to parse Atlassian webhook payload", "err", err)
		http.Error(w, "invalid payload", http.StatusBadRequest)
		return
	}
	if len(inputs) == 0 {
		slog.Debug("ignoring Atlassian webhook event")
		fmt.Fprintf(w, "ignored")
		return
	}
	// Look up the gritz user by Atlassian account ID. A linked actor routes to
	// their member orgs as before; an unlinked actor keeps an empty UserID and
	// routes only via Public rules on Orgs.
	var userID string
	user, err := h.Store.GetUserByAtlassianAccountID(r.Context(), nil, meta.AuthorAccountID)
	switch {
	case err == nil:
		userID = user.ID
	case errors.Is(err, sql.ErrNoRows):
		slog.Info("no linked Atlassian account; routing via org", "atlassian_account_id", meta.AuthorAccountID, "org_id", orgID)
	default:
		slog.Error("failed to look up Atlassian account", "err", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}

	for _, input := range inputs {
		// The event belongs to the org addressed by the ?org= param, independent
		// of the actor's membership. It gates non-member routing: a Public rule on
		// this org can fire even when the actor is unlinked.
		input.Orgs = []int64{orgID}
		input.UserID = userID
		input.Meta = meta

		// Route the event to subscribed tasks
		routed, err := h.Router.Route(r.Context(), input)
		if err != nil {
			slog.Error("failed to route event", "err", err)
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		slog.Info("Atlassian webhook processed", "url", input.URL, "type", input.Type, "tasks_routed", routed)
	}

	fmt.Fprintf(w, "processed")
}

// AtlassianMeta is attached to an eventrouter.InputEvent's Meta field, carrying
// Atlassian-native identity that the router does not interpret.
type AtlassianMeta struct {
	AuthorAccountID   string
	AuthorDisplayName string
}

// Event-type strings set on eventrouter.InputEvent.Type by toInputEvents. They
// form a contract between the extractor (producer) and any consumer that
// dispatches on InputEvent.Type.
const (
	EventTypeCommentCreated     = "comment_created"
	EventTypeIssueCreated       = "issue_created"
	EventTypeLabelAdded         = "label_added"
	EventTypeIssueAssigned      = "issue_assigned"
	EventTypeIssueStatusChanged = "issue_status_changed"
)

// toInputEvents extracts the routable events from a Jira webhook payload: one
// per change it reports, as a single jira:issue_updated can both add labels and
// assign the issue. Every event of a payload shares its actor, which is
// returned once as meta for the caller to set on each event's Meta. It returns
// no events for payloads that should be ignored.
func toInputEvents(body []byte) ([]eventrouter.InputEvent, AtlassianMeta, error) {
	payload, err := atlassian.ParseWebhook(body)
	if err != nil {
		return nil, AtlassianMeta{}, err
	}

	switch payload.WebhookEvent {
	case atlassian.WebhookEventCommentCreated:
		if payload.Comment == nil || payload.Issue == nil {
			return nil, AtlassianMeta{}, nil
		}
		commentBody := strings.TrimSpace(payload.Comment.Body)

		accountID := payload.Comment.Author.AccountID
		displayName := payload.Comment.Author.DisplayName
		if accountID == "" {
			return nil, AtlassianMeta{}, nil
		}

		// The expressive trigger URL is the comment itself, focused via the
		// browse URL's query param when the comment id is available. The router
		// derives the parent issue routing key from it via domain.RoutingKey.
		url := payload.Issue.CommentBrowseURL(payload.Comment.ID)
		if url == "" {
			return nil, AtlassianMeta{}, nil
		}

		description := fmt.Sprintf("%s commented on %s", displayName, payload.Issue.Key)

		return []eventrouter.InputEvent{{
			Source:      "atlassian",
			Type:        EventTypeCommentCreated,
			Description: description,
			Data:        commentBody,
			URL:         url,
			Attrs: eventrouter.Attrs{
				"mention": atlassian.Mentions(commentBody),
				"user":    {accountID},
			},
		}}, AtlassianMeta{AuthorAccountID: accountID, AuthorDisplayName: displayName}, nil

	case atlassian.WebhookEventIssueCreated:
		if payload.Issue == nil || payload.User == nil {
			return nil, AtlassianMeta{}, nil
		}

		accountID := payload.User.AccountID
		displayName := payload.User.DisplayName
		if accountID == "" {
			return nil, AtlassianMeta{}, nil
		}

		url := payload.Issue.BrowseURL()
		if url == "" {
			return nil, AtlassianMeta{}, nil
		}

		// A label or assignee set at creation arrives here, with no
		// changelog, rather than as label_added or issue_assigned, so this
		// event carries them as attrs. The "assignee" attr is the account id,
		// as for issue_assigned.
		var assignee []string
		if a := payload.Issue.Fields.Assignee; a != nil {
			assignee = []string{a.AccountID}
		}
		return []eventrouter.InputEvent{{
			Source:      "atlassian",
			Type:        EventTypeIssueCreated,
			Description: fmt.Sprintf("%s created %s", displayName, payload.Issue.Key),
			Data:        strings.TrimSpace(payload.Issue.Fields.Description),
			URL:         url,
			Attrs: issueAttrs(payload.Issue, eventrouter.Attrs{
				"label":    payload.Issue.Fields.Labels,
				"assignee": assignee,
				"user":     {accountID},
			}),
		}}, AtlassianMeta{AuthorAccountID: accountID, AuthorDisplayName: displayName}, nil

	case atlassian.WebhookEventIssueUpdated:
		if payload.Issue == nil || payload.User == nil {
			return nil, AtlassianMeta{}, nil
		}

		accountID := payload.User.AccountID
		displayName := payload.User.DisplayName
		if accountID == "" {
			return nil, AtlassianMeta{}, nil
		}

		url := payload.Issue.BrowseURL()
		if url == "" {
			return nil, AtlassianMeta{}, nil
		}

		description := strings.TrimSpace(payload.Issue.Fields.Description)
		var events []eventrouter.InputEvent
		// Emit a single event carrying all added labels in the "label" attr so
		// triggers can match a specific label via a label condition.
		if added := payload.AddedLabels(); len(added) > 0 {
			events = append(events, eventrouter.InputEvent{
				Source:      "atlassian",
				Type:        EventTypeLabelAdded,
				Description: fmt.Sprintf("%s added label(s) %s to %s", displayName, strings.Join(quote(added), ", "), payload.Issue.Key),
				Data:        description,
				Attrs:       issueAttrs(payload.Issue, eventrouter.Attrs{"label": added, "user": {accountID}}),
				URL:         url,
			})
		}
		// The "assignee" attr is the new assignee's account id, not their
		// display name, so rules match a stable identity.
		if assignee := payload.NewAssignee(); assignee != nil {
			events = append(events, eventrouter.InputEvent{
				Source:      "atlassian",
				Type:        EventTypeIssueAssigned,
				Description: fmt.Sprintf("%s assigned %s to %s", displayName, payload.Issue.Key, assignee.DisplayName),
				Data:        description,
				Attrs:       issueAttrs(payload.Issue, eventrouter.Attrs{"assignee": {assignee.AccountID}, "user": {accountID}}),
				URL:         url,
			})
		}
		// The "status" and "from" attrs are status names, as Jira shows them,
		// so rules can match a transition into or out of a column.
		if from, to, ok := payload.StatusChange(); ok {
			events = append(events, eventrouter.InputEvent{
				Source:      "atlassian",
				Type:        EventTypeIssueStatusChanged,
				Description: fmt.Sprintf("%s moved %s from %q to %q", displayName, payload.Issue.Key, from, to),
				Data:        description,
				Attrs:       issueAttrs(payload.Issue, eventrouter.Attrs{"status": {to}, "from": {from}, "user": {accountID}}),
				URL:         url,
			})
		}
		if len(events) == 0 {
			return nil, AtlassianMeta{}, nil
		}
		return events, AtlassianMeta{AuthorAccountID: accountID, AuthorDisplayName: displayName}, nil
	}

	return nil, AtlassianMeta{}, nil
}

// issueAttrs adds to attrs, and returns it, the attrs every issue event about
// issue carries: the issue's priority name and its reporter's account id, as
// they stand after the change the event reports. Each is omitted when the
// issue has none.
func issueAttrs(issue *atlassian.Issue, attrs eventrouter.Attrs) eventrouter.Attrs {
	if p := issue.Fields.Priority; p != nil && p.Name != "" {
		attrs["priority"] = []string{p.Name}
	}
	if r := issue.Fields.Reporter; r != nil && r.AccountID != "" {
		attrs["reporter"] = []string{r.AccountID}
	}
	return attrs
}

// quote returns a copy of labels with each element wrapped in double quotes,
// for inclusion in an event description.
func quote(labels []string) []string {
	out := make([]string, len(labels))
	for i, l := range labels {
		out[i] = strconv.Quote(l)
	}
	return out
}
