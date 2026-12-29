package harness

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/gritzapp/gritz/internal/server/a2aserver"
)

// A2AAgent is an agent of the org published over A2A, as a client is
// configured with it: its endpoint, its card and a token.
type A2AAgent struct {
	// URL is the JSON-RPC endpoint.
	URL string
	// CardURL is the agent card's URL.
	CardURL string

	org   *Org
	token string
}

// A2AAgent returns the A2A endpoint of the org's agent agentID, called with
// token as a bearer token ("" for none).
func (o *Org) A2AAgent(agentID int64, token string) *A2AAgent {
	url := fmt.Sprintf("%s/a2a/%d/%d", o.server.URL, o.ID, agentID)
	return &A2AAgent{URL: url, CardURL: url + "/.well-known/agent-card.json", org: o, token: token}
}

// Card fetches the agent card, as a client does before it has a token.
func (a *A2AAgent) Card() *WebhookResponse {
	t := a.org.server.t
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, a.CardURL, nil)
	if err != nil {
		t.Fatalf("Card: %v", err)
	}
	return a.do(req)
}

// Post posts body to the endpoint with header, A2A-Version included or not,
// and returns the raw response.
func (a *A2AAgent) Post(header http.Header, body string) *WebhookResponse {
	t := a.org.server.t
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, a.URL, strings.NewReader(body))
	if err != nil {
		t.Fatalf("Post: %v", err)
	}
	req.Header = header.Clone()
	if req.Header == nil {
		req.Header = http.Header{}
	}
	req.Header.Set("Content-Type", "application/json")
	if a.token != "" {
		req.Header.Set("Authorization", "Bearer "+a.token)
	}
	return a.do(req)
}

// Call calls method with params as an A2A 1.0 client does, and returns the
// JSON-RPC response. It fails the test unless the server answers 200 OK.
func (a *A2AAgent) Call(method string, params any) *a2aserver.Response {
	t := a.org.server.t
	t.Helper()
	data, err := json.Marshal(params)
	if err != nil {
		t.Fatalf("Call: %v", err)
	}
	body, err := json.Marshal(a2aserver.Request{JSONRPC: "2.0", ID: json.RawMessage("1"), Method: method, Params: data})
	if err != nil {
		t.Fatalf("Call: %v", err)
	}
	resp := a.Post(http.Header{a2aserver.VersionHeader: {a2aserver.ProtocolVersion}}, string(body))
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("Call %s: %d %s", method, resp.StatusCode, resp.Body)
	}
	var rpc a2aserver.Response
	if err := json.Unmarshal([]byte(resp.Body), &rpc); err != nil {
		t.Fatalf("Call %s: %v", method, err)
	}
	return &rpc
}

func (a *A2AAgent) do(req *http.Request) *WebhookResponse {
	t := a.org.server.t
	t.Helper()
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", req.Method, req.URL, err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("%s %s: %v", req.Method, req.URL, err)
	}
	return &WebhookResponse{StatusCode: resp.StatusCode, Body: string(body)}
}
