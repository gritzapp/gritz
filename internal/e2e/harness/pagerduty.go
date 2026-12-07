package harness

import (
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/google/uuid"
	gritzv1 "github.com/gritzapp/gritz/internal/proto/gritz/v1"
	"github.com/gritzapp/gritz/internal/x/pagerduty"
)

// PagerDutyWebhook is a PagerDuty webhook subscription of the org, as
// PagerDuty is configured with it: the org's webhook URL and the
// subscription's signing secret.
type PagerDutyWebhook struct {
	URL    string
	Secret string
	// Resp is the AddPagerDutyWebhook response the webhook was made from.
	Resp *gritzv1.AddPagerDutyWebhookResponse

	org *Org
}

// CreatePagerDutyWebhook adds the request's secret as one of the org's
// PagerDuty webhook secrets, as the settings page does.
func (o *Org) CreatePagerDutyWebhook(req *gritzv1.AddPagerDutyWebhookRequest) *PagerDutyWebhook {
	t := o.server.t
	t.Helper()
	resp, err := o.Client.AddPagerDutyWebhook(t.Context(), req)
	if err != nil {
		t.Fatalf("AddPagerDutyWebhook: %v", err)
	}
	return &PagerDutyWebhook{
		URL:    fmt.Sprintf("%s/webhook/pagerduty?org=%d", o.server.URL, o.ID),
		Secret: req.Secret,
		Resp:   resp,
		org:    o,
	}
}

// Send delivers the v3 payload body to the webhook, as PagerDuty does: posted
// to its URL, signed with its secret and with a delivery ID of its own. It
// returns once the events the delivery enqueued are routed.
func (w *PagerDutyWebhook) Send(body string) *WebhookResponse {
	t := w.org.server.t
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, w.URL, strings.NewReader(body))
	if err != nil {
		t.Fatalf("Send: %v", err)
	}
	req.Header.Set(pagerduty.SignatureHeader, pagerduty.SignWebhook([]byte(body), w.Secret))
	req.Header.Set(pagerduty.WebhookIDHeader, uuid.NewString())
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("Send: %v", err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("Send: %v", err)
	}
	w.org.server.drainEvents()
	return &WebhookResponse{StatusCode: resp.StatusCode, Body: string(data)}
}
