// Package pagerduty parses and verifies PagerDuty v3 webhook deliveries and
// canonicalizes PagerDuty incident URLs.
package pagerduty

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

// SignatureHeader is the header a v3 webhook delivery is signed in.
const SignatureHeader = "X-PagerDuty-Signature"

// WebhookIDHeader is the header carrying a delivery's ID, the same across retries.
const WebhookIDHeader = "X-Webhook-Id"

// SignWebhook returns the v1 signature of body under secret, in the
// "v1=<hex>" form PagerDuty puts in SignatureHeader.
func SignWebhook(body []byte, secret string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	return "v1=" + hex.EncodeToString(mac.Sum(nil))
}

// VerifyWebhook reports whether one of header's v1 signatures is the
// HMAC-SHA256 of body under one of secrets. header is a comma-separated list
// of "v1=<hex>" entries; it holds more than one while a secret rotates.
// Entries of other versions are ignored. secrets must not be empty: an org
// without secrets is refused before its deliveries are verified.
func VerifyWebhook(body []byte, header string, secrets []string) error {
	if len(secrets) == 0 {
		panic("pagerduty: VerifyWebhook called without secrets")
	}
	if header == "" {
		return fmt.Errorf("missing %s header", SignatureHeader)
	}
	var sigs [][]byte
	for entry := range strings.SplitSeq(header, ",") {
		version, sigHex, ok := strings.Cut(strings.TrimSpace(entry), "=")
		if !ok || version != "v1" {
			continue
		}
		sig, err := hex.DecodeString(sigHex)
		if err != nil {
			continue
		}
		sigs = append(sigs, sig)
	}
	if len(sigs) == 0 {
		return errors.New("no v1 signature")
	}
	for _, secret := range secrets {
		mac := hmac.New(sha256.New, []byte(secret))
		mac.Write(body)
		expected := mac.Sum(nil)
		for _, sig := range sigs {
			if hmac.Equal(sig, expected) {
				return nil
			}
		}
	}
	return errors.New("signature mismatch")
}

// Webhook is a v3 webhook payload.
type Webhook struct {
	Event Event `json:"event"`
}

// Event is the single event a v3 payload carries.
type Event struct {
	ID           string    `json:"id"`
	EventType    string    `json:"event_type"`
	ResourceType string    `json:"resource_type"`
	OccurredAt   time.Time `json:"occurred_at"`
	// Agent is who or what caused the event, nil when PagerDuty has none.
	Agent *Reference      `json:"agent"`
	Data  json.RawMessage `json:"data"`
}

// Reference is a PagerDuty object reference (user, service, team, ...).
type Reference struct {
	ID      string `json:"id"`
	Type    string `json:"type"`
	Summary string `json:"summary"`
	HTMLURL string `json:"html_url"`
}

// Incident is the data of an event whose data.type is "incident".
type Incident struct {
	ID               string      `json:"id"`
	Number           int         `json:"number"`
	Title            string      `json:"title"`
	Status           string      `json:"status"`
	Urgency          string      `json:"urgency"`
	IncidentKey      string      `json:"incident_key"`
	HTMLURL          string      `json:"html_url"`
	Service          Reference   `json:"service"`
	EscalationPolicy Reference   `json:"escalation_policy"`
	Teams            []Reference `json:"teams"`
	Assignees        []Reference `json:"assignees"`
	// Priority is nil when the incident has no priority.
	Priority *Reference `json:"priority"`
}

// IncidentNote is the data of an incident.annotated event.
type IncidentNote struct {
	ID       string    `json:"id"`
	Content  string    `json:"content"`
	Incident Reference `json:"incident"`
}

// ParseWebhook decodes a v3 webhook payload.
func ParseWebhook(body []byte) (*Webhook, error) {
	var w Webhook
	if err := json.Unmarshal(body, &w); err != nil {
		return nil, err
	}
	return &w, nil
}

// Incident decodes e's data as an incident.
func (e *Event) Incident() (*Incident, error) {
	var inc Incident
	if err := json.Unmarshal(e.Data, &inc); err != nil {
		return nil, fmt.Errorf("decode incident: %w", err)
	}
	return &inc, nil
}

// Note decodes e's data as an incident note.
func (e *Event) Note() (*IncidentNote, error) {
	var note IncidentNote
	if err := json.Unmarshal(e.Data, &note); err != nil {
		return nil, fmt.Errorf("decode incident note: %w", err)
	}
	return &note, nil
}
