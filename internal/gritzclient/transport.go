package gritzclient

import (
	"net/http"

	"golang.org/x/oauth2"

	"github.com/gritzapp/gritz/internal/compat"
)

// Transport sets the auth, client-id and compat headers on every request.
// When Source is non-nil, it is asked for a Bearer token on every request.
// When ClientID is non-empty, it is sent as X-Client-ID so the server can tag
// the resulting notifications with the originator's id and the originator can
// filter them back out. Component is sent as Gritz-Compat and in the
// User-Agent.
type Transport struct {
	Transport http.RoundTripper
	Source    oauth2.TokenSource
	ClientID  string
	Component compat.Component
}

func (t *Transport) RoundTrip(req *http.Request) (*http.Response, error) {
	req = req.Clone(req.Context())
	compat.SetHeaders(req.Header, t.Component)
	if t.Source != nil {
		tok, err := t.Source.Token()
		if err != nil {
			// A RoundTripper must close the body, even on error.
			if req.Body != nil {
				req.Body.Close()
			}
			return nil, err
		}
		req.Header.Set("Authorization", "Bearer "+tok.AccessToken)
	}
	if t.ClientID != "" {
		req.Header.Set("X-Client-ID", t.ClientID)
	}
	return t.Transport.RoundTrip(req)
}

// StaticToken returns a TokenSource that always returns token.
func StaticToken(token string) oauth2.TokenSource {
	return oauth2.StaticTokenSource(&oauth2.Token{AccessToken: token})
}
