package api_test

import (
	"net/http"
	"testing"

	"connectrpc.com/connect"
	"github.com/gritzapp/gritz/internal/compat"
	"github.com/gritzapp/gritz/internal/e2e/harness"
	gritzv1 "github.com/gritzapp/gritz/internal/proto/gritz/v1"
	"github.com/gritzapp/gritz/internal/proto/gritz/v1/gritzv1connect"
	"gotest.tools/v3/assert"
)

func TestPingRejectsOutdatedCompat(t *testing.T) {
	t.Parallel()
	// Arrange
	h := harness.New(t, nil)
	// A bare Connect client: gritzclient sets the current Gritz-Compat.
	client := gritzv1connect.NewGritzServiceClient(http.DefaultClient, h.Server.URL)
	ctx, call := connect.NewClientContext(t.Context())
	call.RequestHeader().Set(compat.Header, "cli/0")

	// Act
	_, err := client.Ping(ctx, &gritzv1.PingRequest{})

	// Assert
	assert.Equal(t, connect.CodeOf(err), connect.CodeFailedPrecondition)
}

func TestEventsRejectsOutdatedCompat(t *testing.T) {
	t.Parallel()
	// Arrange
	h := harness.New(t, nil)
	key := h.Org.CreateKey(&gritzv1.CreateKeyRequest{Name: "notify"})
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, h.Server.URL+"/events", nil)
	assert.NilError(t, err)
	req.Header.Set("Authorization", "Bearer "+key.Token)
	req.Header.Set(compat.Header, "cli/0")

	// Act
	resp, err := http.DefaultClient.Do(req)

	// Assert
	assert.NilError(t, err)
	defer resp.Body.Close()
	assert.Equal(t, resp.StatusCode, http.StatusBadRequest)
}
