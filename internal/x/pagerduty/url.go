package pagerduty

import (
	"net/url"
	"regexp"
	"strings"
)

var (
	subdomainRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)
	incidentRe  = regexp.MustCompile(`^/incidents/([A-Z0-9]+)(?:/|$)`)
)

// reservedSubdomains are PagerDuty hosts that aren't an account's web app.
var reservedSubdomains = map[string]bool{"api": true, "app": true, "events": true, "eu": true}

// CanonicalIncident returns the canonical URL of the incident raw names, and
// false if raw isn't an incident URL. It accepts the web app URL of an
// incident on a US (<sub>.pagerduty.com) or EU (<sub>.eu.pagerduty.com)
// account, drops the query, the fragment and any segments after the ID, and
// returns https://<host>/incidents/<ID>:
//
//	acme.pagerduty.com/incidents/PGR0VU2/timeline  -> acme.pagerduty.com/incidents/PGR0VU2
//	acme.eu.pagerduty.com/incidents/PGR0VU2?x=1    -> acme.eu.pagerduty.com/incidents/PGR0VU2
//
// API URLs (api.pagerduty.com/incidents/<ID>) are rejected: they don't name
// the account, so they can't map to the same canonical URL.
func CanonicalIncident(raw string) (string, bool) {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" {
		return "", false
	}
	host := strings.ToLower(u.Host)
	sub, ok := strings.CutSuffix(host, ".pagerduty.com")
	if !ok {
		return "", false
	}
	sub = strings.TrimSuffix(sub, ".eu")
	if !subdomainRe.MatchString(sub) || reservedSubdomains[sub] {
		return "", false
	}
	m := incidentRe.FindStringSubmatch(u.Path)
	if m == nil {
		return "", false
	}
	return "https://" + host + "/incidents/" + m[1], true
}
