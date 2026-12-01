package pagerdutyserver

import (
	"errors"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"strconv"
	"strings"

	"github.com/gritzapp/gritz/internal/server/eventrouter"
	"github.com/gritzapp/gritz/internal/x/pagerduty"
)

// maxBodySize caps a delivery's body. PagerDuty itself drops payloads over
// 256 KB.
const maxBodySize = 1 << 20

// WebhookHandler verifies, parses and routes one PagerDuty v3 webhook delivery.
type WebhookHandler struct {
	Router Router
	Store  Store
}

func (h *WebhookHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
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

	// A missing or archived org has no secrets.
	secrets, err := h.Store.ListPagerDutyWebhookSecrets(r.Context(), nil, orgID)
	if err != nil {
		slog.Error("failed to list PagerDuty webhook secrets", "org_id", orgID, "err", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	if len(secrets) == 0 {
		slog.Warn("no PagerDuty webhook secrets configured", "org_id", orgID)
		http.Error(w, "webhook not configured", http.StatusForbidden)
		return
	}

	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBodySize))
	if err != nil {
		if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
			http.Error(w, "body too large", http.StatusRequestEntityTooLarge)
			return
		}
		slog.Error("failed to read webhook body", "err", err)
		http.Error(w, "failed to read body", http.StatusBadRequest)
		return
	}

	if err := pagerduty.VerifyWebhook(body, r.Header.Get(pagerduty.SignatureHeader), secrets); err != nil {
		slog.Error("failed to verify PagerDuty webhook signature", "org_id", orgID, "err", err)
		http.Error(w, "invalid signature", http.StatusForbidden)
		return
	}

	input, ok, err := toInputEvent(body, r.Header.Get(pagerduty.WebhookIDHeader))
	if err != nil {
		slog.Error("failed to parse PagerDuty webhook payload", "err", err)
		http.Error(w, "invalid payload", http.StatusBadRequest)
		return
	}
	if !ok {
		// The subscription may list more event types than gritz maps; a 4xx
		// would count toward PagerDuty disabling it.
		slog.Debug("ignoring PagerDuty webhook event")
		fmt.Fprintf(w, "ignored")
		return
	}
	// The event belongs to the org addressed by the ?org= param. It routes
	// without an actor, so only public triggers and link kind entries admit it.
	input.Orgs = []int64{orgID}

	routed, err := h.Router.Route(r.Context(), input)
	if err != nil {
		slog.Error("failed to route event", "err", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	slog.Info("PagerDuty webhook processed", "url", input.URL, "type", input.Type, "tasks_routed", routed)
	fmt.Fprintf(w, "processed")
}

// PagerDutyMeta is attached to an InputEvent's Meta, for logs.
type PagerDutyMeta struct {
	// EventID is the event's ID, event.id in the payload.
	EventID string
	// WebhookID is the delivery's ID, the same across retries.
	WebhookID string
}

// incidentEvents maps the PagerDuty event types whose data is an incident to
// their gritz type and the words describing them, with and without a user.
var incidentEvents = map[string]struct {
	typ     string
	verb    string // "Jane Doe <verb> #12: title"
	passive string // "#12 <passive>: title"
}{
	"incident.triggered":        {EventTypeIncidentTriggered, "triggered", "triggered"},
	"incident.acknowledged":     {EventTypeIncidentAcknowledged, "acknowledged", "acknowledged"},
	"incident.unacknowledged":   {EventTypeIncidentUnacknowledged, "unacknowledged", "unacknowledged"},
	"incident.escalated":        {EventTypeIncidentEscalated, "escalated", "escalated"},
	"incident.reassigned":       {EventTypeIncidentReassigned, "reassigned", "reassigned"},
	"incident.priority_updated": {EventTypeIncidentPriorityUpdated, "changed the priority of", "priority changed"},
	"incident.resolved":         {EventTypeIncidentResolved, "resolved", "resolved"},
	"incident.reopened":         {EventTypeIncidentReopened, "reopened", "reopened"},
}

// toInputEvent extracts the routable event from a v3 webhook payload. It
// returns false for an event type gritz doesn't handle. webhookID is the
// delivery's WebhookIDHeader, carried in Meta.
func toInputEvent(body []byte, webhookID string) (eventrouter.InputEvent, bool, error) {
	payload, err := pagerduty.ParseWebhook(body)
	if err != nil {
		return eventrouter.InputEvent{}, false, err
	}
	event := &payload.Event

	// The user who caused the event; PagerDuty has none for an integration or
	// the escalation policy.
	var user *pagerduty.Reference
	if event.Agent != nil && event.Agent.Type == "user_reference" {
		user = event.Agent
	}
	meta := PagerDutyMeta{EventID: event.ID, WebhookID: webhookID}

	if event.EventType == "incident.annotated" {
		note, err := event.Note()
		if err != nil {
			return eventrouter.InputEvent{}, false, err
		}
		description := fmt.Sprintf("Note added to %s: %s", note.Incident.ID, note.Incident.Summary)
		attrs := eventrouter.Attrs{}
		if user != nil {
			description = fmt.Sprintf("%s added a note to %s: %s", user.Summary, note.Incident.ID, note.Incident.Summary)
			attrs["user"] = []string{user.ID}
		}
		return eventrouter.InputEvent{
			Source:      Source,
			Type:        EventTypeIncidentAnnotated,
			Description: description,
			Data:        note.Content,
			URL:         note.Incident.HTMLURL,
			Attrs:       attrs,
			Details:     map[string]string{"title": note.Incident.Summary},
			Meta:        meta,
		}, true, nil
	}

	words, ok := incidentEvents[event.EventType]
	if !ok {
		return eventrouter.InputEvent{}, false, nil
	}
	inc, err := event.Incident()
	if err != nil {
		return eventrouter.InputEvent{}, false, err
	}
	var teams, assigneeIDs, assigneeNames []string
	for _, team := range inc.Teams {
		teams = append(teams, team.ID)
	}
	for _, a := range inc.Assignees {
		assigneeIDs = append(assigneeIDs, a.ID)
		assigneeNames = append(assigneeNames, a.Summary)
	}
	attrs := eventrouter.Attrs{
		"service":           {inc.Service.ID},
		"team":              teams,
		"escalation_policy": {inc.EscalationPolicy.ID},
		"urgency":           {inc.Urgency},
		"assignee":          assigneeIDs,
	}
	details := map[string]string{
		"number":       strconv.Itoa(inc.Number),
		"title":        inc.Title,
		"status":       inc.Status,
		"service":      inc.Service.Summary,
		"urgency":      inc.Urgency,
		"assignees":    strings.Join(assigneeNames, ", "),
		"incident_key": inc.IncidentKey,
	}
	if inc.Priority != nil {
		attrs["priority"] = []string{inc.Priority.Summary}
		details["priority"] = inc.Priority.Summary
	}
	// Details are shown to the agent; an empty one says nothing.
	maps.DeleteFunc(details, func(_, v string) bool { return v == "" })
	description := fmt.Sprintf("#%d %s: %s", inc.Number, words.passive, inc.Title)
	if user != nil {
		description = fmt.Sprintf("%s %s #%d: %s", user.Summary, words.verb, inc.Number, inc.Title)
		attrs["user"] = []string{user.ID}
	}
	return eventrouter.InputEvent{
		Source:      Source,
		Type:        words.typ,
		Description: description,
		Data:        inc.Title,
		URL:         inc.HTMLURL,
		Attrs:       attrs,
		Details:     details,
		Meta:        meta,
	}, true, nil
}
