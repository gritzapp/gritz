package agent

import (
	"bytes"
	"log/slog"
	"os"
	"path/filepath"
	"testing"

	"github.com/gritzapp/gritz/internal/x/lines"
	"gotest.tools/v3/assert"
	"gotest.tools/v3/golden"
)

// TestOpenCodeGolden feeds a real captured `opencode run --format json`
// session through handleStreamEvent and golden-asserts the rendered log output.
// Regenerate the golden with: go test ./internal/runner/agent/ -run TestOpenCodeGolden -update
func TestOpenCodeGolden(t *testing.T) {
	f, err := os.Open(filepath.Join("testdata", "opencode-session.jsonl"))
	assert.NilError(t, err)
	defer f.Close()

	// Render through a TextHandler at debug level, so step events show, with
	// the (non-deterministic) time attr dropped so the golden output is stable.
	var buf bytes.Buffer
	log := slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{
		Level: slog.LevelDebug,
		ReplaceAttr: func(_ []string, a slog.Attr) slog.Attr {
			if a.Key == slog.TimeKey {
				return slog.Attr{}
			}
			return a
		},
	}))
	agent := &OpenCodeAgent{log: &DriverLog{Logger: *log}}

	for line, err := range lines.Read(f) {
		assert.NilError(t, err)
		agent.handleStreamEvent(line)
	}

	golden.Assert(t, buf.String(), "opencode-session.golden")
}
