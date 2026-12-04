package protoconv_test

import (
	"testing"
	"time"

	"github.com/gritzapp/gritz/internal/domain"
	"github.com/gritzapp/gritz/internal/protoconv"
	"gotest.tools/v3/assert"
)

func TestLinkProtoRoundTrip(t *testing.T) {
	// Arrange
	link := domain.Link{
		ID:        7,
		TaskID:    42,
		Relevance: "related PR",
		URL:       "https://github.com/o/r/pull/5",
		Title:     "Fix bug",
		Kind:      "owned-pr",
		Claim:     "pr-owner",
		CreatedAt: time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC),
	}

	// Act
	got := protoconv.LinkFromProto(protoconv.LinkToProto(&link))

	// Assert
	assert.DeepEqual(t, *got, link)
}
