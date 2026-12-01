package pagerduty

import (
	"testing"

	"gotest.tools/v3/assert"
)

func TestCanonicalIncident(t *testing.T) {
	tests := []struct {
		name string
		raw  string
		want string
		ok   bool
	}{
		{"us", "https://acme.pagerduty.com/incidents/PGR0VU2", "https://acme.pagerduty.com/incidents/PGR0VU2", true},
		{"eu", "https://acme.eu.pagerduty.com/incidents/PGR0VU2", "https://acme.eu.pagerduty.com/incidents/PGR0VU2", true},
		{"timeline", "https://acme.pagerduty.com/incidents/PGR0VU2/timeline", "https://acme.pagerduty.com/incidents/PGR0VU2", true},
		{"log entries", "https://acme.eu.pagerduty.com/incidents/PGR0VU2/log_entries", "https://acme.eu.pagerduty.com/incidents/PGR0VU2", true},
		{"trailing slash", "https://acme.pagerduty.com/incidents/PGR0VU2/", "https://acme.pagerduty.com/incidents/PGR0VU2", true},
		{"query and fragment", "https://acme.pagerduty.com/incidents/PGR0VU2?tab=notes#n1", "https://acme.pagerduty.com/incidents/PGR0VU2", true},
		{"numeric id", "https://acme.pagerduty.com/incidents/Q0RIJJZL24RC6W", "https://acme.pagerduty.com/incidents/Q0RIJJZL24RC6W", true},
		{"uppercase host", "https://ACME.PagerDuty.com/incidents/PGR0VU2", "https://acme.pagerduty.com/incidents/PGR0VU2", true},
		{"hyphenated subdomain", "https://acme-prod.pagerduty.com/incidents/PGR0VU2", "https://acme-prod.pagerduty.com/incidents/PGR0VU2", true},
		{"api url", "https://api.pagerduty.com/incidents/PGR0VU2", "", false},
		{"eu api url", "https://api.eu.pagerduty.com/incidents/PGR0VU2", "", false},
		{"app host", "https://app.pagerduty.com/incidents/PGR0VU2", "", false},
		{"events host", "https://events.pagerduty.com/incidents/PGR0VU2", "", false},
		{"eu without subdomain", "https://eu.pagerduty.com/incidents/PGR0VU2", "", false},
		{"bare domain", "https://pagerduty.com/incidents/PGR0VU2", "", false},
		{"nested subdomain", "https://a.b.pagerduty.com/incidents/PGR0VU2", "", false},
		{"other domain", "https://acme.pagerduty.com.evil.com/incidents/PGR0VU2", "", false},
		{"port", "https://acme.pagerduty.com:8443/incidents/PGR0VU2", "", false},
		{"http", "http://acme.pagerduty.com/incidents/PGR0VU2", "", false},
		{"lowercase id", "https://acme.pagerduty.com/incidents/pgr0vu2", "", false},
		{"no id", "https://acme.pagerduty.com/incidents/", "", false},
		{"other resource", "https://acme.pagerduty.com/services/PF9KMXH", "", false},
		{"id with suffix", "https://acme.pagerduty.com/incidents/PGR0VU2x", "", false},
		{"not a url", "PGR0VU2", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := CanonicalIncident(tt.raw)

			assert.Equal(t, ok, tt.ok)
			assert.Equal(t, got, tt.want)
		})
	}
}
