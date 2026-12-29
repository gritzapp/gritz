package harness

// HTTPResponse is the server's reply to a plain HTTP request: a webhook
// delivery, or a call outside the Connect API.
type HTTPResponse struct {
	StatusCode int
	Body       string
}
