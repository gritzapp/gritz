package harness

import (
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/gritzapp/gritz/internal/x/pagerduty"
)

// PagerDutyWebhook is a PagerDuty webhook subscription of the org, as
// PagerDuty is configured with it: the org's webhook URL and the
// subscription's signing secret.
type PagerDutyWebhook struct {
	URL    string
	Secret string

	org *Org
}

// CreatePagerDutyWebhook stores secret as one of the org's PagerDuty webhook
// secrets. No RPC adds one yet, so it is written to the store.
func (o *Org) CreatePagerDutyWebhook(label, secret string) *PagerDutyWebhook {
	t := o.server.t
	t.Helper()
	if _, err := o.server.Store.CreatePagerDutyWebhook(t.Context(), nil, o.ID, label, secret); err != nil {
		t.Fatalf("CreatePagerDutyWebhook: %v", err)
	}
	return &PagerDutyWebhook{
		URL:    fmt.Sprintf("%s/webhook/pagerduty?org=%d", o.server.URL, o.ID),
		Secret: secret,
		org:    o,
	}
}

// Send delivers the v3 payload body to the webhook, as PagerDuty does: posted
// to its URL and signed with its secret.
func (w *PagerDutyWebhook) Send(body string) *WebhookResponse {
	t := w.org.server.t
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, w.URL, strings.NewReader(body))
	if err != nil {
		t.Fatalf("Send: %v", err)
	}
	req.Header.Set(pagerduty.SignatureHeader, pagerduty.SignWebhook([]byte(body), w.Secret))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("Send: %v", err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("Send: %v", err)
	}
	return &WebhookResponse{StatusCode: resp.StatusCode, Body: string(data)}
}
