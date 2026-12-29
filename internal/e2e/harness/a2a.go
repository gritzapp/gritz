package harness

import (
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/a2aproject/a2a-go/v2/a2a"
	"github.com/a2aproject/a2a-go/v2/a2aclient"
)

// A2AAgent is an agent of the org published over A2A, as a client is
// configured with it: its endpoint, its card and a token.
type A2AAgent struct {
	// URL is the JSON-RPC endpoint.
	URL string
	// CardURL is the agent card's URL.
	CardURL string
	// Client calls the endpoint as an A2A 1.0 JSON-RPC client, with the
	// token.
	Client *a2aclient.Client

	org   *Org
	token string
}

// A2AAgent returns the A2A endpoint of the org's agent agentID, called with
// token as a bearer token ("" for none).
func (o *Org) A2AAgent(agentID int64, token string) *A2AAgent {
	t := o.server.t
	t.Helper()
	url := fmt.Sprintf("%s/a2a/%d/%d", o.server.URL, o.ID, agentID)
	client, err := a2aclient.NewFromEndpoints(t.Context(),
		[]*a2a.AgentInterface{{URL: url, ProtocolBinding: a2a.TransportProtocolJSONRPC, ProtocolVersion: a2a.Version}},
		a2aclient.WithJSONRPCTransport(&http.Client{Transport: bearerTransport(token)}),
	)
	if err != nil {
		t.Fatalf("A2AAgent: %v", err)
	}
	return &A2AAgent{URL: url, CardURL: url + "/.well-known/agent-card.json", Client: client, org: o, token: token}
}

// bearerTransport sends each request with the token as a bearer token, or
// with none for "".
type bearerTransport string

func (b bearerTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if b != "" {
		req = req.Clone(req.Context())
		req.Header.Set("Authorization", "Bearer "+string(b))
	}
	return http.DefaultTransport.RoundTrip(req)
}

// SendMessage sends req through the client and returns the task it answers
// with. It fails the test on an error, or on a result that isn't a task.
func (a *A2AAgent) SendMessage(req *a2a.SendMessageRequest) *a2a.Task {
	t := a.org.server.t
	t.Helper()
	res, err := a.Client.SendMessage(t.Context(), req)
	if err != nil {
		t.Fatalf("SendMessage: %v", err)
	}
	task, ok := res.(*a2a.Task)
	if !ok {
		t.Fatalf("SendMessage: result %T, not a task", res)
	}
	return task
}

// GetTask gets the task req names through the client. It fails the test on
// an error.
func (a *A2AAgent) GetTask(req *a2a.GetTaskRequest) *a2a.Task {
	t := a.org.server.t
	t.Helper()
	task, err := a.Client.GetTask(t.Context(), req)
	if err != nil {
		t.Fatalf("GetTask: %v", err)
	}
	return task
}

// Card fetches the agent card, as a client does before it has a token.
func (a *A2AAgent) Card() *HTTPResponse {
	t := a.org.server.t
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, a.CardURL, nil)
	if err != nil {
		t.Fatalf("Card: %v", err)
	}
	return a.do(req)
}

// Post posts body to the endpoint with header, A2A-Version included or not,
// and returns the raw response, for what an A2A client can't send or can't
// show: a malformed request, another version, an HTTP status.
func (a *A2AAgent) Post(header http.Header, body string) *HTTPResponse {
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

func (a *A2AAgent) do(req *http.Request) *HTTPResponse {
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
	return &HTTPResponse{StatusCode: resp.StatusCode, Body: string(body)}
}
