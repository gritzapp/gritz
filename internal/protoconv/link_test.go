package protoconv_test

import (
	"testing"
	"time"

	"github.com/gritzapp/gritz/internal/model"
	"github.com/gritzapp/gritz/internal/protoconv"
	"gotest.tools/v3/assert"
)

func TestLinkProtoRoundTrip(t *testing.T) {
	disabledAt := time.Date(2026, 6, 2, 9, 30, 0, 0, time.UTC)
	tests := []struct {
		name       string
		disabledAt *time.Time
	}{
		{name: "enabled"},
		{name: "disabled", disabledAt: &disabledAt},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			link := model.Link{
				ID:         7,
				TaskID:     42,
				Relevance:  "related PR",
				URL:        "https://github.com/o/r/pull/5",
				Title:      "Fix bug",
				Kind:       "owned-pr",
				Claim:      "pr-owner",
				CreatedAt:  time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC),
				DisabledAt: tt.disabledAt,
			}

			// Act
			got := protoconv.LinkFromProto(protoconv.LinkToProto(&link))

			// Assert
			assert.DeepEqual(t, *got, link)
		})
	}
}
