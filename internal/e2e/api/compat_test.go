package api_test

import (
	"net/http"
	"testing"

	"connectrpc.com/connect"
	"github.com/gritzapp/gritz/internal/compat"
	"github.com/gritzapp/gritz/internal/e2e/harness"
	gritzv1 "github.com/gritzapp/gritz/internal/proto/gritz/v1"
	"gotest.tools/v3/assert"
)

// outdatedCompat is below the cli minimum.
const outdatedCompat = "cli/0"

func TestPingRejectsOutdatedCompat(t *testing.T) {
	t.Parallel()
	// Arrange
	h := harness.New(t, nil)
	ctx, call := connect.NewClientContext(t.Context())
	call.RequestHeader().Set(compat.Header, outdatedCompat)

	// Act
	_, err := h.Org.Client.Ping(ctx, &gritzv1.PingRequest{})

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
	req.Header.Set(compat.Header, outdatedCompat)

	// Act
	resp, err := http.DefaultClient.Do(req)

	// Assert
	assert.NilError(t, err)
	defer resp.Body.Close()
	assert.Equal(t, resp.StatusCode, http.StatusBadRequest)
}
